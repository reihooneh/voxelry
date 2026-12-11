package tools

import (
	"github.com/reihooneh/voxelry/engine/core"
	"github.com/reihooneh/voxelry/engine/ct"
	"github.com/reihooneh/voxelry/engine/phantom"
)

func init() {
	sizeP := integer("n", "Image size", "px", 32, 160, "96", "")
	sizeP.BrowserMax = 128
	viewsP := integer("views", "Projection angles", "", 6, 180, "30", "Sparse views are where iteration pays off.")
	viewsP.BrowserMax = 90
	itP := integer("iterations", "Iterations", "", 1, 300, "20", "Up to 30 in the browser; the API runs up to 300 within a time budget.")
	itP.BrowserMax = 30
	core.Register(&core.Tool{
		ID: "iterative", Category: "X-ray & CT", Title: "Iterative reconstruction (low dose, sparse views)",
		Problem:   "Can we scan with fewer views and less dose and still read the image?",
		Technique: "SIRT / OS-SART on a matched ray-driven projector, non-negativity, ASD-POCS-style total variation",
		Keywords:  []string{"sart", "sirt", "algebraic", "total variation", "compressed sensing", "low dose", "sparse view", "iterative"},
		Heavy:     true,
		Params: []core.Param{
			phantomParam("head"), sizeP, viewsP,
			number("dose", "Photons per ray (0 = noiseless)", "", 0, 1e7, 1000, "5000", ""),
			choice("method", "Algorithm", "sirt", "sirt", "SIRT (simultaneous, smooth)", "ossart", "OS-SART (ordered subsets, fast)"),
			itP,
			number("relax", "Relaxation λ", "", 0.1, 1.9, 0.05, "0.8", "Step size of each correction."),
			number("tv", "Total-variation strength", "", 0, 10, 0.5, "3", "0 turns the edge-preserving smoothing off."),
			number("wl", "Window level", "HU", -1000, 3000, 5, "40", ""),
			number("ww", "Window width", "HU", 1, 4000, 5, "300", ""),
			seedParam(),
		},
		Presets: []core.Preset{
			{Name: "Low dose, 30 views, SIRT+TV", Values: vals("phantom", "head", "n", "96", "views", "30", "dose", "5000", "method", "sirt", "iterations", "20", "tv", "3")},
			{Name: "Noiseless sparse view, OS-SART", Values: vals("phantom", "head", "n", "96", "views", "20", "dose", "0", "method", "ossart", "iterations", "15", "tv", "1")},
			{Name: "No TV: watch noise creep back", Values: vals("phantom", "head", "n", "96", "views", "30", "dose", "5000", "method", "sirt", "iterations", "30", "tv", "0")},
			{Name: "Abdomen, low dose", Values: vals("phantom", "body", "n", "96", "views", "45", "dose", "8000", "method", "sirt", "iterations", "25", "tv", "4", "ww", "400")},
		},
		Method: "Solve A·x ≈ p for the image x, where A is a ray-driven projector (bilinear samples every half pixel) and Aᵀ its exact adjoint. SIRT: x ← x + λ·C·Aᵀ·R·(p − A·x), with R = 1/row sums and C = 1/column sums; OS-SART applies the same update one subset of views at a time. After each pass, negative μ is clipped to 0 and, if enabled, 10 gradient steps on the isotropic total variation are taken with a total length proportional to how far the data step moved the image (ASD-POCS).",
		References: []string{
			"Andersen A.H. & Kak A.C., Ultrasonic Imaging 6 (1984) 81 — SART",
			"Gregor J. & Benson T., IEEE TMI 27 (2008) 918 — SIRT/OS convergence",
			"Sidky E.Y. & Pan X., Phys. Med. Biol. 53 (2008) 4777 — ASD-POCS total variation",
		},
		Limits: []string{
			"Semi-convergence: with noisy data the error falls, then rises again as the algorithm starts fitting noise; the RMSE curve shows where to stop.",
			"TV favours piecewise-constant images and can flatten fine texture (the 'plastic' look).",
			"Truth is known here only because the phantom is synthetic.",
		},
		Run: runIterative,
	})
}

