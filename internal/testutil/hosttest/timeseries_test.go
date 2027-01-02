package hosttest

import (
	"testing"

	"github.com/cwbudde/go-dws/pkg/dwscript/timeseries"
)

func runTimeSeries(d driver) result {
	e, err := offline([]string{"System.Data.TimeSeries"})
	if err != nil {
		return result{d.name, unavailable, err.Error()}
	}
	if err := timeseries.Register(e); err != nil {
		return result{d.name, unavailable, err.Error()}
	}
	return execute(d, e)
}

func TestTimeSeriesDrivers(t *testing.T) {
	t.Run("control", func(t *testing.T) {
		d := driver{source: `var times: array of Integer := [1,5,10];
            times.Add(12); PrintLn(JSON.Stringify(times));`, want: "[1,5,10,12]\n"}
		if got := runTimeSeries(d); got.state != matched {
			t.Fatalf("%s: %s", got.state, got.detail)
		}
	})
	for _, name := range []string{"basic_unnamed", "next", "nans", "ranges", "rounding"} {
		t.Run(name, func(t *testing.T) {
			if got := runTimeSeries(fixture(t, "TimeSeriesLib/"+name)); got.state != matched {
				t.Fatalf("%s: %s", got.state, got.detail)
			}
		})
	}
}

// UdwsTimeSeriesTests checks compiler messages before either execution.
func TestTimeSeriesCleanCompilation(t *testing.T) {
	d := driver{name: "TimeSeriesLib/warning", setup: "UdwsTimeSeriesTests.pas", source: "var a:=1; PrintLn(--a);", want: "1\n"}
	if got := runTimeSeries(d); got.state != mismatch {
		t.Fatalf("ignored compiler warning: %+v", got)
	}
}
