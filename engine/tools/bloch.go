package tools

import (
	"math"

	"github.com/reihooneh/voxelry/engine/core"
	"github.com/reihooneh/voxelry/engine/mri"
)

func init() {
	core.Register(&core.Tool{
		ID: "bloch", Category: "MRI", Title: "Bloch equation simulator",
		Problem:   "What do the spins actually do during a free induction decay, a spin echo, an inversion or a train of pulses?",
		Technique: "Exact Bloch solution for a Lorentzian ensemble of isochromats: RF rotations, precession, T1/T2 relaxation",
		Keywords:  []string{"bloch", "spin echo", "fid", "t2*", "inversion", "ernst", "steady state", "isochromat", "precession"},
		Params: []core.Param{
			choice("seq", "Experiment", "spinecho", "fid", "Free induction decay", "spinecho", "Spin echo (90°–180°)", "inversion", "Inversion recovery (180°–TI–90°)", "train", "Spoiled pulse train (approach to steady state)"),
			number("t1", "T1", "ms", 10, 5000, 10, "900", ""),
			number("t2", "T2", "ms", 2, 3000, 1, "80", ""),
			number("t2s", "T2*", "ms", 1, 3000, 1, "30", "Must not exceed T2; the difference is field inhomogeneity."),
			number("te", "Echo time TE", "ms", 2, 1000, 1, "60", ""),
			number("ti", "Inversion time TI", "ms", 10, 5000, 10, "400", ""),
			number("tr", "Repetition time TR", "ms", 2, 5000, 1, "20", "Used by the pulse train."),
			number("flip", "Flip angle", "°", 1, 180, 1, "30", "Used by the pulse train and the FID."),
			number("offres", "Off-resonance", "Hz", -200, 200, 1, "0", "Shifts every isochromat (rotating-frame wobble)."),
		},
		Presets: []core.Preset{
			{Name: "Spin echo refocuses T2*", Values: vals("seq", "spinecho", "t1", "900", "t2", "80", "t2s", "30", "te", "60")},
			{Name: "Inversion: null white matter at 1.5 T", Values: vals("seq", "inversion", "t1", "884", "t2", "72", "t2s", "55", "ti", "610", "tr", "5000")},
			{Name: "Ernst angle steady state", Values: vals("seq", "train", "t1", "900", "t2", "80", "t2s", "30", "tr", "20", "flip", "12")},
			{Name: "FID with off-resonance", Values: vals("seq", "fid", "t1", "900", "t2", "80", "t2s", "40", "flip", "90", "offres", "25")},
		},
		Method: "dM/dt = γM×B − (Mx, My, 0)/T2 − (0, 0, Mz − M₀)/T1. Hard pulses are rotations (Rodrigues formula). Between pulses the solution is exact: rotate about z by 2π·Δf·t, multiply Mxy by e^(−t/T2) and set Mz → Mz·e^(−t/T1) + 1 − e^(−t/T1). Isochromats have Lorentzian off-resonance of half-width 1/(2πT2′), 1/T2′ = 1/T2* − 1/T2, so their sum decays as e^(−t/T2*) while a 180° pulse refocuses the T2′ part.",
		References: []string{
			"Bloch F., Phys. Rev. 70 (1946) 460",
			"Hahn E.L., Phys. Rev. 80 (1950) 580 — spin echoes",
			"Hargreaves B., Bloch equation simulator notes, Stanford RAD 229",
			"Ernst R.R. & Anderson W.A., Rev. Sci. Instrum. 37 (1966) 93",
		},
		Limits: []string{
			"Pulses are instantaneous (no slice profile) and gradients are ideal.",
			"201 isochromats represent the inhomogeneity: very long FIDs eventually show a small artificial revival.",
			"Diffusion, flow and magnetisation transfer are ignored.",
		},
		Run: runBloch,
	})
}

type blochRec struct {
	t, mxy, mz []float64
	frames     [][]float32 // per frame: 12 isochromats × 3 + net (3)
}

