//go:build race

package tools

// raceEnabled is true when tests run under the race detector, which slows
// code 5–10× and makes wall-clock limits meaningless.
const raceEnabled = true
