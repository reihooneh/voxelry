package tools

import (
	"math"
	"testing"
)

func TestMTFGaussianMatchesExact(t *testing.T) {
	r := run(t, "mtf", "source", "gaussian", "sigma", "0.6", "pixel", "0.2", "noise", "0")
	got, want := statVal(t, r, "MTF50"), statVal(t, r, "Exact MTF50")
	if math.Abs(got-want)/want > 0.03 {
		t.Fatalf("MTF50 %v vs exact %v", got, want)
	}
}

func TestMTFFilterOrdering(t *testing.T) {
	sharp := run(t, "mtf", "source", "ct", "filter", "ramlak", "n", "128", "views", "360")
	soft := run(t, "mtf", "source", "ct", "filter", "hann", "n", "128", "views", "360")
	if statVal(t, soft, "MTF50") >= statVal(t, sharp, "MTF50") {
		t.Fatal("the Hann filter must be softer than Ram-Lak")
	}
}

func TestNPSParsevalAndWhiteness(t *testing.T) {
	r := run(t, "nps", "source", "white", "sigma", "10", "pairs", "4")
	integ, variance := statVal(t, r, "∫∫ NPS"), statVal(t, r, "Pixel variance")
	if math.Abs(integ-variance)/variance > 0.01 {
		t.Fatalf("Parseval: %v vs %v", integ, variance)
	}
	near(t, "white-noise variance", variance, 100, 8)
	ct := run(t, "nps", "source", "ct", "filter", "ramlak", "n", "128", "dose", "20000")
	if math.Abs(statVal(t, ct, "∫∫ NPS")-statVal(t, ct, "Pixel variance"))/statVal(t, ct, "Pixel variance") > 0.01 {
		t.Fatal("Parseval must hold for CT noise too")
	}
	hann := run(t, "nps", "source", "ct", "filter", "hann", "n", "128", "dose", "20000")
	if statVal(t, hann, "Mean frequency") >= statVal(t, ct, "Mean frequency") {
		t.Fatal("Hann-filtered noise must be coarser than Ram-Lak")
	}
}

// Hanley & McNeil (1982), Table 1: AUC 0.893, SE 0.032.
func TestROCHanleyMcNeil(t *testing.T) {
	r := run(t, "roc", "mode", "counts", "counts", "33,6,6,11,2 / 3,2,2,11,33")
	near(t, "AUC", statVal(t, r, "Empirical AUC"), 0.893, 0.001)
	near(t, "Hanley–McNeil SE", statVal(t, r, "SE (Hanley–McNeil)"), 0.032, 0.001)
	if az := statVal(t, r, "Binormal Az"); az < statVal(t, r, "Empirical AUC") || az > 0.95 {
		t.Fatalf("binormal Az %v should sit just above the trapezoidal AUC", az)
	}
}

func TestROCRecoversSimulatedReader(t *testing.T) {
	r := run(t, "roc", "mode", "simulate", "a", "1.5", "b", "1", "nnormal", "3000", "nabnormal", "3000")
	near(t, "Az", statVal(t, r, "Binormal Az"), statVal(t, r, "True Az of the simulated reader"), 0.012)
}

func TestROCRejectsBadCounts(t *testing.T) {
	tool, _ := toolByID("roc")
	for _, bad := range []string{"1,2", "a,b/c,d", "1,2,3/4,5", "0,0/0,0", "1,2/3,4;DROP", "9999999,1/1,1", ""} {
		if _, err := tool.Execute(vals("mode", "counts", "counts", bad), limitsServer, true); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}
