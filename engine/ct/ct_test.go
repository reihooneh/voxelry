package ct

import (
	"math"
	"testing"

	"github.com/reihooneh/voxelry/engine/num"
	"github.com/reihooneh/voxelry/engine/phantom"
	"github.com/reihooneh/voxelry/engine/physics"
)

// The analytic projection must equal a numerical line integral of the
// rasterised definition.
func TestProjectionMatchesNumericalIntegral(t *testing.T) {
	ph := phantom.Get("head")
	for _, th := range []float64{0, 0.4, 1.3, 2.9} {
		for _, s := range []float64{-0.5, 0, 0.21, 0.6} {
			want := ph.Project(th, s)
			sum := 0.0
			dt := 1e-4
			for t := -1.5; t <= 1.5; t += dt {
				x := s*math.Cos(th) - t*math.Sin(th)
				y := s*math.Sin(th) + t*math.Cos(th)
				sum += physics.HUToMu(ph.HU(x, y)) * dt * ph.FOVcm / 2
			}
			if math.Abs(sum-want) > 2e-3*math.Max(1, want) {
				t.Fatalf("θ=%v s=%v analytic %v numeric %v", th, s, want, sum)
			}
		}
	}
}

func TestFBPRecoversUniformDisc(t *testing.T) {
	ph := phantom.Get("water")
	g := NewGeometry(96, 180, ph.FOVcm)
	hu := ToHU(FBP(Sinogram(ph, g, 0, 1), g, "ramlak"))
	m, sd := ROIStats(hu, g.N, ph)
	if math.Abs(m) > 8 || sd > 8 {
		t.Fatalf("water ROI mean %v HU sd %v", m, sd)
	}
}

func TestFBPHeadRMSE(t *testing.T) {
	ph := phantom.Get("head")
	g := NewGeometry(128, 256, ph.FOVcm)
	mu := FBP(Sinogram(ph, g, 0, 1), g, "shepplogan")
	if e := RMSEHU(mu, ph.Raster(128), 128); e > 120 {
		t.Fatalf("head RMSE %v HU", e)
	}
}

func TestNoiseScalesWithDose(t *testing.T) {
	ph := phantom.Get("water")
	g := NewGeometry(64, 120, ph.FOVcm)
	sd := func(i0 float64) float64 {
		_, s := ROIStats(ToHU(FBP(Sinogram(ph, g, i0, 3), g, "ramlak")), g.N, ph)
		return s
	}
	lo, hi := sd(1e4), sd(4e4)
	if r := lo / hi; r < 1.7 || r > 2.3 {
		t.Fatalf("quadrupling dose should halve noise, ratio %v", r)
	}
}

// ⟨Ax, y⟩ = ⟨x, Aᵀy⟩ for the matched projector pair.
func TestProjectorAdjoint(t *testing.T) {
	g := NewGeometry(32, 20, 25)
	pr := NewProjector(g)
	r := num.NewRand(5)
	x := make([]float64, g.N*g.N)
	y := make([]float64, g.Views*g.Dets)
	for i := range x {
		x[i] = r.Float()
	}
	for i := range y {
		y[i] = r.Float()
	}
	ax := make([]float64, len(y))
	pr.Forward(x, AllViews(g.Views), ax)
	aty := make([]float64, len(x))
	pr.Back(y, AllViews(g.Views), aty)
	l, rr := 0.0, 0.0
	for i := range y {
		l += ax[i] * y[i]
	}
	for i := range x {
		rr += x[i] * aty[i]
	}
	if math.Abs(l-rr)/math.Abs(l) > 1e-10 {
		t.Fatalf("adjoint mismatch %v vs %v", l, rr)
	}
}

// At low dose and few views, SIRT with TV must beat FBP with either filter.
func TestIterativeBeatsFBPAtLowDose(t *testing.T) {
	ph := phantom.Get("head")
	n := 64
	g := NewGeometry(n, 30, ph.FOVcm)
	p := Sinogram(ph, g, 5000, 1)
	truth := ph.Raster(n)
	best := math.Min(RMSEHU(FBP(p, g, "ramlak"), truth, n), RMSEHU(FBP(p, g, "hann"), truth, n))
	res := Iterate(p, g, IterOptions{Method: "sirt", Iterations: 20, Relax: 0.8, TV: 3, Truth: truth})
	if it := res.RMSE[len(res.RMSE)-1]; it >= 0.8*best {
		t.Fatalf("SIRT+TV %v HU should clearly beat FBP %v HU", it, best)
	}
}

func TestSIRTResidualMonotone(t *testing.T) {
	ph := phantom.Get("head")
	g := NewGeometry(48, 30, ph.FOVcm)
	res := Iterate(Sinogram(ph, g, 0, 1), g, IterOptions{Method: "sirt", Iterations: 15, Relax: 1})
	for i := 1; i < len(res.Residual); i++ {
		if res.Residual[i] > res.Residual[i-1]+1e-12 {
			t.Fatalf("SIRT residual must not increase: %v", res.Residual)
		}
	}
}
