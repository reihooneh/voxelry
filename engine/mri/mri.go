// Package mri is the magnetic-resonance core: an exact Bloch simulator for a
// population of isochromats (hard RF pulses as rotations, free precession and
// relaxation as closed-form steps) and the classic signal equations.
package mri

import (
	"math"
)

// Vec is a magnetisation vector (M0 = 1).
type Vec [3]float64

// Spins is a set of isochromats with off-resonance frequencies (Hz).
type Spins struct {
	M      []Vec
	Offset []float64
	T1, T2 float64 // ms
}

// NewSpins builds K isochromats whose off-resonance follows a Lorentzian of
// half-width 1/(2π·T2′) around centre, so the ensemble decays with
// 1/T2* = 1/T2 + 1/T2′ (deterministic quantiles, no randomness).
func NewSpins(k int, t1, t2, t2star, centreHz float64) *Spins {
	s := &Spins{T1: t1, T2: t2}
	inv := 1/t2star - 1/t2 // 1/T2′ in 1/ms
	for i := 0; i < k; i++ {
		u := (float64(i) + 0.5) / float64(k)
		df := centreHz
		if inv > 0 {
			gamma := inv / (2 * math.Pi) * 1000 // Hz
			df += gamma * math.Tan(math.Pi*(u-0.5))
		}
		s.M = append(s.M, Vec{0, 0, 1})
		s.Offset = append(s.Offset, df)
	}
	return s
}

// Pulse applies an instantaneous rotation by flip (degrees) about the axis
// at phase (degrees) in the transverse plane (0 = x, 90 = y).
func (s *Spins) Pulse(flip, phase float64) {
	a := flip * math.Pi / 180
	p := phase * math.Pi / 180
	ux, uy := math.Cos(p), math.Sin(p)
	c, sn := math.Cos(a), math.Sin(a)
	for i, m := range s.M {
		// Rodrigues rotation about u = (ux, uy, 0), left-handed precession
		// convention (Mz → My for a +x pulse, as in most MR texts).
		dot := ux*m[0] + uy*m[1]
		cx := uy*m[2] - 0
		cy := -ux * m[2]
		cz := ux*m[1] - uy*m[0]
		s.M[i] = Vec{
			m[0]*c - cx*sn + ux*dot*(1-c),
			m[1]*c - cy*sn + uy*dot*(1-c),
			m[2]*c - cz*sn,
		}
	}
}

// Free evolves for dt ms: precession about z by 2π·Δf·dt, then exact
// relaxation Mxy·E2, Mz·E1 + (1−E1).
func (s *Spins) Free(dt float64) {
	e1 := math.Exp(-dt / s.T1)
	e2 := math.Exp(-dt / s.T2)
	for i, m := range s.M {
		ph := 2 * math.Pi * s.Offset[i] * dt / 1000
		c, sn := math.Cos(ph), math.Sin(ph)
		x := m[0]*c + m[1]*sn
		y := -m[0]*sn + m[1]*c
		s.M[i] = Vec{x * e2, y * e2, m[2]*e1 + (1 - e1)}
	}
}

// Spoil destroys transverse magnetisation (ideal spoiler gradient).
func (s *Spins) Spoil() {
	for i := range s.M {
		s.M[i][0], s.M[i][1] = 0, 0
	}
}

// Net returns the ensemble mean vector.
func (s *Spins) Net() Vec {
	var v Vec
	for _, m := range s.M {
		v[0] += m[0]
		v[1] += m[1]
		v[2] += m[2]
	}
	k := float64(len(s.M))
	return Vec{v[0] / k, v[1] / k, v[2] / k}
}

// Mxy is the transverse magnitude.
func (v Vec) Mxy() float64 { return math.Hypot(v[0], v[1]) }

// SpinEcho is the signal equation PD·(1−e^(−TR/T1))·e^(−TE/T2).
func SpinEcho(pd, t1, t2, tr, te float64) float64 {
	return pd * (1 - math.Exp(-tr/t1)) * math.Exp(-te/t2)
}

// InversionRecovery is PD·|1 − 2e^(−TI/T1) + e^(−TR/T1)|·e^(−TE/T2).
func InversionRecovery(pd, t1, t2, tr, ti, te float64) float64 {
	return pd * math.Abs(1-2*math.Exp(-ti/t1)+math.Exp(-tr/t1)) * math.Exp(-te/t2)
}

// SpoiledGRE is the Ernst steady state PD·sinα(1−E1)/(1−cosα·E1)·e^(−TE/T2*).
func SpoiledGRE(pd, t1, t2s, tr, te, flipDeg float64) float64 {
	a := flipDeg * math.Pi / 180
	e1 := math.Exp(-tr / t1)
	return pd * math.Sin(a) * (1 - e1) / (1 - math.Cos(a)*e1) * math.Exp(-te/t2s)
}

// ErnstAngle maximises spoiled-GRE signal: arccos(e^(−TR/T1)) in degrees.
func ErnstAngle(tr, t1 float64) float64 { return math.Acos(math.Exp(-tr/t1)) * 180 / math.Pi }

// NullTI is the inversion time that nulls a tissue: T1·ln(2/(1+e^(−TR/T1))).
func NullTI(t1, tr float64) float64 { return t1 * math.Log(2/(1+math.Exp(-tr/t1))) }
