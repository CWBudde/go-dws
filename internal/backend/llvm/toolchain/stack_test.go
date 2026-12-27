package toolchain

import (
	"strings"
	"testing"
)

func TestNativeStackFrames(t *testing.T) {
	for _, tc := range []struct {
		name, report string
		n            int
		good         bool
	}{
		{"zero", "program.ll:main\t0\tstatic\n", 1, true},
		{"maximum", "program.ll:main\t262144\tstatic\nprogram.ll:fn\t4096\tstatic\n", 2, true},
		{"too large", "program.ll:huge\t262145\tstatic\n", 1, false},
		{"variable", "program.ll:vla\t32\tdynamic\n", 1, false},
		{"incomplete", "program.ll:main\t0\tstatic\n", 2, false},
		{"invalid", "program.ll:main\t-1\tstatic\n", 1, false},
		{"malformed", "program.ll:main\t0\n", 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := checkFrames(strings.NewReader(tc.report), tc.n)
			if (err == nil) != tc.good {
				t.Fatalf("expected valid=%v, got %v", tc.good, err)
			}
		})
	}
}