func (r *blochRec) sample(s *mri.Spins, t float64) {
	n := s.Net()
	r.t = append(r.t, t)
	r.mxy = append(r.mxy, n.Mxy())
	r.mz = append(r.mz, n[2])
	if len(r.t)%2 == 0 && len(r.frames) < 260 {
		f := make([]float32, 0, 39)
		k := len(s.M)
		for q := 0; q < 12; q++ {
			m := s.M[(q*k/12+k/24)%k]
			f = append(f, float32(m[0]), float32(m[1]), float32(m[2]))
		}
		f = append(f, float32(n[0]), float32(n[1]), float32(n[2]))
		r.frames = append(r.frames, f)
	}
}

func (r *blochRec) evolve(s *mri.Spins, t0, dur float64, steps int) float64 {
	dt := dur / float64(steps)
	for i := 0; i < steps; i++ {
		s.Free(dt)
		r.sample(s, t0+float64(i+1)*dt)
	}
	return t0 + dur
}

func runBloch(v core.Values) (*core.Result, error) {
	t1, t2, t2s := v.Num("t1"), v.Num("t2"), v.Num("t2s")
	if t2 > t1 {
		return nil, core.InputError("t2", "T2 cannot exceed T1")
	}
	if t2s > t2 {
		return nil, core.InputError("t2s", "T2* cannot exceed T2")
	}
	s := mri.NewSpins(201, t1, t2, t2s, v.Num("offres"))
	rec := &blochRec{}
	rec.sample(s, 0)
	res := &core.Result{}
	seq := v.Str("seq")
	ref := []core.Series{}
	switch seq {
	case "fid":
		s.Pulse(v.Num("flip"), 0)
		rec.sample(s, 0)
		dur := math.Min(5*t2s, 5*t2)
		rec.evolve(s, 0, dur, 240)
		at := t2s
		got := interpAt(rec.t, rec.mxy, at)
		want := math.Sin(v.Num("flip")*math.Pi/180) * math.Exp(-1)
		res.Headline = sf("After a %s° pulse the signal decays with T2* = %s ms: at t = T2* it is %s (theory %s).", core.F(v.Num("flip"), 3), core.F(t2s, 3), core.F(got, 3), core.F(want, 3))
		res.Stats = []core.Stat{stat("Signal at T2*", got, 4, "M₀"), stat("Theory sinα·e⁻¹", want, 4, "M₀"), stat("T2′ (inhomogeneity)", 1/(1/t2s-1/t2), 3, "ms")}
		xs := core.Linspace(0, dur, 100)
		ref = append(ref, expSeries("sinα·e^(−t/T2*)", xs, math.Sin(v.Num("flip")*math.Pi/180), t2s), expSeries("sinα·e^(−t/T2)", xs, math.Sin(v.Num("flip")*math.Pi/180), t2))
		res.Steps = []string{
			sf("Start at equilibrium M = (0, 0, 1) for 201 isochromats spread over a Lorentzian of half-width %s Hz.", core.F(1000/(2*math.Pi)*(1/t2s-1/t2), 3)),
			sf("Tip by %s° about x: Mxy = sin α = %s.", core.F(v.Num("flip"), 3), core.F(math.Sin(v.Num("flip")*math.Pi/180), 4)),
			"Let every isochromat precess at its own frequency while relaxing; they fan out and the vector sum shrinks faster than T2 alone would allow.",
			sf("At t = T2* = %s ms the net signal is %s of M₀ versus sinα·e⁻¹ = %s predicted.", core.F(t2s, 3), core.F(got, 4), core.F(want, 4)),
		}
	case "spinecho":
		te := v.Num("te")
		s.Pulse(90, 0)
		rec.sample(s, 0)
		t := rec.evolve(s, 0, te/2, 120)
		s.Pulse(180, 90)
		rec.sample(s, t)
		t = rec.evolve(s, t, te/2, 120)
		echo := s.Net().Mxy()
		rec.evolve(s, t, te/2, 80)
		want := math.Exp(-te / t2)
		fidAt := math.Exp(-te / t2s)
		res.Headline = sf("Echo at TE = %s ms reaches %s of M₀, matching e^(−TE/T2) = %s; without the 180° pulse it would be only %s (T2*).", core.F(te, 3), core.F(echo, 3), core.F(want, 3), core.F(fidAt, 3))
		res.Stats = []core.Stat{stat("Echo amplitude", echo, 4, "M₀"), stat("Theory e^(−TE/T2)", want, 4, "M₀"), stat("FID at TE (T2*)", fidAt, 4, "M₀"), stat("Recovered by refocusing", (echo-fidAt)*100, 3, "% of M₀")}
		xs := core.Linspace(0, 1.5*te, 100)
		ref = append(ref, expSeries("e^(−t/T2) envelope", xs, 1, t2), expSeries("e^(−t/T2*) (FID)", xs, 1, t2s))
		res.Steps = []string{
			"90° pulse about x tips all isochromats into the transverse plane.",
			sf("For TE/2 = %s ms they dephase: fast ones get ahead, slow ones fall behind (T2* decay).", core.F(te/2, 3)),
			"A 180° pulse about y mirrors every phase, so the fast spins are now behind by exactly what they had gained.",
			sf("After another TE/2 they realign: the echo recovers the inhomogeneity loss and only true T2 decay remains, %s vs e^(−TE/T2) = %s.", core.F(echo, 4), core.F(want, 4)),
		}
	case "inversion":
		ti := v.Num("ti")
		s.Pulse(180, 0)
		rec.sample(s, 0)
		t := rec.evolve(s, 0, ti, 200)
		mzTI := s.Net()[2]
		s.Pulse(90, 0)
		rec.sample(s, t)
		rec.evolve(s, t, math.Min(4*t2s, 200), 80)
		want := 1 - 2*math.Exp(-ti/t1)
		null := mri.NullTI(t1, 1e9)
		res.Headline = sf("At TI = %s ms, Mz = %s (theory 1 − 2e^(−TI/T1) = %s). This tissue is nulled at TI = %s ms.", core.F(ti, 3), core.F(mzTI, 3), core.F(want, 3), core.F(null, 3))
		res.Stats = []core.Stat{stat("Mz at TI", mzTI, 4, "M₀"), stat("Theory", want, 4, "M₀"), stat("Null TI = T1·ln2", null, 4, "ms"), stat("Signal after 90°", math.Abs(mzTI), 3, "M₀")}
		xs := core.Linspace(0, ti, 100)
		ys := make([]float64, len(xs))
		for i, x := range xs {
			ys[i] = 1 - 2*math.Exp(-x/t1)
		}
		ref = append(ref, core.Series{Name: "1 − 2e^(−t/T1)", X: xs, Y: ys, Dashed: true})
		res.Steps = []string{
			"180° pulse inverts the magnetisation: Mz = −1.",
			sf("Mz recovers towards +1 with T1 = %s ms and crosses zero at T1·ln 2 = %s ms.", core.F(t1, 3), core.F(null, 4)),
			sf("At TI = %s ms, Mz = %s; a 90° pulse turns that into transverse signal of size |Mz|.", core.F(ti, 3), core.F(mzTI, 4)),
			"Choosing TI at a tissue's null point suppresses it (FLAIR nulls CSF; STIR nulls fat).",
		}
	case "train":
		tr, flip := v.Num("tr"), v.Num("flip")
		nPulses := 150
		ps := make([]float64, 0, nPulses)
		sig := make([]float64, 0, nPulses)
		t := 0.0
		for p := 0; p < nPulses; p++ {
			s.Pulse(flip, 0)
			rec.sample(s, t)
			ps = append(ps, float64(p+1))
			sig = append(sig, s.Net().Mxy())
			t = rec.evolve(s, t, tr, 4)
			s.Spoil()
		}
		ss := mri.SpoiledGRE(1, t1, 1e12, tr, 0, flip)
		ernst := mri.ErnstAngle(tr, t1)
		last := sig[len(sig)-1]
		res.Headline = sf("After %d pulses the signal settles at %s of M₀ (Ernst formula %s). The Ernst angle for TR = %s ms is %s°.", nPulses, core.F(last, 3), core.F(ss, 3), core.F(tr, 3), core.F(ernst, 3))
		res.Stats = []core.Stat{stat("Steady-state signal", last, 4, "M₀"), stat("Ernst formula", ss, 4, "M₀"), stat("Ernst angle", ernst, 4, "°"), stat("Signal at the Ernst angle", mri.SpoiledGRE(1, t1, 1e12, tr, 0, ernst), 4, "M₀")}
		flat := make([]float64, len(ps))
		for i := range flat {
			flat[i] = ss
		}
		res.Charts = append(res.Charts, core.Chart{ID: "train", Title: "Signal right after each pulse", XLabel: "Pulse number", YLabel: "Mxy (M₀)",
			Series: []core.Series{{Name: "Simulated", X: ps, Y: sig, Points: true}, {Name: "Ernst steady state", X: ps, Y: flat, Dashed: true}}})
		res.Steps = []string{
			sf("Repeat a %s° pulse every TR = %s ms, spoiling the transverse magnetisation before each pulse.", core.F(flip, 3), core.F(tr, 3)),
			"Each pulse takes a fraction of Mz; T1 recovery between pulses gives some back.",
			sf("The two balance at Mz_ss = (1 − E1)/(1 − cosα·E1) with E1 = e^(−TR/T1) = %s.", core.F(math.Exp(-tr/t1), 4)),
			sf("Signal = sinα·Mz_ss = %s; simulated %s. Maximum at the Ernst angle arccos(E1) = %s°.", core.F(ss, 4), core.F(last, 4), core.F(ernst, 4)),
		}
	}
	tx, ty := core.Downsample(rec.t, rec.mxy, 300)
	_, tz := core.Downsample(rec.t, rec.mz, 300)
	main := core.Chart{ID: "signal", Title: "Net magnetisation", XLabel: "Time (ms)", YLabel: "M (M₀)",
		Series: append([]core.Series{{Name: "|Mxy| (signal)", X: tx, Y: ty}, {Name: "Mz", X: tx, Y: tz}}, ref...)}
	res.Charts = append([]core.Chart{main}, res.Charts...)
	res.Extra = map[string]any{"frames": rec.frames, "frameTimes": sampleTimes(rec.t, len(rec.frames))}
	res.Next = []core.Link{
		{Tool: "relaxometry", Label: "Measure T1 or T2 by fitting simulated data", Values: vals("t1", ftoa(clamp(t1, 50, 4000)), "t2", ftoa(clamp(t2, 5, 2000)))},
		{Tool: "mrcontrast", Label: "Turn these T1/T2 values into image contrast", Values: vals()},
	}
	return res, nil
}

func expSeries(name string, xs []float64, a, tau float64) core.Series {
	ys := make([]float64, len(xs))
	for i, x := range xs {
		ys[i] = a * math.Exp(-x/tau)
	}
	return core.Series{Name: name, X: xs, Y: ys, Dashed: true}
}

func interpAt(xs, ys []float64, x float64) float64 {
	for i := 1; i < len(xs); i++ {
		if xs[i] >= x && xs[i] > xs[i-1] {
			f := (x - xs[i-1]) / (xs[i] - xs[i-1])
			return ys[i-1] + f*(ys[i]-ys[i-1])
		}
	}
	return ys[len(ys)-1]
}

func sampleTimes(t []float64, n int) []float64 {
	out := make([]float64, 0, n)
	for i := 1; i < len(t) && len(out) < n; i += 2 {
		out = append(out, math.Round(t[i]*100)/100)
	}
	return out
}
