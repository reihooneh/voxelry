// Package ct is the tomography core: exact parallel-beam sinograms with
// Poisson noise, filtered back-projection, and a matched ray-driven
// projector/back-projector pair for iterative reconstruction (SIRT, OS-SART
// and total-variation regularisation).
package ct

import (
	"math"

	"github.com/reihooneh/voxelry/engine/num"
	"github.com/reihooneh/voxelry/engine/phantom"
	"github.com/reihooneh/voxelry/engine/physics"
)

// Geometry of a parallel-beam scan over [0, π).
type Geometry struct {
	N     int     // image is N×N pixels
	Views int     // projection angles
	Dets  int     // detector bins (odd, centred)
	FOV   float64 // field of view (cm)
}

// NewGeometry chooses a detector that covers the image diagonal.
func NewGeometry(n, views int, fov float64) Geometry {
	d := int(math.Ceil(float64(n)*math.Sqrt2)) + 3
	if d%2 == 0 {
		d++
	}
	return Geometry{N: n, Views: views, Dets: d, FOV: fov}
}

// Pixel returns the pixel size (cm); detector spacing equals it.
func (g Geometry) Pixel() float64 { return g.FOV / float64(g.N) }

// Theta returns the angle of view v.
func (g Geometry) Theta(v int) float64 { return math.Pi * float64(v) / float64(g.Views) }

// DetS returns the signed detector position (cm) of bin d.
func (g Geometry) DetS(d int) float64 { return (float64(d) - float64(g.Dets-1)/2) * g.Pixel() }

// PixelXY returns the centre (cm) of pixel (i, j) with row 0 at the top.
func (g Geometry) PixelXY(i, j int) (float64, float64) {
	h := g.Pixel()
	return (float64(i) + 0.5 - float64(g.N)/2) * h, (float64(g.N)/2 - float64(j) - 0.5) * h
}

// Sinogram returns line integrals of μ (dimensionless) for every view and
// bin. With i0 > 0 it simulates Poisson counts per ray and takes the log.
func Sinogram(ph phantom.Phantom, g Geometry, i0 float64, seed uint64) []float64 {
	p := make([]float64, g.Views*g.Dets)
	half := g.FOV / 2
	r := num.NewRand(seed)
	for v := 0; v < g.Views; v++ {
		th := g.Theta(v)
		for d := 0; d < g.Dets; d++ {
			// Average three sub-rays across the bin (detector aperture).
			s := 0.0
			for k := -1; k <= 1; k++ {
				s += ph.Project(th, (g.DetS(d)+float64(k)*g.Pixel()/3)/half)
			}
			val := s / 3
			if i0 > 0 {
				c := r.Poisson(i0 * math.Exp(-val))
				if c < 1 {
					c = 0.5
				}
				val = math.Log(i0 / c)
			}
			p[v*g.Dets+d] = val
		}
	}
	return p
}

// Filters available for FBP.
var Filters = []string{"ramlak", "shepplogan", "cosine", "hann", "none"}

// filterKernel returns the frequency response (length m) of the band-limited
// ramp of Kak & Slaney (spatial-domain definition, so no DC error) times a window.
func filterKernel(m int, tau float64, window string) []complex128 {
	h := make([]complex128, m)
	for n := 0; n < m; n++ {
		k := n
		if n > m/2 {
			k = n - m
		}
		switch {
		case k == 0:
			h[n] = complex(1/(4*tau*tau), 0)
		case k%2 != 0:
			h[n] = complex(-1/(float64(k*k)*math.Pi*math.Pi*tau*tau), 0)
		}
	}
	num.FFT(h, false)
	for n := 0; n < m; n++ {
		f := float64(n) / float64(m) // cycles per sample, 0..1
		if f > 0.5 {
			f = 1 - f
		}
		w := 1.0
		x := f / 0.5 // 0..1 of Nyquist
		switch window {
		case "shepplogan":
			if x > 0 {
				w = math.Sin(math.Pi*x/2) / (math.Pi * x / 2)
			}
		case "cosine":
			w = math.Cos(math.Pi * x / 2)
		case "hann":
			w = 0.5 * (1 + math.Cos(math.Pi*x))
		}
		h[n] *= complex(w, 0)
	}
	return h
}

