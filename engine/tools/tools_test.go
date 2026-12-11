package tools

import (
	"encoding/json"
	"errors"
	"math"
	"strconv"
	"strings"
	"testing"

	"github.com/reihooneh/voxelry/engine/core"
	"github.com/reihooneh/voxelry/engine/physics"
)

func run(t *testing.T, id string, kv ...string) *core.Result {
	t.Helper()
	tool, ok := core.Get(id)
	if !ok {
		t.Fatalf("tool %s missing", id)
	}
	r, err := tool.Execute(vals(kv...), core.Limits{}, true)
	if err != nil {
		t.Fatalf("%s: %v", id, err)
	}
	return r
}

func statVal(t *testing.T, r *core.Result, label string) float64 {
	t.Helper()
	for _, s := range r.Stats {
		if s.Label == label {
			x, err := strconv.ParseFloat(strings.TrimSuffix(s.Value, "%"), 64)
			if err != nil {
				t.Fatalf("stat %q not numeric: %q", label, s.Value)
			}
			return x
		}
	}
	t.Fatalf("stat %q missing", label)
	return 0
}

func near(t *testing.T, what string, got, want, tol float64) {
	t.Helper()
	if math.Abs(got-want) > tol {
		t.Fatalf("%s: got %v, want %v ± %v", what, got, want, tol)
	}
}

// Every tool must be complete: docs, presets, and runnable defaults and
// presets that produce a well-formed result which round-trips through JSON.
func TestEveryToolIsComplete(t *testing.T) {
	if len(core.All()) < 12 {
		t.Errorf("suite has %d tools; at least 12 required", len(core.All()))
	}
	cats := map[string]int{}
	for _, tool := range core.All() {
		cats[tool.Category]++
		if tool.Title == "" || tool.Problem == "" || tool.Technique == "" || tool.Method == "" {
			t.Errorf("%s: missing documentation", tool.ID)
		}
		if len(tool.References) == 0 || len(tool.Limits) == 0 || len(tool.Presets) < 2 {
			t.Errorf("%s: needs references, limits and at least two presets", tool.ID)
		}
		cases := append([]core.Preset{{Name: "defaults", Values: map[string]string{}}}, tool.Presets...)
		for _, p := range cases {
			r, err := tool.Execute(p.Values, core.Limits{Browser: true}, true)
			if err != nil {
				t.Errorf("%s / %s: %v", tool.ID, p.Name, err)
				continue
			}
			if r.Headline == "" || len(r.Steps) < 3 || len(r.Stats) < 2 {
				t.Errorf("%s / %s: thin result", tool.ID, p.Name)
			}
			for _, s := range r.Stats {
				if strings.Contains(s.Value, "NaN") {
					t.Errorf("%s / %s: NaN in %s", tool.ID, p.Name, s.Label)
				}
			}
			for _, img := range r.Images {
				if img.W*img.H == 0 || len(img.Data) == 0 {
					t.Errorf("%s: empty image %s", tool.ID, img.ID)
				}
			}
			for _, ch := range r.Charts {
				for _, s := range ch.Series {
					if len(s.X) != len(s.Y) {
						t.Errorf("%s: series %s length mismatch", tool.ID, s.Name)
					}
					for _, y := range s.Y {
						if math.IsNaN(y) || math.IsInf(y, 0) {
							t.Errorf("%s: non-finite value in chart %s", tool.ID, ch.ID)
							break
						}
					}
				}
			}
			for _, l := range r.Next {
				nt, ok := core.Get(l.Tool)
				if !ok {
					t.Errorf("%s: next link to unknown tool %s", tool.ID, l.Tool)
					continue
				}
				if _, err := nt.Validate(l.Values, core.Limits{Browser: true}, true); err != nil {
					t.Errorf("%s → %s: invalid carried inputs: %v", tool.ID, l.Tool, err)
				}
			}
			if _, err := json.Marshal(r); err != nil {
				t.Errorf("%s: JSON: %v", tool.ID, err)
			}
		}
	}
	if len(cats) < 3 || len(cats) > 6 {
		t.Fatalf("want 3–6 categories, got %d", len(cats))
	}
}

