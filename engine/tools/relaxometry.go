package tools

import (
	"math"
	"sort"

	"github.com/reihooneh/voxelry/engine/core"
	"github.com/reihooneh/voxelry/engine/num"
)

func init() {
	trials := integer("trials", "Monte Carlo repeats", "", 0, 1000, "200", "Refits with fresh noise to check bias and interval coverage.")
	trials.BrowserMax = 400
	core.Register(&core.Tool{
		ID: "relaxometry", Category: "MRI", Title: "T1 / T2 mapping fit",
		Problem:   "How precisely can a scan measure a tissue's T1 or T2, and how many points and how much SNR does it need?",
		Technique: "Nonlinear least squares (Levenberg–Marquardt) on Rician magnitude data, Jacobian covariance, Monte Carlo coverage",
		Keywords:  []string{"t1 mapping", "t2 mapping", "relaxometry", "inversion recovery", "multi-echo", "curve fit", "rician", "quantitative mri"},
		Params: []core.Param{
			choice("mode", "Measurement", "t1", "t1", "T1 by inversion recovery", "t2", "T2 by multi-echo spin echo"),
			number("t1", "True T1", "ms", 50, 4000, 10, "900", ""),
			number("t2", "True T2", "ms", 5, 2000, 1, "80", ""),
			integer("points", "Number of TIs / echoes", "", 4, 32, "8", ""),
			number("tmax", "Longest TI / TE", "ms", 20, 8000, 10, "3000", ""),
			number("snr", "SNR of the largest signal", "", 3, 2000, 1, "50", ""),
			trials,
			seedParam(),
		},
		Presets: []core.Preset{
			{Name: "T1 of white matter, 8 TIs", Values: vals("mode", "t1", "t1", "884", "points", "8", "tmax", "3000", "snr", "50")},
			{Name: "T2 of muscle, 16 echoes", Values: vals("mode", "t2", "t2", "44", "points", "16", "tmax", "200", "snr", "80")},
			{Name: "Low SNR: Rician bias", Values: vals("mode", "t2", "t2", "80", "points", "12", "tmax", "400", "snr", "8")},
		},
		Method: "T1: S(TI) = |a + b·e^(−TI/T1)| (three parameters, b ≈ −2a for perfect inversion). T2: S(TE) = S₀·e^(−TE/T2), started from a log-linear fit. Noise is Rician: S = √((s + n₁)² + n₂²), n ~ N(0, σ²), σ = S_max/SNR. Levenberg–Marquardt minimises the squared residuals; the standard error comes from σ̂²(JᵀJ)⁻¹ with σ̂² = SSE/(n − p). Monte Carlo refits estimate bias, spread and how often the 95% interval contains the truth.",
		References: []string{
			"Barral J.K. et al., Magn. Reson. Med. 64 (2010) 1057 — robust T1 mapping from IR",
			"Gudbjartsson H. & Patz S., Magn. Reson. Med. 34 (1995) 910 — Rician noise in MR magnitude",
			"Marquardt D.W., J. SIAM 11 (1963) 431",
		},
		Limits: []string{
			"Mono-exponential tissue: myelin water, fat and partial volume make real decays multi-exponential.",
			"Perfect pulses are assumed apart from the free inversion efficiency term; B1 errors and stimulated echoes are ignored.",
			"At low SNR the magnitude floor biases T2 upwards; the interval then under-covers.",
		},
		Run: runRelaxometry,
	})
}

type relaxModel struct {
	f    func(x float64, p []float64) float64
	p0   func(xs, ys []float64) []float64
	idx  int // index of the relaxation time in p
	name string
}

