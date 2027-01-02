package hosttest

import (
	"testing"

	"github.com/cwbudde/go-dws/pkg/dwscript/tabular"
)

func runTabular(d driver) result {
	e, err := offline([]string{"System.Data.Tabular"})
	if err != nil {
		return result{d.name, unavailable, err.Error()}
	}
	if err := tabular.Register(e); err != nil {
		return result{d.name, unavailable, err.Error()}
	}
	return execute(d, e)
}

func TestTabularDriver(t *testing.T) {
	t.Run("control", func(t *testing.T) {
		d := driver{source: `var v := new Float[3];
           for var i:=0 to v.High do v[i]:=i+1;
           PrintLn(JSON.Stringify(v));`, want: "[1,2,3]\n"}
		if got := runTabular(d); got.state != matched {
			t.Fatalf("%s: %s", got.state, got.detail)
		}
	})
	t.Run("newcolumns_compute", func(t *testing.T) {
		d := fixture(t, "TabularLib/newcolumns_compute")
		if d.want != "333333000\n" {
			t.Fatalf("expected sum: got %q", d.want)
		}
		if got := runTabular(d); got.state != matched {
			t.Fatalf("%s: %s", got.state, got.detail)
		}
	})
}

func TestTabularCleanCompilation(t *testing.T) {
	d := driver{name: "TabularLib/warning", setup: "UdwsTabularTests.pas", source: "var a:=1; PrintLn(--a);", want: "1\n"}
	if got := runTabular(d); got.state != mismatch {
		t.Fatalf("ignored compiler warning: %+v", got)
	}
}
