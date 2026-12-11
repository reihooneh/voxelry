package tools

import (
	"math"

	"github.com/reihooneh/voxelry/engine/core"
	"github.com/reihooneh/voxelry/engine/num"
	"github.com/reihooneh/voxelry/engine/physics"
)

// deInsert is a circular insert in the dual-energy phantom.
type deInsert struct {
	name          string
	x, y, r       float64
	water, iodine float64 // g/cm³ of water, mg/mL of iodine
	bone          float64 // g/cm³ of cortical bone
}

// deSystem holds the effective attenuation of each basis material for the
// low and high beams (energy-integrating detector weights, after the patient).
type deSystem struct {
	lowBeam, highBeam Beam
	m                 [4]float64 // [μw_L μI_L; μw_H μI_H] per unit g/cm³
	boneL, boneH      float64
}

func newDESystem(lowKVp, lowAl, highKVp, highCu float64) deSystem {
	water := physics.Materials["water"]
	lo := KramersBeam(lowKVp, lowAl, 0).Through(water, 20)
	hi := KramersBeam(highKVp, 6, highCu).Through(water, 20)
	eff := func(b Beam, m *physics.Material) float64 {
		s, w := 0.0, 0.0
		for i, e := range b.E {
			s += b.N[i] * e * m.MuRhoAt(e)
			w += b.N[i] * e
		}
		return s / w
	}
	io, bone := physics.Materials["iodine"], physics.Materials["bone"]
	return deSystem{lowBeam: lo, highBeam: hi,
		m:     [4]float64{eff(lo, water), eff(lo, io), eff(hi, water), eff(hi, io)},
		boneL: eff(lo, bone), boneH: eff(hi, bone)}
}

// decompose returns (water g/cm³, iodine mg/mL) from two effective μ values.
func (s deSystem) decompose(muL, muH float64) (float64, float64) {
	det := s.m[0]*s.m[3] - s.m[1]*s.m[2]
	w := (muL*s.m[3] - s.m[1]*muH) / det
	i := (s.m[0]*muH - s.m[2]*muL) / det
	return w, i * 1000
}

// noiseGain returns the SD of the iodine estimate (mg/mL) per unit SD of
// each measured μ (independent, equal noise), from M⁻¹.
func (s deSystem) noiseGain() float64 {
	det := s.m[0]*s.m[3] - s.m[1]*s.m[2]
	// Row 2 of M⁻¹ = [−m₂, m₀]/det.
	return 1000 * math.Sqrt(s.m[2]*s.m[2]+s.m[0]*s.m[0]) / math.Abs(det)
}

func init() {
	core.Register(&core.Tool{
		ID: "dualenergy", Category: "X-ray & CT", Title: "Dual-energy material decomposition",
		Problem:   "How much iodine is in this lesion, and can we remove the contrast to get a virtual non-contrast image?",
		Technique: "Spectrum-weighted basis attenuation, 2×2 linear decomposition per pixel, error propagation through M⁻¹",
		Keywords:  []string{"dual energy", "spectral", "iodine", "material decomposition", "virtual non-contrast", "kvp switching"},
		Params: []core.Param{
			number("lowkvp", "Low tube voltage", "kVp", 60, 100, 5, "80", ""),
			number("lowal", "Low-beam aluminium", "mm", 0, 10, 0.5, "6", ""),
			number("highkvp", "High tube voltage", "kVp", 100, 150, 5, "140", ""),
			number("highcu", "High-beam copper (tin-like)", "mm", 0, 1, 0.05, "0.4", "Extra filtration widens the energy gap."),
			number("iodine", "Iodine in the brightest insert", "mg/mL", 0, 30, 0.5, "10", ""),
			number("noise", "Image noise per energy", "HU", 0, 60, 1, "12", ""),
			seedParam(),
		},
		Presets: []core.Preset{
			{Name: "80/140 kVp + filter", Values: vals("lowkvp", "80", "highkvp", "140", "highcu", "0.4", "iodine", "10", "noise", "12")},
			{Name: "Narrow gap 100/120 kVp", Values: vals("lowkvp", "100", "highkvp", "120", "highcu", "0", "iodine", "10", "noise", "12")},
			{Name: "Noiseless check", Values: vals("lowkvp", "80", "highkvp", "140", "highcu", "0.4", "iodine", "15", "noise", "0")},
		},
		Method: "For each beam (after 20 cm of water), the energy-integrating detector sees μ_eff = Σ N(E)·E·μ(E) / Σ N(E)·E. Writing every pixel as ρ_w·(μ/ρ)_w + c_I·(μ/ρ)_I gives two linear equations [μ_L; μ_H] = M·[ρ_w; c_I]. Solve with M⁻¹ per pixel. Noise propagates as σ_I = σ_μ·‖row₂(M⁻¹)‖, so the iodine map gets noisier as the two beams' effective energies approach each other.",
		References: []string{
			"Alvarez R.E. & Macovski A., Phys. Med. Biol. 21 (1976) 733 — energy-selective reconstructions",
			"McCollough C.H. et al., Radiology 276 (2015) 637 — dual- and multi-energy CT principles",
		},
		Limits: []string{
			"Image-domain decomposition with fixed effective spectra: real scanners correct beam hardening per ray.",
			"Two basis materials cannot separate three: bone shows up partly as 'iodine' (watch the bone insert).",
			"Noise in the two energy images is assumed independent and equal.",
		},
		Run: runDualEnergy,
	})
}

