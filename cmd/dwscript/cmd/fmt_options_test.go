package cmd

import (
	"testing"

	"github.com/cwbudde/go-dws/pkg/printer"
	"github.com/spf13/cobra"
)

func TestUpstreamIndentOptions(t *testing.T) {
	for _, tt := range []struct {
		name   string
		args   []string
		spaces bool
		width  int
	}{
		{"default", nil, false, 3},
		{"explicit width", []string{"--indent=2"}, true, 2},
		{"tabs win", []string{"--indent=4", "--tabs"}, false, 4},
		{"order independent", []string{"--tabs", "--indent=4"}, false, 4},
		{"disable tabs", []string{"--tabs=false"}, true, 3},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cmd := &cobra.Command{}
			addIndentFlags(cmd)
			if err := cmd.ParseFlags(tt.args); err != nil {
				t.Fatal(err)
			}
			opts, err := formatOptions(cmd, printer.StyleUpstream)
			if err != nil || opts.Style != printer.StyleUpstream || opts.UseSpaces != tt.spaces || opts.IndentWidth != tt.width {
				t.Fatalf("got %+v, %v, want upstream with UseSpaces=%v, IndentWidth=%d", opts, err, tt.spaces, tt.width)
			}
		})
	}
}
