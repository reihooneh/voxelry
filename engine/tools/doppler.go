package tools

import (
	"math"
	"math/cmplx"

	"github.com/reihooneh/voxelry/engine/core"
	"github.com/reihooneh/voxelry/engine/num"
	"github.com/reihooneh/voxelry/engine/physics"
)

// arterialWaveform is a triphasic peripheral-artery velocity shape scaled to
// a peak of 1 (systolic peak, brief reversal, small diastolic forward flow).
func arterialWaveform(phase float64) float64 {
	p := phase - math.Floor(phase)
	g := func(mu, s float64) float64 { return math.Exp(-0.5 * (p - mu) * (p - mu) / (s * s)) }
	return 1.0*g(0.12, 0.045) - 0.28*g(0.28, 0.04) + 0.12*g(0.42, 0.06) + 0.03
}

// kasai returns the lag-one autocorrelation velocity estimate (cm/s).
func kasai(s []complex128, f0MHz, prfKHz, cosT float64) float64 {
	var r complex128
	for i := 0; i+1 < len(s); i++ {
		r += s[i+1] * cmplx.Conj(s[i])
	}
	c := physics.SpeedOfSoundTissue * 100 // cm/s
	return c * prfKHz * 1e3 * cmplx.Phase(r) / (4 * math.Pi * f0MHz * 1e6 * cosT)
}

func init() {
	core.Register(&core.Tool{
		ID: "doppler", Category: "Ultrasound", Title: "Doppler velocity & aliasing",
		Problem:   "Why does fast blood flow wrap around on a Doppler display, and how wrong is the velocity if the angle is off?",
		Technique: "Slow-time IQ simulation of pulsatile flow, Kasai lag-one autocorrelation, short-time Fourier spectrogram, Nyquist analysis",
		Keywords:  []string{"doppler", "aliasing", "prf", "nyquist", "kasai", "autocorrelation", "spectral doppler", "angle correction", "blood flow"},
		Params: []core.Param{
			number("f0", "Transmit frequency", "MHz", 1, 15, 0.5, "5", ""),
			number("angle", "Beam-to-flow angle", "°", 0, 80, 1, "60", ""),
			number("vpeak", "Peak systolic velocity", "cm/s", 5, 400, 1, "100", ""),
			number("prf", "Pulse repetition frequency", "kHz", 0.5, 20, 0.1, "8", ""),
			integer("ensemble", "Ensemble length (pulses per estimate)", "", 4, 64, "16", ""),
			number("snr", "Signal-to-noise ratio", "dB", -5, 40, 1, "20", ""),
			number("angleerr", "Angle error to assess", "°", 0, 15, 1, "5", ""),
			seedParam(),
		},
		Presets: []core.Preset{
			{Name: "Femoral artery, no aliasing", Values: vals("f0", "5", "angle", "60", "vpeak", "100", "prf", "8")},
			{Name: "Stenosis jet: aliasing", Values: vals("f0", "5", "angle", "60", "vpeak", "250", "prf", "4")},
			{Name: "Raise PRF to fix it", Values: vals("f0", "5", "angle", "60", "vpeak", "250", "prf", "18")},
			{Name: "Steep angle: big angle error", Values: vals("f0", "5", "angle", "75", "vpeak", "100", "prf", "5", "angleerr", "5")},
		},
		Method: "Doppler shift f_d = 2·v·f₀·cos θ / c. Each pulse samples the echo once (slow time, rate PRF), so phases advance by 2π·f_d/PRF per pulse. Kasai's estimator takes the phase of the lag-one autocorrelation R(1) = Σ s[n+1]·s*[n]: v̂ = c·PRF·arg R(1)/(4π·f₀·cos θ). The phase wraps at ±π, so velocities beyond v_Nyquist = c·PRF/(4·f₀·cos θ) alias to v − 2v_Nyquist. Max unambiguous depth = c/(2·PRF). Angle error δθ gives relative velocity error ≈ tan θ·δθ.",
		References: []string{
			"Kasai C. et al., IEEE Trans. Sonics Ultrason. 32 (1985) 458",
			"Evans D.H. & McDicken W.N., Doppler Ultrasound: Physics, Instrumentation and Signal Processing, Wiley 2000",
		},
		Limits: []string{
			"One sample volume with a single velocity (plug flow): real spectra broaden from velocity gradients and the beam's transit time.",
			"No clutter from vessel walls, so no wall filter is needed or simulated.",
			"Noise is white and complex Gaussian at the stated SNR.",
		},
		Run: runDoppler,
	})
}

