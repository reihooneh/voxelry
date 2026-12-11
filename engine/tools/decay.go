package tools

import (
	"math"

	"github.com/reihooneh/voxelry/engine/core"
	"github.com/reihooneh/voxelry/engine/physics"
)

type genPair struct {
	parent, daughter string
	br               float64 // branching ratio to the daughter
	unit             string  // display time unit
	scale            float64 // hours per display unit
}

var generators = map[string]genPair{
	"motc": {"mo99", "tc99m", 0.875, "h", 1},
	"gega": {"ge68", "ga68", 1.0, "h", 1},
	"srrb": {"sr82", "rb82", 1.0, "min", 1.0 / 60},
}

// daughterActivity is the Bateman solution for a parent–daughter pair.
func daughterActivity(ap0, ad0, lp, ld, br, t float64) float64 {
	return ad0*math.Exp(-ld*t) + br*ld/(ld-lp)*ap0*(math.Exp(-lp*t)-math.Exp(-ld*t))
}

func init() {
	core.Register(&core.Tool{
		ID: "decay", Category: "Nuclear medicine & safety", Title: "Radionuclide generators & decay",
		Problem:   "When is a Tc-99m or Ga-68 generator ready to milk again, and how much activity will each elution give?",
		Technique: "Bateman equations for parent–daughter decay with elutions, transient vs secular equilibrium, checked against RK4 integration",
		Keywords:  []string{"bateman", "generator", "elution", "technetium", "molybdenum", "gallium", "germanium", "half-life", "equilibrium", "radiopharmacy"},
		Params: []core.Param{
			choice("pair", "Generator", "motc", "motc", "Mo-99 → Tc-99m", "gega", "Ge-68 → Ga-68", "srrb", "Sr-82 → Rb-82"),
			number("activity", "Parent activity at start", "GBq", 0.01, 1000, 0.1, "20", ""),
			number("interval", "Time between elutions", "display unit", 0.05, 200, 0.05, "24", "Hours for Mo/Tc and Ge/Ga; minutes for Sr/Rb."),
			integer("elutions", "Number of elutions", "", 0, 12, "4", ""),
			number("efficiency", "Elution efficiency", "", 0.3, 1, 0.01, "0.85", "Fraction of the daughter removed each time."),
		},
		Presets: []core.Preset{
			{Name: "Tc-99m generator, daily milking", Values: vals("pair", "motc", "activity", "20", "interval", "24", "elutions", "4", "efficiency", "0.85")},
			{Name: "Tc-99m: milk every 6 h", Values: vals("pair", "motc", "activity", "20", "interval", "6", "elutions", "8", "efficiency", "0.85")},
			{Name: "Ga-68 generator (secular)", Values: vals("pair", "gega", "activity", "1.85", "interval", "4", "elutions", "5", "efficiency", "0.7")},
			{Name: "Rb-82 cardiac generator", Values: vals("pair", "srrb", "activity", "3.7", "interval", "10", "elutions", "6", "efficiency", "0.9")},
		},
		Method: "Parent: A_p(t) = A_p0·e^(−λ_p t). Daughter (Bateman): A_d(t) = A_d0·e^(−λ_d t) + BR·λ_d/(λ_d − λ_p)·A_p0·(e^(−λ_p t) − e^(−λ_d t)), λ = ln2/T½. From zero, the daughter peaks at t_max = ln(λ_d/λ_p)/(λ_d − λ_p). If T½(parent) ≫ T½(daughter) the ratio settles to BR·λ_d/(λ_d − λ_p) (transient equilibrium; → BR when the parent barely decays, secular equilibrium). Each elution removes a fraction ε of the daughter and the build-up restarts.",
		References: []string{
			"Bateman H., Proc. Cambridge Phil. Soc. 15 (1910) 423",
			"Cherry S.R., Sorenson J.A., Phelps M.E., Physics in Nuclear Medicine, 4th ed., Elsevier 2012, ch. 4–5",
			"NNDC/ENSDF nuclear data for half-lives",
		},
		Limits: []string{
			"Mo-99 branching to Tc-99m is taken as 87.5%; Tc-99 ground state build-up (which affects labelling) is not tracked.",
			"Elution efficiency is a constant; real columns vary with age and volume.",
			"Activities only: no dose, breakthrough or radiochemical purity checks.",
		},
		Run: runDecay,
	})
}

