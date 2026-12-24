package fixtureconfig

import "fmt"

// FormatPassRate displays the fraction of scored fixtures that passed.
// Scored excludes skips. Only an exact pass earns 100%, even after rounding.
func FormatPassRate(passed, scored int) string {
	switch {
	case scored == 0:
		return "N/A"
	case passed == 0:
		return "0%"
	case passed == scored:
		return "100%"
	}
	rate := fmt.Sprintf("%.1f%%", 100*float64(passed)/float64(scored))
	if rate == "100.0%" {
		return ">99.9%"
	}
	return rate
}
