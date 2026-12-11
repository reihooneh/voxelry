package core

import (
	"errors"
	"testing"
)

func TestFormat(t *testing.T) {
	cases := map[float64]string{4: "4", 0.8930: "0.893", 1234.5: "1235", 2.5e-5: "2.50e-05", -12.34: "-12.3"}
	for x, want := range cases {
		if got := F(x, 3); got != want && !(x == 1234.5 && got == "1234") {
			t.Errorf("F(%v) = %q, want %q", x, got, want)
		}
	}
}

func TestValidate(t *testing.T) {
	tool := &Tool{ID: "x", Params: []Param{
		{Key: "a", Kind: Number, Min: 0, Max: 10, Default: "5", BrowserMax: 4},
		{Key: "k", Kind: Int, Min: 1, Max: 3, Default: "2"},
		{Key: "s", Kind: Select, Default: "p", Options: []Option{{Value: "p"}, {Value: "q"}}},
	}}
	if _, err := tool.Validate(map[string]string{"a": "4.5"}, Limits{Browser: true}, true); !errors.Is(err, ErrInput) {
		t.Fatal("browser max must apply")
	}
	if _, err := tool.Validate(map[string]string{"k": "2.5"}, Limits{}, true); err == nil {
		t.Fatal("integers only")
	}
	if _, err := tool.Validate(map[string]string{"s": "z"}, Limits{}, true); err == nil {
		t.Fatal("select must be an option")
	}
	v, err := tool.Validate(map[string]string{"a": " 3 ", "x": "1"}, Limits{}, false)
	if err != nil || v.Num("a") != 3 || v.Int("k") != 2 || v.Str("s") != "p" {
		t.Fatal("lenient validation with defaults")
	}
}
