package api

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/reihooneh/voxelry/engine/core"
	"github.com/reihooneh/voxelry/engine/study"
)

// Reader-study rooms: the one feature that needs a server. An organiser
// creates a study; the server renders the cases and keeps the truth table
// secret; any number of readers rate the cases from their own devices; the
// organiser sees pooled ROC results. Rooms live in memory (the free Render
// instance has no persistent disk and sleeps when idle), so organisers can
// export a room and re-import it to rebuild it exactly after a restart.

const (
	studyTTL      = 12 * time.Hour
	maxStudies    = 150
	maxReaders    = 120
	studyVersion  = 1
	maxNameLength = 24
)

var nameRe = regexp.MustCompile(`^[\p{L}\p{N} ._-]{1,24}$`)
var idRe = regexp.MustCompile(`^[a-f0-9]{10}$`)

type reader struct {
	Name    string `json:"name"`
	Ratings []int  `json:"ratings"`
}

type studyRoom struct {
	ID       string
	key      string
	Settings study.Settings
	Cases    []study.Case
	Readers  []reader
	Created  time.Time
}

type studyStore struct {
	mu    sync.Mutex
	rooms map[string]*studyRoom
	now   func() time.Time
}

func newStudyStore(now func() time.Time) *studyStore {
	return &studyStore{rooms: map[string]*studyRoom{}, now: now}
}

func randHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

func (st *studyStore) sweep() {
	for id, r := range st.rooms {
		if st.now().Sub(r.Created) > studyTTL {
			delete(st.rooms, id)
		}
	}
	for len(st.rooms) >= maxStudies { // evict the oldest
		var oldest *studyRoom
		for _, r := range st.rooms {
			if oldest == nil || r.Created.Before(oldest.Created) {
				oldest = r
			}
		}
		delete(st.rooms, oldest.ID)
	}
}

func (st *studyStore) add(s study.Settings, readers []reader) (*studyRoom, error) {
	cases, err := study.Generate(s)
	if err != nil {
		return nil, err
	}
	room := &studyRoom{ID: randHex(5), key: randHex(16), Settings: s, Cases: cases, Readers: readers, Created: st.now()}
	st.mu.Lock()
	defer st.mu.Unlock()
	st.sweep()
	st.rooms[room.ID] = room
	return room, nil
}

func (st *studyStore) get(id string) (*studyRoom, bool) {
	if !idRe.MatchString(id) {
		return nil, false
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	r, ok := st.rooms[id]
	if ok && st.now().Sub(r.Created) > studyTTL {
		delete(st.rooms, id)
		return nil, false
	}
	return r, ok
}

func (s *Server) routeStudies() {
	s.studies = newStudyStore(s.cfg.Now)
	s.mux.HandleFunc("POST /v1/studies", s.createStudy)
	s.mux.HandleFunc("POST /v1/studies/import", s.importStudy)
	s.mux.HandleFunc("GET /v1/studies/{id}", s.getStudy)
	s.mux.HandleFunc("POST /v1/studies/{id}/ratings", s.rateStudy)
	s.mux.HandleFunc("GET /v1/studies/{id}/results", s.studyResults)
	s.mux.HandleFunc("GET /v1/studies/{id}/export", s.exportStudy)
}

func (s *Server) decode(w http.ResponseWriter, r *http.Request, v any, limit int64) bool {
	if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		writeErr(w, http.StatusUnsupportedMediaType, "send application/json")
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			writeErr(w, http.StatusRequestEntityTooLarge, "body too large")
		} else {
			writeErr(w, http.StatusBadRequest, "invalid JSON body")
		}
		return false
	}
	if dec.More() {
		writeErr(w, http.StatusBadRequest, "one JSON object only")
		return false
	}
	return true
}

