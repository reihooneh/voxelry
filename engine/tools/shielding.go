package tools

import (
	"math"

	"github.com/reihooneh/voxelry/engine/core"
	"github.com/reihooneh/voxelry/engine/physics"
)

// DecayFactor Rt is the mean dose-rate fraction over an uptake time t (h)
// for a nuclide of half-life T (h): 1.443·(T/t)·(1 − e^(−0.693·t/T)).
func DecayFactor(t, half float64) float64 {
	if t <= 0 {
		return 1
	}
	return 1.443 * half / t * (1 - math.Exp(-math.Ln2*t/half))
}

func init() {
	core.Register(&core.Tool{
		ID: "shielding", Category: "Nuclear medicine & safety", Title: "PET room shielding designer",
		Problem:   "How much lead or concrete does a PET uptake-room wall need so the person next door stays under their dose limit?",
		Technique: "AAPM TG-108 workload model (dose-rate constant, body absorption, decay during uptake), Archer broad-beam transmission and its closed-form inverse",
		Keywords:  []string{"shielding", "pet", "511 kev", "lead", "concrete", "tg-108", "occupancy", "dose limit", "radiation protection", "archer"},
		Params: []core.Param{
			choice("nuclide", "Radionuclide", "f18", "f18", "F-18 (FDG)", "ga68", "Ga-68", "c11", "C-11", "rb82", "Rb-82"),
			number("activity", "Injected activity per patient", "MBq", 10, 1000, 5, "370", ""),
			number("patients", "Patients per week", "", 1, 300, 1, "40", ""),
			number("uptake", "Uptake time in the room", "min", 1, 180, 1, "60", ""),
			number("distance", "Distance to the occupied point", "m", 0.3, 15, 0.1, "3", ""),
			choice("occupancy", "Occupancy factor T", "1", "1", "1 — office, lab, nurse station", "0.5", "1/2 — patient room", "0.2", "1/5 — corridor", "0.05", "1/20 — toilet, store", "0.025", "1/40 — outdoors, stairway"),
			choice("goal", "Design goal", "0.02", "0.02", "0.02 mSv/week — public (1 mSv/yr)", "0.1", "0.1 mSv/week — controlled area (5 mSv/yr)"),
			choice("body", "Patient body absorption", "yes", "yes", "Include (×0.64, TG-108)", "no", "Ignore (point source in air)"),
		},
		Presets: []core.Preset{
			{Name: "FDG uptake room next to an office", Values: vals("nuclide", "f18", "activity", "370", "patients", "40", "uptake", "60", "distance", "3", "occupancy", "1", "goal", "0.02")},
			{Name: "Busy centre, corridor wall", Values: vals("nuclide", "f18", "activity", "555", "patients", "100", "uptake", "60", "distance", "2.5", "occupancy", "0.2", "goal", "0.02")},
			{Name: "Ga-68 DOTATATE, controlled area", Values: vals("nuclide", "ga68", "activity", "185", "patients", "15", "uptake", "50", "distance", "2", "occupancy", "1", "goal", "0.1")},
		},
		Method: "Dose at 1 m per patient over the uptake time t: D₁ = Γ·f_body·A₀·t·R_t, with Γ (F-18) = 0.143 µSv·m²/(MBq·h), f_body = 0.64 and R_t = 1.443·(T½/t)·(1 − e^(−0.693t/T½)). Weekly dose at the barrier point: D_w = N·D₁/d². Required transmission B = P/(T·D_w). Broad-beam 511-keV transmission follows Archer: B(x) = [(1 + β/α)e^(αγx) − β/α]^(−1/γ), inverted exactly: x = ln[(B^(−γ) + β/α)/(1 + β/α)]/(αγ).",
		References: []string{
			"Madsen M.T. et al., AAPM Task Group 108: PET and PET/CT shielding requirements, Med. Phys. 33 (2006) 4",
			"Archer B.R., Thornby J.I., Bushong S.C., Health Phys. 44 (1983) 507",
			"NCRP Report 147 (2004) — occupancy factors",
		},
		Limits: []string{
			"Dose-rate constants for nuclides other than F-18 are rounded typical values; a qualified medical physicist must sign off any real design.",
			"One source position and one wall; scatter, the PET/CT room, the scanner's own shielding and the hot lab are not included.",
			"Decay before the uptake starts (transport, injection) is ignored, which is conservative.",
		},
		Run: runShielding,
	})
}

