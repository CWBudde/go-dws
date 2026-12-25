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
		{"-3.5", true},
		{"0", false},
		{"0.0", false},
		{"false", false},
		{"b", false},
		{"", false},
		{"  true  ", true},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			if got := ToBoolean(tt.in); got != tt.want {
				t.Errorf("ToBoolean(%q) = %v, want %v", tt.in, got, tt.want)
			}
		})
	}
}
