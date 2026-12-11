package tools

import (
	"math"

	"github.com/reihooneh/voxelry/engine/core"
	"github.com/reihooneh/voxelry/engine/ct"
	"github.com/reihooneh/voxelry/engine/phantom"
)

func phantomParam(def string) core.Param {
	return choice("phantom", "Phantom", def, "head", "Head (Shepp–Logan, HU)", "body", "Abdomen with contrast", "water", "Water cylinder", "edge", "Edge rod (for MTF)")
}

func filterParam(def string) core.Param {
	return choice("filter", "Reconstruction filter", def, "ramlak", "Ram-Lak (sharp)", "shepplogan", "Shepp–Logan", "cosine", "Cosine", "hann", "Hann (smooth)", "none", "None (plain back-projection)")
}

func init() {
	sizeP := integer("n", "Image size", "px", 32, 256, "128", "Pixels across; the field of view is fixed.")
	sizeP.BrowserMax = 192
	viewsP := integer("views", "Projection angles", "", 6, 720, "180", "Views over 180°. Too few causes streaks.")
	viewsP.BrowserMax = 360
	core.Register(&core.Tool{
		ID: "ct", Category: "X-ray & CT", Title: "CT scanner & filtered back-projection",
		Problem:   "How does a CT scanner turn thousands of X-ray shadows into a slice, and what do fewer views or less dose cost?",
		Technique: "Exact Radon transform of ellipses, Poisson photon noise, ramp filtering by FFT, back-projection",
		Keywords:  []string{"radon", "sinogram", "fbp", "reconstruction", "hounsfield", "window", "streaks", "dose", "noise"},
		Heavy:     false,
		Params: []core.Param{
			phantomParam("head"), sizeP, viewsP, filterParam("shepplogan"),
			number("dose", "Photons per ray (0 = noiseless)", "", 0, 1e7, 1000, "200000", "Lower dose → more quantum noise."),
			number("wl", "Window level", "HU", -1000, 3000, 5, "40", ""),
			number("ww", "Window width", "HU", 1, 4000, 5, "400", ""),
			seedParam(),
		},
		Presets: []core.Preset{
			{Name: "Brain window", Values: vals("phantom", "head", "n", "128", "views", "180", "filter", "shepplogan", "dose", "200000", "wl", "40", "ww", "120")},
			{Name: "Too few views (streaks)", Values: vals("phantom", "head", "n", "128", "views", "24", "filter", "ramlak", "dose", "0", "wl", "40", "ww", "400")},
			{Name: "Low-dose abdomen", Values: vals("phantom", "body", "n", "128", "views", "180", "filter", "hann", "dose", "8000", "wl", "40", "ww", "400")},
			{Name: "No filter: the 1/r blur", Values: vals("phantom", "head", "n", "96", "views", "180", "filter", "none", "dose", "0")},
		},
		Method: "Projection p(θ,s) = ∫ μ(x,y) along x·cosθ + y·sinθ = s, computed exactly for each ellipse: p = 2ab·√(a²(θ) − s′²)/a²(θ) with a²(θ) = a²cos²(θ−φ) + b²sin²(θ−φ). Counts N = Poisson(N₀·e^(−p)), measured p = ln(N₀/N). FBP: q = p ⊛ h with the band-limited ramp h(0) = 1/(4τ²), h(odd n) = −1/(n²π²τ²) times a window, then μ(x,y) = (π/V)·Σ q(θ, x·cosθ + y·sinθ). HU = 1000·(μ − μ_water)/μ_water at 70 keV.",
		References: []string{
			"Kak A.C. & Slaney M., Principles of Computerized Tomographic Imaging, IEEE Press 1988, ch. 3",
			"Shepp L.A. & Logan B.F., IEEE Trans. Nucl. Sci. 21 (1974) 21–43",
			"Hsieh J., Computed Tomography: Principles, Design, Artifacts, 2nd ed., SPIE 2009",
		},
		Limits: []string{
			"Parallel-beam, monoenergetic geometry: no fan beam, no beam hardening, no scatter.",
			"Photons per ray is an abstract dose knob, not a CTDI value.",
			"Truth is the analytic phantom, so pixel partial-volume differences at sharp edges add a small error.",
		},
		Run: runCT,
	})
}

