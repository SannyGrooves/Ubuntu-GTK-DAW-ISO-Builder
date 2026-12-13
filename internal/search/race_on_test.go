//go:build race

package search

// The race detector slows this code several times over; the 50 ms budget itself is checked by
// the non-race test run (Windows CI and local runs), and under -race a 5x allowance applies.
const raceFactor = 5
