// Package core defines the contract every Voxelry tool follows: a typed,
// bounded parameter schema, a pure Run function and a self-describing result
// (headline, stats, charts, images, tables, worked steps, method and limits).
//
// The same schema drives the browser form, URL validation, the HTTP API and
// the generated OpenAPI document, so a bound is written exactly once.
package core

import (
	"encoding/base64"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

// ParamKind is the type of one input.
type ParamKind string

const (
	Number ParamKind = "number"
	Int    ParamKind = "int"
	Select ParamKind = "select"
	Text   ParamKind = "text"
)

// Option is one choice of a Select parameter.
type Option struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// Param describes one bounded input.
type Param struct {
	Key     string    `json:"key"`
	Label   string    `json:"label"`
	Kind    ParamKind `json:"kind"`
	Unit    string    `json:"unit,omitempty"`
	Min     float64   `json:"min"`
	Max     float64   `json:"max"`
	Step    float64   `json:"step,omitempty"`
	Default string    `json:"default"`
	Options []Option  `json:"options,omitempty"`
	Help    string    `json:"help,omitempty"`
	// MaxLen bounds Text parameters; Pattern is a description shown to users.
	MaxLen int `json:"maxLen,omitempty"`
	// Heavy marks a parameter whose browser maximum is lower than the API's.
	BrowserMax float64 `json:"browserMax,omitempty"`
}

// Preset is a named set of inputs.
type Preset struct {
	Name   string            `json:"name"`
	Values map[string]string `json:"values"`
}

// Link suggests a next tool, with inputs carried over.
type Link struct {
	Tool   string            `json:"tool"`
	Label  string            `json:"label"`
	Values map[string]string `json:"values"`
}

// Tool is one module of the suite.
type Tool struct {
	ID         string   `json:"id"`
	Category   string   `json:"category"`
	Title      string   `json:"title"`
	Problem    string   `json:"problem"`
	Technique  string   `json:"technique"`
	Keywords   []string `json:"keywords"`
	Params     []Param  `json:"params"`
	Presets    []Preset `json:"presets"`
	Method     string   `json:"method"`
	References []string `json:"references"`
	Limits     []string `json:"limits"`
	// Heavy tools can be sent to the server for larger runs.
	Heavy bool                            `json:"heavy"`
	Run   func(v Values) (*Result, error) `json:"-"`
}

// Stat is one headline number.
type Stat struct {
	Label string `json:"label"`
	Value string `json:"value"`
	Unit  string `json:"unit,omitempty"`
	Note  string `json:"note,omitempty"`
}

// Series is one line on a chart.
type Series struct {
	Name   string    `json:"name"`
	X      []float64 `json:"x"`
	Y      []float64 `json:"y"`
	Dashed bool      `json:"dashed,omitempty"`
	Points bool      `json:"points,omitempty"`
}

// Marker is a labelled vertical or horizontal guide line.
type Marker struct {
	Axis  string  `json:"axis"` // "x" or "y"
	At    float64 `json:"at"`
	Label string  `json:"label"`
}

// Chart is a line chart.
type Chart struct {
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	XLabel  string   `json:"xLabel"`
	YLabel  string   `json:"yLabel"`
	LogY    bool     `json:"logY,omitempty"`
	Series  []Series `json:"series"`
	Markers []Marker `json:"markers,omitempty"`
}

// Image is a 2D map quantised to 8 bits for display.
type Image struct {
	ID       string  `json:"id"`
	Title    string  `json:"title"`
	W        int     `json:"w"`
	H        int     `json:"h"`
	Data     string  `json:"data"` // base64 of W*H bytes, row-major, top row first
	Lo       float64 `json:"lo"`
	Hi       float64 `json:"hi"`
	Unit     string  `json:"unit,omitempty"`
	Colormap string  `json:"colormap"` // grey | heat | diverging
	XLabel   string  `json:"xLabel,omitempty"`
	YLabel   string  `json:"yLabel,omitempty"`
}

// Table is a small grid of strings.
type Table struct {
	Title   string     `json:"title"`
	Columns []string   `json:"columns"`
	Rows    [][]string `json:"rows"`
}

// Result is what every tool returns.
type Result struct {
	Tool     string   `json:"tool"`
	Headline string   `json:"headline"`
	Stats    []Stat   `json:"stats"`
	Charts   []Chart  `json:"charts,omitempty"`
	Images   []Image  `json:"images,omitempty"`
	Tables   []Table  `json:"tables,omitempty"`
	Steps    []string `json:"steps"`
	Warnings []string `json:"warnings,omitempty"`
	Next     []Link   `json:"next,omitempty"`
	// Extra carries tool-specific data for rich views (e.g. 3D trajectories).
	Extra map[string]any `json:"extra,omitempty"`
}

// ErrInput marks a validation failure (HTTP 400 in the API).
var ErrInput = errors.New("invalid input")

// InputError reports which parameter failed.
func InputError(key, msg string) error {
	return fmt.Errorf("%w: %s: %s", ErrInput, key, msg)
}

// Values are validated inputs.
type Values struct {
	nums   map[string]float64
	strs   map[string]string
	budget func() bool
}

// Budget reports whether a long-running tool may keep working (false once
// the caller's time budget is spent).
func (v Values) Budget() bool { return v.budget == nil || v.budget() }

// Num returns a numeric value.
func (v Values) Num(k string) float64 { return v.nums[k] }

// Int returns an integer value.
func (v Values) Int(k string) int { return int(v.nums[k]) }

// Str returns a select or text value.
func (v Values) Str(k string) string { return v.strs[k] }

// Limits caps work for a caller: the browser uses BrowserMax where set, and
// Budget (optional) stops iterative tools when time runs out.
type Limits struct {
	Browser bool
	Budget  func() bool
}

// Validate checks raw string inputs against the schema. Missing keys take the
// default; unknown keys are rejected when strict is set.
func (t *Tool) Validate(raw map[string]string, lim Limits, strict bool) (Values, error) {
	v := Values{nums: map[string]float64{}, strs: map[string]string{}, budget: lim.Budget}
	if len(raw) > 64 {
		return v, InputError("*", "too many parameters")
	}
	known := map[string]bool{}
	for _, p := range t.Params {
		known[p.Key] = true
		s, ok := raw[p.Key]
		if !ok {
			s = p.Default
		}
		if len(s) > 4096 {
			return v, InputError(p.Key, "value too long")
		}
		switch p.Kind {
		case Number, Int:
			s = strings.TrimSpace(s)
			if len(s) > 32 {
				return v, InputError(p.Key, "number too long")
			}
			x, err := strconv.ParseFloat(s, 64)
			if err != nil || math.IsNaN(x) || math.IsInf(x, 0) {
				return v, InputError(p.Key, "not a finite number")
			}
			hi := p.Max
			if lim.Browser && p.BrowserMax > 0 {
				hi = p.BrowserMax
			}
			if x < p.Min || x > hi {
				return v, InputError(p.Key, fmt.Sprintf("must be between %g and %g", p.Min, hi))
			}
			if p.Kind == Int && x != math.Trunc(x) {
				return v, InputError(p.Key, "must be a whole number")
			}
			v.nums[p.Key] = x
		case Select:
			found := false
			for _, o := range p.Options {
				if o.Value == s {
					found = true
					break
				}
			}
			if !found {
				return v, InputError(p.Key, "not one of the allowed options")
			}
			v.strs[p.Key] = s
		case Text:
			if p.MaxLen > 0 && len(s) > p.MaxLen {
				return v, InputError(p.Key, fmt.Sprintf("longer than %d characters", p.MaxLen))
			}
			v.strs[p.Key] = s
		}
	}
	if strict {
		for k := range raw {
			if !known[k] {
				return v, InputError(k, "unknown parameter")
			}
		}
	}
	return v, nil
}

// Defaults returns the default raw inputs.
func (t *Tool) Defaults() map[string]string {
	m := map[string]string{}
	for _, p := range t.Params {
		m[p.Key] = p.Default
	}
	return m
}

// Execute validates and runs a tool.
func (t *Tool) Execute(raw map[string]string, lim Limits, strict bool) (*Result, error) {
	v, err := t.Validate(raw, lim, strict)
	if err != nil {
		return nil, err
	}
	r, err := t.Run(v)
	if err != nil {
		return nil, err
	}
	r.Tool = t.ID
	return r, nil
}

var registry = map[string]*Tool{}

// Register adds a tool; it panics on duplicates (a programming error).
func Register(t *Tool) {
	if _, dup := registry[t.ID]; dup {
		panic("duplicate tool " + t.ID)
	}
	registry[t.ID] = t
}

// Get returns a tool by id.
func Get(id string) (*Tool, bool) {
	t, ok := registry[id]
	return t, ok
}

// Categories in display order.
var Categories = []string{"X-ray & CT", "MRI", "Ultrasound", "Nuclear medicine & safety", "Image quality"}

// All returns tools in category order, then registration order by id list.
func All() []*Tool {
	out := make([]*Tool, 0, len(registry))
	for _, t := range registry {
		out = append(out, t)
	}
	rank := map[string]int{}
	for i, c := range Categories {
		rank[c] = i
	}
	sort.SliceStable(out, func(i, j int) bool {
		if rank[out[i].Category] != rank[out[j].Category] {
			return rank[out[i].Category] < rank[out[j].Category]
		}
		return Order(out[i].ID) < Order(out[j].ID)
	})
	return out
}

// ToolOrder fixes the display order within categories.
var ToolOrder = []string{"spectrum", "ct", "iterative", "dualenergy", "bloch", "mrcontrast", "kspace", "relaxometry", "beamform", "doppler", "decay", "shielding", "mtf", "nps", "roc"}

// Order returns the display rank of a tool id.
func Order(id string) int {
	for i, x := range ToolOrder {
		if x == id {
			return i
		}
	}
	return len(ToolOrder)
}

// NewImage quantises a float map into an 8-bit image between lo and hi.
func NewImage(id, title string, w, h int, data []float64, lo, hi float64, unit, cmap string) Image {
	b := make([]byte, w*h)
	span := hi - lo
	if span <= 0 {
		span = 1
	}
	for i := 0; i < w*h && i < len(data); i++ {
		x := (data[i] - lo) / span
		if math.IsNaN(x) {
			x = 0
		}
		if x < 0 {
			x = 0
		}
		if x > 1 {
			x = 1
		}
		b[i] = byte(math.Round(x * 255))
	}
	return Image{ID: id, Title: title, W: w, H: h, Data: base64.StdEncoding.EncodeToString(b), Lo: lo, Hi: hi, Unit: unit, Colormap: cmap}
}

// AutoRange returns robust display limits (0.5 and 99.5 percentiles).
func AutoRange(data []float64) (float64, float64) {
	if len(data) == 0 {
		return 0, 1
	}
	c := append([]float64(nil), data...)
	sort.Float64s(c)
	lo := c[int(0.005*float64(len(c)-1))]
	hi := c[int(0.995*float64(len(c)-1))]
	if hi <= lo {
		hi = lo + 1
	}
	return lo, hi
}

// F formats a number with sensible significant figures.
func F(x float64, sig int) string {
	if math.IsNaN(x) {
		return "–"
	}
	if math.IsInf(x, 1) {
		return "∞"
	}
	if x == 0 {
		return "0"
	}
	a := math.Abs(x)
	if a >= 1e6 || a < 1e-3 {
		return strconv.FormatFloat(x, 'e', sig-1, 64)
	}
	d := sig - 1 - int(math.Floor(math.Log10(a)))
	if d < 0 {
		d = 0
	}
	out := strconv.FormatFloat(x, 'f', d, 64)
	if strings.Contains(out, ".") {
		out = strings.TrimRight(strings.TrimRight(out, "0"), ".")
	}
	return out
}

// Linspace returns n evenly spaced values.
func Linspace(a, b float64, n int) []float64 {
	out := make([]float64, n)
	if n == 1 {
		out[0] = a
		return out
	}
	for i := range out {
		out[i] = a + (b-a)*float64(i)/float64(n-1)
	}
	return out
}

// Downsample keeps at most n points of a series (for compact charts).
func Downsample(x, y []float64, n int) ([]float64, []float64) {
	if len(x) <= n {
		return x, y
	}
	ox := make([]float64, 0, n)
	oy := make([]float64, 0, n)
	step := float64(len(x)-1) / float64(n-1)
	for i := 0; i < n; i++ {
		k := int(math.Round(float64(i) * step))
		ox = append(ox, x[k])
		oy = append(oy, y[k])
	}
	return ox, oy
}
