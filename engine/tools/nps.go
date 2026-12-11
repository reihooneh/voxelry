package tools

import (
	"math"
	"math/cmplx"

	"github.com/reihooneh/voxelry/engine/core"
	"github.com/reihooneh/voxelry/engine/ct"
	"github.com/reihooneh/voxelry/engine/num"
	"github.com/reihooneh/voxelry/engine/phantom"
)

// npsResult is a 2D noise power spectrum and its radial average.
type npsResult struct {
	nps2   []float64 // m×m, zero frequency at the centre
	m      int
	f, rad []float64
	varROI float64 // mean ROI variance (HU²)
	integ  float64 // ∫∫ NPS df (should equal the variance)
	peak   float64
	mean   float64
}

// noiseNPS averages |DFT|² of mean-subtracted m×m ROIs taken from noise-only
// images (n×n, pixel px mm) inside a centred circle of radius rmax pixels.
func noiseNPS(images [][]float64, n, m int, px, rmax float64) npsResult {
	acc := make([]float64, m*m)
	buf := make([]complex128, m*m)
	rois := 0
	varSum := 0.0
	c := float64(n) / 2
	for _, img := range images {
		for y0 := 0; y0+m <= n; y0 += m / 2 {
			for x0 := 0; x0+m <= n; x0 += m / 2 {
				// ROI corners must lie inside the uniform circle.
				ok := true
				for _, q := range [4][2]float64{{0, 0}, {1, 0}, {0, 1}, {1, 1}} {
					dx := float64(x0) + q[0]*float64(m) - c
					dy := float64(y0) + q[1]*float64(m) - c
					if math.Hypot(dx, dy) > rmax {
						ok = false
					}
				}
				if !ok {
					continue
				}
				mean := 0.0
				for y := 0; y < m; y++ {
					for x := 0; x < m; x++ {
						mean += img[(y0+y)*n+x0+x]
					}
				}
				mean /= float64(m * m)
				v := 0.0
				for y := 0; y < m; y++ {
					for x := 0; x < m; x++ {
						d := img[(y0+y)*n+x0+x] - mean
						buf[y*m+x] = complex(d, 0)
						v += d * d
					}
				}
				varSum += v / float64(m*m)
				num.FFT2(buf, m, false)
				for i := range buf {
					a := cmplx.Abs(buf[i])
					acc[i] += a * a
				}
				rois++
			}
		}
	}
	res := npsResult{m: m}
	if rois == 0 {
		return res
	}
	scale := px * px / float64(m*m) / float64(rois)
	for i := range acc {
		acc[i] *= scale
	}
	res.varROI = varSum / float64(rois)
	df := 1 / (float64(m) * px)
	s := 0.0
	for _, x := range acc {
		s += x
	}
	res.integ = s * df * df
	res.nps2 = num.FFTShift2(acc, m)
	// Radial average in bins of df.
	nb := m / 2
	sum := make([]float64, nb)
	cnt := make([]float64, nb)
	for y := 0; y < m; y++ {
		for x := 0; x < m; x++ {
			fx := float64(x-m/2) * df
			fy := float64(y-m/2) * df
			b := int(math.Round(math.Hypot(fx, fy) / df))
			if b < nb {
				sum[b] += res.nps2[y*m+x]
				cnt[b]++
			}
		}
	}
	num1, den := 0.0, 0.0
	best := -1.0
	for b := 0; b < nb; b++ {
		f := float64(b) * df
		val := sum[b] / math.Max(cnt[b], 1)
		res.f = append(res.f, f)
		res.rad = append(res.rad, val)
		if val > best {
			best, res.peak = val, f
		}
		num1 += f * val * f
		den += val * f
	}
	if den > 0 {
		res.mean = num1 / den
	}
	return res
}

