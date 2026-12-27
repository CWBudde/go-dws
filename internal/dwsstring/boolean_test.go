package dwsstring

import "testing"

func TestToBoolean(t *testing.T) {
	tests := []struct {
		in   string
		want bool
	}{
		{"true", true},
		{"True", true},
		{"T", true},
		{"yes", true},
		{"y", true},
		{"1", true}, {"001", true}, {"000", false}, {"000p", false},
		{"42", true}, {"100", true}, {"12p", false},
		{"0", false},
		{"0.0", false},
		{"false", false},
		{"b", false},
		{"", false},
		// Only unpadded digit runs count as numbers.
		{"  true  ", false}, {" 1", false},
		{"-3", false}, {"-3.5", false}, {"+1", false},
		{"0.5", false}, {"1e5", false}, {"0x1", false},
		{"inf", false}, {"nan", false},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			if got := ToBoolean(tt.in); got != tt.want {
				t.Errorf("ToBoolean(%q) = %v, want %v", tt.in, got, tt.want)
			}
		})
	}
}
