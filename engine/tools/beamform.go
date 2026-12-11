package tools

import (
	"math"
	"math/cmplx"

	"github.com/reihooneh/voxelry/engine/core"
	"github.com/reihooneh/voxelry/engine/physics"
)

// array is a linear ultrasound transducer focused at (xf, zf) in mm.
type array struct {
	x, w   []float64
	k      float64 // wavenumber (1/mm)
	xf, zf float64
	lambda float64
}

func newArray(fMHz float64, n int, pitch, focus, steerDeg float64, apod string) array {
	lambda := physics.SpeedOfSoundTissue / (fMHz * 1e6) * 1000 // mm
	a := array{k: 2 * math.Pi / lambda, lambda: lambda}
	th := steerDeg * math.Pi / 180
	a.xf, a.zf = focus*math.Sin(th), focus*math.Cos(th)
	for i := 0; i < n; i++ {
		a.x = append(a.x, (float64(i)-float64(n-1)/2)*pitch)
		w := 1.0
		if apod == "hann" {
			w = 0.5 - 0.5*math.Cos(2*math.Pi*(float64(i)+0.5)/float64(n))
		}
		a.w = append(a.w, w)
	}
	return a
}

// field returns the complex CW pressure at (x, z) mm with delays that align
// every element's phase at the focus (point sources, 1/√r spreading).
func (a array) field(x, z float64) complex128 {
	var s complex128
	for i, xe := range a.x {
		r := math.Hypot(x-xe, z)
		rf := math.Hypot(a.xf-xe, a.zf)
		if r < 1e-6 {
			r = 1e-6
		}
		s += complex(a.w[i]/math.Sqrt(r), 0) * cmplx.Rect(1, -a.k*(r-rf))
	}
	return s
}

// pattern evaluates |p| along the arc of radius equal to the focal distance,
// as a function of angle (degrees).
func (a array) pattern(angles []float64) []float64 {
	R := math.Hypot(a.xf, a.zf)
	out := make([]float64, len(angles))
	for i, d := range angles {
		t := d * math.Pi / 180
		out[i] = cmplx.Abs(a.field(R*math.Sin(t), R*math.Cos(t)))
	}
	return out
}

func init() {
	core.Register(&core.Tool{
		ID: "beamform", Category: "Ultrasound", Title: "Ultrasound beamforming & resolution",
		Problem:   "How sharp is an ultrasound beam at the focus, and when do grating lobes create ghost echoes?",
		Technique: "Narrowband delay-and-sum field synthesis over the array, beam pattern, −6 dB width search, grating-lobe prediction",
		Keywords:  []string{"beamforming", "delay and sum", "transducer", "array", "f-number", "grating lobe", "apodization", "lateral resolution", "focus", "steering"},
		Params: []core.Param{
			number("freq", "Centre frequency", "MHz", 1, 15, 0.5, "5", ""),
			integer("elements", "Active elements", "", 8, 192, "64", ""),
			number("pitch", "Element pitch", "mm", 0.05, 1, 0.01, "0.3", "Centre-to-centre spacing."),
			number("focus", "Focal depth", "mm", 10, 150, 1, "40", ""),
			number("steer", "Steering angle", "°", -40, 40, 1, "0", ""),
			choice("apod", "Apodisation", "rect", "rect", "None (rectangular)", "hann", "Hann (lower side lobes)"),
		},
		Presets: []core.Preset{
			{Name: "Linear array, 5 MHz", Values: vals("freq", "5", "elements", "64", "pitch", "0.3", "focus", "40", "steer", "0", "apod", "rect")},
			{Name: "Steered with coarse pitch: grating lobe", Values: vals("freq", "5", "elements", "64", "pitch", "0.45", "focus", "40", "steer", "25", "apod", "rect")},
			{Name: "Hann apodisation", Values: vals("freq", "5", "elements", "64", "pitch", "0.3", "focus", "40", "steer", "0", "apod", "hann")},
			{Name: "Phased array, cardiac", Values: vals("freq", "2.5", "elements", "64", "pitch", "0.3", "focus", "80", "steer", "20", "apod", "hann")},
		},
		Method: "λ = c/f with c = 1540 m/s. Each element n at xₙ is a point source delayed so its wave arrives at the focus in phase: p(x, z) = Σ wₙ·e^(−ik(rₙ − rₙ,focus))/√rₙ. The lateral −6 dB width at the focus is found by scanning the beam pattern; for an unapodised aperture D theory gives ≈ 1.206·λ·z/D. Grating lobes appear where sin θ_g = sin θ_s ± m·λ/p is within ±1, so a pitch ≤ λ/2 avoids them at any steering angle.",
		References: []string{
			"Szabo T.L., Diagnostic Ultrasound Imaging: Inside Out, 2nd ed., Academic Press 2014, ch. 6–7",
			"Jensen J.A., Estimation of Blood Velocities Using Ultrasound, Cambridge 1996 (Field II background)",
			"Steinberg B.D., Principles of Aperture and Array System Design, Wiley 1976",
		},
		Limits: []string{
			"Continuous-wave (single frequency) field: real pulses are broadband, which smooths side lobes and adds axial resolution.",
			"Elements are point sources: element directivity, the elevation lens and attenuation are ignored.",
			"The −6 dB width is one-way; pulse-echo (two-way) beams are narrower.",
		},
		Run: runBeamform,
	})
}

