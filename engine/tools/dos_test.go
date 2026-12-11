package tools

import (
	"testing"
	"time"

	"github.com/reihooneh/voxelry/engine/core"
)

// The largest valid input of every tool must finish quickly on one core at
// server limits (Render's free CPU is slower, so the budget here is strict).
func TestLargestValidInputsAreBounded(t *testing.T) {
	if testing.Short() || raceEnabled {
		t.Skip("timing test: run without -race (CI runs it in a separate step)")
	}
	for _, tool := range core.All() {
		raw := map[string]string{}
		for _, p := range tool.Params {
			if p.Kind == core.Number || p.Kind == core.Int {
				raw[p.Key] = ftoa(p.Max)
			}
		}
		// Keep combinations valid where tools cross-check inputs.
		switch tool.ID {
		case "bloch":
			raw["t2"], raw["t2s"] = "3000", "3000"
		case "dualenergy":
			raw["lowkvp"] = "100"
		case "kspace":
			raw["n"] = "256"
		}
		start := time.Now()
		_, err := tool.Execute(raw, core.Limits{Budget: func() bool { return time.Since(start) < 3*time.Second }}, true)
		el := time.Since(start)
		t.Logf("%-12s %6.2fs err=%v", tool.ID, el.Seconds(), err)
		if el > 8*time.Second {
			t.Errorf("%s took %v at its largest valid input", tool.ID, el)
		}
	}
}