func relaxModelFor(mode string) relaxModel {
	if mode == "t1" {
		return relaxModel{
			f: func(x float64, p []float64) float64 { return math.Abs(p[0] + p[1]*math.Exp(-x/p[2])) },
			p0: func(xs, ys []float64) []float64 {
				mx, mi := 0.0, 0
				for i, y := range ys {
					if y > mx {
						mx = y
					}
					if y < ys[mi] {
						mi = i
					}
				}
				return []float64{mx, -2 * mx, math.Max(xs[mi]/math.Ln2, 10)}
			},
			idx: 2, name: "T1",
		}
	}
	return relaxModel{
		f: func(x float64, p []float64) float64 { return p[0] * math.Exp(-x/p[1]) },
		p0: func(xs, ys []float64) []float64 {
			// Log-linear least squares on positive points.
			var sx, sy, sxx, sxy, n float64
			for i := range xs {
				if ys[i] > 0 {
					l := math.Log(ys[i])
					sx += xs[i]
					sy += l
					sxx += xs[i] * xs[i]
					sxy += xs[i] * l
					n++
				}
			}
			slope := (n*sxy - sx*sy) / math.Max(n*sxx-sx*sx, 1e-12)
			t := -1 / slope
			if !(t > 0) || t > 1e5 {
				t = xs[len(xs)/2]
			}
			return []float64{math.Exp((sy - slope*sx) / n), t}
		},
		idx: 1, name: "T2",
	}
}

func relaxData(mode string, t1, t2 float64, xs []float64, snr float64, r *num.Rand) []float64 {
	ys := make([]float64, len(xs))
	var smax float64
	for i, x := range xs {
		var s float64
		if mode == "t1" {
			s = 1 - 2*math.Exp(-x/t1)
		} else {
			s = math.Exp(-x / t2)
		}
		ys[i] = s
		smax = math.Max(smax, math.Abs(s))
	}
	sigma := smax / snr
	for i := range ys {
		if r != nil {
			ys[i] = math.Hypot(ys[i]+sigma*r.Norm(), sigma*r.Norm())
		} else {
			ys[i] = math.Abs(ys[i])
		}
	}
	return ys
}