func runShielding(v core.Values) (*core.Result, error) {
	nuc := physics.Nuclides[v.Str("nuclide")]
	A := v.Num("activity")
	tU := v.Num("uptake") / 60
	fb := 1.0
	if v.Str("body") == "yes" {
		fb = 0.64
	}
	rt := DecayFactor(tU, nuc.HalfLifeH)
	d1 := nuc.Gamma * fb * A * tU * rt // µSv at 1 m per patient
	d := v.Num("distance")
	weekly := v.Num("patients") * d1 / (d * d) / 1000 // mSv/week
	occ := mustFloat(v.Str("occupancy"))
	goal := mustFloat(v.Str("goal"))
	B := goal / (occ * weekly)
	res := &core.Result{}
	need := map[string]float64{}
	for _, m := range []string{"lead", "concrete", "iron"} {
		need[m] = physics.Shields[m].Thickness(math.Min(B, 1))
	}
	if B >= 1 {
		res.Headline = sf("No shielding needed: the unshielded dose (%s mSv/week × T = %s) is already under the %s mSv/week goal.", core.F(weekly, 3), core.F(occ, 3), core.F(goal, 3))
	} else {
		res.Headline = sf("Transmission must be ≤ %s: about %s mm of lead, or %s cm of concrete, or %s cm of steel.",
			core.F(B, 3), core.F(need["lead"]*10, 3), core.F(need["concrete"], 3), core.F(need["iron"], 3))
	}
	res.Stats = []core.Stat{
		stat("Decay factor R_t", rt, 4, ""),
		stat("Dose per patient at 1 m", d1, 4, "µSv"),
		stat("Unshielded weekly dose at the point", weekly, 4, "mSv/week"),
		stat("Required transmission", math.Min(B, 1), 3, ""),
		stat("Lead", need["lead"]*10, 3, "mm"),
		stat("Concrete (2.35 g/cm³)", need["concrete"], 3, "cm"),
		stat("Steel", need["iron"], 3, "cm"),
	}
	xs := core.Linspace(0, 5, 80) // cm of lead
	ys := make([]float64, len(xs))
	xc := core.Linspace(0, 60, 80)
	yc := make([]float64, len(xc))
	for i := range xs {
		ys[i] = physics.Shields["lead"].Transmission(xs[i])
		yc[i] = physics.Shields["concrete"].Transmission(xc[i])
	}
	xsmm := make([]float64, len(xs))
	for i := range xs {
		xsmm[i] = xs[i] * 10
	}
	res.Charts = []core.Chart{
		{ID: "lead", Title: "511 keV broad-beam transmission, lead", XLabel: "Lead (mm)", YLabel: "Transmission", LogY: true,
			Series: []core.Series{{Name: "Archer fit (TG-108)", X: xsmm, Y: ys}}, Markers: []core.Marker{{Axis: "y", At: math.Max(math.Min(B, 1), 1e-6), Label: "required"}}},
		{ID: "concrete", Title: "511 keV broad-beam transmission, concrete", XLabel: "Concrete (cm)", YLabel: "Transmission", LogY: true,
			Series: []core.Series{{Name: "Archer fit (TG-108)", X: xc, Y: yc}}, Markers: []core.Marker{{Axis: "y", At: math.Max(math.Min(B, 1), 1e-6), Label: "required"}}},
	}
	res.Steps = []string{
		sf("R_t = 1.443 × (%s h / %s h) × (1 − e^(−0.693 × %s/%s)) = %s.", core.F(nuc.HalfLifeH, 4), core.F(tU, 3), core.F(tU, 3), core.F(nuc.HalfLifeH, 4), core.F(rt, 4)),
		sf("Per patient at 1 m: %s × %s × %s MBq × %s h × %s = %s µSv.", core.F(nuc.Gamma, 3), core.F(fb, 2), core.F(A, 4), core.F(tU, 3), core.F(rt, 4), core.F(d1, 4)),
		sf("Weekly at %s m: %s patients × %s µSv / %s² = %s mSv.", core.F(d, 3), core.F(v.Num("patients"), 4), core.F(d1, 4), core.F(d, 3), core.F(weekly, 4)),
		sf("Required B = P/(T·D_w) = %s / (%s × %s) = %s.", core.F(goal, 3), core.F(occ, 3), core.F(weekly, 4), core.F(B, 4)),
		sf("Invert Archer for each material: lead %s mm, concrete %s cm, steel %s cm.", core.F(need["lead"]*10, 3), core.F(need["concrete"], 3), core.F(need["iron"], 3)),
	}
	res.Next = []core.Link{{Tool: "decay", Label: "Check generator activity over the week", Values: vals("pair", generatorFor(v.Str("nuclide")))}}
	return res, nil
}

// generatorFor names the generator that supplies a nuclide (Tc-99m's for
// cyclotron products, which have none).
func generatorFor(n string) string {
	switch n {
	case "ga68":
		return "gega"
	case "rb82":
		return "srrb"
	}
	return "motc"
}

func mustFloat(s string) float64 {
	x, err := parseF(s)
	if err != nil {
		return math.NaN()
	}
	return x
}
