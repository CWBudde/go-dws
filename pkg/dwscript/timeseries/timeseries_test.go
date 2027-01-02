package timeseries_test

import (
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/pkg/dwscript"
	"github.com/cwbudde/go-dws/pkg/dwscript/timeseries"
)

func engine(t *testing.T) *dwscript.Engine {
	t.Helper()
	e, err := dwscript.New(dwscript.WithOutput(nil), dwscript.WithCapabilities(dwscript.Capabilities{
		HostUnits: []string{"System.Data.TimeSeries"},
	}))
	if err != nil {
		t.Fatal(err)
	}
	if err := timeseries.Register(e); err != nil {
		t.Fatal(err)
	}
	return e
}

const setup = `uses System.Data.TimeSeries;
var ts := TimeSeries.Create;
var times : array of Integer;
var values : array of Float;
`

func check(t *testing.T, body, want string) {
	t.Helper()
	r, err := engine(t).Eval(setup + body)
	if err != nil || r == nil || !r.Success || r.Output != want {
		t.Fatalf("got %+v, %v, want %q", r, err, want)
	}
}

func TestTimeSeriesEmpty(t *testing.T) {
	check(t, `PrintLn(ts.SequenceCount);
        PrintLn(ts.AddSequence('', 0));
        PrintLn(IsNaN(ts.GetSample('',0)));
        var t := 7;
        PrintLn(ts.NextTimeStamp(t));
        PrintLn(t);
        PrintLn(ts.ExtractSamples('',-10,10,times,values,[]));
        PrintLn(times.Length+values.Length);`, "0\n0\nTrue\nFalse\n7\n0\n0\n")
}

func TestTimeSeriesDuplicateTime(t *testing.T) {
	check(t, `PrintLn(ts.AddSequence('A',1));
        PrintLn(ts.AddSequence('a',1));
        PrintLn(ts.AddSequence('A',0));
        PrintLn(ts.SequenceCount);
        ts.StoreSample('A',9,8);
        ts.StoreSample('a',9,3);
        ts.StoreSample('A',-5,1.5);
        ts.StoreSample('A',9,2.5);
        PrintLn(ts.GetSample('A',9));
        PrintLn(ts.GetSample('a',9));
        PrintLn(IsNaN(ts.GetSample('A',0)));
        PrintLn(ts.ExtractSamples('A',-5,9,times,values,[]));
        PrintLn(JSON.Stringify(times));
        PrintLn(JSON.Stringify(values));`, "0\n1\n2\n3\n2.5\n3\nTrue\n2\n[-5,9]\n[1.5,2.5]\n")
}

func TestTimeSeriesExtractAppends(t *testing.T) {
	check(t, `ts.AddSequence('s',0);
        ts.StoreSample('s',0,1);
        ts.StoreSample('s',10,3);
        ts.StoreSample('s',5,2);
        times.Add(-1);
        values.Add(-2,-3);
        var alias := times;
        var options: TimeSeriesExtractionOptions := [tseoIgnoreNulls];
        PrintLn(ts.ExtractSamples('s',5,5,times,values,options));
        PrintLn(ts.ExtractSamples('s',6,9,times,values,[]));
        PrintLn(ts.ExtractSamples('s',5,0,times,values,[]));
        PrintLn(ts.ExtractSamples('s',0,4,times,values,[]));
        PrintLn(JSON.Stringify(alias));
        PrintLn(JSON.Stringify(values));`, "1\n0\n0\n1\n[-1,5,0]\n[-2,-3,2,1]\n")
}

func TestTimeSeriesNextWritesCaller(t *testing.T) {
	check(t, `ts.AddSequence('one',0);
        ts.AddSequence('two',0);
        ts.StoreSample('one',10,2);
        ts.StoreSample('two',-4,1);
        ts.StoreSample('two',10,3);
        times.Add(-5,1);
        var i := 0;
        function Idx : Integer;
        begin Result := i; Inc(i); end;
        PrintLn(ts.NextTimeStamp(times[Idx()]));
        PrintLn(i);
        PrintLn(ts.NextTimeStamp(times[1]));
        PrintLn(JSON.Stringify(times));
        PrintLn(ts.NextTimeStamp(times[0]));
        PrintLn(ts.NextTimeStamp(times[0]));
        PrintLn(JSON.Stringify(times));`, "True\n1\nFalse\n[-4,1]\nTrue\nFalse\n[10,1]\n")
}

func TestTimeSeriesUnknownName(t *testing.T) {
	for _, body := range []string{
		"ts.StoreSample('test',1,1);",
		"Print(ts.GetSample('test',1));",
		"Print(ts.ExtractSamples('test',0,2,times,values,[]));",
	} {
		r, err := engine(t).Eval(setup + `ts.AddSequence('Test',0);` + body)
		if err == nil || !strings.Contains(err.Error(), `Unknown sequence "test"`) || r != nil && r.Output != "" {
			t.Errorf("%s: got %+v, %v", body, r, err)
		}
	}
}

// The first access to a timestamp prepares every column up to that
// sequence. Later empty columns still have no rows.
func TestTimeSeriesSharedTimestamps(t *testing.T) {
	check(t, `ts.AddSequence('a',0);
        ts.AddSequence('b',0);
        ts.AddSequence('c',0);
        ts.StoreSample('b',1,5);
        PrintLn(ts.ExtractSamples('a',1,1,times,values,[]));
        PrintLn(ts.ExtractSamples('c',1,1,times,values,[]));
        PrintLn(IsNaN(ts.GetSample('c',1)));
        PrintLn(ts.ExtractSamples('c',1,1,times,values,[]));
        PrintLn(JSON.Stringify(times));
        PrintLn(JSON.Stringify(values));`, "1\n0\nTrue\n1\n[1,1]\n[null,null]\n")
}

func TestTimeSeriesFailedReadKeepsOutput(t *testing.T) {
	check(t, `ts.AddSequence('a',0);
        ts.StoreSample('a',3,5);
        times.Add(-1);
        values.Add(1);
        try
           ts.ExtractSamples('missing',0,10,times,values,[]);
        except
           on E: EHost do PrintLn(E.Message);
        end;
        PrintLn(ts.ExtractSamples('a',0,10,times,values,[]));
        PrintLn(JSON.Stringify(times));
        PrintLn(JSON.Stringify(values));`, "Unknown sequence \"missing\"\n1\n[-1,3]\n[1,5]\n")
}

func TestTimeSeriesCheckedArguments(t *testing.T) {
	e := engine(t)
	for _, body := range []string{
		"ts.NextTimeStamp(0);",
		"ts.ExtractSamples('s',0,1,values,times,[]);",
		"Print(ReadSample(ts,'s',1));",
		"TimeSeries.Connect('shared');",
	} {
		if _, err := e.Compile(setup + body); err == nil {
			t.Errorf("compiled %s", body)
		}
	}
}
