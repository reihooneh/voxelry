// Package api is Voxelry's HTTP service: the same engine the browser runs,
// with higher limits for heavy reconstructions, behind validation, CORS,
// per-client rate limits, a concurrency cap and structured logs.
package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/reihooneh/voxelry/engine/core"
	_ "github.com/reihooneh/voxelry/engine/tools"
)

// Version is reported by /healthz.
const Version = "1.0.0"

// Config tunes the server.
type Config struct {
	AllowedOrigins []string      // exact origins allowed by CORS
	RatePerMin     int           // requests per client per minute
	HeavyPerMin    int           // heavy runs per client per minute
	MaxBody        int64         // bytes
	RunBudget      time.Duration // time budget for one tool run
	MaxConcurrent  int           // simultaneous tool runs
	Logger         *slog.Logger
	Now            func() time.Time
}

// DefaultConfig is used in production.
func DefaultConfig() Config {
	return Config{
		AllowedOrigins: []string{"https://reihooneh.github.io"},
		RatePerMin:     60,
		HeavyPerMin:    6,
		MaxBody:        16 << 10,
		RunBudget:      20 * time.Second,
		MaxConcurrent:  2,
		Now:            time.Now,
	}
}

// Server holds the handler state.
type Server struct {
	cfg     Config
	mux     *http.ServeMux
	limits  *limiter
	heavy   *limiter
	slots   chan struct{}
	started time.Time
	openapi []byte
	studies *studyStore
}

// New builds a server.
func New(cfg Config) *Server {
	if cfg.Logger == nil {
		cfg.Logger = slog.New(slog.NewJSONHandler(io.Discard, nil))
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	s := &Server{cfg: cfg, mux: http.NewServeMux(),
		limits: newLimiter(cfg.RatePerMin, cfg.Now), heavy: newLimiter(cfg.HeavyPerMin, cfg.Now),
		slots: make(chan struct{}, max(cfg.MaxConcurrent, 1)), started: cfg.Now()}
	s.openapi = OpenAPI()
	s.mux.HandleFunc("GET /healthz", s.health)
	s.mux.HandleFunc("GET /{$}", s.index)
	s.mux.HandleFunc("GET /v1/openapi.json", s.spec)
	s.mux.HandleFunc("GET /v1/tools", s.listTools)
	s.mux.HandleFunc("GET /v1/tools/{id}", s.getTool)
	s.mux.HandleFunc("POST /v1/tools/{id}/run", s.runTool)
	s.routeStudies()
	return s
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(c int) { w.status = c; w.ResponseWriter.WriteHeader(c) }

// ServeHTTP applies the middleware chain: recovery, logging, security
// headers, CORS, rate limiting, then routing.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	start := s.cfg.Now()
	sw := &statusWriter{ResponseWriter: w, status: 200}
	defer func() {
		if rec := recover(); rec != nil {
			s.cfg.Logger.Error("panic", "path", r.URL.Path, "panic", fmt.Sprint(rec))
			writeErr(sw, http.StatusInternalServerError, "internal error")
		}
		s.cfg.Logger.Info("request", "method", r.Method, "path", r.URL.Path, "status", sw.status,
			"ms", s.cfg.Now().Sub(start).Milliseconds(), "client", clientTag(r))
	}()
	h := sw.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
	h.Set("Cache-Control", "no-store")
	h.Set("Cross-Origin-Resource-Policy", "cross-origin")
	origin := r.Header.Get("Origin")
	if origin != "" {
		if !s.originAllowed(origin) {
			writeErr(sw, http.StatusForbidden, "origin not allowed")
			return
		}
		h.Set("Access-Control-Allow-Origin", origin)
		h.Set("Vary", "Origin")
		h.Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		h.Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		h.Set("Access-Control-Max-Age", "600")
	}
	if r.Method == http.MethodOptions {
		sw.WriteHeader(http.StatusNoContent)
		return
	}
	if r.URL.Path != "/healthz" {
		if ok, retry := s.limits.allow(clientKey(r)); !ok {
			h.Set("Retry-After", strconv.Itoa(retry))
			writeErr(sw, http.StatusTooManyRequests, "rate limit exceeded")
			return
		}
	}
	s.mux.ServeHTTP(sw, r)
}

func (s *Server) originAllowed(o string) bool {
	for _, a := range s.cfg.AllowedOrigins {
		if o == a {
			return true
		}
	}
	return false
}

// clientKey identifies a client for rate limiting. Behind Render's proxy the
// real client address is the last X-Forwarded-For entry (the one the proxy
// appended); earlier entries are client-supplied and could be forged.
func clientKey(r *http.Request) string {
	if xf := r.Header.Get("X-Forwarded-For"); xf != "" {
		parts := strings.Split(xf, ",")
		last := strings.TrimSpace(parts[len(parts)-1])
		if net.ParseIP(last) != nil {
			return last
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// clientTag is a short one-way hash for logs (no raw IP addresses stored).
func clientTag(r *http.Request) string {
	h := sha256.Sum256([]byte("voxelry:" + clientKey(r)))
	return hex.EncodeToString(h[:4])
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"ok": false, "error": msg})
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{"status": "ok", "version": Version, "tools": len(core.All()),
		"uptimeSeconds": int(s.cfg.Now().Sub(s.started).Seconds())})
}

func (s *Server) index(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{"name": "Voxelry API", "version": Version,
		"docs": "/v1/openapi.json", "tools": "/v1/tools", "health": "/healthz",
		"site": "https://reihooneh.github.io/voxelry/"})
}

