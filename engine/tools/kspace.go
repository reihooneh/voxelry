package tools

import (
	"math"
	"math/cmplx"

	"github.com/reihooneh/voxelry/engine/core"
	"github.com/reihooneh/voxelry/engine/num"
	"github.com/reihooneh/voxelry/engine/phantom"
)

func init() {
	core.Register(&core.Tool{
		ID: "kspace", Category: "MRI", Title: "k-space explorer",
		Problem:   "Why does skipping lines of k-space save time but cause ghosts, ringing or blur, and which shortcut is safest?",
		Technique: "2D FFT image ↔ k-space, sampling masks (truncation, parallel-imaging-style undersampling, partial Fourier, variable-density random), zero-filled reconstruction",
		Keywords:  []string{"k-space", "fourier", "aliasing", "gibbs", "ringing", "partial fourier", "undersampling", "compressed sensing", "scan time"},
		Params: []core.Param{
			choice("n", "Matrix", "128", "64", "64 × 64", "128", "128 × 128", "256", "256 × 256"),
			choice("pattern", "Sampling", "undersample", "full", "Full (reference)", "lowpass", "Centre only (low resolution)", "undersample", "Every R-th line (aliasing)", "partial", "Partial Fourier (zero-filled)", "random", "Random lines, dense centre"),
			number("fraction", "Fraction kept (centre / partial / random)", "", 0.1, 1, 0.05, "0.5", ""),
			integer("r", "Acceleration R (every R-th line)", "", 2, 8, "2", ""),
			number("noise", "Noise (% of peak signal)", "%", 0, 20, 0.5, "0", ""),
			seedParam(),
		},
		Presets: []core.Preset{
			{Name: "R = 2: fold-over ghost", Values: vals("n", "128", "pattern", "undersample", "r", "2")},
			{Name: "Truncation: Gibbs ringing", Values: vals("n", "128", "pattern", "lowpass", "fraction", "0.35")},
			{Name: "Partial Fourier 5/8", Values: vals("n", "128", "pattern", "partial", "fraction", "0.625")},
			{Name: "Random 30% (incoherent)", Values: vals("n", "128", "pattern", "random", "fraction", "0.3")},
		},
		Method: "The MR signal is the 2D Fourier transform of the image: S(kx, ky) = ΣΣ ρ(x, y)·e^(−2πi(kx·x + ky·y)/N). Each phase-encoding line ky costs one TR, so scan time ∝ lines kept. Skipping every R-th line periodises the image with period N/R (fold-over ghosts); keeping only the centre convolves with a sinc (Gibbs ringing, ≈9% overshoot); partial Fourier drops one side of k-space and loses phase information (blur when zero-filled); random lines turn aliasing into noise-like artefacts that compressed sensing can remove.",
		References: []string{
			"Twieg D.B., Med. Phys. 10 (1983) 610 — the k-trajectory formulation",
			"Pruessmann K.P. et al., Magn. Reson. Med. 42 (1999) 952 — SENSE",
			"Lustig M., Donoho D., Pauly J.M., Magn. Reson. Med. 58 (2007) 1182 — compressed sensing MRI",
		},
		Limits: []string{
			"Single coil and zero-filled reconstruction: parallel imaging (SENSE/GRAPPA) and compressed-sensing solvers are not run, so the artefacts are what those methods must undo.",
			"The object is real-valued; real scans have phase that partial Fourier must estimate.",
			"Only phase-encoding lines (ky) are skipped; readout (kx) is always fully sampled except in 'centre only'.",
		},
		Run: runKSpace,
	})
}

func kspaceObject(n int) []float64 {
	ph := phantom.Get("head")
	hu := ph.Raster(n)
	img := make([]float64, n*n)
	for i, h := range hu {
		// MR-like brightness: skull dim, brain mid, CSF-ish structures brighter.
		switch {
		case h > 500:
			img[i] = 0.25
		case h < -900:
			img[i] = 0
		default:
			img[i] = 0.6 + (h-20)/40
		}
		if img[i] < 0 {
			img[i] = 0
		}
	}
	return img
}