// heavyGate applies the heavy-run limit and a concurrency slot.
func (s *Server) heavyGate(w http.ResponseWriter, r *http.Request) (func(), bool) {
	if ok, retry := s.heavy.allow(clientKey(r)); !ok {
		w.Header().Set("Retry-After", itoa(retry))
		writeErr(w, http.StatusTooManyRequests, "creation limit exceeded")
		return nil, false
	}
	select {
	case s.slots <- struct{}{}:
		return func() { <-s.slots }, true
	default:
		w.Header().Set("Retry-After", "5")
		writeErr(w, http.StatusServiceUnavailable, "server busy, try again shortly")
		return nil, false
	}
}

type createReq struct {
	Cases      int     `json:"cases"`
	Dose       float64 `json:"dose"`
	ContrastHU float64 `json:"contrastHU"`
	SizeMM     float64 `json:"sizeMM"`
	Filter     string  `json:"filter"`
}

func (s *Server) createStudy(w http.ResponseWriter, r *http.Request) {
	var req createReq
	if !s.decode(w, r, &req, 2048) {
		return
	}
	var sb [8]byte
	_, _ = rand.Read(sb[:])
	set := study.Settings{Cases: req.Cases, Dose: req.Dose, ContrastHU: req.ContrastHU, SizeMM: req.SizeMM, Filter: req.Filter,
		Seed: binary.LittleEndian.Uint64(sb[:])%(1<<40) + 1}
	if err := set.Validate(); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	done, ok := s.heavyGate(w, r)
	if !ok {
		return
	}
	defer done()
	room, err := s.studies.add(set, nil)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	s.cfg.Logger.Info("study created", "cases", set.Cases)
	writeJSON(w, http.StatusCreated, map[string]any{"ok": true, "id": room.ID, "adminKey": room.key,
		"expires": room.Created.Add(studyTTL).UTC().Format(time.RFC3339)})
}

func (s *Server) getStudy(w http.ResponseWriter, r *http.Request) {
	room, ok := s.studies.get(r.PathValue("id"))
	if !ok {
		writeErr(w, http.StatusNotFound, "study not found (it may have expired or the server restarted)")
		return
	}
	s.studies.mu.Lock()
	nReaders := len(room.Readers)
	s.studies.mu.Unlock()
	pub := room.Settings
	pub.Seed = 0
	writeJSON(w, 200, map[string]any{"ok": true, "id": room.ID, "settings": pub, "readers": nReaders, "size": study.N,
		"cases": room.Cases, "expires": room.Created.Add(studyTTL).UTC().Format(time.RFC3339)})
}

type rateReq struct {
	Name    string `json:"name"`
	Ratings []int  `json:"ratings"`
}

func (s *Server) rateStudy(w http.ResponseWriter, r *http.Request) {
	room, ok := s.studies.get(r.PathValue("id"))
	if !ok {
		writeErr(w, http.StatusNotFound, "study not found")
		return
	}
	var req rateReq
	if !s.decode(w, r, &req, 4096) {
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if !nameRe.MatchString(req.Name) {
		writeErr(w, http.StatusBadRequest, "name: 1–24 letters, digits, spaces, dots, dashes or underscores")
		return
	}
	if len(req.Ratings) != len(room.Cases) {
		writeErr(w, http.StatusBadRequest, "rate every case exactly once")
		return
	}
	for _, v := range req.Ratings {
		if v < 1 || v > 5 {
			writeErr(w, http.StatusBadRequest, "ratings are 1 to 5")
			return
		}
	}
	s.studies.mu.Lock()
	if len(room.Readers) >= maxReaders {
		s.studies.mu.Unlock()
		writeErr(w, http.StatusConflict, "this study is full")
		return
	}
	room.Readers = append(room.Readers, reader{Name: req.Name, Ratings: req.Ratings})
	s.studies.mu.Unlock()
	auc, err := rocFor(room.Cases, [][]int{req.Ratings})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"ok": true, "auc": auc["auc"], "headline": auc["headline"]})
}

