// Package num holds the small numerical library every tool shares: FFTs,
// Levenberg–Marquardt, root finding, special functions, interpolation and a
// seeded random source. Standard library only.
package num

import (
	"errors"
	"math"
	"math/cmplx"
	"math/rand/v2"
)

// NextPow2 returns the smallest power of two >= n.
func NextPow2(n int) int {
	p := 1
	for p < n {
		p <<= 1
	}
	return p
}

// FFT computes an in-place radix-2 FFT. len(a) must be a power of two.
// inverse=true computes the unscaled inverse; callers divide by n.
func FFT(a []complex128, inverse bool) {
	n := len(a)
	if n&(n-1) != 0 {
		panic("FFT length must be a power of two")
	}
	for i, j := 1, 0; i < n; i++ {
		bit := n >> 1
		for ; j&bit != 0; bit >>= 1 {
			j ^= bit
		}
		j ^= bit
		if i < j {
			a[i], a[j] = a[j], a[i]
		}
	}
	sign := -1.0
	if inverse {
		sign = 1.0
	}
	for size := 2; size <= n; size <<= 1 {
		ang := sign * 2 * math.Pi / float64(size)
		wl := cmplx.Rect(1, ang)
		for start := 0; start < n; start += size {
			w := complex(1, 0)
			half := size / 2
			for k := 0; k < half; k++ {
				u := a[start+k]
				t := w * a[start+k+half]
				a[start+k] = u + t
				a[start+k+half] = u - t
				w *= wl
			}
		}
	}
}

// IFFT computes the scaled inverse FFT in place.
func IFFT(a []complex128) {
	FFT(a, true)
	s := complex(1/float64(len(a)), 0)
	for i := range a {
		a[i] *= s
	}
}

// FFT2 transforms a row-major n×n power-of-two grid in place.
func FFT2(a []complex128, n int, inverse bool) {
	row := make([]complex128, n)
	for y := 0; y < n; y++ {
		copy(row, a[y*n:(y+1)*n])
		FFT(row, inverse)
		copy(a[y*n:(y+1)*n], row)
	}
	for x := 0; x < n; x++ {
		for y := 0; y < n; y++ {
			row[y] = a[y*n+x]
		}
		FFT(row, inverse)
		for y := 0; y < n; y++ {
			a[y*n+x] = row[y]
		}
	}
	if inverse {
		s := complex(1/float64(n*n), 0)
		for i := range a {
			a[i] *= s
		}
	}
}

// FFTShift2 moves the zero frequency to the centre of an n×n grid.
func FFTShift2(a []float64, n int) []float64 {
	out := make([]float64, len(a))
	h := n / 2
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			out[((y+h)%n)*n+(x+h)%n] = a[y*n+x]
		}
	}
	return out
}

// Rand is a seeded, reproducible random source.
type Rand struct{ r *rand.Rand }

// NewRand returns a PCG source for a seed.
func NewRand(seed uint64) *Rand { return &Rand{rand.New(rand.NewPCG(seed, 0x9e3779b97f4a7c15))} }

// Float returns a uniform number in [0,1).
func (r *Rand) Float() float64 { return r.r.Float64() }

// Norm returns a standard normal deviate.
func (r *Rand) Norm() float64 { return r.r.NormFloat64() }

// Poisson samples a Poisson count: exact (Knuth) for small means, a
// continuity-corrected normal approximation above 50.
func (r *Rand) Poisson(mean float64) float64 {
	if mean <= 0 {
		return 0
	}
	if mean > 50 {
		x := math.Round(mean + math.Sqrt(mean)*r.Norm())
		if x < 0 {
			return 0
		}
		return x
	}
	l := math.Exp(-mean)
	k := 0.0
	p := 1.0
	for {
		p *= r.Float()
		if p <= l {
			return k
		}
		k++
	}
}

// NormCDF is the standard normal cumulative distribution.
func NormCDF(x float64) float64 { return 0.5 * math.Erfc(-x/math.Sqrt2) }

