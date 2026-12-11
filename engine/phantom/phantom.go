// Package phantom builds analytic test objects from ellipses. Because every
// ellipse has a closed-form line integral, CT projections are exact rather
// than sampled from a pixel grid (avoiding the "inverse crime").
package phantom

import (
	"math"

	"github.com/reihooneh/voxelry/engine/physics"
)

// Ellipse adds DeltaHU inside the ellipse; coordinates are in the unit
// field of view [-1,1]², Phi in degrees.
type Ellipse struct {
	DeltaHU, A, B, X0, Y0, Phi float64
}

// Phantom is a sum of ellipses over air (−1000 HU) in a field of view FOVcm wide.
type Phantom struct {
	ID, Name string
	FOVcm    float64
	E        []Ellipse
	// ROI is a uniform region (centre x, y and radius, unit coordinates)
	// used for noise measurements.
	ROI [3]float64
}

// Names in menu order.
var Order = []string{"head", "water", "edge", "body"}

// Get returns a phantom by id (head when unknown).
func Get(id string) Phantom {
	switch id {
	case "water":
		return Phantom{ID: "water", Name: "Water cylinder", FOVcm: 25,
			E: []Ellipse{{1000, 0.8, 0.8, 0, 0, 0}}, ROI: [3]float64{0, 0, 0.45}}
	case "edge":
		return Phantom{ID: "edge", Name: "Edge rod (MTF)", FOVcm: 25,
			E: []Ellipse{{1000, 0.85, 0.85, 0, 0, 0}, {500, 0.35, 0.35, 0, 0, 0}}, ROI: [3]float64{0, 0.6, 0.12}}
	case "body":
		return Phantom{ID: "body", Name: "Abdomen", FOVcm: 40,
			E: []Ellipse{
				{960, 0.9, 0.62, 0, 0, 0},          // soft tissue shell → −40 HU (fat-ish)
				{90, 0.78, 0.5, 0, 0, 0},           // organs → +50 HU
				{1150, 0.1, 0.1, 0, -0.38, 0},      // vertebra
				{-50, 0.28, 0.22, -0.38, 0.05, 15}, // liver lower density region
				{250, 0.07, 0.07, 0.05, -0.12, 0},  // aorta with contrast
				{-90, 0.06, 0.06, 0.4, 0.18, 0},    // cyst
			}, ROI: [3]float64{0.2, 0.15, 0.1}}
	default:
		// Shepp–Logan geometry with contrasts in Hounsfield units.
		return Phantom{ID: "head", Name: "Head (Shepp–Logan)", FOVcm: 25,
			E: []Ellipse{
				{2000, 0.69, 0.92, 0, 0, 0},
				{-980, 0.6624, 0.874, 0, -0.0184, 0},
				{-15, 0.11, 0.31, 0.22, 0, -18},
				{-15, 0.16, 0.41, -0.22, 0, 18},
				{15, 0.21, 0.25, 0, 0.35, 0},
				{10, 0.046, 0.046, 0, 0.1, 0},
				{10, 0.046, 0.046, 0, -0.1, 0},
				{10, 0.046, 0.023, -0.08, -0.605, 0},
				{10, 0.023, 0.023, 0, -0.606, 0},
				{10, 0.023, 0.046, 0.06, -0.605, 0},
			}, ROI: [3]float64{0, 0.25, 0.08}}
	}
}

// HU returns the phantom value at (x,y) in unit coordinates.
func (p Phantom) HU(x, y float64) float64 {
	v := -1000.0
	for _, e := range p.E {
		c, s := math.Cos(e.Phi*math.Pi/180), math.Sin(e.Phi*math.Pi/180)
		dx, dy := x-e.X0, y-e.Y0
		u := dx*c + dy*s
		w := -dx*s + dy*c
		if u*u/(e.A*e.A)+w*w/(e.B*e.B) <= 1 {
			v += e.DeltaHU
		}
	}
	return v
}

// Raster samples the phantom on an n×n grid (2×2 supersampled), top row
// first (y = +1 at the top), in HU.
func (p Phantom) Raster(n int) []float64 {
	img := make([]float64, n*n)
	for j := 0; j < n; j++ {
		for i := 0; i < n; i++ {
			s := 0.0
			for a := 0; a < 2; a++ {
				for b := 0; b < 2; b++ {
					x := -1 + (float64(i)+0.25+0.5*float64(a))*2/float64(n)
					y := 1 - (float64(j)+0.25+0.5*float64(b))*2/float64(n)
					s += p.HU(x, y)
				}
			}
			img[j*n+i] = s / 4
		}
	}
	return img
}

// Project returns the exact line integral of μ (dimensionless, μ·cm) along
// the ray at angle theta (radians) and signed offset s (unit coordinates).
// The ray set {x cosθ + y sinθ = s} matches the reconstruction code.
func (p Phantom) Project(theta, s float64) float64 {
	sum := 0.0
	half := p.FOVcm / 2
	for _, e := range p.E {
		phi := e.Phi * math.Pi / 180
		sp := s - (e.X0*math.Cos(theta) + e.Y0*math.Sin(theta))
		ct, st := math.Cos(theta-phi), math.Sin(theta-phi)
		a2 := e.A*e.A*ct*ct + e.B*e.B*st*st
		if sp*sp <= a2 {
			length := 2 * e.A * e.B * math.Sqrt(a2-sp*sp) / a2
			sum += physics.MuWater70 * e.DeltaHU / 1000 * length * half
		}
	}
	return sum
}

// InROI reports whether (x,y) lies in the phantom's uniform ROI.
func (p Phantom) InROI(x, y float64) bool {
	dx, dy := x-p.ROI[0], y-p.ROI[1]
	return dx*dx+dy*dy <= p.ROI[2]*p.ROI[2]
}
