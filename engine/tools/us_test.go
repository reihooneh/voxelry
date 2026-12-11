package tools

import (
	"math"
	"math/cmplx"
	"testing"

	"github.com/reihooneh/voxelry/engine/physics"
)

func TestBeamWidthMatchesTheory(t *testing.T) {
	// Large F-number keeps the focal-zone far-field approximation valid.
	r := run(t, "beamform", "freq", "5", "elements", "64", "pitch", "0.15", "focus", "60", "apod", "rect")
	got, want := statVal(t, r, "−6 dB width at focus"), statVal(t, r, "Theory 1.206·λ·F#")
	if math.Abs(got-want)/want > 0.05 {
		t.Fatalf("−6 dB width %v vs theory %v", got, want)
	}
}

func TestGratingLobes(t *testing.T) {
	// Half-wavelength pitch: no grating lobes even when steered.
	lambda := physics.SpeedOfSoundTissue / 5e6 * 1000
	r := run(t, "beamform", "freq", "5", "elements", "64", "pitch", ftoa(lambda/2), "steer", "30", "apod", "hann")
	if s := statVal(t, r, "Highest lobe outside main beam"); s > -25 {
		t.Fatalf("λ/2 pitch with Hann should keep lobes low, got %v dB", s)
	}
	// Coarse pitch, steered: a strong grating lobe at the predicted angle.
	a := newArray(5, 64, 0.45, 40, 25, "rect")
	want := math.Asin(math.Sin(25*math.Pi/180)-a.lambda/0.45) * 180 / math.Pi
	angles := []float64{}
	for d := want - 4; d <= want+4; d += 0.05 {
		angles = append(angles, d)
	}
	p := a.pattern(angles)
	main := a.pattern([]float64{25})[0]
	best, at := 0.0, 0.0
	for i, x := range p {
		if x > best {
			best, at = x, angles[i]
		}
	}
	if math.Abs(at-want) > 1 || 20*math.Log10(best/main) < -10 {
		t.Fatalf("grating lobe at %v° (%v dB), predicted %v°", at, 20*math.Log10(best/main), want)
	}
}

func TestKasaiExactAndAliases(t *testing.T) {
	f0, prf, cosT := 5.0, 5.0, 0.5
	c := physics.SpeedOfSoundTissue * 100
	vnyq := c * prf * 1e3 / (4 * f0 * 1e6 * cosT)
	sig := func(v float64) []complex128 {
		fd := 2 * v * f0 * 1e6 * cosT / c
		s := make([]complex128, 16)
		for i := range s {
			s[i] = cmplx.Rect(1, 2*math.Pi*fd*float64(i)/(prf*1e3))
		}
		return s
	}
	near(t, "below Nyquist", kasai(sig(0.6*vnyq), f0, prf, cosT), 0.6*vnyq, 1e-6)
	near(t, "aliased", kasai(sig(1.3*vnyq), f0, prf, cosT), 1.3*vnyq-2*vnyq, 1e-6)
}

func TestDopplerReportsAliasing(t *testing.T) {
	r := run(t, "doppler", "vpeak", "250", "prf", "4", "angle", "60")
	if r.Stats[2].Value[0] == '0' {
		t.Fatal("expected aliased estimates")
	}
	ok := run(t, "doppler", "vpeak", "100", "prf", "8", "angle", "60")
	if ok.Stats[2].Value[0] != '0' {
		t.Fatal("no aliasing expected")
	}
}