func runRelaxometry(v core.Values) (*core.Result, error) {
	mode := v.Str("mode")
	t1, t2 := v.Num("t1"), v.Num("t2")
	truth := t1
	if mode == "t2" {
		truth = t2
	}
	np := v.Int("points")
	tmax := v.Num("tmax")
	tmin := math.Min(10, tmax/float64(np))
	xs := make([]float64, np)
	for i := range xs {
		// Log-spaced for IR, linear for echoes.
		if mode == "t1" {
			xs[i] = tmin * math.Pow(tmax/tmin, float64(i)/float64(np-1))
		} else {
			xs[i] = tmin + (tmax-tmin)*float64(i)/float64(np-1)
		}
	}
	m := relaxModelFor(mode)
	rnd := num.NewRand(uint64(v.Int("seed")))
	ys := relaxData(mode, t1, t2, xs, v.Num("snr"), rnd)
	fit := num.LevenbergMarquardt(m.f, xs, ys, m.p0(xs, ys), 200)
	est := fit.P[m.idx]
	se := math.NaN()
	if fit.Cov != nil {
		se = math.Sqrt(math.Max(fit.Cov[m.idx*len(fit.P)+m.idx], 0))
	}
	if math.IsNaN(est) || est <= 0 {
		return nil, core.InputError("snr", "the fit failed for this noise draw; raise the SNR or the number of points")
	}
	res := &core.Result{}
	// Monte Carlo.
	nt := v.Int("trials")
	var ests []float64
	cover := 0
	for k := 0; k < nt; k++ {
		y := relaxData(mode, t1, t2, xs, v.Num("snr"), rnd)
		f := num.LevenbergMarquardt(m.f, xs, y, m.p0(xs, y), 100)
		e := f.P[m.idx]
		if math.IsNaN(e) || e <= 0 || e > 50*truth {
			continue
		}
		ests = append(ests, e)
		if f.Cov != nil {
			s := math.Sqrt(math.Max(f.Cov[m.idx*len(f.P)+m.idx], 0))
			if math.Abs(e-truth) <= 1.96*s {
				cover++
			}
		}
	}
	res.Headline = sf("Fitted %s = %s ± %s ms (95%% CI %s–%s); truth %s ms.", m.name, core.F(est, 4), core.F(1.96*se, 3), core.F(est-1.96*se, 4), core.F(est+1.96*se, 4), core.F(truth, 4))
	res.Stats = []core.Stat{
		stat("Estimate", est, 4, "ms"),
		stat("Standard error", se, 3, "ms"),
		stat("Relative precision", se/est*100, 3, "%"),
		stat("Fit iterations", float64(fit.Iterations), 3, ""),
	}
	if len(ests) > 5 {
		mean, sd := num.MeanSD(ests)
		res.Stats = append(res.Stats,
			stat("Monte Carlo mean", mean, 4, "ms"),
			stat("Bias", (mean-truth)/truth*100, 3, "%"),
			stat("Monte Carlo SD", sd, 3, "ms"),
			stat("95% CI coverage", float64(cover)/float64(len(ests))*100, 3, "%"))
		// Histogram.
		sort.Float64s(ests)
		lo, hi := ests[0], ests[len(ests)-1]
		if hi <= lo {
			hi = lo + 1
		}
		const bins = 24
		hx := make([]float64, bins)
		hy := make([]float64, bins)
		for i := range hx {
			hx[i] = lo + (float64(i)+0.5)*(hi-lo)/bins
		}
		for _, e := range ests {
			b := int((e - lo) / (hi - lo) * bins)
			if b >= bins {
				b = bins - 1
			}
			hy[b]++
		}
		res.Charts = append(res.Charts, core.Chart{ID: "hist", Title: sf("%d refits with fresh noise", len(ests)), XLabel: m.name + " estimate (ms)", YLabel: "Count",
			Series: []core.Series{{Name: "Estimates", X: hx, Y: hy, Points: true}}, Markers: []core.Marker{{Axis: "x", At: truth, Label: "truth"}}})
	}
	cx := core.Linspace(0, tmax, 120)
	cy := make([]float64, len(cx))
	for i, x := range cx {
		cy[i] = m.f(x, fit.P)
	}
	res.Charts = append([]core.Chart{{ID: "fit", Title: "Data and fitted curve", XLabel: map[string]string{"t1": "TI (ms)", "t2": "TE (ms)"}[mode], YLabel: "Magnitude signal",
		Series: []core.Series{{Name: "Measured", X: xs, Y: ys, Points: true}, {Name: "Fit", X: cx, Y: cy}}}}, res.Charts...)
	res.Steps = []string{
		sf("Acquire %d points up to %s ms (%s spacing) with SNR %s.", np, core.F(tmax, 4), map[string]string{"t1": "log", "t2": "even"}[mode], core.F(v.Num("snr"), 3)),
		sf("Model: %s.", map[string]string{"t1": "|a + b·e^(−TI/T1)|", "t2": "S₀·e^(−TE/T2)"}[mode]),
		sf("Starting guess %s; Levenberg–Marquardt converged in %d iterations (SSE %s).", fmtVec(m.p0(xs, ys)), fit.Iterations, core.F(fit.SSE, 3)),
		sf("Covariance σ̂²(JᵀJ)⁻¹ gives SE = %s ms, so the 95%% interval is ± %s ms.", core.F(se, 3), core.F(1.96*se, 3)),
	}
	if len(ests) > 5 {
		res.Steps = append(res.Steps, sf("Repeating with %d fresh noise draws: the interval contained the truth %s of the time.", len(ests), pct(float64(cover)/float64(len(ests)))))
	}
	if mode == "t2" && v.Num("snr") < 15 {
		res.Warnings = append(res.Warnings, "At this SNR the magnitude noise floor lifts the tail of the decay, so T2 is overestimated.")
	}
	res.Next = []core.Link{{Tool: "mrcontrast", Label: "Use measured values to plan contrast", Values: vals()}}
	return res, nil
}

func fmtVec(p []float64) string {
	s := "("
	for i, x := range p {
		if i > 0 {
			s += ", "
		}
		s += core.F(x, 3)
	}
	return s + ")"
}