// Filter applies the ramp filter to each view; "none" returns a copy
// (plain back-projection, which blurs as 1/r).
func Filter(p []float64, g Geometry, window string) []float64 {
	out := make([]float64, len(p))
	if window == "none" {
		copy(out, p)
		return out
	}
	tau := g.Pixel()
	m := num.NextPow2(2 * g.Dets)
	H := filterKernel(m, tau, window)
	buf := make([]complex128, m)
	for v := 0; v < g.Views; v++ {
		for i := range buf {
			buf[i] = 0
		}
		for d := 0; d < g.Dets; d++ {
			buf[d] = complex(p[v*g.Dets+d], 0)
		}
		num.FFT(buf, false)
		for i := range buf {
			buf[i] *= H[i]
		}
		num.IFFT(buf)
		for d := 0; d < g.Dets; d++ {
			out[v*g.Dets+d] = real(buf[d]) * tau
		}
	}
	return out
}

// BackProject smears each filtered view back across the image with linear
// interpolation and the π/V weight, giving μ in 1/cm.
func BackProject(q []float64, g Geometry) []float64 {
	img := make([]float64, g.N*g.N)
	h := g.Pixel()
	c0 := float64(g.Dets-1) / 2
	for v := 0; v < g.Views; v++ {
		th := g.Theta(v)
		ct, st := math.Cos(th), math.Sin(th)
		row := q[v*g.Dets : (v+1)*g.Dets]
		for j := 0; j < g.N; j++ {
			for i := 0; i < g.N; i++ {
				x, y := g.PixelXY(i, j)
				t := (x*ct+y*st)/h + c0
				k := int(math.Floor(t))
				if k < 0 || k >= g.Dets-1 {
					continue
				}
				f := t - float64(k)
				img[j*g.N+i] += row[k]*(1-f) + row[k+1]*f
			}
		}
	}
	w := math.Pi / float64(g.Views)
	for i := range img {
		img[i] *= w
	}
	return img
}

// FBP reconstructs μ (1/cm) from a sinogram.
func FBP(p []float64, g Geometry, window string) []float64 {
	return BackProject(Filter(p, g, window), g)
}

// ToHU converts a μ image to Hounsfield units.
func ToHU(mu []float64) []float64 {
	out := make([]float64, len(mu))
	for i, m := range mu {
		out[i] = physics.MuToHU(m)
	}
	return out
}

// Projector is a matched ray-driven forward/back projector (A and Aᵀ).
type Projector struct {
	G    Geometry
	step float64 // sample spacing along a ray, in pixels
}

// NewProjector samples each ray every half pixel.
func NewProjector(g Geometry) *Projector { return &Projector{G: g, step: 0.5} }

// walk visits every bilinear sample of ray (v,d) with its weight.
func (pr *Projector) walk(v, d int, visit func(idx int, w float64)) {
	g := pr.G
	n := float64(g.N)
	th := g.Theta(v)
	ct, st := math.Cos(th), math.Sin(th)
	s := g.DetS(d) / g.Pixel() // in pixels
	R := n / math.Sqrt2
	if math.Abs(s) >= R {
		return
	}
	half := math.Sqrt(R*R - s*s)
	ds := pr.step
	w0 := ds * g.Pixel()
	for t := -half; t <= half; t += ds {
		// Point on the ray in pixel units (x right, y up), then to (col,row).
		x := s*ct - t*st
		y := s*st + t*ct
		col := x + n/2 - 0.5
		row := n/2 - 0.5 - y
		c := int(math.Floor(col))
		r := int(math.Floor(row))
		fx := col - float64(c)
		fy := row - float64(r)
		for _, q := range [4][3]float64{{0, 0, (1 - fx) * (1 - fy)}, {1, 0, fx * (1 - fy)}, {0, 1, (1 - fx) * fy}, {1, 1, fx * fy}} {
			cc, rr := c+int(q[0]), r+int(q[1])
			if cc < 0 || rr < 0 || cc >= g.N || rr >= g.N || q[2] == 0 {
				continue
			}
			visit(rr*g.N+cc, q[2]*w0)
		}
	}
}