func runIterative(v core.Values) (*core.Result, error) {
	ph := phantom.Get(v.Str("phantom"))
	n := v.Int("n")
	g := ct.NewGeometry(n, v.Int("views"), ph.FOVcm)
	dose := v.Num("dose")
	if dose > 0 && dose < 100 {
		return nil, core.InputError("dose", "use 0 (noiseless) or at least 100 photons per ray")
	}
	sino := ct.Sinogram(ph, g, dose, uint64(v.Int("seed")))
	truth := ph.Raster(n)
	fbpFilter := "hann"
	if dose == 0 {
		fbpFilter = "ramlak"
	}
	fbp := ct.FBP(sino, g, fbpFilter)
	res := ct.Iterate(sino, g, ct.IterOptions{Method: v.Str("method"), Iterations: v.Int("iterations"), Relax: v.Num("relax"), TV: v.Num("tv"), Truth: truth, Budget: v.Budget})
	if res.Done == 0 {
		return nil, core.InputError("iterations", "time budget exhausted before the first iteration")
	}
	wl, ww := v.Num("wl"), v.Num("ww")
	lo, hi := wl-ww/2, wl+ww/2
	fe := ct.RMSEHU(fbp, truth, n)
	ie := res.RMSE[len(res.RMSE)-1]
	best, bestAt := ie, res.Done
	for i, e := range res.RMSE {
		if e < best {
			best, bestAt = e, i+1
		}
	}
	_, fsd := ct.ROIStats(ct.ToHU(fbp), n, ph)
	_, isd := ct.ROIStats(ct.ToHU(res.Image), n, ph)
	r := &core.Result{
		Headline: sf("%s after %d iterations: soft-tissue error %s HU vs %s HU for FBP (%s filter) from the same %d views.",
			map[string]string{"sirt": "SIRT", "ossart": "OS-SART"}[v.Str("method")], res.Done, core.F(ie, 3), core.F(fe, 3), fbpFilter, g.Views),
		Stats: []core.Stat{
			stat("Iterative RMSE", ie, 3, "HU"),
			stat("FBP RMSE", fe, 3, "HU"),
			{Label: "Best iteration", Value: itoa(bestAt), Note: sf("RMSE %s HU", core.F(best, 3))},
			stat("Iterative ROI noise", isd, 3, "HU"),
			stat("FBP ROI noise", fsd, 3, "HU"),
			stat("Final data residual", res.Residual[len(res.Residual)-1]*100, 3, "%"),
		},
		Images: []core.Image{
			core.NewImage("truth", "Truth", n, n, truth, lo, hi, "HU", "grey"),
			core.NewImage("fbp", sf("FBP (%s)", fbpFilter), n, n, ct.ToHU(fbp), lo, hi, "HU", "grey"),
			core.NewImage("iter", "Iterative", n, n, ct.ToHU(res.Image), lo, hi, "HU", "grey"),
		},
	}
	if res.Done < v.Int("iterations") {
		r.Warnings = append(r.Warnings, sf("Stopped after %d of %d iterations to stay within the time budget.", res.Done, v.Int("iterations")))
	}
	its := make([]float64, res.Done)
	fl := make([]float64, res.Done)
	for i := range its {
		its[i] = float64(i + 1)
		fl[i] = fe
	}
	resPct := make([]float64, len(res.Residual))
	for i, x := range res.Residual {
		resPct[i] = x * 100
	}
	r.Charts = []core.Chart{
		{ID: "rmse", Title: "Error against truth per iteration", XLabel: "Iteration", YLabel: "Soft-tissue RMSE (HU)",
			Series: []core.Series{{Name: "Iterative", X: its, Y: res.RMSE, Points: res.Done < 30}, {Name: "FBP", X: its, Y: fl, Dashed: true}}},
		{ID: "residual", Title: "Data mismatch ‖Ax − p‖/‖p‖", XLabel: "Iteration", YLabel: "Residual (%)", LogY: true,
			Series: []core.Series{{Name: "Residual", X: its, Y: resPct}}},
	}
	r.Steps = []string{
		sf("Simulate the scan: %d views, %d bins. %s", g.Views, g.Dets, noiseStep(dose)),
		"Precompute row sums R = A·1 and column sums C = Aᵀ·1 of the matched projector.",
		sf("%s: %d passes with λ = %s; each pass forward-projects, compares with the data, back-projects the normalised difference and clips μ < 0.", map[string]string{"sirt": "SIRT", "ossart": "OS-SART (up to 10 view subsets)"}[v.Str("method")], res.Done, core.F(v.Num("relax"), 3)),
		tvStep(v.Num("tv")),
		sf("Compare with FBP using the %s filter: %s HU vs %s HU soft-tissue RMSE; the lowest error was at iteration %d.", fbpFilter, core.F(fe, 3), core.F(ie, 3), bestAt),
	}
	r.Next = []core.Link{
		{Tool: "ct", Label: "Back to FBP with full sampling", Values: vals("phantom", v.Str("phantom"), "n", itoa(min(n, 160)), "views", "180", "dose", ftoa(dose))},
		{Tool: "nps", Label: "See how filters reshape noise texture", Values: vals("source", "ct", "filter", "hann", "dose", "20000")},
	}
	return r, nil
}

func tvStep(w float64) string {
	if w == 0 {
		return "Total variation is off: nothing stops the iterations from fitting noise."
	}
	return sf("TV: 10 normalised gradient steps on Σ|∇x| per pass, total length %s × the size of the last data update.", core.F(w, 3))
}
