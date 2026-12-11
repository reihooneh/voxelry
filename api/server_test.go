package api

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const site = "https://reihooneh.github.io"

func newTest(t *testing.T, mod func(*Config)) *Server {
	t.Helper()
	c := DefaultConfig()
	if mod != nil {
		mod(&c)
	}
	return New(c)
}

func do(s *Server, method, path, body, origin string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	if origin != "" {
		r.Header.Set("Origin", origin)
	}
	r.RemoteAddr = "203.0.113.9:4000"
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w
}

func TestHealthz(t *testing.T) {
	w := do(newTest(t, nil), "GET", "/healthz", "", "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"status":"ok"`) {
		t.Fatalf("healthz: %d %s", w.Code, w.Body)
	}
	if w.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("security headers missing")
	}
}

func TestCORS(t *testing.T) {
	s := newTest(t, nil)
	if w := do(s, "GET", "/v1/tools", "", site); w.Code != 200 || w.Header().Get("Access-Control-Allow-Origin") != site {
		t.Fatalf("allowed origin: %d %q", w.Code, w.Header().Get("Access-Control-Allow-Origin"))
	}
	if w := do(s, "GET", "/v1/tools", "", "https://evil.example"); w.Code != 403 || w.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("foreign origin must be refused, got %d", w.Code)
	}
	if w := do(s, "OPTIONS", "/v1/tools/ct/run", "", site); w.Code != 204 || !strings.Contains(w.Header().Get("Access-Control-Allow-Methods"), "POST") {
		t.Fatalf("preflight: %d", w.Code)
	}
}

func TestRunToolAndValidation(t *testing.T) {
	s := newTest(t, nil)
	w := do(s, "POST", "/v1/tools/spectrum/run", `{"inputs":{"kvp":100,"al":"3"}}`, site)
	if w.Code != 200 {
		t.Fatalf("run: %d %s", w.Code, w.Body)
	}
	var out struct {
		OK     bool `json:"ok"`
		Result struct {
			Headline string `json:"headline"`
		} `json:"result"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || !out.OK || out.Result.Headline == "" {
		t.Fatalf("bad body %s", w.Body)
	}
	cases := []struct {
		path, body string
		code       int
	}{
		{"/v1/tools/nope/run", `{"inputs":{}}`, 404},
		{"/v1/tools/spectrum/run", `{"inputs":{"kvp":9999}}`, 400},
		{"/v1/tools/spectrum/run", `{"inputs":{"kvp":"NaN"}}`, 400},
		{"/v1/tools/spectrum/run", `{"inputs":{"evil":"1"}}`, 400},
		{"/v1/tools/spectrum/run", `{"inputs":{"kvp":[1,2]}}`, 400},
		{"/v1/tools/spectrum/run", `{"inputs":{}, "extra":1}`, 400},
		{"/v1/tools/spectrum/run", `not json`, 400},
		{"/v1/tools/spectrum/run", `{"inputs":{}}{"inputs":{}}`, 400},
		{"/v1/tools/roc/run", `{"inputs":{"counts":"1,2/3,4; DROP TABLE"}}`, 400},
		{"/v1/tools/spectrum/run", `{"inputs":{"x":"` + strings.Repeat("a", 20000) + `"}}`, 413},
	}
	for _, c := range cases {
		if w := do(s, "POST", c.path, c.body, site); w.Code != c.code {
			t.Errorf("%s %.40s: got %d want %d (%s)", c.path, c.body, w.Code, c.code, w.Body)
		}
	}
	r := httptest.NewRequest("POST", "/v1/tools/spectrum/run", strings.NewReader(`{"inputs":{}}`))
	r.Header.Set("Content-Type", "text/plain")
	w = httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != 415 {
		t.Fatalf("content type: %d", w.Code)
	}
	if w := do(s, "DELETE", "/v1/tools", "", ""); w.Code != 405 {
		t.Fatalf("method: %d", w.Code)
	}
}

func TestHeavyRunUsesServerLimitsAndBudget(t *testing.T) {
	s := newTest(t, func(c *Config) { c.RunBudget = 300 * time.Millisecond })
	// 256 px is beyond the browser limit but allowed on the server; the tiny
	// budget forces an early stop, which must be reported, not fail.
	w := do(s, "POST", "/v1/tools/iterative/run", `{"inputs":{"n":160,"views":180,"iterations":300}}`, site)
	if w.Code != 200 {
		t.Fatalf("heavy run: %d %s", w.Code, w.Body)
	}
	if !strings.Contains(w.Body.String(), "time budget") {
		t.Fatal("an early stop must be reported")
	}
}

func TestRateLimit(t *testing.T) {
	now := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	s := newTest(t, func(c *Config) { c.RatePerMin = 3; c.Now = func() time.Time { return now } })
	for i := 0; i < 3; i++ {
		if w := do(s, "GET", "/v1/tools", "", ""); w.Code != 200 {
			t.Fatalf("request %d: %d", i, w.Code)
		}
	}
	w := do(s, "GET", "/v1/tools", "", "")
	if w.Code != 429 || w.Header().Get("Retry-After") == "" {
		t.Fatalf("expected 429 with Retry-After, got %d", w.Code)
	}
	if w := do(s, "GET", "/healthz", "", ""); w.Code != 200 {
		t.Fatal("health checks are never rate limited")
	}
	now = now.Add(61 * time.Second)
	if w := do(s, "GET", "/v1/tools", "", ""); w.Code != 200 {
		t.Fatal("window should reset")
	}
}

func TestBusyServerSheds(t *testing.T) {
	s := newTest(t, func(c *Config) { c.MaxConcurrent = 1 })
	s.slots <- struct{}{} // occupy the only slot
	if w := do(s, "POST", "/v1/tools/spectrum/run", `{"inputs":{}}`, site); w.Code != 503 {
		t.Fatalf("expected 503, got %d", w.Code)
	}
	<-s.slots
}

func TestOpenAPIListsEveryTool(t *testing.T) {
	w := do(newTest(t, nil), "GET", "/v1/openapi.json", "", "")
	var doc map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	paths := doc["paths"].(map[string]any)
	for _, id := range []string{"spectrum", "ct", "iterative", "roc", "nps", "bloch"} {
		if _, ok := paths["/v1/tools/"+id+"/run"]; !ok {
			t.Errorf("missing %s", id)
		}
	}
	if doc["openapi"] != "3.1.0" {
		t.Fatal("version")
	}
}