func runDualEnergy(v core.Values) (*core.Result, error) {
	if v.Num("highkvp") < v.Num("lowkvp")+10 {
		return nil, core.InputError("highkvp", "must be at least 10 kVp above the low beam")
	}
	sys := newDESystem(v.Num("lowkvp"), v.Num("lowal"), v.Num("highkvp"), v.Num("highcu"))
	det := sys.m[0]*sys.m[3] - sys.m[1]*sys.m[2]
	if math.Abs(det) < 1e-9 {
		return nil, core.InputError("highkvp", "the two beams are too similar to separate materials")
	}
	c := v.Num("iodine")
	ins := []deInsert{
		{"Iodine (full)", 0.45, 0, 0.16, 1.0, c, 0},
		{"Iodine (half)", -0.225, 0.39, 0.16, 1.0, c / 2, 0},
		{"Iodine (quarter)", -0.225, -0.39, 0.16, 1.0, c / 4, 0},
		{"Bone", 0, 0, 0.12, 0, 0, 1.92},
	}
	const n = 96
	water := physics.Materials["water"]
	muW70 := water.Mu(70)
	r := num.NewRand(uint64(v.Int("seed")))
	sd := v.Num("noise") / 1000 * muW70 // HU → μ (approx, 1/cm)
	lowHU := make([]float64, n*n)
	iod := make([]float64, n*n)
	wat := make([]float64, n*n)
	sums := make([]float64, len(ins))
	sq := make([]float64, len(ins))
	cnt := make([]float64, len(ins))
	lowW := sys.m[0]
	for j := 0; j < n; j++ {
		for i := 0; i < n; i++ {
			x := (float64(i)+0.5)/n*2 - 1
			y := 1 - (float64(j)+0.5)/n*2
			k := j*n + i
			if x*x+y*y > 0.85*0.85 {
				lowHU[k] = -1000
				continue
			}
			rw, ci, rb := 1.0, 0.0, 0.0
			which := -1
			for q, in := range ins {
				if (x-in.x)*(x-in.x)+(y-in.y)*(y-in.y) <= in.r*in.r {
					rw, ci, rb, which = in.water, in.iodine, in.bone, q
				}
			}
			muL := rw*sys.m[0] + ci/1000*sys.m[1] + rb*sys.boneL
			muH := rw*sys.m[2] + ci/1000*sys.m[3] + rb*sys.boneH
			if sd > 0 {
				muL += sd * r.Norm()
				muH += sd * r.Norm()
			}
			lowHU[k] = 1000 * (muL - lowW) / lowW
			wd, id := sys.decompose(muL, muH)
			iod[k], wat[k] = id, wd
			if which >= 0 {
				sums[which] += id
				sq[which] += id * id
				cnt[which]++
			}
		}
	}
	gain := sys.noiseGain()
	sigI := gain * sd
	tbl := core.Table{Title: "Iodine recovered in each insert", Columns: []string{"Insert", "True iodine (mg/mL)", "Measured mean (mg/mL)", "SD (mg/mL)"}}
	for q, in := range ins {
		m := sums[q] / cnt[q]
		s := math.Sqrt(math.Max(sq[q]/cnt[q]-m*m, 0))
		tbl.Rows = append(tbl.Rows, []string{in.name, core.F(in.iodine, 3), core.F(m, 3), core.F(s, 2)})
	}
	full := sums[0] / cnt[0]
	res := &core.Result{
		Headline: sf("Iodine map reads %s mg/mL in the %s mg/mL insert; iodine noise %s mg/mL (each HU of image noise becomes %s mg/mL of iodine noise).",
			core.F(full, 3), core.F(c, 3), core.F(sigI, 2), core.F(gain*muW70/1000, 3)),
		Stats: []core.Stat{
			stat("Low-beam mean energy", sys.lowBeam.MeanEnergy(), 3, "keV"),
			stat("High-beam mean energy", sys.highBeam.MeanEnergy(), 3, "keV"),
			stat("Iodine noise (predicted)", sigI, 3, "mg/mL"),
			stat("Condition number of M", condition2(sys.m), 3, ""),
			stat("Bone's false iodine", sums[3]/cnt[3], 3, "mg/mL"),
		},
		Images: []core.Image{
			core.NewImage("low", sf("%s kVp image", core.F(v.Num("lowkvp"), 3)), n, n, lowHU, -200, 600, "HU", "grey"),
			core.NewImage("iodine", "Iodine map", n, n, iod, 0, math.Max(c, 1)*1.1, "mg/mL", "heat"),
			core.NewImage("water", "Virtual non-contrast (water map)", n, n, wat, 0.8, 1.2, "g/cm³", "grey"),
		},
		Tables: []core.Table{tbl},
	}
	// Noise vs high kVp sweep.
	xs := core.Linspace(math.Max(100, v.Num("lowkvp")+10), 150, 11)
	ys := make([]float64, len(xs))
	for i, kv := range xs {
		s := newDESystem(v.Num("lowkvp"), v.Num("lowal"), kv, v.Num("highcu"))
		ys[i] = s.noiseGain() * math.Max(sd, 1e-4*muW70)
	}
	res.Charts = []core.Chart{
		{ID: "sweep", Title: "Iodine-map noise as the high beam changes", XLabel: "High tube voltage (kVp)", YLabel: "Iodine SD (mg/mL)",
			Series:  []core.Series{{Name: sf("Low beam %s kVp", core.F(v.Num("lowkvp"), 3)), X: xs, Y: ys, Points: true}},
			Markers: []core.Marker{{Axis: "x", At: v.Num("highkvp"), Label: "current"}}},
		{ID: "spectra", Title: "Detected spectra after 20 cm water", XLabel: "Energy (keV)", YLabel: "Relative energy fluence",
			Series: []core.Series{normSeries("Low beam", sys.lowBeam), normSeries("High beam", sys.highBeam)}},
	}
	res.Steps = []string{
		sf("Filter both beams and pass them through 20 cm of water; mean energies %s and %s keV.", core.F(sys.lowBeam.MeanEnergy(), 3), core.F(sys.highBeam.MeanEnergy(), 3)),
		sf("Effective mass attenuation (cm²/g): water %s / %s, iodine %s / %s (low / high).", core.F(sys.m[0], 4), core.F(sys.m[2], 4), core.F(sys.m[1], 4), core.F(sys.m[3], 4)),
		sf("Per pixel solve M·[ρ_w, c_I] = [μ_L, μ_H] with det M = %s.", core.F(det, 4)),
		sf("Noise: σ_I = ‖row₂ M⁻¹‖·σ_μ = %s mg/mL for %s HU image noise.", core.F(sigI, 3), core.F(v.Num("noise"), 3)),
		sf("Bone is not a basis material, so it is expressed as water + iodine: it appears as %s mg/mL of false iodine.", core.F(sums[3]/cnt[3], 3)),
	}
	res.Next = []core.Link{{Tool: "spectrum", Label: "Inspect the high-energy beam", Values: vals("mode", "poly", "kvp", ftoa(v.Num("highkvp")), "al", "6", "cu", ftoa(v.Num("highcu")), "water", "20")}}
	return res, nil
}

func normSeries(name string, b Beam) core.Series {
	peak := 0.0
	y := make([]float64, len(b.N))
	for i := range b.N {
		y[i] = b.N[i] * b.E[i]
		peak = math.Max(peak, y[i])
	}
	for i := range y {
		y[i] /= peak
	}
	return core.Series{Name: name, X: b.E, Y: y}
}

// condition2 is the 2-norm condition number of a 2×2 matrix.
func condition2(m [4]float64) float64 {
	a, b, c, d := m[0], m[1], m[2], m[3]
	s1 := a*a + b*b + c*c + d*d
	det := math.Abs(a*d - b*c)
	disc := math.Sqrt(math.Max(s1*s1-4*det*det, 0))
	smax := math.Sqrt((s1 + disc) / 2)
	smin := math.Sqrt(math.Max((s1-disc)/2, 1e-300))
	return smax / smin
}