// Hostile inputs must be rejected with ErrInput, never panic.
func TestHostileInputsAreRejected(t *testing.T) {
	bad := []string{"NaN", "Inf", "-Inf", "1e309", "0x10", "", "  ", "1e5000", strings.Repeat("9", 40), "<script>", "1;rm -rf /"}
	for _, tool := range core.All() {
		for _, p := range tool.Params {
			if p.Kind == core.Text {
				continue
			}
			for _, b := range bad {
				_, err := tool.Execute(map[string]string{p.Key: b}, core.Limits{}, true)
				if err == nil {
					t.Errorf("%s.%s accepted %q", tool.ID, p.Key, b)
				} else if !errors.Is(err, core.ErrInput) {
					t.Errorf("%s.%s: %q gave a non-input error %v", tool.ID, p.Key, b, err)
				}
			}
		}
		if _, err := tool.Execute(map[string]string{"evil": "1"}, core.Limits{}, true); !errors.Is(err, core.ErrInput) {
			t.Errorf("%s: unknown key must be rejected", tool.ID)
		}
	}
}

// The browser limits must be enforced on heavy parameters.
func TestBrowserLimits(t *testing.T) {
	tool, _ := core.Get("iterative")
	if _, err := tool.Validate(vals("n", "160"), core.Limits{Browser: true}, true); err == nil {
		t.Fatal("browser should not run 160-pixel iterative reconstructions")
	}
	if _, err := tool.Validate(vals("n", "160"), core.Limits{}, true); err != nil {
		t.Fatal("the server may run 160 pixels")
	}
}

func TestSpectrumMonoHVLIsExact(t *testing.T) {
	r := run(t, "spectrum", "mode", "mono", "mono", "60", "al", "0", "cu", "0")
	want := math.Ln2 / physics.Materials["aluminium"].Mu(60) * 10
	near(t, "HVL₁ of a 60 keV line", statVal(t, r, "First HVL"), want, 0.002)
	near(t, "mono homogeneity", statVal(t, r, "Homogeneity coefficient"), 1, 0.002)
	near(t, "effective energy", statVal(t, r, "Effective energy"), 60, 0.05)
}

func TestSpectrumTypicalHVLAndHardening(t *testing.T) {
	r := run(t, "spectrum", "kvp", "80", "al", "2.5")
	h1 := statVal(t, r, "First HVL")
	if h1 < 2.0 || h1 > 3.6 {
		t.Fatalf("80 kVp, 2.5 mm Al: HVL %v mm outside the clinical range", h1)
	}
	if statVal(t, r, "Second HVL") <= h1 {
		t.Fatal("a polyenergetic beam hardens: HVL₂ > HVL₁")
	}
	if statVal(t, r, "Mean energy out") <= statVal(t, r, "Mean energy in") {
		t.Fatal("the patient must harden the beam")
	}
	more := run(t, "spectrum", "kvp", "80", "al", "5")
	if statVal(t, more, "First HVL") <= h1 {
		t.Fatal("more filtration must raise the HVL")
	}
}

func TestCTNoiselessWaterIsAccurate(t *testing.T) {
	r := run(t, "ct", "phantom", "water", "n", "96", "views", "180", "dose", "0", "filter", "ramlak")
	near(t, "water ROI mean", statVal(t, r, "ROI mean"), 0, 8)
}

func TestIterativeBeatsFBPAtLowDose(t *testing.T) {
	r := run(t, "iterative", "n", "64", "views", "30", "dose", "5000", "iterations", "20", "tv", "3")
	if statVal(t, r, "Iterative RMSE") >= statVal(t, r, "FBP RMSE") {
		t.Fatal("SIRT+TV should beat FBP at low dose")
	}
}

func TestDualEnergyNoiselessIsExact(t *testing.T) {
	r := run(t, "dualenergy", "noise", "0", "iodine", "12")
	got, _ := strconv.ParseFloat(r.Tables[0].Rows[0][2], 64)
	near(t, "iodine in the full insert", got, 12, 0.01)
	half, _ := strconv.ParseFloat(r.Tables[0].Rows[1][2], 64)
	near(t, "iodine in the half insert", half, 6, 0.01)
}

func TestDualEnergyNoiseMatchesPropagation(t *testing.T) {
	r := run(t, "dualenergy", "noise", "15", "iodine", "10", "seed", "3")
	pred := statVal(t, r, "Iodine noise (predicted)")
	meas, _ := strconv.ParseFloat(r.Tables[0].Rows[0][3], 64)
	if math.Abs(meas-pred)/pred > 0.2 {
		t.Fatalf("measured iodine SD %v vs predicted %v", meas, pred)
	}
	narrow := run(t, "dualenergy", "noise", "15", "lowkvp", "100", "highkvp", "120", "highcu", "0")
	if statVal(t, narrow, "Iodine noise (predicted)") <= pred {
		t.Fatal("a narrower energy gap must amplify noise more")
	}
}

var limitsServer = core.Limits{}

func toolByID(id string) (*core.Tool, bool) { return core.Get(id) }
