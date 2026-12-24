package dwscript

import (
	"errors"
	"fmt"
	"math"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func TestNarrowIntegerLimits(t *testing.T) {
	type Small int8
	type Short int16
	type Index int32
	type Units int64
	type Count int

	testNarrowLimits[int8](t, math.MinInt8, math.MaxInt8)
	testNarrowLimits[int16](t, math.MinInt16, math.MaxInt16)
	testNarrowLimits[int32](t, math.MinInt32, math.MaxInt32)
	testNarrowLimits[int64](t, math.MinInt64, math.MaxInt64)
	testNarrowLimits[int](t, math.MinInt, math.MaxInt)
	testNarrowLimits[Small](t, math.MinInt8, math.MaxInt8)
	testNarrowLimits[Short](t, math.MinInt16, math.MaxInt16)
	testNarrowLimits[Index](t, math.MinInt32, math.MaxInt32)
	testNarrowLimits[Units](t, math.MinInt64, math.MaxInt64)
	testNarrowLimits[Count](t, math.MinInt, math.MaxInt)
}

func testNarrowLimits[T ~int | ~int8 | ~int16 | ~int32 | ~int64](t *testing.T, lower, upper int64) {
	target := reflect.TypeFor[T]().String()
	for _, checked := range []bool{true, false} {
		t.Run(fmt.Sprintf("%s/checked=%t", target, checked), func(t *testing.T) {
			calls := 0
			engine := typedHostEngine(t, map[string]any{
				"CopyHost": func(dest *T, n T) T {
					calls++
					old := *dest
					*dest = n
					return old
				},
				"ReadHost": func(f func() (T, error)) (T, error) { return f() },
			}, WithTypeCheck(checked))

			for _, limit := range []int64{lower, upper} {
				value := strconv.FormatInt(limit, 10)
				if limit == math.MinInt64 {
					// The parser reads the magnitude before applying unary minus.
					value = "-9223372036854775807-1"
				}
				source := fmt.Sprintf(`
					function Boundary:Integer; begin Result:=%s; end;
					var n:=Boundary();
					PrintLn(CopyHost(n,0));
					PrintLn(CopyHost(n,Boundary()));
					PrintLn(n);
					PrintLn(ReadHost(@Boundary));`, value)
				want := fmt.Sprintf("%d\n0\n%d\n%d\n", limit, limit, limit)
				result, err := engine.Eval(source)
				if err != nil || !result.Success || result.Output != want {
					t.Fatalf("boundary %d: Eval = %+v, %v, want %q", limit, result, err, want)
				}
			}
			// TestNarrowIntegerLiterals covers values beyond the runtime range.
			if upper < math.MaxInt64 {
				checkNarrowOverflow(t, engine, target, lower-1)
				checkNarrowOverflow(t, engine, target, upper+1)
			}
			if calls != 4 {
				t.Errorf("CopyHost called %d times, want only the four valid calls", calls)
			}
		})
	}
}

func checkNarrowOverflow(t *testing.T, engine *Engine, target string, n int64) {
	t.Helper()
	value := strconv.FormatInt(n, 10)
	for _, source := range []string{
		"var n:=1; CopyHost(n," + value + ");",
		"var n:=" + value + "; CopyHost(n,1);",
		"function Bad:Integer; begin Result:=" + value + "; end; ReadHost(@Bad);",
	} {
		_, err := engine.Eval(source)
		if _, ok := err.(*RuntimeError); !ok || !strings.Contains(err.Error(), value) || !strings.Contains(err.Error(), target) {
			t.Errorf("%s: got %v, want conversion error for %s to %s", source, err, value, target)
		}
	}
}

func TestNarrowIntegerLiterals(t *testing.T) {
	engine := typedHostEngine(t, nil)
	for _, literal := range []string{"-9223372036854775809", "9223372036854775808"} {
		_, err := engine.Parse("PrintLn(" + literal + ");")
		if err == nil || !strings.Contains(err.Error(), "as integer") {
			t.Errorf("Parse(%s) = %v, want integer literal error", literal, err)
		}
	}
}

func TestNarrowCollectionsAndVariadics(t *testing.T) {
	type Small int8
	for _, checked := range []bool{true, false} {
		engine := typedHostEngine(t, map[string]any{
			"PackHost":  func(...Small) { t.Error("called with invalid variadic argument") },
			"BatchHost": func(map[string][]Small) { t.Error("called with invalid array element") },
		}, WithTypeCheck(checked))
		for _, tc := range []struct{ source, path string }{
			{"PackHost(1,128);", "variadic argument 1"},
			{`type TBatch=record items:array of Integer; end;
				var data:TBatch:=(items:[1,128]);
				BatchHost(data);`, "argument 0: record field items: array element 1"},
		} {
			_, err := engine.Eval(tc.source)
			if _, ok := err.(*RuntimeError); !ok || !strings.Contains(err.Error(), tc.path) || !strings.Contains(err.Error(), "128") {
				t.Errorf("checked=%t %s: got %v, want conversion error at %s", checked, tc.source, err, tc.path)
			}
		}
	}
}

func TestNarrowWriteback(t *testing.T) {
	engine := typedHostEngine(t, map[string]any{
		"SetHost": func(*int8, *int8) { t.Error("called with invalid pointer") },
		"WrapHost": func(a, b *int8, f func() (int8, error)) error {
			*a, *b = 3, 4
			v, err := f()
			if v != 0 || err == nil {
				t.Errorf("callback = %d, %v, want zero and a conversion error", v, err)
			}
			return fmt.Errorf("wrapped: %w", err)
		},
		"ReturnHost": func(a, b *int8, f func() (int8, error)) (int8, error) {
			*a, *b = 3, 4
			return f()
		},
		"PanicHost": func(a, b *int8, f func() int8) { *a, *b = 3, 4; f() },
		"HandleHost": func(a, b *int8, f func() (int8, error)) error {
			if _, err := f(); err != nil {
				*a, *b = 3, 4
			}
			return nil
		},
		"FailHost": func(a, b *int8) error { *a, *b = 3, 4; return errors.New("ordinary failure") },
	})
	for _, tc := range []struct{ call, message, want string }{
		{"SetHost(a,b)", "argument 1: pointer element", "1\n128\n2\n"},
		{"WrapHost(a,c,@Bad)", "wrapped: callback result", "1\n128\n2\n"},
		{"ReturnHost(a,c,@Bad)", "callback result", "1\n128\n2\n"},
		{"PanicHost(a,c,@Bad)", "callback result", "1\n128\n2\n"},
		{"HandleHost(a,c,@Bad)", "", "3\n128\n4\n"},
		{"FailHost(a,c)", "ordinary failure", "3\n128\n4\n"},
	} {
		t.Run(tc.call, func(t *testing.T) {
			source := `
				function Bad:Integer; begin Result:=128; end;
				var a:=1; var b:=128; var c:=2;
				try ` + tc.call + `; except on E:Exception do PrintLn(E.Message); end;
				PrintLn(a); PrintLn(b); PrintLn(c);`
			result, err := engine.Eval(source)
			if err != nil || !result.Success || !strings.HasSuffix(result.Output, tc.want) {
				t.Fatalf("Eval = %+v, %v, want final values %q", result, err, tc.want)
			}
			message := strings.TrimSuffix(result.Output, tc.want)
			if !strings.Contains(message, tc.message) || (tc.message == "" && message != "") {
				t.Errorf("exception output = %q, want %q", message, tc.message)
			}
		})
	}
}
