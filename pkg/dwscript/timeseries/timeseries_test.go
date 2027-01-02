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

// Check the stored value before any packing. Both signs of a tie go
// to the even neighbor, including at a decimal place and at a decade.
func TestTimeSeriesPrecision(t *testing.T) {
	check(t, `ts.AddSequence('whole',0);
        ts.AddSequence('tenths',1);
        ts.AddSequence('tens',-1);
        ts.StoreSample('whole',1,-2.5);
        ts.StoreSample('whole',2,3.5);
        ts.StoreSample('tenths',1,1.25);
        ts.StoreSample('tenths',2,-1.75);
        ts.StoreSample('tens',1,25);
        ts.StoreSample('tens',2,-35);
        PrintLn(ts.GetSample('whole',1));
        PrintLn(ts.GetSample('whole',2));
        PrintLn(ts.GetSample('tenths',1));
        PrintLn(ts.GetSample('tenths',2));
        PrintLn(ts.GetSample('tens',1));
        PrintLn(ts.GetSample('tens',2));`, "-2\n4\n1.2\n-1.8\n20\n-40\n")
}

func TestTimeSeriesOptimizeEdits(t *testing.T) {
	check(t, `ts.Optimize;
        ts.AddSequence('x',2);
        ts.AddSequence('y',3);
        ts.StoreSample('x',12,0/0);
        ts.StoreSample('x',8,3.75);
        ts.StoreSample('x',0,1.125);
        ts.StoreSample('y',5,1.2345);
        procedure Dump;
        begin
           times.Clear; values.Clear;
           PrintLn(ts.ExtractSamples('x',0,12,times,values,[]));
           PrintLn(JSON.Stringify(times));
           PrintLn(JSON.Stringify(values));
           times.Clear; values.Clear;
           PrintLn(ts.ExtractSamples('x',0,12,times,values,[tseoIgnoreNulls]));
           PrintLn(JSON.Stringify(times));
           PrintLn(JSON.Stringify(values));
           PrintLn(IsNaN(ts.GetSample('x',5)));
           PrintLn(ts.GetSample('y',5));
        end;
        Dump;
        ts.Optimize;
        ts.Optimize;
        Dump;
        ts.StoreSample('x',8,0/0);
        ts.StoreSample('x',12,1.375);
        ts.StoreSample('x',2,0);
        ts.StoreSample('x',-5,10);
        ts.StoreSample('y',16,7);
        Dump;
        ts.Optimize;
        Dump;
        var t := 12;
        PrintLn(ts.NextTimeStamp(t));
        PrintLn(t);
        PrintLn(ts.GetSample('x',-5));`,
		strings.Repeat("4\n[0,5,8,12]\n[1.12,null,3.75,null]\n2\n[0,8]\n[1.12,3.75]\nTrue\n1.234\n", 2)+
			strings.Repeat("5\n[0,2,5,8,12]\n[1.12,0,null,null,1.38]\n3\n[0,2,12]\n[1.12,0,1.38]\nTrue\n1.234\n", 2)+"True\n16\n10\n")
}

func TestTimeSeriesOptimizeWideValues(t *testing.T) {
	check(t, `ts.AddSequence('wide',1);
        ts.StoreSample('wide',High(Integer),99999999999999.9);
        ts.StoreSample('wide',Low(Integer),-99999999999999.9);
        for var pass:=0 to 1 do begin
            times.Clear; values.Clear;
            PrintLn(ts.ExtractSamples('wide',Low(Integer),High(Integer),times,values,[]));
            PrintLn(JSON.Stringify(times));
            PrintLn(Round(values[0]*10));
            PrintLn(Round(values[1]*10));
            ts.Optimize;
        end;`, strings.Repeat("2\n[-9223372036854775808,9223372036854775807]\n-999999999999999\n999999999999999\n", 2))
}

// System.Math.RoundTo accepts powers of ten from -20 through 20.
// Reject invalid precision before a name or index is consumed.
func TestTimeSeriesDecimalBounds(t *testing.T) {
	check(t, `for var n in [-21,21,Low(Integer),High(Integer)] do begin
            try ts.AddSequence('bad',n);
            except on E:EHost do PrintLn('caught'); end;
        end;
        PrintLn(ts.AddSequence('hi',20));
        PrintLn(ts.AddSequence('lo',-20));
        ts.StoreSample('hi',1,1e-20);
        ts.StoreSample('lo',1,1.4e20);
        PrintLn(ts.GetSample('hi',1)=1e-20);
        PrintLn(ts.GetSample('lo',1)=1e20);`, strings.Repeat("caught\n", 4)+"0\n1\nTrue\nTrue\n")
}

// The requested step can be far smaller than the space between adjacent
// Floats. A scale and unscale in that case can turn a finite value into INF.
func TestTimeSeriesFiniteExtremes(t *testing.T) {
	check(t, `const big = 1.7976931348623157e308;
        for var n := -20 to 20 do begin
            var name := n.ToString;
            ts.AddSequence(name,n);
            ts.StoreSample(name,1,big);
            ts.StoreSample(name,2,-big);
        end;
        for var pass:=0 to 1 do begin
            for var n := -20 to 20 do begin
                var name:=n.ToString;
                if ts.GetSample(name,1) <> big then PrintLn(name);
                if ts.GetSample(name,2) <> -big then PrintLn(name);
            end;
            PrintLn(ts.SequenceCount);
            ts.Optimize;
        end;`, "41\n41\n")
}

func TestTimeSeriesFractionalPrecision(t *testing.T) {
	// The nearest Float to 1.245 is above the half, 2.675 is below.
	check(t, `ts.AddSequence('s',2);
        ts.StoreSample('s',1,1.245);
        ts.StoreSample('s',2,2.675);
        ts.StoreSample('s',3,-2.675);
        ts.Optimize;
        PrintLn(ts.ExtractSamples('s',1,3,times,values,[]));
        PrintLn(JSON.Stringify(values));`, "3\n[1.25,2.67,-2.67]\n")
}
