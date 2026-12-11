package tools

import (
	"math"

	"github.com/reihooneh/voxelry/engine/core"
	"github.com/reihooneh/voxelry/engine/num"
	"github.com/reihooneh/voxelry/engine/physics"
)

// Beam is a discretised photon spectrum (1-keV bins).
type Beam struct {
	E, N []float64
}

// KramersBeam builds a tungsten-like bremsstrahlung spectrum N(E) ∝ (kVp−E)/E
// filtered by aluminium and copper (mm).
func KramersBeam(kvp, alMM, cuMM float64) Beam {
	b := Beam{}
	al, cu := physics.Materials["aluminium"], physics.Materials["copper"]
	for e := 10.5; e < kvp; e++ {
		n := (kvp - e) / e
		n *= math.Exp(-al.Mu(e)*alMM/10 - cu.Mu(e)*cuMM/10)
		b.E = append(b.E, e)
		b.N = append(b.N, n)
	}
	return b
}

// MonoBeam is a single energy line.
func MonoBeam(e float64) Beam { return Beam{E: []float64{e}, N: []float64{1}} }

// Through attenuates the beam by a slab of material (cm).
func (b Beam) Through(m *physics.Material, cm float64) Beam {
	out := Beam{E: b.E, N: make([]float64, len(b.N))}
	for i, e := range b.E {
		out.N[i] = b.N[i] * math.Exp(-m.Mu(e)*cm)
	}
	return out
}

// Kerma is proportional to air kerma: Σ N·E·(μen/ρ)air.
func (b Beam) Kerma() float64 {
	s := 0.0
	for i, e := range b.E {
		s += b.N[i] * e * physics.AirMuEnRho(e)
	}
	return s
}

// MeanEnergy is the fluence-weighted mean energy (keV).
func (b Beam) MeanEnergy() float64 {
	s, w := 0.0, 0.0
	for i, e := range b.E {
		s += b.N[i] * e
		w += b.N[i]
	}
	if w == 0 {
		return math.NaN()
	}
	return s / w
}

// EffectiveMu is the detector-weighted (energy-integrating) mean μ of a
// material for this beam: Σ N·E·μ / Σ N·E.
func (b Beam) EffectiveMu(m *physics.Material) float64 {
	s, w := 0.0, 0.0
	for i, e := range b.E {
		s += b.N[i] * e * m.Mu(e)
		w += b.N[i] * e
	}
	return s / w
}

// HVL returns the first and second half-value layers in aluminium (mm).
func HVL(b Beam) (float64, float64) {
	al := physics.Materials["aluminium"]
	k0 := b.Kerma()
	at := func(frac float64) float64 {
		x, err := num.Bisect(func(mm float64) float64 { return b.Through(al, mm/10).Kerma() - frac*k0 }, 0, 400, 1e-6)
		if err != nil {
			return math.NaN()
		}
		return x
	}
	h1 := at(0.5)
	return h1, at(0.25) - h1
}

// EffectiveEnergy finds the mono energy whose aluminium HVL equals hvlMM.
func EffectiveEnergy(hvlMM float64) float64 {
	al := physics.Materials["aluminium"]
	target := math.Ln2 / (hvlMM / 10)
	e, err := num.Bisect(func(e float64) float64 { return al.Mu(e) - target }, 10, 150, 1e-6)
	if err != nil {
		return math.NaN()
	}
	return e
}

