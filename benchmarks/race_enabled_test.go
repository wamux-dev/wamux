//go:build race

package benchmarks

// raceEnabled reports whether the test binary was built with -race. Memory
// boundary tests that measure runtime GC behavior skip in that mode because the
// race detector adds allocation overhead unrelated to GOMEMLIMIT.
const raceEnabled = true
