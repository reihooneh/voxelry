package physics

import (
	"math"
	"testing"
)

func TestTablesAreMonotoneBetweenEdges(t *testing.T) {
	for id, m := range Materials {
		if len(m.E) != len(m.MuRho) {
			t.Fatalf("%s: table length mismatch", id)
		}
		for i := 1; i < len(m.E); i++ {
			if m.E[i] < m.E[i-1] {
				t.Fatalf("%s: energies not sorted", id)
			}
			if m.E[i] > m.E[i-1] && m.MuRho[i] >= m.MuRho[i-1] {
				t.Fatalf("%s: μ/ρ should fall between edges at %v keV", id, m.E[i])
			}
		}
	}
}

func TestKEdges(t *testing.T) {
	pb := Materials["lead"]
	if pb.MuRhoAt(87.9) > pb.MuRhoAt(88.1)/3 {
		t.Fatal("lead K-edge missing")
	}
	io := Materials["iodine"]
	if io.MuRhoAt(33.0) > io.MuRhoAt(33.3)/3 {
		t.Fatal("iodine K-edge missing")
	}
	if math.Abs(Materials["water"].MuRhoAt(60)-0.2059) > 1e-9 {
		t.Fatal("tabulated point must be exact")
	}
}

func TestHUConversion(t *testing.T) {
	if math.Abs(MuToHU(HUToMu(123))-123) > 1e-9 {
		t.Fatal("round trip")
	}
	if math.Abs(MuToHU(0)+1000) > 1e-9 {
		t.Fatal("air must be −1000 HU")
	}
}

func TestArcherInverse(t *testing.T) {
	for name, a := range Shields {
		if math.Abs(a.Transmission(0)-1) > 1e-12 {
			t.Fatalf("%s: B(0) must be 1", name)
		}
		for _, b := range []float64{0.5, 0.1, 1e-3} {
			x := a.Thickness(b)
			if math.Abs(a.Transmission(x)-b)/b > 1e-9 {
				t.Fatalf("%s: inverse failed at %v", name, b)
			}
		}
	}
	// TG-108 reports a lead TVL near 1.7 cm for 511 keV broad beam.
	tvl := Shields["lead"].Thickness(0.1)
	if tvl < 1.4 || tvl > 1.9 {
		t.Fatalf("lead TVL %v cm out of the expected range", tvl)
	}
}