// Forward computes A x for the views in subset (nil = all).
func (pr *Projector) Forward(x []float64, views []int, out []float64) {
	g := pr.G
	for _, v := range views {
		for d := 0; d < g.Dets; d++ {
			s := 0.0
			pr.walk(v, d, func(i int, w float64) { s += w * x[i] })
			out[v*g.Dets+d] = s
		}
	}
}

// Back computes Aᵀ y for the views in subset, adding into out.
func (pr *Projector) Back(y []float64, views []int, out []float64) {
	g := pr.G
	for _, v := range views {
		for d := 0; d < g.Dets; d++ {
			val := y[v*g.Dets+d]
			if val == 0 {
				continue
			}
			pr.walk(v, d, func(i int, w float64) { out[i] += w * val })
		}
	}
}

// AllViews lists 0..V-1.
func AllViews(v int) []int {
	out := make([]int, v)
	for i := range out {
		out[i] = i
	}
	return out
}

// IterOptions configures iterative reconstruction.
type IterOptions struct {
	Method     string // "sirt" or "ossart"
	Iterations int
	Relax      float64 // relaxation λ
	TV         float64 // total-variation step weight (0 = off)
	Truth      []float64
	Budget     func() bool // returns false to stop early (time budget)
}

// IterResult holds the image and convergence history.
type IterResult struct {
	Image    []float64
	Residual []float64 // relative data residual ‖Ax−p‖/‖p‖ per iteration
	RMSE     []float64 // HU error vs truth per iteration (when truth given)
	Done     int
}

// Iterate runs SIRT or OS-SART with non-negativity and optional TV steps.
func Iterate(p []float64, g Geometry, o IterOptions) IterResult {
	pr := NewProjector(g)
	n := g.N * g.N
	x := make([]float64, n)
	ones := make([]float64, n)
	for i := range ones {
		ones[i] = 1
	}
	all := AllViews(g.Views)
	var subsets [][]int
	if o.Method == "ossart" {
		k := g.Views
		if k > 10 {
			k = 10
		}
		subsets = make([][]int, k)
		for v := 0; v < g.Views; v++ {
			subsets[v%k] = append(subsets[v%k], v)
		}
	} else {
		subsets = [][]int{all}
	}
	// Row sums (A·1) and column sums per subset (Aᵀ·1).
	rowSum := make([]float64, len(p))
	pr.Forward(ones, all, rowSum)
	colSums := make([][]float64, len(subsets))
	onesP := make([]float64, len(p))
	for i := range onesP {
		onesP[i] = 1
	}
	for k, sub := range subsets {
		colSums[k] = make([]float64, n)
		pr.Back(onesP, sub, colSums[k])
	}
	pn := 0.0
	for _, v := range p {
		pn += v * v
	}
	pn = math.Sqrt(pn)
	ax := make([]float64, len(p))
	corr := make([]float64, n)
	prev := make([]float64, n)
	res := IterResult{}
	for it := 0; it < o.Iterations; it++ {
		if o.Budget != nil && it > 0 && !o.Budget() {
			break
		}
		copy(prev, x)
		for k, sub := range subsets {
			pr.Forward(x, sub, ax)
			for _, v := range sub {
				for d := 0; d < g.Dets; d++ {
					i := v*g.Dets + d
					if rowSum[i] > 1e-12 {
						ax[i] = (p[i] - ax[i]) / rowSum[i]
					} else {
						ax[i] = 0
					}
				}
			}
			for i := range corr {
				corr[i] = 0
			}
			pr.Back(ax, sub, corr)
			for i := range x {
				if colSums[k][i] > 1e-12 {
					x[i] += o.Relax * corr[i] / colSums[k][i]
				}
				if x[i] < 0 {
					x[i] = 0
				}
			}
		}
		if o.TV > 0 {
			dp := 0.0
			for i := range x {
				d := x[i] - prev[i]
				dp += d * d
			}
			tvSteps(x, g.N, o.TV*math.Sqrt(dp))
		}
		// Convergence bookkeeping.
		pr.Forward(x, all, ax)
		r := 0.0
		for i := range p {
			d := ax[i] - p[i]
			r += d * d
		}
		res.Residual = append(res.Residual, math.Sqrt(r)/math.Max(pn, 1e-12))
		if o.Truth != nil {
			res.RMSE = append(res.RMSE, RMSEHU(x, o.Truth, g.N))
		}
		res.Done = it + 1
	}
	res.Image = x
	return res
}

