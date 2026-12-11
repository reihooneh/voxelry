// Package physics holds the reference data the tools share: X-ray mass
// attenuation coefficients, MR relaxation times, radionuclide half-lives and
// shielding fits. Every table names its source; values are rounded.
package physics

import (
	"math"

	"github.com/reihooneh/voxelry/engine/num"
)

// Material is an X-ray absorber with tabulated μ/ρ (cm²/g) against energy (keV).
type Material struct {
	ID      string
	Name    string
	Density float64 // g/cm³
	E       []float64
	MuRho   []float64
}

// Energies used by the attenuation tables (keV). A repeated energy marks an
// absorption edge (value below, then above).
var stdE = []float64{10, 15, 20, 30, 40, 50, 60, 80, 100, 150}

// Materials: μ/ρ from the NIST X-ray Mass Attenuation Coefficients tables
// (Hubbell & Seltzer, NISTIR 5632), rounded to 3–4 significant figures.
var Materials = map[string]*Material{
	"water": {ID: "water", Name: "Water", Density: 1.0, E: stdE,
		MuRho: []float64{5.329, 1.673, 0.8096, 0.3756, 0.2683, 0.2269, 0.2059, 0.1837, 0.1707, 0.1505}},
	"bone": {ID: "bone", Name: "Cortical bone", Density: 1.92, E: stdE,
		MuRho: []float64{28.51, 9.032, 4.001, 1.331, 0.6655, 0.4242, 0.3148, 0.2229, 0.1855, 0.1480}},
	"adipose": {ID: "adipose", Name: "Adipose tissue", Density: 0.95, E: stdE,
		MuRho: []float64{3.268, 1.083, 0.5719, 0.3112, 0.2414, 0.2135, 0.1990, 0.1801, 0.1683, 0.1491}},
	"aluminium": {ID: "aluminium", Name: "Aluminium", Density: 2.699, E: stdE,
		MuRho: []float64{26.23, 7.955, 3.441, 1.128, 0.5685, 0.3681, 0.2778, 0.2018, 0.1704, 0.1378}},
	"copper": {ID: "copper", Name: "Copper", Density: 8.96, E: stdE,
		MuRho: []float64{215.9, 74.05, 33.79, 10.92, 4.862, 2.613, 1.593, 0.7630, 0.4584, 0.2217}},
	"lead": {ID: "lead", Name: "Lead", Density: 11.35,
		// Below 20 keV (L edges) lead absorbs everything that matters here,
		// so the table starts at 20 keV and is extrapolated below it.
		E:     []float64{20, 30, 40, 50, 60, 80, 88.0, 88.0, 100, 150},
		MuRho: []float64{86.36, 30.32, 14.36, 8.041, 5.021, 2.419, 1.910, 7.683, 5.549, 2.014}},
	"iodine": {ID: "iodine", Name: "Iodine", Density: 4.93,
		E:     []float64{10, 15, 20, 30, 33.17, 33.17, 40, 50, 60, 80, 100, 150},
		MuRho: []float64{162.0, 59.0, 22.1, 8.65, 6.55, 36.0, 22.1, 12.3, 7.61, 3.51, 1.94, 0.66}},
}

// MuRho returns μ/ρ (cm²/g) at energy e (keV) by log-log interpolation.
func (m *Material) MuRhoAt(e float64) float64 { return num.LogLogInterp(m.E, m.MuRho, e) }

// Mu returns the linear attenuation coefficient (1/cm) at its nominal density.
func (m *Material) Mu(e float64) float64 { return m.MuRhoAt(e) * m.Density }

// AirMuEn is the mass energy-absorption coefficient of dry air (cm²/g), NIST.
var airE = []float64{10, 15, 20, 30, 40, 50, 60, 80, 100, 150}
var airMuEn = []float64{4.742, 1.334, 0.5389, 0.1537, 0.06833, 0.04098, 0.03041, 0.02407, 0.02325, 0.02496}

// AirMuEnRho returns μen/ρ of air (cm²/g).
func AirMuEnRho(e float64) float64 { return num.LogLogInterp(airE, airMuEn, e) }

// Tissue holds MR properties at one field strength.
type Tissue struct {
	ID, Name    string
	T1, T2, T2s float64 // ms
	PD          float64 // relative proton density
}