// NormPDF is the standard normal density.
func NormPDF(x float64) float64 { return math.Exp(-0.5*x*x) / math.Sqrt(2*math.Pi) }

// NormInv is the standard normal quantile.
func NormInv(p float64) float64 {
	if p <= 0 {
		return math.Inf(-1)
	}
	if p >= 1 {
		return math.Inf(1)
	}
	return -math.Sqrt2 * math.Erfcinv(2*p)
}

// ErrNoBracket is returned when a root is not bracketed.
var ErrNoBracket = errors.New("root not bracketed")

// Bisect finds a root of f in [a,b] to tolerance tol.
func Bisect(f func(float64) float64, a, b, tol float64) (float64, error) {
	fa, fb := f(a), f(b)
	if fa == 0 {
		return a, nil
	}
	if fb == 0 {
		return b, nil
	}
	if (fa > 0) == (fb > 0) {
		return 0, ErrNoBracket
	}
	for i := 0; i < 200 && b-a > tol; i++ {
		m := 0.5 * (a + b)
		fm := f(m)
		if (fm > 0) == (fa > 0) {
			a, fa = m, fm
		} else {
			b = m
		}
	}
	return 0.5 * (a + b), nil
}

// GoldenMax maximises a unimodal f on [a,b].
func GoldenMax(f func(float64) float64, a, b, tol float64) float64 {
	g := (math.Sqrt(5) - 1) / 2
	c := b - g*(b-a)
	d := a + g*(b-a)
	fc, fd := f(c), f(d)
	for i := 0; i < 200 && b-a > tol; i++ {
		if fc > fd {
			b, d, fd = d, c, fc
			c = b - g*(b-a)
			fc = f(c)
		} else {
			a, c, fc = c, d, fd
			d = a + g*(b-a)
			fd = f(d)
		}
	}
	return 0.5 * (a + b)
}

// LogLogInterp interpolates y(x) on log-log axes. Repeated x values mark an
// absorption edge: the lower entry applies below, the upper above.
func LogLogInterp(xs, ys []float64, x float64) float64 {
	n := len(xs)
	if x <= xs[0] {
		i := 0
		return math.Exp(math.Log(ys[i]) + (math.Log(ys[i+1])-math.Log(ys[i]))/(math.Log(xs[i+1])-math.Log(xs[i]))*(math.Log(x)-math.Log(xs[i])))
	}
	if x >= xs[n-1] {
		i := n - 2
		return math.Exp(math.Log(ys[i]) + (math.Log(ys[i+1])-math.Log(ys[i]))/(math.Log(xs[i+1])-math.Log(xs[i]))*(math.Log(x)-math.Log(xs[i])))
	}
	for i := 0; i < n-1; i++ {
		if x >= xs[i] && x < xs[i+1] {
			if xs[i+1] == xs[i] {
				continue
			}
			t := (math.Log(x) - math.Log(xs[i])) / (math.Log(xs[i+1]) - math.Log(xs[i]))
			return math.Exp(math.Log(ys[i]) + t*(math.Log(ys[i+1])-math.Log(ys[i])))
		}
	}
	return ys[n-1]
}

// Interp is linear interpolation on sorted xs (clamped at the ends).
func Interp(xs, ys []float64, x float64) float64 {
	n := len(xs)
	if x <= xs[0] {
		return ys[0]
	}
	if x >= xs[n-1] {
		return ys[n-1]
	}
	lo, hi := 0, n-1
	for hi-lo > 1 {
		m := (lo + hi) / 2
		if xs[m] <= x {
			lo = m
		} else {
			hi = m
		}
	}
	t := (x - xs[lo]) / (xs[hi] - xs[lo])
	return ys[lo] + t*(ys[hi]-ys[lo])
}

// Mean and standard deviation (n-1).
func MeanSD(a []float64) (float64, float64) {
	if len(a) == 0 {
		return math.NaN(), math.NaN()
	}
	m := 0.0
	for _, x := range a {
		m += x
	}
	m /= float64(len(a))
	if len(a) < 2 {
		return m, 0
	}
	s := 0.0
	for _, x := range a {
		s += (x - m) * (x - m)
	}
	return m, math.Sqrt(s / float64(len(a)-1))
}