// tvSteps takes normalised gradient-descent steps on isotropic total
// variation. As in ASD-POCS (Sidky & Pan 2008), the total step length is tied
// to how far the last data-consistency update moved the image, so the
// regulariser never overpowers the measurements.
func tvSteps(x []float64, n int, stepLen float64) {
	const eps = 1e-8
	if stepLen <= 0 {
		return
	}
	g := make([]float64, len(x))
	for step := 0; step < 10; step++ {
		for i := range g {
			g[i] = 0
		}
		at := func(i, j int) float64 {
			if i < 0 {
				i = 0
			}
			if j < 0 {
				j = 0
			}
			if i >= n {
				i = n - 1
			}
			if j >= n {
				j = n - 1
			}
			return x[j*n+i]
		}
		for j := 0; j < n; j++ {
			for i := 0; i < n; i++ {
				c := at(i, j)
				dx := c - at(i-1, j)
				dy := c - at(i, j-1)
				d1 := math.Sqrt(dx*dx + dy*dy + eps)
				dx2 := at(i+1, j) - c
				dy2 := at(i+1, j) - at(i+1, j-1)
				d2 := math.Sqrt(dx2*dx2 + dy2*dy2 + eps)
				dx3 := at(i, j+1) - at(i-1, j+1)
				dy3 := at(i, j+1) - c
				d3 := math.Sqrt(dx3*dx3 + dy3*dy3 + eps)
				g[j*n+i] = (dx+dy)/d1 - dx2/d2 - dy3/d3
			}
		}
		norm := 0.0
		for _, v := range g {
			norm += v * v
		}
		norm = math.Sqrt(norm)
		if norm == 0 {
			return
		}
		a := stepLen / 10 / norm
		for i := range x {
			x[i] -= a * g[i]
			if x[i] < 0 {
				x[i] = 0
			}
		}
	}
}

// RMSEHU compares a μ image with a HU truth over soft-tissue pixels
// (truth between −200 and +200 HU), where streaks and noise matter clinically
// and where partial-volume pixels at bone edges do not dominate the score.
func RMSEHU(mu, truthHU []float64, n int) float64 {
	s, c := 0.0, 0
	for j := 0; j < n; j++ {
		for i := 0; i < n; i++ {
			if truthHU[j*n+i] < -200 || truthHU[j*n+i] > 200 {
				continue
			}
			d := physics.MuToHU(mu[j*n+i]) - truthHU[j*n+i]
			s += d * d
			c++
		}
	}
	return math.Sqrt(s / float64(c))
}

// ROIStats returns mean and SD (HU) of pixels inside the phantom ROI.
func ROIStats(hu []float64, n int, ph phantom.Phantom) (float64, float64) {
	var vals []float64
	for j := 0; j < n; j++ {
		for i := 0; i < n; i++ {
			x := (float64(i)+0.5)/float64(n)*2 - 1
			y := 1 - (float64(j)+0.5)/float64(n)*2
			if ph.InROI(x, y) {
				vals = append(vals, hu[j*n+i])
			}
		}
	}
	return num.MeanSD(vals)
}
