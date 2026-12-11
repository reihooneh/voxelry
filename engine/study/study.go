// Package study generates reader-study cases: low-dose CT slices of a head
// phantom, half of which hide a small low-contrast lesion. The truth table is
// deterministic from the settings and seed, so a study can be rebuilt from
// an export after the server restarts.
package study

import (
	"encoding/base64"
	"fmt"
	"math"

	"github.com/reihooneh/voxelry/engine/core"
	"github.com/reihooneh/voxelry/engine/ct"
	"github.com/reihooneh/voxelry/engine/num"
	"github.com/reihooneh/voxelry/engine/phantom"
)

// Settings define a study. All fields are bounded by Validate.
type Settings struct {
	Cases      int     `json:"cases"`
	Dose       float64 `json:"dose"`       // photons per ray
	ContrastHU float64 `json:"contrastHU"` // lesion contrast
	SizeMM     float64 `json:"sizeMM"`     // lesion diameter
	Filter     string  `json:"filter"`
	Seed       uint64  `json:"seed"`
}

// N is the image size of every case.
const N = 96

// Validate bounds every field.
func (s Settings) Validate() error {
	switch {
	case s.Cases < 6 || s.Cases > 40 || s.Cases%2 != 0:
		return fmt.Errorf("%w: cases must be an even number from 6 to 40", core.ErrInput)
	case !(s.Dose >= 2000 && s.Dose <= 1e6):
		return fmt.Errorf("%w: dose must be 2000–1,000,000 photons per ray", core.ErrInput)
	case !(s.ContrastHU >= 3 && s.ContrastHU <= 80):
		return fmt.Errorf("%w: contrast must be 3–80 HU", core.ErrInput)
	case !(s.SizeMM >= 3 && s.SizeMM <= 20):
		return fmt.Errorf("%w: lesion size must be 3–20 mm", core.ErrInput)
	case s.Filter != "ramlak" && s.Filter != "shepplogan" && s.Filter != "hann":
		return fmt.Errorf("%w: filter must be ramlak, shepplogan or hann", core.ErrInput)
	case s.Seed == 0 || s.Seed > 1<<40:
		return fmt.Errorf("%w: bad seed", core.ErrInput)
	}
	return nil
}

// Case is one slice shown to readers.
type Case struct {
	Present bool    `json:"-"`
	X, Y    float64 `json:"-"`
	Image   string  `json:"image"` // base64 8-bit grey, N×N, brain window
}

// Generate builds the cases. Exactly half contain a lesion (shuffled).
func Generate(s Settings) ([]Case, error) {
	if err := s.Validate(); err != nil {
		return nil, err
	}
	r := num.NewRand(s.Seed)
	present := make([]bool, s.Cases)
	for i := 0; i < s.Cases/2; i++ {
		present[i] = true
	}
	for i := len(present) - 1; i > 0; i-- { // Fisher–Yates
		j := int(r.Float() * float64(i+1))
		present[i], present[j] = present[j], present[i]
	}
	base := phantom.Get("head")
	g := ct.NewGeometry(N, 180, base.FOVcm)
	out := make([]Case, s.Cases)
	for i := range out {
		ph := base
		ph.E = append([]phantom.Ellipse(nil), base.E...)
		c := Case{Present: present[i]}
		// Lesion site inside the brain, away from the ventricles' centre line.
		ang := r.Float() * 2 * math.Pi
		rad := 0.18 + 0.25*r.Float()
		c.X, c.Y = rad*math.Cos(ang)*0.8, rad*math.Sin(ang)
		if c.Present {
			a := s.SizeMM / 10 / 2 / (base.FOVcm / 2)
			ph.E = append(ph.E, phantom.Ellipse{DeltaHU: s.ContrastHU, A: a, B: a, X0: c.X, Y0: c.Y})
		}
		hu := ct.ToHU(ct.FBP(ct.Sinogram(ph, g, s.Dose, s.Seed*1000+uint64(i)+1), g, s.Filter))
		img := make([]byte, N*N)
		for k, h := range hu {
			x := (h - (20 - 60)) / 120 // window level 20, width 120
			img[k] = byte(math.Round(255 * math.Max(0, math.Min(1, x))))
		}
		c.Image = base64.StdEncoding.EncodeToString(img)
		out[i] = c
	}
	return out, nil
}

// Counts tallies 1–5 ratings into the "normal / abnormal" string the ROC
// tool reads.
func Counts(cases []Case, ratings [][]int) string {
	nn := make([]int, 5)
	ab := make([]int, 5)
	for _, rs := range ratings {
		for i, v := range rs {
			if i >= len(cases) || v < 1 || v > 5 {
				continue
			}
			if cases[i].Present {
				ab[v-1]++
			} else {
				nn[v-1]++
			}
		}
	}
	f := func(a []int) string {
		s := ""
		for i, x := range a {
			if i > 0 {
				s += ","
			}
			s += fmt.Sprint(x)
		}
		return s
	}
	return f(nn) + " / " + f(ab)
}
