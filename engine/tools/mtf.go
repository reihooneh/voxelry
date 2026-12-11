package tools

import (
	"math"
	"math/cmplx"

	"github.com/reihooneh/voxelry/engine/core"
	"github.com/reihooneh/voxelry/engine/ct"
	"github.com/reihooneh/voxelry/engine/num"
	"github.com/reihooneh/voxelry/engine/phantom"
)

// edgeMTF measures the MTF of an image containing a disc of radius R (mm)
// centred at the image centre, by the circular-edge method: oversampled
// radial ESF → LSF → |FFT|. px is the pixel size (mm).
type mtfResult struct {
	r, esf, lsf []float64
	f, mtf      []float64
	mtf50       float64
	mtf10       float64
}

func edgeMTF(img []float64, n int, px, R float64) mtfResult {
	const over = 4
	win := 16 * px
	nb := int(2 * win / px * over)
	sum := make([]float64, nb)
	cnt := make([]float64, nb)
	c := float64(n) / 2
	for j := 0; j < n; j++ {
		for i := 0; i < n; i++ {
			dx := (float64(i) + 0.5 - c) * px
			dy := (float64(j) + 0.5 - c) * px
			r := math.Hypot(dx, dy) - R
			if r < -win || r >= win {
				continue
			}
			b := int((r + win) / (px / over))
			if b >= 0 && b < nb {
				sum[b] += img[j*n+i]
				cnt[b]++
			}
		}
	}
	res := mtfResult{}
	dr := px / over
	for b := 0; b < nb; b++ {
		if cnt[b] == 0 {
			// Fill rare empty bins from the neighbour.
			if b > 0 {
				sum[b], cnt[b] = sum[b-1]/math.Max(cnt[b-1], 1), 1
			}
		}
		res.r = append(res.r, -win+(float64(b)+0.5)*dr)
		res.esf = append(res.esf, sum[b]/math.Max(cnt[b], 1))
	}
	// LSF by central differences (sign so the edge is positive), Hann window.
	res.lsf = make([]float64, nb)
	for b := 1; b < nb-1; b++ {
		res.lsf[b] = -(res.esf[b+1] - res.esf[b-1]) / (2 * dr)
	}
	tot := 0.0
	for _, x := range res.lsf {
		tot += x
	}
	if tot < 0 {
		for i := range res.lsf {
			res.lsf[i] = -res.lsf[i]
		}
	}
	m := num.NextPow2(nb * 4)
	buf := make([]complex128, m)
	for b := 0; b < nb; b++ {
		buf[b] = complex(res.lsf[b]*tukey(float64(b)+0.5, float64(nb), 0.5), 0)
	}
	num.FFT(buf, false)
	dc := cmplx.Abs(buf[0])
	nyq := 1 / (2 * px)
	for k := 0; k < m/2; k++ {
		f := float64(k) / (float64(m) * dr)
		if f > 1.2*nyq {
			break
		}
		res.f = append(res.f, f)
		res.mtf = append(res.mtf, cmplx.Abs(buf[k])/dc)
	}
	res.mtf50 = crossing(res.f, res.mtf, 0.5)
	res.mtf10 = crossing(res.f, res.mtf, 0.1)
	return res
}

// tukey is a tapered-cosine window: flat in the middle, Hann-like tails
// over a fraction alpha of the length (keeps the LSF peak untouched).
func tukey(x, n, alpha float64) float64 {
	u := x / n
	edge := alpha / 2
	switch {
	case u < edge:
		return 0.5 - 0.5*math.Cos(math.Pi*u/edge)
	case u > 1-edge:
		return 0.5 - 0.5*math.Cos(math.Pi*(1-u)/edge)
	}
	return 1
}

func crossing(f, y []float64, level float64) float64 {
	for i := 1; i < len(y); i++ {
		if y[i] < level && y[i-1] >= level {
			return f[i-1] + (level-y[i-1])/(y[i]-y[i-1])*(f[i]-f[i-1])
		}
	}
	return math.NaN()
}