// Tissues at 1.5 T and 3 T. T1/T2 mostly from Stanisz et al. (MRM 2005);
// CSF, fat and T2* are typical literature values. Treat as illustrative.
var Tissues = map[string]map[string]Tissue{
	"1.5": {
		"wm":     {"wm", "White matter", 884, 72, 55, 0.69},
		"gm":     {"gm", "Grey matter", 1124, 95, 65, 0.80},
		"csf":    {"csf", "CSF", 4000, 2000, 400, 1.00},
		"fat":    {"fat", "Fat", 343, 58, 40, 0.90},
		"muscle": {"muscle", "Skeletal muscle", 1008, 44, 30, 0.80},
		"liver":  {"liver", "Liver", 576, 46, 30, 0.70},
		"blood":  {"blood", "Blood", 1441, 290, 100, 0.90},
		"lesion": {"lesion", "Oedematous lesion", 1400, 140, 90, 0.85},
	},
	"3": {
		"wm":     {"wm", "White matter", 1084, 69, 45, 0.69},
		"gm":     {"gm", "Grey matter", 1820, 99, 55, 0.80},
		"csf":    {"csf", "CSF", 4300, 2000, 300, 1.00},
		"fat":    {"fat", "Fat", 382, 68, 30, 0.90},
		"muscle": {"muscle", "Skeletal muscle", 1412, 50, 25, 0.80},
		"liver":  {"liver", "Liver", 812, 42, 20, 0.70},
		"blood":  {"blood", "Blood", 1932, 275, 60, 0.90},
		"lesion": {"lesion", "Oedematous lesion", 2000, 130, 70, 0.85},
	},
}

// TissueOrder for menus.
var TissueOrder = []string{"wm", "gm", "csf", "fat", "muscle", "liver", "blood", "lesion"}

// Nuclide is a radionuclide.
type Nuclide struct {
	ID, Name  string
	HalfLifeH float64 // hours
	// Gamma is an approximate dose-rate constant (µSv·m²/(MBq·h)) at 1 m.
	Gamma float64
}

// Lambda returns the decay constant (1/h).
func (n Nuclide) Lambda() float64 { return math.Ln2 / n.HalfLifeH }

// Nuclides: half-lives from NNDC/ENSDF; Γ for 511-keV emitters follows AAPM
// TG-108 (F-18 0.143); others are rounded typical values.
var Nuclides = map[string]Nuclide{
	"mo99":  {"mo99", "Mo-99", 65.94, 0.0},
	"tc99m": {"tc99m", "Tc-99m", 6.0067, 0.0195},
	"ge68":  {"ge68", "Ge-68", 270.95 * 24, 0.0},
	"ga68":  {"ga68", "Ga-68", 67.71 / 60, 0.134},
	"sr82":  {"sr82", "Sr-82", 25.35 * 24, 0.0},
	"rb82":  {"rb82", "Rb-82", 1.2575 / 60, 0.159},
	"f18":   {"f18", "F-18", 109.77 / 60, 0.143},
	"c11":   {"c11", "C-11", 20.36 / 60, 0.139},
}

// Archer holds broad-beam transmission fit parameters (1/cm) for 511 keV,
// from AAPM TG-108 (Madsen et al., Med. Phys. 2006).
type Archer struct{ Alpha, Beta, Gamma float64 }

// Shields for 511 keV photons.
var Shields = map[string]Archer{
	"lead":     {1.543, -0.4408, 2.136},
	"concrete": {0.1539, -0.1161, 2.0752},
	"iron":     {0.5704, -0.3063, 0.6326},
}

// Transmission returns broad-beam transmission B(x) through x cm.
func (a Archer) Transmission(x float64) float64 {
	r := a.Beta / a.Alpha
	return math.Pow((1+r)*math.Exp(a.Alpha*a.Gamma*x)-r, -1/a.Gamma)
}

// Thickness returns the thickness (cm) giving transmission b (0<b<=1).
func (a Archer) Thickness(b float64) float64 {
	if b >= 1 {
		return 0
	}
	r := a.Beta / a.Alpha
	return math.Log((math.Pow(b, -a.Gamma)+r)/(1+r)) / (a.Alpha * a.Gamma)
}

// SpeedOfSoundTissue is the conventional soft-tissue value (m/s).
const SpeedOfSoundTissue = 1540.0

// MuWater70 is μ of water at 70 keV (1/cm), the CT reference energy here.
var MuWater70 = Materials["water"].Mu(70)

// HUToMu converts Hounsfield units to μ (1/cm) at the reference energy.
func HUToMu(hu float64) float64 { return MuWater70 * (1 + hu/1000) }

// MuToHU converts μ (1/cm) to Hounsfield units.
func MuToHU(mu float64) float64 { return 1000 * (mu - MuWater70) / MuWater70 }