func runDoppler(v core.Values) (*core.Result, error) {
	f0, prf := v.Num("f0"), v.Num("prf")
	th := v.Num("angle") * math.Pi / 180
	cosT := math.Cos(th)
	c := physics.SpeedOfSoundTissue * 100 // cm/s
	vnyq := c * prf * 1e3 / (4 * f0 * 1e6 * cosT)
	vpk := v.Num("vpeak")
	fdPeak := 2 * vpk * f0 * 1e6 * cosT / c
	ens := v.Int("ensemble")
	// One cardiac cycle of 1 s, slow-time samples at the PRF.
	ns := int(prf * 1e3)
	sig := make([]complex128, ns)
	rnd := num.NewRand(uint64(v.Int("seed")))
	sd := math.Pow(10, -v.Num("snr")/20) / math.Sqrt2
	phase := 0.0
	dt := 1 / (prf * 1e3)
	for i := 0; i < ns; i++ {
		vel := vpk * arterialWaveform(float64(i)*dt)
		fd := 2 * vel * f0 * 1e6 * cosT / c
		phase += 2 * math.Pi * fd * dt
		sig[i] = cmplx.Rect(1, phase) + complex(sd*rnd.Norm(), sd*rnd.Norm())
	}
	// Kasai estimates per ensemble.
	var tt, vt, ve []float64
	aliased := 0
	for s := 0; s+ens <= ns; s += ens {
		tm := (float64(s) + float64(ens)/2) * dt
		est := kasai(sig[s:s+ens], f0, prf, cosT)
		tru := vpk * arterialWaveform(tm)
		tt = append(tt, tm*1000)
		vt = append(vt, tru)
		ve = append(ve, est)
		if math.Abs(tru) > vnyq {
			aliased++
		}
	}
	// Spectrogram: 64-point FFT windows, hop 1/96 of the cycle.
	const nf = 64
	frames := 96
	spec := make([]float64, nf*frames)
	buf := make([]complex128, nf)
	for f := 0; f < frames; f++ {
		st := int(float64(f) / float64(frames) * float64(ns-nf))
		for i := 0; i < nf; i++ {
			w := 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(nf-1))
			buf[i] = sig[st+i] * complex(w, 0)
		}
		num.FFT(buf, false)
		for k := 0; k < nf; k++ {
			// Row 0 = +Nyquist at the top, centre = 0 velocity.
			idx := (k + nf/2) % nf // fftshift: idx 0 = −Nyquist
			row := nf - 1 - k
			spec[row*frames+f] = 20 * math.Log10(cmplx.Abs(buf[idx])+1e-6)
		}
	}
	mx := -1e9
	for _, x := range spec {
		mx = math.Max(mx, x)
	}
	aerr := v.Num("angleerr") * math.Pi / 180
	relErr := (math.Cos(th)/math.Cos(th+aerr) - 1) * 100
	dmax := c / (2 * prf * 1e3) // cm
	res := &core.Result{
		Stats: []core.Stat{
			stat("Peak Doppler shift", fdPeak/1000, 3, "kHz"),
			stat("Nyquist velocity", vnyq, 3, "cm/s"),
			{Label: "Estimates aliased", Value: sf("%d / %d", aliased, len(tt))},
			stat("Max depth at this PRF", dmax, 3, "cm"),
			stat(sf("Velocity error from %s° angle error", core.F(v.Num("angleerr"), 2)), relErr, 3, "%"),
		},
	}
	if aliased > 0 {
		res.Headline = sf("Aliasing: the peak of %s cm/s exceeds the Nyquist limit of %s cm/s, so systole wraps to negative velocities. Raise the PRF above %s kHz, lower f₀ or use a shallower angle.",
			core.F(vpk, 3), core.F(vnyq, 3), core.F(prf*vpk/vnyq*1.1, 3))
	} else {
		res.Headline = sf("No aliasing: peak %s cm/s is inside ±%s cm/s. Kasai tracks the waveform with %d-pulse ensembles.", core.F(vpk, 3), core.F(vnyq, 3), ens)
	}
	res.Charts = []core.Chart{{ID: "velocity", Title: "Velocity over one cardiac cycle", XLabel: "Time (ms)", YLabel: "Velocity (cm/s)",
		Series:  []core.Series{{Name: "True", X: tt, Y: vt, Dashed: true}, {Name: "Kasai estimate", X: tt, Y: ve}},
		Markers: []core.Marker{{Axis: "y", At: vnyq, Label: "+Nyquist"}, {Axis: "y", At: -vnyq, Label: "−Nyquist"}}}}
	si := core.NewImage("spectrogram", sf("Spectral Doppler (±%s cm/s)", core.F(vnyq, 3)), frames, nf, spec, mx-45, mx, "dB", "heat")
	si.XLabel, si.YLabel = "time", "velocity"
	res.Images = []core.Image{si}
	res.Steps = []string{
		sf("f_d = 2·v·f₀·cosθ/c = 2 × %s cm/s × %s MHz × cos %s° / 154000 cm/s = %s kHz at peak.", core.F(vpk, 3), core.F(f0, 3), core.F(v.Num("angle"), 3), core.F(fdPeak/1000, 3)),
		sf("Sampling at PRF %s kHz can only represent ±PRF/2 = ±%s kHz, i.e. ±%s cm/s.", core.F(prf, 3), core.F(prf/2, 3), core.F(vnyq, 3)),
		sf("Kasai: phase of Σ s[n+1]s*[n] over %d pulses → velocity every %s ms.", ens, core.F(float64(ens)*dt*1000, 3)),
		"Spectrogram: 64-pulse Hann-windowed FFTs across the cycle; aliased energy reappears at the opposite edge.",
		sf("A %s° error in the assumed angle at %s° changes the velocity by %s%% (tan θ grows steeply past 60°).", core.F(v.Num("angleerr"), 2), core.F(v.Num("angle"), 3), core.F(relErr, 3)),
	}
	res.Next = []core.Link{{Tool: "beamform", Label: "Check the beam at this frequency", Values: vals("freq", ftoa(f0))}}
	return res, nil
}
