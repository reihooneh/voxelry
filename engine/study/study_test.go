package study

import (
	"strings"
	"testing"
)

var base = Settings{Cases: 10, Dose: 50000, ContrastHU: 20, SizeMM: 10, Filter: "hann", Seed: 42}

func TestGenerateIsBalancedAndDeterministic(t *testing.T) {
	a, err := Generate(base)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := Generate(base)
	pos := 0
	for i := range a {
		if a[i].Present {
			pos++
		}
		if a[i].Present != b[i].Present || a[i].Image != b[i].Image {
			t.Fatal("same seed must rebuild the same study")
		}
	}
	if pos != 5 {
		t.Fatalf("half the cases must have a lesion, got %d", pos)
	}
}

func TestValidateBounds(t *testing.T) {
	bad := []Settings{
		{Cases: 7, Dose: 5e4, ContrastHU: 20, SizeMM: 8, Filter: "hann", Seed: 1},
		{Cases: 400, Dose: 5e4, ContrastHU: 20, SizeMM: 8, Filter: "hann", Seed: 1},
		{Cases: 10, Dose: 1e9, ContrastHU: 20, SizeMM: 8, Filter: "hann", Seed: 1},
		{Cases: 10, Dose: 5e4, ContrastHU: -5, SizeMM: 8, Filter: "hann", Seed: 1},
		{Cases: 10, Dose: 5e4, ContrastHU: 20, SizeMM: 8, Filter: "<script>", Seed: 1},
		{Cases: 10, Dose: 5e4, ContrastHU: 20, SizeMM: 8, Filter: "hann", Seed: 0},
	}
	for i, s := range bad {
		if s.Validate() == nil {
			t.Errorf("case %d accepted", i)
		}
	}
}

func TestCountsSplitByTruth(t *testing.T) {
	cs, _ := Generate(base)
	perfect := make([]int, len(cs))
	for i, c := range cs {
		perfect[i] = 1
		if c.Present {
			perfect[i] = 5
		}
	}
	if got := Counts(cs, [][]int{perfect}); got != "5,0,0,0,0 / 0,0,0,0,5" {
		t.Fatalf("counts %q", got)
	}
	if !strings.Contains(Counts(cs, [][]int{{9, 0}}), "0,0,0,0,0 / 0,0,0,0,0") {
		t.Fatal("out-of-range ratings must be ignored")
	}
}