func init() {
	core.Register(&core.Tool{
		ID: "spectrum", Category: "X-ray & CT", Title: "X-ray beam & half-value layer",
		Problem:   "How penetrating is this X-ray beam, and how much survives the patient?",
		Technique: "Kramers bremsstrahlung spectrum, NIST attenuation, air-kerma weighting, bisection for HVL",
		Keywords:  []string{"kvp", "filtration", "hvl", "beam hardening", "kerma", "quality", "aluminium", "copper"},
		Params: []core.Param{
			choice("mode", "Beam", "poly", "poly", "Polyenergetic tube (Kramers)", "mono", "Monoenergetic line"),
			number("kvp", "Tube voltage", "kVp", 25, 150, 1, "80", "Peak voltage; sets the highest photon energy."),
			number("mono", "Line energy (mono mode)", "keV", 20, 150, 1, "60", ""),
			number("al", "Aluminium filtration", "mm", 0, 10, 0.1, "2.5", "Total filtration, inherent plus added."),
			number("cu", "Copper filtration", "mm", 0, 1, 0.05, "0", "Extra copper hardens the beam further."),
			number("water", "Patient (water) thickness", "cm", 0, 40, 1, "20", ""),
		},
		Presets: []core.Preset{
			{Name: "General radiography 80 kVp", Values: vals("mode", "poly", "kvp", "80", "al", "2.5", "cu", "0", "water", "20")},
			{Name: "Mammography-like 30 kVp", Values: vals("mode", "poly", "kvp", "30", "al", "0.5", "cu", "0", "water", "5")},
			{Name: "CT 120 kVp, 0.1 mm Cu", Values: vals("mode", "poly", "kvp", "120", "al", "6", "cu", "0.1", "water", "30")},
			{Name: "Check: 60 keV line", Values: vals("mode", "mono", "mono", "60", "al", "0", "water", "10")},
		},
		Method: "N(E) ∝ (kVp − E)/E (Kramers) for E < kVp, then N(E)·exp(−Σ μ(E)·t) for each filter and the patient. Air kerma K ∝ Σ N(E)·E·(μen/ρ)air(E). HVL₁ solves K(t) = K(0)/2 by bisection in aluminium; HVL₂ = t(K/4) − HVL₁. Effective energy solves μ_Al(E) = ln 2 / HVL₁.",
		References: []string{
			"Kramers H.A., Phil. Mag. 46 (1923) 836 — bremsstrahlung spectrum",
			"Hubbell J.H. & Seltzer S.M., NISTIR 5632, X-ray mass attenuation coefficients",
			"Bushberg et al., The Essential Physics of Medical Imaging, 4th ed., ch. 6",
		},
		Limits: []string{
			"Kramers' law ignores tungsten characteristic lines and anode self-filtration, so HVLs are a little low compared with measured tubes.",
			"Attenuation coefficients are interpolated log-log between tabulated energies (accurate to a few per cent).",
			"Scatter reaching the detector is ignored (narrow-beam geometry).",
		},
		Run: runSpectrum,
	})
}

