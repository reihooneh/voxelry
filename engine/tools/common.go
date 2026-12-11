// Package tools registers the fifteen Voxelry tools. Each file is one tool:
// its schema, presets, method notes and a pure Run function built on the
// shared engine packages.
package tools

import (
	"fmt"
	"strconv"

	"github.com/reihooneh/voxelry/engine/core"
)

func number(key, label, unit string, min, max, step float64, def string, help string) core.Param {
	return core.Param{Key: key, Label: label, Kind: core.Number, Unit: unit, Min: min, Max: max, Step: step, Default: def, Help: help}
}

func integer(key, label, unit string, min, max float64, def string, help string) core.Param {
	return core.Param{Key: key, Label: label, Kind: core.Int, Unit: unit, Min: min, Max: max, Step: 1, Default: def, Help: help}
}

func choice(key, label, def string, opts ...string) core.Param {
	p := core.Param{Key: key, Label: label, Kind: core.Select, Default: def}
	for i := 0; i+1 < len(opts); i += 2 {
		p.Options = append(p.Options, core.Option{Value: opts[i], Label: opts[i+1]})
	}
	return p
}

func seedParam() core.Param {
	return integer("seed", "Random seed", "", 1, 99999, "7", "Change it to draw a different noise realisation.")
}

func vals(kv ...string) map[string]string {
	m := map[string]string{}
	for i := 0; i+1 < len(kv); i += 2 {
		m[kv[i]] = kv[i+1]
	}
	return m
}

func stat(label string, v float64, sig int, unit string) core.Stat {
	return core.Stat{Label: label, Value: core.F(v, sig), Unit: unit}
}

func sf(format string, a ...any) string { return fmt.Sprintf(format, a...) }

func ftoa(x float64) string { return strconv.FormatFloat(x, 'g', 6, 64) }

func itoa(x int) string { return strconv.Itoa(x) }

func parseF(s string) (float64, error) { return strconv.ParseFloat(s, 64) }