// Solve solves a small dense system A x = b by Gaussian elimination with
// partial pivoting. A is row-major n×n and is not modified.
func Solve(A []float64, b []float64, n int) ([]float64, error) {
	m := append([]float64(nil), A...)
	x := append([]float64(nil), b...)
	for c := 0; c < n; c++ {
		p := c
		for r := c + 1; r < n; r++ {
			if math.Abs(m[r*n+c]) > math.Abs(m[p*n+c]) {
				p = r
			}
		}
		if math.Abs(m[p*n+c]) < 1e-300 {
			return nil, errors.New("singular matrix")
		}
		if p != c {
			for k := 0; k < n; k++ {
				m[c*n+k], m[p*n+k] = m[p*n+k], m[c*n+k]
			}
			x[c], x[p] = x[p], x[c]
		}
		for r := c + 1; r < n; r++ {
			f := m[r*n+c] / m[c*n+c]
			for k := c; k < n; k++ {
				m[r*n+k] -= f * m[c*n+k]
			}
			x[r] -= f * x[c]
		}
	}
	for r := n - 1; r >= 0; r-- {
		s := x[r]
		for k := r + 1; k < n; k++ {
			s -= m[r*n+k] * x[k]
		}
		x[r] = s / m[r*n+r]
	}
	return x, nil
}

// Invert returns the inverse of a small n×n matrix.
func Invert(A []float64, n int) ([]float64, error) {
	inv := make([]float64, n*n)
	for c := 0; c < n; c++ {
		e := make([]float64, n)
		e[c] = 1
		col, err := Solve(A, e, n)
		if err != nil {
			return nil, err
		}
		for r := 0; r < n; r++ {
			inv[r*n+c] = col[r]
		}
	}
	return inv, nil
}

// LMResult is the outcome of a Levenberg–Marquardt fit.
type LMResult struct {
	P          []float64
	Cov        []float64 // parameter covariance (scaled by residual variance)
	SSE        float64
	Iterations int
	Converged  bool
}

// LevenbergMarquardt minimises Σ (model(x_i,p) − y_i)² with a numerical
// Jacobian. Covariance is σ²(JᵀJ)⁻¹ with σ² = SSE/(n−k).
func LevenbergMarquardt(model func(x float64, p []float64) float64, xs, ys, p0 []float64, maxIter int) LMResult {
	k := len(p0)
	n := len(xs)
	p := append([]float64(nil), p0...)
	sse := func(q []float64) float64 {
		s := 0.0
		for i := range xs {
			r := model(xs[i], q) - ys[i]
			s += r * r
		}
		return s
	}
	jac := func(q []float64) []float64 {
		J := make([]float64, n*k)
		for j := 0; j < k; j++ {
			h := 1e-6 * math.Max(math.Abs(q[j]), 1e-3)
			qp := append([]float64(nil), q...)
			qm := append([]float64(nil), q...)
			qp[j] += h
			qm[j] -= h
			for i := range xs {
				J[i*k+j] = (model(xs[i], qp) - model(xs[i], qm)) / (2 * h)
			}
		}
		return J
	}
	lambda := 1e-3
	cur := sse(p)
	res := LMResult{}
	for it := 0; it < maxIter; it++ {
		res.Iterations = it + 1
		J := jac(p)
		JtJ := make([]float64, k*k)
		Jtr := make([]float64, k)
		for i := 0; i < n; i++ {
			r := ys[i] - model(xs[i], p)
			for a := 0; a < k; a++ {
				Jtr[a] += J[i*k+a] * r
				for b := 0; b < k; b++ {
					JtJ[a*k+b] += J[i*k+a] * J[i*k+b]
				}
			}
		}
		improved := false
		for tries := 0; tries < 30; tries++ {
			A := append([]float64(nil), JtJ...)
			for a := 0; a < k; a++ {
				A[a*k+a] += lambda * (JtJ[a*k+a] + 1e-12)
			}
			d, err := Solve(A, Jtr, k)
			if err != nil {
				lambda *= 10
				continue
			}
			q := make([]float64, k)
			for a := range q {
				q[a] = p[a] + d[a]
			}
			s := sse(q)
			if s < cur && !math.IsNaN(s) {
				rel := (cur - s) / math.Max(cur, 1e-300)
				p, cur = q, s
				lambda = math.Max(lambda/10, 1e-12)
				improved = true
				if rel < 1e-12 {
					res.Converged = true
				}
				break
			}
			lambda *= 10
		}
		if !improved || res.Converged {
			res.Converged = true
			break
		}
	}
	res.P = p
	res.SSE = cur
	J := jac(p)
	JtJ := make([]float64, k*k)
	for i := 0; i < n; i++ {
		for a := 0; a < k; a++ {
			for b := 0; b < k; b++ {
				JtJ[a*k+b] += J[i*k+a] * J[i*k+b]
			}
		}
	}
	if inv, err := Invert(JtJ, k); err == nil && n > k {
		s2 := cur / float64(n-k)
		for i := range inv {
			inv[i] *= s2
		}
		res.Cov = inv
	}
	return res
}

