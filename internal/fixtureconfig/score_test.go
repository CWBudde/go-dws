package fixtureconfig

import "testing"

func TestFormatPassRate(t *testing.T) {
	for _, tt := range []struct {
		name, want     string
		passed, scored int
	}{
		{"in scope", "99.9%", 1793, 1795},
		{"simple scripts", "99.5%", 441, 443},
		{"perfect", "100%", 443, 443},
		{"single loss in large suite", ">99.9%", 9999, 10000},
		{"unscored", "N/A", 0, 0},
		{"all failed", "0%", 0, 1},
		{"partial whole percent", "50.0%", 1, 2},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := FormatPassRate(tt.passed, tt.scored); got != tt.want {
				t.Errorf("FormatPassRate(%d, %d) = %q, want %q", tt.passed, tt.scored, got, tt.want)
			}
		})
	}
}
