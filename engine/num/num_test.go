package num

import (
	"math"
	"math/cmplx"
	"testing"
)

func TestFFTMatchesDFT(t *testing.T) {
	n := 64
	a := make([]complex128, n)
	r := NewRand(1)
	for i := range a {
		a[i] = complex(r.Norm(), r.Norm())
	}
	want := make([]complex128, n)
	for k := 0; k < n; k++ {
		for j := 0; j < n; j++ {
			want[k] += a[j] * cmplx.Rect(1, -2*math.Pi*float64(j*k)/float64(n))
		}
	}
	got := append([]complex128(nil), a...)
	FFT(got, false)
	for k := range got {
		if cmplx.Abs(got[k]-want[k]) > 1e-9 {
			t.Fatalf("bin %d: got %v want %v", k, got[k], want[k])
		}
	}
	IFFT(got)
	for k := range got {
		if cmplx.Abs(got[k]-a[k]) > 1e-12 {
			t.Fatalf("round trip failed at %d", k)
		}
	}
}

func TestFFT2RoundTrip(t *testing.T) {
	n := 16
	a := make([]complex128, n*n)
	for i := range a {
		a[i] = complex(float64(i%7), 0)
	}
	b := append([]complex128(nil), a...)
	FFT2(b, n, false)
	if math.Abs(real(b[0])-func() float64 {
		s := 0.0
		for _, v := range a {
			s += real(v)
		}
		return s
	}()) > 1e-9 {
		t.Fatal("DC term should equal the sum")
	}
	FFT2(b, n, true)
	for i := range a {
		if cmplx.Abs(a[i]-b[i]) > 1e-9 {
			t.Fatal("2D round trip failed")
		}
	}
}

func TestSolveAndInvert(t *testing.T) {
	A := []float64{4, 1, 2, 1, 3, 0, 2, 0, 5}
	x, err := Solve(A, []float64{1, 2, 3}, 3)
	if err != nil {
		t.Fatal(err)
	}
	for r := 0; r < 3; r++ {
		s := 0.0
		for c := 0; c < 3; c++ {
			s += A[r*3+c] * x[c]
		}
		if math.Abs(s-float64(r+1)) > 1e-12 {
			t.Fatal("residual too large")
		}
	}
	if _, err := Solve([]float64{1, 2, 2, 4}, []float64{1, 1}, 2); err == nil {
		t.Fatal("singular system should fail")
	}
}

func TestLMRecoversExponential(t *testing.T) {
	xs := Linspace(0, 200, 12)
	ys := make([]float64, len(xs))
	for i, x := range xs {
		ys[i] = 1000 * math.Exp(-x/80)
	}
	res := LevenbergMarquardt(func(x float64, p []float64) float64 { return p[0] * math.Exp(-x/p[1]) }, xs, ys, []float64{500, 30}, 200)
	if math.Abs(res.P[1]-80) > 1e-4 || math.Abs(res.P[0]-1000) > 1e-3 {
		t.Fatalf("got %v", res.P)
	}
}

func TestRootsAndSpecial(t *testing.T) {
	r, err := Bisect(func(x float64) float64 { return x*x - 2 }, 0, 2, 1e-12)
	if err != nil || math.Abs(r-math.Sqrt2) > 1e-10 {
		t.Fatal("bisect")
	}
	if _, err := Bisect(func(x float64) float64 { return x*x + 1 }, 0, 2, 1e-9); err == nil {
		t.Fatal("expected no bracket")
	}
	if math.Abs(NormInv(0.975)-1.959963985) > 1e-6 {
		t.Fatal("NormInv")
	}
	if m := GoldenMax(func(x float64) float64 { return -(x - 3) * (x - 3) }, 0, 10, 1e-9); math.Abs(m-3) > 1e-6 {
		t.Fatal("golden")
	}
	// Edge-aware log-log interpolation picks the right side of an edge.
	xs := []float64{10, 20, 20, 40}
	ys := []float64{10, 5, 50, 20}
	if v := LogLogInterp(xs, ys, 30); v < 20 || v > 50 {
		t.Fatalf("above-edge interpolation %v", v)
	}
	if v := LogLogInterp(xs, ys, 15); v < 5 || v > 10 {
		t.Fatalf("below-edge interpolation %v", v)
	}
}

func TestPoissonMoments(t *testing.T) {
	r := NewRand(7)
	for _, m := range []float64{3, 400} {
		s, s2 := 0.0, 0.0
		n := 20000
		for i := 0; i < n; i++ {
			x := r.Poisson(m)
			s += x
			s2 += x * x
		}
		mean := s / float64(n)
		v := s2/float64(n) - mean*mean
		if math.Abs(mean-m)/m > 0.03 || math.Abs(v-m)/m > 0.06 {
			t.Fatalf("mean %v var %v for %v", mean, v, m)
		}
	}
}

// Linspace is duplicated here to keep num free of core.
func Linspace(a, b float64, n int) []float64 {
	out := make([]float64, n)
	for i := range out {
		out[i] = a + (b-a)*float64(i)/float64(n-1)
	}
	return out
}

func TestNelderMeadRosenbrock(t *testing.T) {
	f := func(p []float64) float64 { return (1-p[0])*(1-p[0]) + 100*(p[1]-p[0]*p[0])*(p[1]-p[0]*p[0]) }
	x, _ := NelderMead(f, []float64{-1.2, 1}, 0.5, 5000)
	if math.Abs(x[0]-1) > 1e-3 || math.Abs(x[1]-1) > 1e-3 {
		t.Fatalf("got %v", x)
	}
	H := Hessian(func(p []float64) float64 { return 3*p[0]*p[0] + 2*p[0]*p[1] + p[1]*p[1] }, []float64{0.3, -0.2}, 1e-3)
	if math.Abs(H[0]-6) > 1e-6 || math.Abs(H[1]-2) > 1e-6 || math.Abs(H[3]-2) > 1e-6 {
		t.Fatalf("hessian %v", H)
	}
}