func init() {
	nP := integer("n", "CT image size", "px", 64, 160, "128", "")
	nP.BrowserMax = 128
	core.Register(&core.Tool{
		ID: "nps", Category: "Image quality", Title: "Noise texture: noise power spectrum",
		Problem:   "Two images can have the same noise SD yet look different: is the noise fine-grained or blotchy?",
		Technique: "Difference images of repeated scans, overlapping ROIs, 2D FFT periodogram averaging, radial average, Parseval check",
		Keywords:  []string{"nps", "noise power spectrum", "noise texture", "wiener spectrum", "variance", "ct noise", "filter"},
		Params: []core.Param{
			choice("source", "Noise source", "ct", "ct", "CT reconstructions of a water cylinder", "white", "Synthetic white noise", "blurred", "Synthetic correlated (blurred) noise"),
			filterParam("ramlak"),
			nP,
			integer("views", "CT views", "", 30, 360, "180", ""),
			number("dose", "CT photons per ray", "", 1000, 1e7, 1000, "20000", ""),
			integer("pairs", "Scan pairs to average", "", 1, 6, "2", ""),
			number("sigma", "Synthetic noise SD", "HU", 1, 100, 1, "10", ""),
			number("blur", "Synthetic correlation length", "px", 0.5, 4, 0.1, "1.5", ""),
			seedParam(),
		},
		Presets: []core.Preset{
			{Name: "CT, Ram-Lak: fine-grained noise", Values: vals("source", "ct", "filter", "ramlak", "n", "128", "dose", "20000")},
			{Name: "CT, Hann: blotchy noise", Values: vals("source", "ct", "filter", "hann", "n", "128", "dose", "20000")},
			{Name: "Check: white noise is flat", Values: vals("source", "white", "sigma", "10")},
			{Name: "Correlated noise", Values: vals("source", "blurred", "sigma", "10", "blur", "2")},
		},
		Method: "Subtract two scans of the same object and divide by √2: the anatomy cancels and stationary noise remains. Cut 32 × 32 ROIs (50% overlap) inside the uniform region, remove each ROI's mean and average the periodograms: NPS(fx, fy) = (Δx·Δy/(Nx·Ny))·⟨|DFT(ROI)|²⟩. By Parseval, ∫∫ NPS df = pixel variance, which the tool checks. The radial average and its peak and mean frequency describe texture: CT's ramp filter suppresses low frequencies, giving a band-pass NPS.",
		References: []string{
			"Boedeker K.L., Cooper V.N., McNitt-Gray M.F., Phys. Med. Biol. 52 (2007) 4027 — CT NPS",
			"Siewerdsen J.H., Cunningham I.A., Jaffray D.A., Med. Phys. 29 (2002) 2655 — NPS normalisation",
			"ICRU Report 87 (2012) — radiation dose and image-quality assessment in CT",
		},
		Limits: []string{
			"Assumes noise is stationary inside the ROI region; CT noise actually varies with position and direction.",
			"A 32-pixel ROI limits frequency resolution; the lowest bin is affected by mean subtraction.",
			"Synthetic correlated noise uses a Gaussian blur, so its NPS is exactly Gaussian-shaped by design.",
		},
		Run: runNPS,
	})
}

