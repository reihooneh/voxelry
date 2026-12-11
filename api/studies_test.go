package api

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestStudyLifecycle(t *testing.T) {
	s := newTest(t, nil)
	w := do(s, "POST", "/v1/studies", `{"cases":8,"dose":40000,"contrastHU":25,"sizeMM":10,"filter":"hann"}`, site)
	if w.Code != 201 {
		t.Fatalf("create: %d %s", w.Code, w.Body)
	}
	var cr struct{ ID, AdminKey string }
	_ = json.Unmarshal(w.Body.Bytes(), &cr)
	g := do(s, "GET", "/v1/studies/"+cr.ID, "", site)
	if g.Code != 200 || strings.Contains(g.Body.String(), "present") || strings.Contains(g.Body.String(), `"seed":4`) {
		t.Fatalf("public view must not leak the truth: %s", g.Body.String()[:200])
	}
	room, _ := s.studies.get(cr.ID)
	perfect := make([]int, 8)
	for i, c := range room.Cases {
		perfect[i] = 1
		if c.Present {
			perfect[i] = 5
		}
	}
	body, _ := json.Marshal(map[string]any{"name": "Dr Ada", "ratings": perfect})
	rw := do(s, "POST", "/v1/studies/"+cr.ID+"/ratings", string(body), site)
	if rw.Code != 201 || !strings.Contains(rw.Body.String(), `"auc":"1"`) {
		t.Fatalf("perfect reader should score AUC 1: %d %s", rw.Code, rw.Body)
	}
	if w := do(s, "GET", "/v1/studies/"+cr.ID+"/results", "", site); w.Code != 403 {
		t.Fatal("results need the organiser key")
	}
	if w := doAuth(s, "GET", "/v1/studies/"+cr.ID+"/results", strings.Repeat("0", 32)); w.Code != 403 {
		t.Fatal("wrong key must fail")
	}
	if w := do(s, "GET", "/v1/studies/"+cr.ID+"/results?key="+cr.AdminKey, "", site); w.Code != 403 {
		t.Fatal("keys in query strings (which end up in logs) are not accepted")
	}
	res := doAuth(s, "GET", "/v1/studies/"+cr.ID+"/results", cr.AdminKey)
	if res.Code != 200 || !strings.Contains(res.Body.String(), "Dr Ada") {
		t.Fatalf("results: %d", res.Code)
	}
	exp := doAuth(s, "GET", "/v1/studies/"+cr.ID+"/export", cr.AdminKey)
	if exp.Code != 200 {
		t.Fatal("export")
	}
	imp := do(s, "POST", "/v1/studies/import", exp.Body.String(), site)
	if imp.Code != 201 {
		t.Fatalf("import: %d %s", imp.Code, imp.Body)
	}
	var ir struct{ ID string }
	_ = json.Unmarshal(imp.Body.Bytes(), &ir)
	again, _ := s.studies.get(ir.ID)
	for i := range again.Cases {
		if again.Cases[i].Present != room.Cases[i].Present {
			t.Fatal("import must rebuild the same truth table")
		}
	}
	if len(again.Readers) != 1 {
		t.Fatal("import must restore readers")
	}
}

func TestStudyRejectsBadInput(t *testing.T) {
	s := newTest(t, nil)
	for _, b := range []string{
		`{"cases":1000,"dose":40000,"contrastHU":25,"sizeMM":10,"filter":"hann"}`,
		`{"cases":8,"dose":40000,"contrastHU":25,"sizeMM":10,"filter":"hann","seed":5}`,
		`{"cases":8,"dose":"lots","contrastHU":25,"sizeMM":10,"filter":"hann"}`,
	} {
		if w := do(s, "POST", "/v1/studies", b, site); w.Code != 400 {
			t.Errorf("%s → %d", b, w.Code)
		}
	}
	if w := do(s, "GET", "/v1/studies/../../etc", "", site); w.Code == 200 {
		t.Fatal("path traversal style ids must not resolve")
	}
	w := do(s, "POST", "/v1/studies", `{"cases":6,"dose":40000,"contrastHU":25,"sizeMM":10,"filter":"hann"}`, site)
	var cr struct{ ID string }
	_ = json.Unmarshal(w.Body.Bytes(), &cr)
	for _, b := range []string{
		`{"name":"<img src=x onerror=alert(1)>","ratings":[1,2,3,4,5,1]}`,
		`{"name":"Bo","ratings":[1,2,3]}`,
		`{"name":"Bo","ratings":[1,2,3,4,5,9]}`,
		`{"name":"` + strings.Repeat("x", 40) + `","ratings":[1,2,3,4,5,1]}`,
	} {
		if w := do(s, "POST", "/v1/studies/"+cr.ID+"/ratings", b, site); w.Code != 400 {
			t.Errorf("%.50s → %d", b, w.Code)
		}
	}
	bad := `{"version":1,"settings":{"cases":8,"dose":40000,"contrastHU":25,"sizeMM":10,"filter":"hann","seed":7},"readers":[{"name":"A","ratings":[1]}]}`
	if w := do(s, "POST", "/v1/studies/import", bad, site); w.Code != 400 {
		t.Fatalf("import with wrong rating count: %d", w.Code)
	}
}

func doAuth(s *Server, method, path, key string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, nil)
	r.Header.Set("Origin", site)
	r.Header.Set("Authorization", "Bearer "+key)
	r.RemoteAddr = "203.0.113.9:4000"
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w
}

func TestForgedForwardedForDoesNotDodgeLimits(t *testing.T) {
	s := newTest(t, func(c *Config) { c.RatePerMin = 2 })
	for i := 0; i < 4; i++ {
		r := httptest.NewRequest("GET", "/v1/tools", nil)
		r.Header.Set("X-Forwarded-For", fmt.Sprintf("10.0.0.%d, 198.51.100.7", i))
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if i >= 2 && w.Code != 429 {
			t.Fatalf("request %d: forged first hops must not reset the limit (got %d)", i, w.Code)
		}
	}
}
