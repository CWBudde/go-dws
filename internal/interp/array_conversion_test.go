package interp

import (
	"os"
	"path/filepath"
	"testing"
)

func TestArrayConversions(t *testing.T) {
	for _, name := range []string{"dynamic_array_assign", "array_map"} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join("..", "..", "testdata", "fixtures", "ArrayPass", name)
			source, err := os.ReadFile(path + ".pas")
			if err != nil {
				t.Fatal(err)
			}
			want, err := os.ReadFile(path + ".txt")
			if err != nil {
				t.Fatal(err)
			}
			if got := runHelperScript(t, string(source)); got != string(want) {
				t.Errorf("got %q, want %q", got, want)
			}
		})
	}
	t.Run("float square callback", func(t *testing.T) {
		const source = `var a : array of Float := [1.5, 2.5];
var b := a.Map(Sqr);
PrintLn(b[0], ',', b[1]);`
		if got := runHelperScript(t, source); got != "2.25,6.25\n" {
			t.Errorf("got %q", got)
		}
	})
	t.Run("sparse enum round trip", func(t *testing.T) {
		const source = `type E = (Red=2, Blue=7);
type Shade = E;
var colors : array of Shade;
colors := [7, 2];
var codes : array of Integer;
codes := [colors[0], colors[1]];
PrintLn(colors[0].Name, ':', codes[0]+codes[1]);`
		if got := runHelperScript(t, source); got != "Blue:9\n" {
			t.Errorf("got %q", got)
		}
	})
}