func runCT(v core.Values) (*core.Result, error) {
	ph := phantom.Get(v.Str("phantom"))
	n := v.Int("n")
	g := ct.NewGeometry(n, v.Int("views"), ph.FOVcm)
	dose := v.Num("dose")
	if dose > 0 && dose < 100 {
		return nil, core.InputError("dose", "use 0 (noiseless) or at least 100 photons per ray")
	}
	sino := ct.Sinogram(ph, g, dose, uint64(v.Int("seed")))
	mu := ct.FBP(sino, g, v.Str("filter"))
	hu := ct.ToHU(mu)
	truth := ph.Raster(n)
	wl, ww := v.Num("wl"), v.Num("ww")
	lo, hi := wl-ww/2, wl+ww/2
	r := &core.Result{}
	imgs := []core.Image{}
	imgs = append(imgs, core.NewImage("truth", "Phantom (truth)", n, n, truth, lo, hi, "HU", "grey"))
	slo, shi := core.AutoRange(sino)
	si := core.NewImage("sinogram", "Sinogram (rows = angles)", g.Dets, g.Views, sino, slo, shi, "μ·cm", "grey")
	si.XLabel, si.YLabel = "detector bin", "angle 0→180°"
	imgs = append(imgs, si)
	if v.Str("filter") == "none" {
		alo, ahi := core.AutoRange(mu)
		imgs = append(imgs, core.NewImage("recon", "Back-projection (no filter, autoscaled)", n, n, mu, alo, ahi, "μ (a.u.)", "grey"))
	} else {
		imgs = append(imgs, core.NewImage("recon", "Reconstruction", n, n, hu, lo, hi, "HU", "grey"))
	}
	r.Images = imgs
	rmse := ct.RMSEHU(mu, truth, n)
	m, sd := ct.ROIStats(hu, n, ph)
	need := int(math.Ceil(math.Pi / 2 * float64(n)))
	r.Headline = sf("%d views × %d detector bins → %d×%d slice. Soft-tissue error %s HU, noise %s HU in the uniform ROI.", g.Views, g.Dets, n, n, core.F(rmse, 3), core.F(sd, 3))
	if v.Str("filter") == "none" {
		r.Headline = "Without the ramp filter every point is smeared as 1/r: the slice is a blur. The filter is what makes back-projection exact."
	}
	r.Stats = []core.Stat{
		stat("Soft-tissue RMSE", rmse, 3, "HU"),
		stat("ROI mean", m, 3, "HU"),
		stat("ROI noise (SD)", sd, 3, "HU"),
		{Label: "Views for full sampling", Value: itoa(need), Note: "≈ π/2 × image size"},
		stat("Pixel size", g.Pixel()*10, 3, "mm"),
	}
	if g.Views < need/3 {
		r.Warnings = append(r.Warnings, sf("Only %d views for a %d-pixel image (about %d needed): expect streaks from angular undersampling.", g.Views, n, need))
	}
	// Central profile.
	row := n / 2
	xs := make([]float64, n)
	yt := make([]float64, n)
	yr := make([]float64, n)
	for i := 0; i < n; i++ {
		x, _ := g.PixelXY(i, row)
		xs[i] = x
		yt[i] = truth[row*n+i]
		yr[i] = hu[row*n+i]
	}
	if v.Str("filter") != "none" {
		r.Charts = []core.Chart{{ID: "profile", Title: "Profile through the centre row", XLabel: "Position (cm)", YLabel: "HU",
			Series: []core.Series{{Name: "Truth", X: xs, Y: yt, Dashed: true}, {Name: "Reconstruction", X: xs, Y: yr}}}}
	}
	r.Steps = []string{
		sf("Geometry: %d parallel views over 180°, %d detector bins of %s mm covering the %s cm field's diagonal.", g.Views, g.Dets, core.F(g.Pixel()*10, 3), core.F(ph.FOVcm, 3)),
		sf("Project each of the %d ellipses exactly (closed-form chord length) and average three sub-rays per bin.", len(ph.E)),
		noiseStep(dose),
		filterStep(v.Str("filter"), g),
		sf("Back-project: each pixel adds the filtered value at s = x·cosθ + y·sinθ (linear interpolation), summed over views and scaled by π/%d.", g.Views),
		sf("Convert μ to HU with μ_water(70 keV) and display window %s ± %s HU.", core.F(wl, 4), core.F(ww/2, 4)),
	}
	r.Next = []core.Link{
		{Tool: "iterative", Label: "Reconstruct the same scan iteratively", Values: vals("phantom", v.Str("phantom"), "n", itoa(min(n, 128)), "views", itoa(min(g.Views, 90)), "dose", ftoa(dose))},
		{Tool: "mtf", Label: "Measure this scanner's sharpness (MTF)", Values: vals("source", "ct", "filter", v.Str("filter"), "n", itoa(n), "views", itoa(max(g.Views, 30)), "dose", ftoa(dose))},
		{Tool: "nps", Label: "Measure its noise texture (NPS)", Values: vals("source", "ct", "filter", v.Str("filter"), "n", itoa(min(n, 128)), "views", itoa(min(max(g.Views, 30), 360)), "dose", ftoa(math.Max(dose, 20000)))},
	}
	return r, nil
}

func noiseStep(dose float64) string {
	if dose == 0 {
		return "Noiseless: use the exact line integrals as measurements."
	}
	return sf("Noise: counts N ~ Poisson(%s·e^(−p)), then p = ln(N₀/N). Relative noise grows as e^(p/2)/√N₀ behind dense paths.", core.F(dose, 3))
}

func filterStep(f string, g ct.Geometry) string {
	names := map[string]string{"ramlak": "plain ramp (Ram-Lak)", "shepplogan": "ramp × sinc (Shepp–Logan)", "cosine": "ramp × cosine", "hann": "ramp × Hann window"}
	if f == "none" {
		return "Skip the filter (plain back-projection) to show why it is needed."
	}
	return sf("Filter each view by FFT (zero-padded to %d) with the %s, multiplied by τ = %s cm.", 2*g.Dets, names[f], core.F(g.Pixel(), 3))
}
