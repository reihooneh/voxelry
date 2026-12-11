package tools

import (
	"math"

	"github.com/reihooneh/voxelry/engine/core"
	"github.com/reihooneh/voxelry/engine/mri"
	"github.com/reihooneh/voxelry/engine/num"
	"github.com/reihooneh/voxelry/engine/physics"
)

func tissueParam(key, label, def string) core.Param {
	opts := []string{}
	for _, id := range physics.TissueOrder {
		opts = append(opts, id, physics.Tissues["1.5"][id].Name)
	}
	return choice(key, label, def, opts...)
}

func init() {
	core.Register(&core.Tool{
		ID: "mrcontrast", Category: "MRI", Title: "MR contrast optimiser",
		Problem:   "Which TR, TE, TI or flip angle makes two tissues look most different per minute of scanning?",
		Technique: "Spin-echo, inversion-recovery and spoiled-GRE signal equations; grid search refined by golden-section search",
		Keywords:  []string{"tr", "te", "ti", "t1-weighted", "t2-weighted", "flair", "stir", "contrast", "cnr", "flip angle", "field strength"},
		Params: []core.Param{
			choice("field", "Field strength", "1.5", "1.5", "1.5 T", "3", "3 T"),
			tissueParam("a", "Tissue A", "wm"),
			tissueParam("b", "Tissue B", "gm"),
			choice("seq", "Sequence", "se", "se", "Spin echo (optimise TR, TE)", "ir", "Inversion recovery (optimise TI)", "gre", "Spoiled gradient echo (optimise flip)"),
			number("tr", "TR (for IR and GRE)", "ms", 3, 15000, 1, "6000", ""),
			number("te", "TE (for IR and GRE)", "ms", 1, 300, 1, "10", ""),
		},
		Presets: []core.Preset{
			{Name: "Grey vs white matter, SE", Values: vals("field", "1.5", "a", "wm", "b", "gm", "seq", "se")},
			{Name: "Lesion vs CSF: FLAIR", Values: vals("field", "1.5", "a", "lesion", "b", "csf", "seq", "ir", "tr", "9000", "te", "100")},
			{Name: "Liver vs fat, 3 T GRE", Values: vals("field", "3", "a", "liver", "b", "fat", "seq", "gre", "tr", "8", "te", "2")},
		},
		Method: "Signals: SE = PD(1 − e^(−TR/T1))e^(−TE/T2); IR = PD|1 − 2e^(−TI/T1) + e^(−TR/T1)|e^(−TE/T2); spoiled GRE = PD·sinα(1 − E1)/(1 − cosα·E1)·e^(−TE/T2*). The figure of merit is contrast efficiency |S_A − S_B|/√TR (contrast per square root of time, since averaging improves SNR as √time). A coarse grid finds the best region; golden-section search refines it. Null points: TI = T1·ln(2/(1 + e^(−TR/T1))).",
		References: []string{
			"Stanisz G.J. et al., Magn. Reson. Med. 54 (2005) 507 — T1/T2 at 1.5 T and 3 T",
			"Haacke E.M. et al., Magnetic Resonance Imaging: Physical Principles and Sequence Design, Wiley 1999",
			"Bernstein M.A., King K.F., Zhou X.J., Handbook of MRI Pulse Sequences, Elsevier 2004",
		},
		Limits: []string{
			"Relaxation times are typical literature values; real tissue varies with age, disease and measurement method.",
			"Efficiency ignores readout bandwidth, SAR and how many slices fit in one TR.",
			"Magnitude IR images are used, so contrast can reverse sign near null points.",
		},
		Run: runMRContrast,
	})
}