func runSpectrum(v core.Values) (*core.Result, error) {
	var b Beam
	title := ""
	if v.Str("mode") == "mono" {
		b = MonoBeam(v.Num("mono"))
		b = b.Through(physics.Materials["aluminium"], v.Num("al")/10).Through(physics.Materials["copper"], v.Num("cu")/10)
		title = sf("%s keV line", core.F(v.Num("mono"), 3))
	} else {
		b = KramersBeam(v.Num("kvp"), v.Num("al"), v.Num("cu"))
		title = sf("%s kVp beam", core.F(v.Num("kvp"), 3))
	}
	if b.Kerma() <= 0 || math.IsNaN(b.Kerma()) {
		return nil, core.InputError("al", "the filters absorb the whole beam")
	}
	raw := KramersBeam(v.Num("kvp"), 0, 0)
	water := physics.Materials["water"]
	exit := b.Through(water, v.Num("water"))
	h1, h2 := HVL(b)
	eff := EffectiveEnergy(h1)
	trans := exit.Kerma() / b.Kerma()
	r := &core.Result{
		Headline: sf("%s: HVL %s mm Al, effective energy %s keV; %s of the kerma leaves %s cm of tissue.",
			title, core.F(h1, 3), core.F(eff, 3), pct(trans), core.F(v.Num("water"), 3)),
		Stats: []core.Stat{
			stat("First HVL", h1, 4, "mm Al"),
			stat("Second HVL", h2, 4, "mm Al"),
			stat("Homogeneity coefficient", h1/h2, 4, ""),
			stat("Mean energy in", b.MeanEnergy(), 3, "keV"),
			stat("Mean energy out", exit.MeanEnergy(), 3, "keV"),
			stat("Effective energy", eff, 4, "keV"),
			{Label: "Kerma transmitted", Value: pct(trans)},
		},
	}
	// Spectrum chart (normalised to the filtered peak).
	peak := 0.0
	for _, n := range b.N {
		peak = math.Max(peak, n)
	}
	norm := func(n []float64, f float64) []float64 {
		out := make([]float64, len(n))
		for i := range n {
			out[i] = n[i] / f
		}
		return out
	}
	ch := core.Chart{ID: "spectrum", Title: "Photon spectrum", XLabel: "Energy (keV)", YLabel: "Relative photons per keV"}
	if v.Str("mode") == "poly" {
		rp := 0.0
		for _, n := range raw.N {
			rp = math.Max(rp, n)
		}
		ch.Series = append(ch.Series,
			core.Series{Name: "Unfiltered", X: raw.E, Y: norm(raw.N, rp), Dashed: true},
			core.Series{Name: "After filters", X: b.E, Y: norm(b.N, peak)},
			core.Series{Name: "After patient (×1/transmission)", X: exit.E, Y: norm(exit.N, peak*math.Max(trans, 1e-12))},
		)
		ch.Markers = []core.Marker{{Axis: "x", At: b.MeanEnergy(), Label: "mean in"}, {Axis: "x", At: exit.MeanEnergy(), Label: "mean out"}}
	} else {
		ch.Series = append(ch.Series, core.Series{Name: "Line", X: []float64{b.E[0] - 0.5, b.E[0], b.E[0] + 0.5}, Y: []float64{0, 1, 0}})
	}
	// Transmission curve in aluminium.
	al := physics.Materials["aluminium"]
	tmax := math.Max(4*h1, 1)
	xs := core.Linspace(0, tmax, 60)
	ys := make([]float64, len(xs))
	for i, x := range xs {
		ys[i] = b.Through(al, x/10).Kerma() / b.Kerma()
	}
	r.Charts = []core.Chart{ch, {ID: "hvl", Title: "Kerma transmission through aluminium", XLabel: "Aluminium (mm)", YLabel: "Transmitted fraction",
		Series:  []core.Series{{Name: "Transmission", X: xs, Y: ys}},
		Markers: []core.Marker{{Axis: "x", At: h1, Label: "HVL₁"}, {Axis: "x", At: h1 + h2, Label: "HVL₁+HVL₂"}, {Axis: "y", At: 0.5, Label: "½"}}}}
	r.Steps = []string{
		sf("Build the spectrum on 1-keV bins up to %s (%d bins).", title, len(b.E)),
		sf("Filter: multiply each bin by exp(−μ_Al·%s mm − μ_Cu·%s mm).", core.F(v.Num("al"), 3), core.F(v.Num("cu"), 3)),
		sf("Air kerma of the filtered beam K₀ ∝ Σ N·E·(μen/ρ)air = %s (arbitrary units).", core.F(b.Kerma(), 4)),
		sf("Bisection on aluminium thickness: K(t)=K₀/2 at t = %s mm (HVL₁); K(t)=K₀/4 at %s mm, so HVL₂ = %s mm.", core.F(h1, 4), core.F(h1+h2, 4), core.F(h2, 4)),
		sf("Homogeneity coefficient HVL₁/HVL₂ = %s (1 means a monoenergetic beam; lower means more hardening ahead).", core.F(h1/h2, 3)),
		sf("Effective energy: μ_Al(E) = ln2/HVL₁ = %s /cm gives E = %s keV.", core.F(math.Ln2/(h1/10), 4), core.F(eff, 4)),
		sf("Through %s cm of water the mean energy rises from %s to %s keV (beam hardening) and %s of the kerma survives.", core.F(v.Num("water"), 3), core.F(b.MeanEnergy(), 3), core.F(exit.MeanEnergy(), 3), pct(trans)),
	}
	r.Next = []core.Link{
		{Tool: "dualenergy", Label: "Use this beam as the high-energy beam in a dual-energy scan", Values: vals("highkvp", ftoa(clamp(v.Num("kvp"), 100, 150)), "highcu", ftoa(v.Num("cu")))},
		{Tool: "ct", Label: "Scan a phantom with CT", Values: vals()},
	}
	return r, nil
}

func pct(x float64) string {
	if x < 0.001 {
		return core.F(x*100, 2) + "%"
	}
	return core.F(x*100, 3) + "%"
}

func clamp(x, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, x)) }