func runDecay(v core.Values) (*core.Result, error) {
	gp := generators[v.Str("pair")]
	P, D := physics.Nuclides[gp.parent], physics.Nuclides[gp.daughter]
	lp, ld := P.Lambda(), D.Lambda()
	ap0 := v.Num("activity")
	step := v.Num("interval") * gp.scale // hours
	nel := v.Int("elutions")
	eff := v.Num("efficiency")
	tmax := math.Log(ld/lp) / (ld - lp)
	ratio := gp.br * ld / (ld - lp)
	horizon := step * float64(nel+1)
	if nel == 0 {
		horizon = math.Max(3*tmax, 6*D.HalfLifeH)
	}
	var ts, aps, ads []float64
	tbl := core.Table{Title: "Elutions", Columns: []string{"#", "Time (" + gp.unit + ")", "Parent (GBq)", "Daughter eluted (GBq)", "% of equilibrium"}}
	ad := 0.0
	tStart := 0.0
	segAp := ap0
	segs := nel + 1
	totalEluted := 0.0
	for s := 0; s < segs; s++ {
		end := tStart + step
		if nel == 0 {
			end = horizon
		}
		n := 80
		for i := 0; i <= n; i++ {
			dt := (end - tStart) * float64(i) / float64(n)
			ts = append(ts, (tStart+dt)/gp.scale)
			aps = append(aps, segAp*math.Exp(-lp*dt))
			ads = append(ads, daughterActivity(segAp, ad, lp, ld, gp.br, dt))
		}
		dt := end - tStart
		adEnd := daughterActivity(segAp, ad, lp, ld, gp.br, dt)
		apEnd := segAp * math.Exp(-lp*dt)
		if s < nel {
			got := eff * adEnd
			eq := ratio * apEnd
			totalEluted += got
			tbl.Rows = append(tbl.Rows, []string{itoa(s + 1), core.F(end/gp.scale, 4), core.F(apEnd, 4), core.F(got, 4), core.F(adEnd/eq*100, 3)})
			ad = adEnd - got
		}
		segAp = apEnd
		tStart = end
	}
	unit := gp.unit
	res := &core.Result{
		Headline: sf("%s → %s: from a fresh column the daughter peaks after %s %s; the generator settles at %s %s per GBq of %s (%s equilibrium).",
			P.Name, D.Name, core.F(tmax/gp.scale, 3), unit, core.F(ratio, 3), D.Name, P.Name, eqKind(P, D)),
		Stats: []core.Stat{
			stat("Parent half-life", P.HalfLifeH/gp.scale, 4, unit),
			stat("Daughter half-life", D.HalfLifeH/gp.scale, 4, unit),
			stat("Time to maximum daughter", tmax/gp.scale, 4, unit),
			stat("Equilibrium ratio A_d/A_p", ratio, 4, ""),
			stat("Total eluted", totalEluted, 4, "GBq"),
		},
		Tables: []core.Table{tbl},
		Charts: []core.Chart{{ID: "activity", Title: "Activity on the column", XLabel: "Time (" + unit + ")", YLabel: "Activity (GBq)",
			Series:  []core.Series{{Name: P.Name + " (parent)", X: ts, Y: aps, Dashed: true}, {Name: D.Name + " (daughter)", X: ts, Y: ads}},
			Markers: []core.Marker{{Axis: "x", At: tmax / gp.scale, Label: "t_max"}}}},
	}
	res.Steps = []string{
		sf("λ_p = ln2/%s h = %s /h; λ_d = ln2/%s h = %s /h.", core.F(P.HalfLifeH, 4), core.F(lp, 4), core.F(D.HalfLifeH, 4), core.F(ld, 4)),
		sf("t_max = ln(λ_d/λ_p)/(λ_d − λ_p) = %s h.", core.F(tmax, 4)),
		sf("Equilibrium ratio BR·λ_d/(λ_d − λ_p) = %s × %s = %s.", core.F(gp.br, 3), core.F(ld/(ld-lp), 5), core.F(ratio, 4)),
		sf("Between elutions apply the Bateman solution with the leftover daughter as A_d0; each elution removes %s.", pct(eff)),
		sf("%d elutions yield %s GBq in total.", nel, core.F(totalEluted, 4)),
	}
	res.Next = []core.Link{{Tool: "shielding", Label: "Plan shielding for the PET room", Values: vals("nuclide", map[string]string{"motc": "f18", "gega": "ga68", "srrb": "rb82"}[v.Str("pair")])}}
	return res, nil
}

func eqKind(p, d physics.Nuclide) string {
	if p.HalfLifeH/d.HalfLifeH > 100 {
		return "secular"
	}
	return "transient"
}