// rocFor pools ratings and runs the ROC tool on them (tool chaining on the server).
func rocFor(cases []study.Case, ratings [][]int) (map[string]any, error) {
	t, _ := core.Get("roc")
	res, err := t.Execute(map[string]string{"mode": "counts", "counts": study.Counts(cases, ratings)}, core.Limits{}, true)
	if err != nil {
		return nil, err
	}
	out := map[string]any{"headline": res.Headline, "result": res}
	for _, st := range res.Stats {
		if st.Label == "Empirical AUC" {
			out["auc"] = st.Value
		}
	}
	return out, nil
}

func (s *Server) authorised(w http.ResponseWriter, r *http.Request) (*studyRoom, bool) {
	room, ok := s.studies.get(r.PathValue("id"))
	if !ok {
		writeErr(w, http.StatusNotFound, "study not found")
		return nil, false
	}
	key := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if len(key) != 32 || subtle.ConstantTimeCompare([]byte(key), []byte(room.key)) != 1 {
		writeErr(w, http.StatusForbidden, "organiser key required")
		return nil, false
	}
	return room, true
}

func (s *Server) studyResults(w http.ResponseWriter, r *http.Request) {
	room, ok := s.authorised(w, r)
	if !ok {
		return
	}
	s.studies.mu.Lock()
	readers := append([]reader(nil), room.Readers...)
	s.studies.mu.Unlock()
	truth := make([]bool, len(room.Cases))
	for i, c := range room.Cases {
		truth[i] = c.Present
	}
	per := []map[string]any{}
	all := [][]int{}
	for _, rd := range readers {
		all = append(all, rd.Ratings)
		if a, err := rocFor(room.Cases, [][]int{rd.Ratings}); err == nil {
			per = append(per, map[string]any{"name": rd.Name, "auc": a["auc"]})
		}
	}
	out := map[string]any{"ok": true, "readers": per, "truth": truth}
	if len(all) > 0 {
		pooled, err := rocFor(room.Cases, all)
		if err == nil {
			out["pooled"] = pooled["result"]
		}
	}
	writeJSON(w, 200, out)
}

type exportDoc struct {
	Version  int            `json:"version"`
	Settings study.Settings `json:"settings"`
	Readers  []reader       `json:"readers"`
}

func (s *Server) exportStudy(w http.ResponseWriter, r *http.Request) {
	room, ok := s.authorised(w, r)
	if !ok {
		return
	}
	s.studies.mu.Lock()
	doc := exportDoc{Version: studyVersion, Settings: room.Settings, Readers: append([]reader(nil), room.Readers...)}
	s.studies.mu.Unlock()
	w.Header().Set("Content-Disposition", `attachment; filename="voxelry-study-`+room.ID+`.json"`)
	writeJSON(w, 200, doc)
}

func (s *Server) importStudy(w http.ResponseWriter, r *http.Request) {
	var doc exportDoc
	if !s.decode(w, r, &doc, 64<<10) {
		return
	}
	if doc.Version != studyVersion {
		writeErr(w, http.StatusBadRequest, "unsupported export version")
		return
	}
	if err := doc.Settings.Validate(); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if len(doc.Readers) > maxReaders {
		writeErr(w, http.StatusBadRequest, "too many readers")
		return
	}
	for _, rd := range doc.Readers {
		if !nameRe.MatchString(rd.Name) || len(rd.Ratings) != doc.Settings.Cases {
			writeErr(w, http.StatusBadRequest, "invalid reader entry")
			return
		}
		for _, v := range rd.Ratings {
			if v < 1 || v > 5 {
				writeErr(w, http.StatusBadRequest, "ratings are 1 to 5")
				return
			}
		}
	}
	done, ok := s.heavyGate(w, r)
	if !ok {
		return
	}
	defer done()
	room, err := s.studies.add(doc.Settings, doc.Readers)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"ok": true, "id": room.ID, "adminKey": room.key,
		"expires": room.Created.Add(studyTTL).UTC().Format(time.RFC3339)})
}

func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}