func runKSpace(v core.Values) (*core.Result, error) {
	n := 128
	switch v.Str("n") {
	case "64":
		n = 64
	case "256":
		n = 256
	}
	img := kspaceObject(n)
	k := make([]complex128, n*n)
	for i, x := range img {
		k[i] = complex(x, 0)
	}
	num.FFT2(k, n, false)
	peak := cmplx.Abs(k[0])
	rnd := num.NewRand(uint64(v.Int("seed")))
	if sd := v.Num("noise") / 100 * peak / float64(n); sd > 0 {
		for i := range k {
			k[i] += complex(sd*rnd.Norm(), sd*rnd.Norm())
		}
	}
	// Row mask over ky (rows) and optional kx mask (centre only).
	rows := make([]bool, n)
	cols := make([]bool, n)
	for i := range cols {
		cols[i] = true
	}
	kyOf := func(i int) int { // signed frequency of FFT index i
		if i >= n/2 {
			return i - n
		}
		return i
	}
	frac := v.Num("fraction")
	pattern := v.Str("pattern")
	r := v.Int("r")
	switch pattern {
	case "full":
		for i := range rows {
			rows[i] = true
		}
	case "lowpass":
		half := int(math.Round(frac * float64(n) / 2))
		for i := range rows {
			f := kyOf(i)
			rows[i] = f >= -half && f < half
			cols[i] = rows[i]
		}
	case "undersample":
		for i := range rows {
			rows[i] = ((kyOf(i)%r)+r)%r == 0
		}
	case "partial":
		if frac < 0.5 {
			return nil, core.InputError("fraction", "partial Fourier needs at least half of k-space")
		}
		top := int(math.Round(frac*float64(n))) - n/2
		for i := range rows {
			f := kyOf(i)
			rows[i] = f >= -n/2 && f < top
		}
	case "random":
		centre := int(math.Max(2, 0.08*float64(n)))
		want := int(frac * float64(n))
		got := 0
		for i := range rows {
			if f := kyOf(i); f >= -centre/2 && f < centre/2 {
				rows[i] = true
				got++
			}
		}
		for tries := 0; got < want && tries < 100*n; tries++ {
			// Density ∝ 1/(1+|ky|/8): sample a candidate and accept by density.
			i := int(rnd.Float() * float64(n))
			f := math.Abs(float64(kyOf(i)))
			if !rows[i] && rnd.Float() < 1/(1+f/8) {
				rows[i] = true
				got++
			}
		}
	}
	kept := 0
	mask := make([]float64, n*n)
	for y := 0; y < n; y++ {
		if rows[y] {
			kept++
		}
		for x := 0; x < n; x++ {
			if !(rows[y] && cols[x]) {
				k[y*n+x] = 0
			} else {
				mask[y*n+x] = 1
			}
		}
	}
	klog := make([]float64, n*n)
	for i := range k {
		klog[i] = math.Log10(1e-6 + cmplx.Abs(k[i])/peak)
	}
	klog = num.FFTShift2(klog, n)
	num.FFT2(k, n, true)
	rec := make([]float64, n*n)
	errMap := make([]float64, n*n)
	se, sx := 0.0, 0.0
	for i := range k {
		rec[i] = cmplx.Abs(k[i])
		errMap[i] = rec[i] - img[i]
		se += errMap[i] * errMap[i]
		sx += img[i] * img[i]
	}
	nrmse := math.Sqrt(se / sx)
	gibbs := gibbsOvershoot(256, 0.35)
	speed := float64(n) / float64(kept)
	res := &core.Result{
		Headline: sf("Kept %d of %d phase-encoding lines (%s faster). Image error %s%% of signal energy.", kept, n, core.F(speed, 3)+"×", core.F(nrmse*100, 3)),
		Stats: []core.Stat{
			{Label: "Lines acquired", Value: sf("%d / %d", kept, n)},
			stat("Scan-time saving", speed, 3, "×"),
			stat("Normalised RMSE", nrmse*100, 3, "%"),
			stat("Gibbs overshoot (1D step, theory ≈ 8.95%)", gibbs*100, 3, "%"),
		},
		Images: []core.Image{
			core.NewImage("object", "Object", n, n, img, 0, 1.1, "a.u.", "grey"),
			core.NewImage("kspace", "Acquired k-space (log |S|)", n, n, klog, -5, 0, "log₁₀", "heat"),
			core.NewImage("recon", "Zero-filled reconstruction", n, n, rec, 0, 1.1, "a.u.", "grey"),
			core.NewImage("error", "Error (recon − object)", n, n, errMap, -0.3, 0.3, "a.u.", "diverging"),
		},
	}
	// Profile through the centre column (phase-encode direction shows ghosts).
	col := n / 2
	ys := make([]float64, n)
	yt := make([]float64, n)
	yr := make([]float64, n)
	for j := 0; j < n; j++ {
		ys[j] = float64(j)
		yt[j] = img[j*n+col]
		yr[j] = rec[j*n+col]
	}
	res.Charts = []core.Chart{{ID: "profile", Title: "Profile down the centre column (phase-encode direction)", XLabel: "Row", YLabel: "Intensity",
		Series: []core.Series{{Name: "Object", X: ys, Y: yt, Dashed: true}, {Name: "Reconstruction", X: ys, Y: yr}}}}
	res.Steps = []string{
		sf("Fourier-transform the %d × %d object to get its k-space (centre = contrast, edges = fine detail).", n, n),
		patternStep(pattern, r, frac),
		sf("Zero the %d skipped lines and inverse-transform; take the magnitude.", n-kept),
		sf("Scan time scales with lines acquired: %d of %d → %s× faster; error %s%%.", kept, n, core.F(speed, 3), core.F(nrmse*100, 3)),
	}
	if pattern == "undersample" {
		res.Steps = append(res.Steps, sf("Ghosts appear shifted by N/R = %d rows: sampling every %d-th line makes the field of view %d times smaller, so the image wraps.", n/r, r, r))
	}
	res.Next = []core.Link{{Tool: "mtf", Label: "Quantify resolution loss as an MTF", Values: vals("source", "gaussian")}}
	return res, nil
}

func patternStep(p string, r int, f float64) string {
	switch p {
	case "lowpass":
		return sf("Keep only the central %s of k-space in both directions (a low-resolution scan).", pct(f))
	case "undersample":
		return sf("Keep every %d-th ky line (what parallel imaging does before unfolding).", r)
	case "partial":
		return sf("Keep %s of ky lines, one side plus the centre (partial Fourier), and zero-fill the rest.", pct(f))
	case "random":
		return sf("Keep a fully sampled centre plus random lines up to %s, denser near the centre.", pct(f))
	}
	return "Keep every line (reference)."
}

// gibbsOvershoot truncates a centred 1D square wave to a fraction of its
// spectrum and returns the overshoot relative to the step height.
func gibbsOvershoot(n int, frac float64) float64 {
	a := make([]complex128, n)
	for i := n / 4; i < 3*n/4; i++ {
		a[i] = 1
	}
	num.FFT(a, false)
	half := int(frac * float64(n) / 2)
	for i := range a {
		f := i
		if i >= n/2 {
			f = i - n
		}
		if f < -half || f > half {
			a[i] = 0
		}
	}
	num.IFFT(a)
	mx := 0.0
	for _, c := range a {
		mx = math.Max(mx, real(c))
	}
	return mx - 1
}