func runBeamform(v core.Values) (*core.Result, error) {
	n := v.Int("elements")
	pitch, focus, steer := v.Num("pitch"), v.Num("focus"), v.Num("steer")
	a := newArray(v.Num("freq"), n, pitch, focus, steer, v.Str("apod"))
	D := float64(n) * pitch
	fnum := focus / D
	// Beam pattern on the focal arc.
	angles := core.Linspace(-80, 80, 1601)
	pat := a.pattern(angles)
	peak, pi := 0.0, 0
	for i, p := range pat {
		if p > peak {
			peak, pi = p, i
		}
	}
	db := make([]float64, len(pat))
	for i, p := range pat {
		db[i] = 20 * math.Log10(math.Max(p/peak, 1e-6))
	}
	// −6 dB width around the main lobe (interpolated), converted to mm on the arc.
	edge := func(dir int) float64 {
		for i := pi; i > 0 && i < len(db)-1; i += dir {
			nxt := i + dir
			if db[nxt] < -6 {
				f := (-6 - db[i]) / (db[nxt] - db[i])
				return angles[i] + f*(angles[nxt]-angles[i])
			}
		}
		return angles[pi]
	}
	wDeg := edge(1) - edge(-1)
	width := focus * wDeg * math.Pi / 180
	theory := 1.206 * a.lambda * fnum
	// Grating lobes.
	ss := math.Sin(steer * math.Pi / 180)
	var gl []float64
	for m := -3; m <= 3; m++ {
		if m == 0 {
			continue
		}
		s := ss + float64(m)*a.lambda/pitch
		if math.Abs(s) <= 1 {
			gl = append(gl, math.Asin(s)*180/math.Pi)
		}
	}
	// Highest side/grating lobe outside the main lobe (beyond the first nulls).
	lo, hi := pi, pi
	for lo > 0 && db[lo-1] < db[lo] {
		lo--
	}
	for hi < len(db)-1 && db[hi+1] < db[hi] {
		hi++
	}
	side := -120.0
	for i := range db {
		if i < lo || i > hi {
			side = math.Max(side, db[i])
		}
	}
	res := &core.Result{
		Headline: sf("λ = %s mm, aperture %s mm, F/%s: lateral −6 dB width %s mm at %s mm depth (theory ≈ %s mm). %s",
			core.F(a.lambda, 3), core.F(D, 3), core.F(fnum, 2), core.F(width, 3), core.F(focus, 3), core.F(theory, 3), gratingNote(gl)),
		Stats: []core.Stat{
			stat("Wavelength", a.lambda, 3, "mm"),
			stat("Pitch / wavelength", pitch/a.lambda, 3, "λ"),
			stat("F-number", fnum, 3, ""),
			stat("−6 dB width at focus", width, 3, "mm"),
			stat("Theory 1.206·λ·F#", theory, 3, "mm"),
			stat("Highest lobe outside main beam", side, 3, "dB"),
		},
	}
	markers := []core.Marker{{Axis: "x", At: steer, Label: "steer"}}
	for _, g := range gl {
		markers = append(markers, core.Marker{Axis: "x", At: g, Label: "grating"})
	}
	ax, ay := core.Downsample(angles, db, 400)
	res.Charts = []core.Chart{{ID: "pattern", Title: "Beam pattern on the focal arc", XLabel: "Angle (°)", YLabel: "Level (dB)",
		Series: []core.Series{{Name: "One-way pattern", X: ax, Y: ay}}, Markers: markers}}
	// Field image (dB).
	const W, H = 96, 120
	half := math.Max(D*0.8, focus*0.9)
	zmax := focus * 2
	img := make([]float64, W*H)
	mx := 0.0
	for j := 0; j < H; j++ {
		z := 2 + (zmax-2)*float64(j)/float64(H-1)
		for i := 0; i < W; i++ {
			x := -half + 2*half*float64(i)/float64(W-1)
			p := cmplx.Abs(a.field(x, z))
			img[j*W+i] = p
			mx = math.Max(mx, p)
		}
	}
	for i := range img {
		img[i] = 20 * math.Log10(math.Max(img[i]/mx, 1e-5))
	}
	fi := core.NewImage("field", sf("Pressure field, %s mm wide × %s mm deep", core.F(2*half, 3), core.F(zmax, 3)), W, H, img, -40, 0, "dB", "heat")
	fi.XLabel, fi.YLabel = "lateral", "depth ↓"
	res.Images = []core.Image{fi}
	res.Steps = []string{
		sf("Wavelength λ = c/f = 1540 m/s ÷ %s MHz = %s mm; pitch is %s λ.", core.F(v.Num("freq"), 3), core.F(a.lambda, 3), core.F(pitch/a.lambda, 3)),
		sf("Delay each of %d elements so its path to the focus (%s, %s) mm is in phase.", n, core.F(a.xf, 3), core.F(a.zf, 3)),
		"Sum the delayed spherical waves at every point of a 96 × 120 grid and along the focal arc.",
		sf("Scan the pattern for the −6 dB points: %s° wide = %s mm at the focus, vs 1.206·λ·F# = %s mm.", core.F(wDeg, 3), core.F(width, 3), core.F(theory, 3)),
		sf("Grating lobes: sin θ = sin θ_s ± m·λ/p → %s.", gratingList(gl)),
	}
	res.Next = []core.Link{{Tool: "doppler", Label: "Measure blood flow with this probe frequency", Values: vals("f0", ftoa(clamp(v.Num("freq"), 1, 15)))}}
	return res, nil
}

func gratingNote(gl []float64) string {
	if len(gl) == 0 {
		return "No grating lobes in real space."
	}
	return sf("Grating lobe at %s°: ghost echoes are possible.", core.F(gl[0], 3))
}

func gratingList(gl []float64) string {
	if len(gl) == 0 {
		return "none within ±90° (pitch small enough)"
	}
	s := ""
	for i, g := range gl {
		if i > 0 {
			s += ", "
		}
		s += core.F(g, 3) + "°"
	}
	return s
}