func runMRContrast(v core.Values) (*core.Result, error) {
	tab := physics.Tissues[v.Str("field")]
	A, B := tab[v.Str("a")], tab[v.Str("b")]
	if A.ID == B.ID {
		return nil, core.InputError("b", "choose two different tissues")
	}
	r := &core.Result{}
	switch v.Str("seq") {
	case "se":
		eff := func(tr, te float64) float64 {
			return math.Abs(mri.SpinEcho(A.PD, A.T1, A.T2, tr, te)-mri.SpinEcho(B.PD, B.T1, B.T2, tr, te)) / math.Sqrt(tr/1000)
		}
		const g = 64
		trs := make([]float64, g)
		tes := make([]float64, g)
		for i := 0; i < g; i++ {
			trs[i] = 100 * math.Pow(80, float64(i)/(g-1)) // 100 … 8000 ms, log spaced
			tes[i] = 5 + 245*float64(i)/(g-1)             // 5 … 250 ms
		}
		img := make([]float64, g*g)
		bi, bj, best := 0, 0, -1.0
		for j := 0; j < g; j++ { // rows: TE from top (long) to bottom (short)
			te := tes[g-1-j]
			for i := 0; i < g; i++ {
				e := eff(trs[i], te)
				img[j*g+i] = e
				if e > best {
					best, bi, bj = e, i, j
				}
			}
		}
		// Refine by alternating golden-section searches.
		tr, te := trs[bi], tes[g-1-bj]
		for k := 0; k < 6; k++ {
			tr = num.GoldenMax(func(x float64) float64 { return eff(x, te) }, math.Max(100, tr*0.6), math.Min(8000, tr*1.6), 0.01)
			te = num.GoldenMax(func(x float64) float64 { return eff(tr, x) }, math.Max(5, te-30), math.Min(250, te+30), 0.001)
		}
		best = eff(tr, te)
		sa, sb := mri.SpinEcho(A.PD, A.T1, A.T2, tr, te), mri.SpinEcho(B.PD, B.T1, B.T2, tr, te)
		weight := "T1-weighted"
		if te > 40 && tr > 2000 {
			weight = "T2-weighted"
		} else if te <= 40 && tr > 2000 {
			weight = "proton-density-weighted"
		}
		r.Headline = sf("Best spin echo for %s vs %s at %s T: TR %s ms, TE %s ms (%s); %s is brighter.", A.Name, B.Name, v.Str("field"), core.F(tr, 3), core.F(te, 3), weight, brighter(A, B, sa, sb))
		r.Stats = []core.Stat{stat("Optimal TR", tr, 4, "ms"), stat("Optimal TE", te, 3, "ms"), stat("Signal A", sa, 3, "M₀"), stat("Signal B", sb, 3, "M₀"), stat("Contrast efficiency", best, 3, "M₀/√s")}
		im := core.NewImage("map", "Contrast efficiency over TR (→, log 100–8000 ms) and TE (↑, 5–250 ms)", g, g, img, 0, best, "M₀/√s", "heat")
		im.XLabel, im.YLabel = "TR (log)", "TE"
		r.Images = []core.Image{im}
		xs := core.Linspace(5, 250, 80)
		ya, yb := make([]float64, len(xs)), make([]float64, len(xs))
		for i, x := range xs {
			ya[i] = mri.SpinEcho(A.PD, A.T1, A.T2, tr, x)
			yb[i] = mri.SpinEcho(B.PD, B.T1, B.T2, tr, x)
		}
		r.Charts = []core.Chart{{ID: "te", Title: sf("Signal vs TE at TR = %s ms", core.F(tr, 3)), XLabel: "TE (ms)", YLabel: "Signal (M₀)",
			Series: []core.Series{{Name: A.Name, X: xs, Y: ya}, {Name: B.Name, X: xs, Y: yb}}, Markers: []core.Marker{{Axis: "x", At: te, Label: "optimum"}}}}
		r.Steps = []string{
			sf("%s: T1 %s, T2 %s ms, PD %s. %s: T1 %s, T2 %s ms, PD %s.", A.Name, core.F(A.T1, 4), core.F(A.T2, 3), core.F(A.PD, 2), B.Name, core.F(B.T1, 4), core.F(B.T2, 3), core.F(B.PD, 2)),
			"Evaluate |S_A − S_B|/√TR on a 64 × 64 grid (TR log-spaced 100–8000 ms, TE 5–250 ms).",
			sf("Refine the best cell with alternating golden-section searches: TR = %s ms, TE = %s ms.", core.F(tr, 4), core.F(te, 3)),
			sf("Signals there: %s and %s; efficiency %s M₀ per √s.", core.F(sa, 3), core.F(sb, 3), core.F(best, 3)),
		}
	case "ir":
		tr, te := v.Num("tr"), v.Num("te")
		eff := func(ti float64) float64 {
			return math.Abs(mri.InversionRecovery(A.PD, A.T1, A.T2, tr, ti, te) - mri.InversionRecovery(B.PD, B.T1, B.T2, tr, ti, te))
		}
		tis := core.Linspace(10, math.Min(tr*0.95, 6000), 400)
		best, bt := -1.0, 0.0
		for _, ti := range tis {
			if e := eff(ti); e > best {
				best, bt = e, ti
			}
		}
		ti := num.GoldenMax(eff, math.Max(10, bt-20), bt+20, 0.01)
		nA, nB := mri.NullTI(A.T1, tr), mri.NullTI(B.T1, tr)
		ya, yb := make([]float64, len(tis)), make([]float64, len(tis))
		for i, x := range tis {
			ya[i] = mri.InversionRecovery(A.PD, A.T1, A.T2, tr, x, te)
			yb[i] = mri.InversionRecovery(B.PD, B.T1, B.T2, tr, x, te)
		}
		r.Headline = sf("Most contrast at TI = %s ms. To null %s use TI = %s ms; to null %s use %s ms.", core.F(ti, 4), A.Name, core.F(nA, 4), B.Name, core.F(nB, 4))
		r.Stats = []core.Stat{stat("Best TI", ti, 4, "ms"), stat("Null TI for A", nA, 4, "ms"), stat("Null TI for B", nB, 4, "ms"), stat("Contrast at best TI", eff(ti), 3, "M₀"), stat("Contrast at B's null", eff(nB), 3, "M₀")}
		r.Charts = []core.Chart{{ID: "ti", Title: sf("Magnitude IR signal (TR %s ms, TE %s ms)", core.F(tr, 4), core.F(te, 3)), XLabel: "TI (ms)", YLabel: "Signal (M₀)",
			Series: []core.Series{{Name: A.Name, X: tis, Y: ya}, {Name: B.Name, X: tis, Y: yb}}, Markers: []core.Marker{{Axis: "x", At: nA, Label: "null A"}, {Axis: "x", At: nB, Label: "null B"}}}}
		r.Steps = []string{
			"Inversion makes Mz = −1; it recovers through zero at a tissue-specific time.",
			sf("Null point TI = T1·ln(2/(1 + e^(−TR/T1))): %s → %s ms, %s → %s ms.", A.Name, core.F(nA, 4), B.Name, core.F(nB, 4)),
			"Search TI on a 400-point grid, then refine with golden-section search.",
			sf("Best contrast %s M₀ at TI = %s ms.", core.F(eff(ti), 3), core.F(ti, 4)),
		}
	case "gre":
		tr, te := v.Num("tr"), v.Num("te")
		f := func(fl float64) float64 {
			return math.Abs(mri.SpoiledGRE(A.PD, A.T1, A.T2s, tr, te, fl) - mri.SpoiledGRE(B.PD, B.T1, B.T2s, tr, te, fl))
		}
		fls := core.Linspace(1, 90, 180)
		best, bf := -1.0, 1.0
		for _, fl := range fls {
			if e := f(fl); e > best {
				best, bf = e, fl
			}
		}
		fl := num.GoldenMax(f, math.Max(1, bf-1), math.Min(90, bf+1), 1e-4)
		ya, yb := make([]float64, len(fls)), make([]float64, len(fls))
		for i, x := range fls {
			ya[i] = mri.SpoiledGRE(A.PD, A.T1, A.T2s, tr, te, x)
			yb[i] = mri.SpoiledGRE(B.PD, B.T1, B.T2s, tr, te, x)
		}
		r.Headline = sf("Best flip angle %s° for %s vs %s (Ernst angles %s° and %s°).", core.F(fl, 3), A.Name, B.Name, core.F(mri.ErnstAngle(tr, A.T1), 3), core.F(mri.ErnstAngle(tr, B.T1), 3))
		r.Stats = []core.Stat{stat("Best flip", fl, 3, "°"), stat("Ernst angle A", mri.ErnstAngle(tr, A.T1), 3, "°"), stat("Ernst angle B", mri.ErnstAngle(tr, B.T1), 3, "°"), stat("Contrast", f(fl), 3, "M₀")}
		r.Charts = []core.Chart{{ID: "flip", Title: sf("Spoiled GRE signal (TR %s ms, TE %s ms)", core.F(tr, 3), core.F(te, 3)), XLabel: "Flip angle (°)", YLabel: "Signal (M₀)",
			Series: []core.Series{{Name: A.Name, X: fls, Y: ya}, {Name: B.Name, X: fls, Y: yb}}, Markers: []core.Marker{{Axis: "x", At: fl, Label: "best"}}}}
		r.Steps = []string{
			"Steady-state spoiled GRE: S = PD·sinα(1 − E1)/(1 − cosα·E1)·e^(−TE/T2*).",
			sf("E1 = e^(−TR/T1): %s for %s, %s for %s.", core.F(math.Exp(-tr/A.T1), 4), A.Name, core.F(math.Exp(-tr/B.T1), 4), B.Name),
			"Scan flip angles 1–90°, then refine with golden-section search.",
			sf("The best contrast (%s) is above both Ernst angles because the tissues' signals diverge as the flip grows.", core.F(f(fl), 3)),
		}
	}
	r.Next = []core.Link{
		{Tool: "bloch", Label: sf("Watch %s's spins in the Bloch simulator", A.Name), Values: vals("seq", "inversion", "t1", ftoa(A.T1), "t2", ftoa(math.Min(A.T2, A.T1)), "t2s", ftoa(math.Min(A.T2s, A.T2)), "ti", ftoa(clamp(mri.NullTI(A.T1, 1e9), 10, 5000)), "tr", "5000")},
		{Tool: "kspace", Label: "See how the image is sampled in k-space", Values: vals()},
	}
	return r, nil
}

func brighter(a, b physics.Tissue, sa, sb float64) string {
	if sa >= sb {
		return a.Name
	}
	return b.Name
}