// NelderMead minimises f from x0 with initial simplex scale step.
func NelderMead(f func([]float64) float64, x0 []float64, step float64, maxIter int) ([]float64, float64) {
	n := len(x0)
	pts := make([][]float64, n+1)
	vals := make([]float64, n+1)
	for i := range pts {
		p := append([]float64(nil), x0...)
		if i > 0 {
			p[i-1] += step
		}
		pts[i] = p
		vals[i] = f(p)
	}
	order := func() {
		for i := 1; i < len(pts); i++ {
			for j := i; j > 0 && vals[j] < vals[j-1]; j-- {
				pts[j], pts[j-1] = pts[j-1], pts[j]
				vals[j], vals[j-1] = vals[j-1], vals[j]
			}
		}
	}
	at := func(c []float64, w []float64, t float64) []float64 {
		out := make([]float64, n)
		for i := range out {
			out[i] = c[i] + t*(w[i]-c[i])
		}
		return out
	}
	for it := 0; it < maxIter; it++ {
		order()
		if math.Abs(vals[n]-vals[0]) < 1e-12*(1+math.Abs(vals[0])) {
			break
		}
		c := make([]float64, n)
		for i := 0; i < n; i++ {
			for k := 0; k < n; k++ {
				c[k] += pts[i][k] / float64(n)
			}
		}
		xr := at(c, pts[n], -1)
		fr := f(xr)
		switch {
		case fr < vals[0]:
			xe := at(c, pts[n], -2)
			if fe := f(xe); fe < fr {
				pts[n], vals[n] = xe, fe
			} else {
				pts[n], vals[n] = xr, fr
			}
		case fr < vals[n-1]:
			pts[n], vals[n] = xr, fr
		default:
			xc := at(c, pts[n], 0.5)
			if fc := f(xc); fc < vals[n] {
				pts[n], vals[n] = xc, fc
			} else {
				for i := 1; i <= n; i++ {
					pts[i] = at(pts[0], pts[i], 0.5)
					vals[i] = f(pts[i])
				}
			}
		}
	}
	order()
	return pts[0], vals[0]
}

// Hessian returns a central-difference Hessian of f at x.
func Hessian(f func([]float64) float64, x []float64, h float64) []float64 {
	n := len(x)
	H := make([]float64, n*n)
	e := func(i, j int, si, sj float64) float64 {
		p := append([]float64(nil), x...)
		p[i] += si * h
		p[j] += sj * h
		return f(p)
	}
	for i := 0; i < n; i++ {
		for j := i; j < n; j++ {
			v := (e(i, j, 1, 1) - e(i, j, 1, -1) - e(i, j, -1, 1) + e(i, j, -1, -1)) / (4 * h * h)
			H[i*n+j], H[j*n+i] = v, v
		}
	}
	return H
}
