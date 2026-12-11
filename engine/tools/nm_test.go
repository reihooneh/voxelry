package tools

import (
	"math"
	"testing"

	"github.com/reihooneh/voxelry/engine/physics"
)

func TestGeneratorTmaxMoTc(t *testing.T) {
	r := run(t, "decay", "pair", "motc", "elutions", "0")
	near(t, "Tc-99m t_max", statVal(t, r, "Time to maximum daughter"), 22.9, 0.1)
}

// The closed-form Bateman solution must match RK4 integration.
func TestBatemanMatchesRK4(t *testing.T) {
	P, D := physics.Nuclides["mo99"], physics.Nuclides["tc99m"]
	lp, ld, br := P.Lambda(), D.Lambda(), 0.875
	ap, ad := 10.0, 1.5
	h := 0.01
	for i := 0; i < 4000; i++ {
		f := func(a, b float64) (float64, float64) { return -lp * a, br*lp*a*ld/lp - ld*b }
		k1a, k1b := f(ap, ad)
		k2a, k2b := f(ap+h/2*k1a, ad+h/2*k1b)
		k3a, k3b := f(ap+h/2*k2a, ad+h/2*k2b)
		k4a, k4b := f(ap+h*k3a, ad+h*k3b)
		ap += h / 6 * (k1a + 2*k2a + 2*k3a + k4a)
		ad += h / 6 * (k1b + 2*k2b + 2*k3b + k4b)
	}
	want := daughterActivity(10, 1.5, lp, ld, br, 40)
	near(t, "Bateman vs RK4 at 40 h", ad, want, 1e-8)
}

func TestSecularEquilibriumRatio(t *testing.T) {
	r := run(t, "decay", "pair", "gega", "elutions", "0")
	near(t, "Ge/Ga ratio", statVal(t, r, "Equilibrium ratio A_d/A_p"), 1, 0.001)
}

func TestShieldingTG108Numbers(t *testing.T) {
	near(t, "R_t for F-18, 1 h", DecayFactor(1, 109.77/60), 0.832, 0.002)
	r := run(t, "shielding", "nuclide", "f18", "activity", "555", "uptake", "60", "patients", "1", "distance", "1", "body", "yes")
	// 0.143 × 0.64 × 555 × 1 × 0.832 ≈ 42.3 µSv (TG-108 quotes ≈ 0.092 µSv·m²/MBq·h with body absorption).
	near(t, "dose per patient", statVal(t, r, "Dose per patient at 1 m"), 0.143*0.64*555*DecayFactor(1, 109.77/60), 0.05)
	thick := run(t, "shielding", "nuclide", "f18", "patients", "100", "distance", "2", "occupancy", "1")
	thin := run(t, "shielding", "nuclide", "f18", "patients", "100", "distance", "2", "occupancy", "0.025")
	if statVal(t, thick, "Lead") <= statVal(t, thin, "Lead") {
		t.Fatal("higher occupancy must need more lead")
	}
	far := run(t, "shielding", "patients", "1", "activity", "10", "distance", "15", "occupancy", "0.025")
	if math.Abs(statVal(t, far, "Lead")) > 1e-9 {
		t.Fatal("tiny workloads need no shielding")
	}
}