func runNPS(v core.Values) (*core.Result, error) {
	const m = 32
	var imgs [][]float64
	var n int
	var px, rmax float64
	src := v.Str("source")
	seed := uint64(v.Int("seed"))
	switch src {
	case "ct":
		if v.Str("filter") == "none" {
			return nil, core.InputError("filter", "pick a reconstruction filter")
		}
		ph := phantom.Get("water")
		n = v.Int("n")
		g := ct.NewGeometry(n, v.Int("views"), ph.FOVcm)
		px = g.Pixel() * 10
		rmax = 0.6 * float64(n) / 2
		for k := 0; k < v.Int("pairs"); k++ {
			a := ct.ToHU(ct.FBP(ct.Sinogram(ph, g, v.Num("dose"), seed+uint64(2*k)), g, v.Str("filter")))
			b := ct.ToHU(ct.FBP(ct.Sinogram(ph, g, v.Num("dose"), seed+uint64(2*k+1)), g, v.Str("filter")))
			d := make([]float64, n*n)
			for i := range d {
				d[i] = (a[i] - b[i]) / math.Sqrt2
			}
			imgs = append(imgs, d)
		}
	default:
		n = 128
		px = 0.5
		rmax = 1e9
		r := num.NewRand(seed)
		for k := 0; k < v.Int("pairs"); k++ {
			w := make([]float64, n*n)
			for i := range w {
				w[i] = r.Norm()
			}
			if src == "blurred" {
				w = gaussBlur(w, n, v.Num("blur"))
			}
			_, sd := num.MeanSD(w)
			for i := range w {
				w[i] *= v.Num("sigma") / sd
			}
			imgs = append(imgs, w)
		}
	}
	res0 := noiseNPS(imgs, n, m, px, rmax)
	if res0.f == nil {
		return nil, core.InputError("n", "the image is too small for 32-pixel noise regions")
	}
	sd := math.Sqrt(res0.varROI)
	r := &core.Result{
		Headline: sf("Noise SD %s HU; the spectrum peaks at %s lp/mm with mean frequency %s lp/mm. ∫NPS = %s HU² vs pixel variance %s HU² (Parseval).",
			core.F(sd, 3), core.F(res0.peak, 3), core.F(res0.mean, 3), core.F(res0.integ, 4), core.F(res0.varROI, 4)),
		Stats: []core.Stat{
			stat("Noise SD", sd, 3, "HU"),
			stat("Peak frequency", res0.peak, 3, "lp/mm"),
			stat("Mean frequency", res0.mean, 3, "lp/mm"),
			stat("∫∫ NPS", res0.integ, 4, "HU²"),
			stat("Pixel variance", res0.varROI, 4, "HU²"),
		},
	}
	lo, hi := core.AutoRange(res0.nps2)
	im := core.NewImage("nps2d", "2D NPS (zero frequency at centre)", m, m, res0.nps2, math.Max(lo, 0), hi, "HU²·mm²", "heat")
	im.XLabel, im.YLabel = "fx", "fy"
	nlo, nhi := core.AutoRange(imgs[0])
	r.Images = []core.Image{core.NewImage("noise", "Noise-only image", n, n, imgs[0], nlo, nhi, "HU", "grey"), im}
	r.Charts = []core.Chart{{ID: "nps", Title: "Radially averaged NPS", XLabel: "Spatial frequency (lp/mm)", YLabel: "NPS (HU²·mm²)",
		Series: []core.Series{{Name: "NPS", X: res0.f, Y: res0.rad, Points: true}}, Markers: []core.Marker{{Axis: "x", At: res0.peak, Label: "peak"}}}}
	r.Steps = []string{
		sourceStep(src, v),
		sf("Cut %d-pixel ROIs with 50%% overlap inside the uniform region and remove each ROI's mean.", m),
		sf("Average |DFT|² over all ROIs and scale by Δx·Δy/(N_x·N_y) = %s mm²/%d.", core.F(px*px, 3), m*m),
		sf("Check Parseval: ∫∫NPS = %s HU² vs pixel variance %s HU².", core.F(res0.integ, 4), core.F(res0.varROI, 4)),
		sf("Radially average: the peak at %s lp/mm and mean frequency %s lp/mm describe the texture (higher = finer grain).", core.F(res0.peak, 3), core.F(res0.mean, 3)),
	}
	r.Next = []core.Link{
		{Tool: "mtf", Label: "Pair this with the sharpness (MTF) of the same filter", Values: vals("source", "ct", "filter", orFilter(v.Str("filter")), "n", itoa(min(n, 256)), "views", "360")},
		{Tool: "roc", Label: "Turn image quality into reader performance (ROC)", Values: vals()},
	}
	return r, nil
}

func orFilter(f string) string {
	if f == "none" {
		return "ramlak"
	}
	return f
}

func sourceStep(src string, v core.Values) string {
	switch src {
	case "ct":
		return sf("Reconstruct %d pairs of water-cylinder scans (%s photons/ray, %s filter) and form (A − B)/√2.", v.Int("pairs"), core.F(v.Num("dose"), 3), v.Str("filter"))
	case "blurred":
		return sf("Draw white Gaussian noise, blur it with σ = %s px and rescale to %s HU SD.", core.F(v.Num("blur"), 3), core.F(v.Num("sigma"), 3))
	}
	return sf("Draw white Gaussian noise with SD %s HU (its NPS is flat at σ²·Δx·Δy).", core.F(v.Num("sigma"), 3))
}

// gaussBlur applies a separable periodic Gaussian blur of σ pixels.
func gaussBlur(a []float64, n int, sigma float64) []float64 {
	r := int(math.Ceil(3 * sigma))
	k := make([]float64, 2*r+1)
	s := 0.0
	for i := -r; i <= r; i++ {
		k[i+r] = math.Exp(-0.5 * float64(i*i) / (sigma * sigma))
		s += k[i+r]
	}
	for i := range k {
		k[i] /= s
	}
	tmp := make([]float64, n*n)
	out := make([]float64, n*n)
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			v := 0.0
			for i := -r; i <= r; i++ {
				v += k[i+r] * a[y*n+((x+i)%n+n)%n]
			}
			tmp[y*n+x] = v
		}
	}
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			v := 0.0
			for i := -r; i <= r; i++ {
				v += k[i+r] * tmp[(((y+i)%n+n)%n)*n+x]
			}
			out[y*n+x] = v
		}
	}
	return out
}