func init() {
	core.Register(&core.Tool{
		ID: "mtf", Category: "Image quality", Title: "Sharpness: MTF from an edge",
		Problem:   "How much fine detail does this imaging system keep, as a single curve and an MTF50 number?",
		Technique: "Circular-edge method: 4× oversampled radial edge-spread function, differentiation, Tukey window, FFT",
		Keywords:  []string{"mtf", "modulation transfer function", "resolution", "sharpness", "edge spread", "line spread", "mtf50", "slanted edge"},
		Params: []core.Param{
			choice("source", "Image to measure", "ct", "ct", "CT reconstruction of an edge rod", "gaussian", "Synthetic edge with Gaussian blur (has an exact answer)"),
			filterParam("ramlak"),
			integer("n", "CT image size", "px", 64, 256, "128", ""),
			integer("views", "CT views", "", 30, 720, "360", ""),
			number("dose", "CT photons per ray (0 = noiseless)", "", 0, 1e7, 1000, "0", ""),
			number("sigma", "Gaussian blur σ (synthetic)", "mm", 0.1, 3, 0.05, "0.6", ""),
			number("pixel", "Pixel size (synthetic)", "mm", 0.05, 1, 0.01, "0.2", ""),
			number("noise", "Noise (synthetic, % of edge contrast)", "%", 0, 20, 0.5, "0", ""),
			seedParam(),
		},
		Presets: []core.Preset{
			{Name: "CT, Ram-Lak filter", Values: vals("source", "ct", "filter", "ramlak", "n", "128", "views", "360", "dose", "0")},
			{Name: "CT, Hann filter (softer)", Values: vals("source", "ct", "filter", "hann", "n", "128", "views", "360", "dose", "0")},
			{Name: "Check: Gaussian σ = 0.6 mm", Values: vals("source", "gaussian", "sigma", "0.6", "pixel", "0.2", "noise", "0")},
		},
		Method: "Every pixel near the rod's boundary is binned by its signed distance to the edge in quarter-pixel bins, giving an oversampled edge-spread function (ESF) from many sub-pixel positions. Its derivative is the line-spread function (LSF); after a Tukey window that tapers only the tails, MTF(f) = |F{LSF}(f)|/|F{LSF}(0)|. MTF50 and MTF10 are where the curve crosses 0.5 and 0.1. For a Gaussian blur of σ the exact answer is MTF(f) = e^(−2π²σ²f²).",
		References: []string{
			"Judy P.F., Med. Phys. 3 (1976) 233 — the CT line-spread function",
			"Richard S. et al., Med. Phys. 39 (2012) 4115 — task-based CT image quality with circular edges",
			"ISO 12233:2017 — slanted-edge resolution measurement",
		},
		Limits: []string{
			"Assumes a shift-invariant, isotropic system; CT resolution varies across the field of view.",
			"Noise in the ESF becomes high-frequency noise in the MTF; raise the dose or average more edge.",
			"Non-linear reconstructions (e.g. TV) have contrast-dependent MTFs, so measure at the contrast you care about.",
		},
		Run: runMTF,
	})
}