func (s *Server) spec(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_, _ = w.Write(s.openapi)
}

func (s *Server) listTools(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{"categories": core.Categories, "tools": core.All()})
}

func (s *Server) getTool(w http.ResponseWriter, r *http.Request) {
	t, ok := core.Get(r.PathValue("id"))
	if !ok {
		writeErr(w, http.StatusNotFound, "unknown tool")
		return
	}
	writeJSON(w, 200, t)
}

// runRequest is the body of POST /v1/tools/{id}/run.
type runRequest struct {
	Inputs map[string]json.RawMessage `json:"inputs"`
}

func (s *Server) runTool(w http.ResponseWriter, r *http.Request) {
	t, ok := core.Get(r.PathValue("id"))
	if !ok {
		writeErr(w, http.StatusNotFound, "unknown tool")
		return
	}
	if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		writeErr(w, http.StatusUnsupportedMediaType, "send application/json")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, s.cfg.MaxBody)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	var req runRequest
	if err := dec.Decode(&req); err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			writeErr(w, http.StatusRequestEntityTooLarge, "body too large")
			return
		}
		writeErr(w, http.StatusBadRequest, "body must be {\"inputs\": {…}}")
		return
	}
	if dec.More() {
		writeErr(w, http.StatusBadRequest, "one JSON object only")
		return
	}
	in := map[string]string{}
	for k, raw := range req.Inputs {
		var sv string
		if err := json.Unmarshal(raw, &sv); err == nil {
			in[k] = sv
			continue
		}
		var nv json.Number
		d := json.NewDecoder(strings.NewReader(string(raw)))
		d.UseNumber()
		if err := d.Decode(&nv); err == nil {
			in[k] = nv.String()
			continue
		}
		writeErr(w, http.StatusBadRequest, "input "+strconv.Quote(k)+" must be a string or number")
		return
	}
	if t.Heavy {
		if ok, retry := s.heavy.allow(clientKey(r)); !ok {
			w.Header().Set("Retry-After", strconv.Itoa(retry))
			writeErr(w, http.StatusTooManyRequests, "heavy-run limit exceeded")
			return
		}
	}
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	default:
		w.Header().Set("Retry-After", "5")
		writeErr(w, http.StatusServiceUnavailable, "server busy, try again shortly")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), s.cfg.RunBudget)
	defer cancel()
	budget := func() bool { return ctx.Err() == nil }
	start := s.cfg.Now()
	res, err := t.Execute(in, core.Limits{Budget: budget}, true)
	if err != nil {
		if errors.Is(err, core.ErrInput) {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		s.cfg.Logger.Error("run failed", "tool", t.ID, "err", err.Error())
		writeErr(w, http.StatusInternalServerError, "could not run this tool")
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "ms": s.cfg.Now().Sub(start).Milliseconds(), "result": res})
}

// limiter is a per-client fixed-window counter (one-minute windows) with a
// bounded table so a flood of distinct clients cannot exhaust memory.
type limiter struct {
	mu     sync.Mutex
	per    int
	now    func() time.Time
	window time.Time
	counts map[string]int
}

func newLimiter(per int, now func() time.Time) *limiter {
	return &limiter{per: per, now: now, counts: map[string]int{}}
}

func (l *limiter) allow(key string) (bool, int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if now.Sub(l.window) >= time.Minute {
		l.window = now.Truncate(time.Minute)
		l.counts = map[string]int{}
	}
	retry := int(time.Minute-now.Sub(l.window))/int(time.Second) + 1
	if len(l.counts) > 50000 {
		return false, retry
	}
	if l.counts[key] >= l.per {
		return false, retry
	}
	l.counts[key]++
	return true, 0
}