func runMTF(v core.Values) (*core.Result, error) {
	var img []float64
	var n int
	var px, R float64
	var label string
	exact := false
	sigma := v.Num("sigma")
	if v.Str("source") == "gaussian" {
		px = v.Num("pixel")
		R = 40 * px
		n = 128
		rnd := num.NewRand(uint64(v.Int("seed")))
		img = make([]float64, n*n)
		c := float64(n) / 2
		for j := 0; j < n; j++ {
			for i := 0; i < n; i++ {
				r := math.Hypot((float64(i)+0.5-c)*px, (float64(j)+0.5-c)*px)
				img[j*n+i] = 0.5*math.Erfc((r-R)/(sigma*math.Sqrt2)) + v.Num("noise")/100*rnd.Norm()
			}
		}
		label = sf("synthetic edge, σ = %s mm", core.F(sigma, 3))
		exact = true
	} else {
		if v.Str("filter") == "none" {
			return nil, core.InputError("filter", "an unfiltered back-projection has no meaningful MTF; pick a filter")
		}
		dose := v.Num("dose")
		if dose > 0 && dose < 100 {
			return nil, core.InputError("dose", "use 0 (noiseless) or at least 100 photons per ray")
		}
		ph := phantom.Get("edge")
		n = v.Int("n")
		g := ct.NewGeometry(n, v.Int("views"), ph.FOVcm)
		img = ct.ToHU(ct.FBP(ct.Sinogram(ph, g, dose, uint64(v.Int("seed"))), g, v.Str("filter")))
		px = g.Pixel() * 10
		R = 0.35 * ph.FOVcm / 2 * 10
		label = sf("CT edge rod, %s filter, %d px", v.Str("filter"), n)
	}
	m := edgeMTF(img, n, px, R)
	nyq := 1 / (2 * px)
	res := &core.Result{
		Headline: sf("MTF50 = %s lp/mm, MTF10 = %s lp/mm (%s); the pixel Nyquist limit is %s lp/mm.", core.F(m.mtf50, 3), core.F(m.mtf10, 3), label, core.F(nyq, 3)),
		Stats: []core.Stat{
			stat("MTF50", m.mtf50, 3, "lp/mm"),
			stat("MTF10", m.mtf10, 3, "lp/mm"),
			stat("Nyquist frequency", nyq, 3, "lp/mm"),
			stat("Pixel size", px, 3, "mm"),
		},
	}
	series := []core.Series{{Name: "Measured MTF", X: m.f, Y: m.mtf}}
	if exact {
		ya := make([]float64, len(m.f))
		for i, f := range m.f {
			ya[i] = math.Exp(-2 * math.Pi * math.Pi * sigma * sigma * f * f)
		}
		series = append(series, core.Series{Name: "Exact e^(−2π²σ²f²)", X: m.f, Y: ya, Dashed: true})
		f50 := math.Sqrt(math.Ln2/2) / (math.Pi * sigma)
		res.Stats = append(res.Stats, stat("Exact MTF50", f50, 3, "lp/mm"))
	}
	res.Charts = []core.Chart{
		{ID: "mtf", Title: "Modulation transfer function", XLabel: "Spatial frequency (lp/mm)", YLabel: "MTF", Series: series,
			Markers: []core.Marker{{Axis: "x", At: nyq, Label: "Nyquist"}, {Axis: "y", At: 0.5, Label: "50%"}}},
		{ID: "esf", Title: "Edge-spread function (oversampled)", XLabel: "Distance from edge (mm)", YLabel: "Value", Series: []core.Series{{Name: "ESF", X: m.r, Y: m.esf, Points: true}}},
		{ID: "lsf", Title: "Line-spread function", XLabel: "Distance from edge (mm)", YLabel: "dESF/dr", Series: []core.Series{{Name: "LSF", X: m.r, Y: m.lsf}}},
	}
	lo, hi := core.AutoRange(img)
	res.Images = []core.Image{core.NewImage("edge", "Measured image", n, n, img, lo, hi, "", "grey")}
	res.Steps = []string{
		sf("Bin every pixel within ±16 pixels of the %s mm-radius edge by its distance to the edge, in %s mm bins (4× oversampling).", core.F(R, 3), core.F(px/4, 3)),
		"Average each bin to get the ESF; many pixels at different sub-pixel offsets fill in the curve.",
		"Differentiate (central differences) to get the LSF and apply a Tukey (tapered-cosine) window so noise in the tails is damped without touching the peak.",
		"FFT the LSF, take the magnitude and normalise to 1 at zero frequency.",
		sf("Read off MTF50 = %s and MTF10 = %s lp/mm.", core.F(m.mtf50, 3), core.F(m.mtf10, 3)),
	}
	res.Next = []core.Link{{Tool: "nps", Label: "Now measure the noise texture of the same reconstruction", Values: vals("source", "ct", "filter", v.Str("filter"), "n", itoa(min(n, 128)), "views", itoa(min(v.Int("views"), 360)), "dose", "20000")}}
	return res, nil
}
