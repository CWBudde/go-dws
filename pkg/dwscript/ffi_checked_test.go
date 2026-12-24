package dwscript

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTypedHostDefaultEngine(t *testing.T) {
	engine, err := New()
	if err != nil {
		t.Fatal(err)
	}
	engine.SetOutput(nil)
	calls := 0
	if err := engine.RegisterFunction("HostFn", func() int64 { calls++; return 123 }); err != nil {
		t.Fatal(err)
	}
	if err := engine.RegisterFunction("HOSTFN", func(s string) string { return s }); err == nil {
		t.Fatal("case-only duplicate was accepted")
	}
	program, err := engine.Compile("PrintLn(hOStFn());")
	if err != nil || calls != 0 {
		t.Fatalf("Compile error %v, calls %d", err, calls)
	}
	result, err := engine.Run(program)
	if err != nil || !result.Success || result.Output != "123\n" || calls != 1 {
		t.Fatalf("Run = %+v, %v, calls %d", result, err, calls)
	}
}

func TestTypedHostParameterlessCalls(t *testing.T) {
	for _, tc := range []struct {
		name, source, output, compileErr string
		hostCalls, applyCalls            int
	}{
		{"script calls", `function ScriptFn: Integer; begin Result:=42; end;
			PrintLn(ScriptFn); PrintLn(ScriptFn());`, "42\n42\n", "", 0, 0},
		{"host call", `PrintLn(HostFn());`, "42\n", "", 1, 0},
		{"bare host", `PrintLn(HostFn);`, "", `Unknown name "HostFn"`, 0, 0},
		{"script shadows host", `function hOSTfn: Integer; begin Result:=7; end;
			PrintLn(HostFn); PrintLn(HostFn());`, "7\n7\n", "", 0, 0},
		{"variable shadows host", `var hOSTfn:=7; PrintLn(HostFn);`, "7\n", "", 0, 0},
		{"variable is not callable", `var hOSTfn:=HostFn(); PrintLn(HostFn());`, "", "is not a function", 0, 0},
		{"script wrapper reference", `function Wrap: Integer; begin Result:=HostFn(); end;
			PrintLn(HostApply(@Wrap));`, "42\n", "", 1, 1},
		{"host reference", `PrintLn(HostApply(@HostFn));`, "", `Unknown name "HostFn"`, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			hostCalls, applyCalls := 0, 0
			engine := typedHostEngine(t, map[string]any{
				"HostFn":    func() int64 { hostCalls++; return 42 },
				"HostApply": func(f func() int64) int64 { applyCalls++; return f() },
			})
			result, err := engine.Eval(tc.source)
			if tc.compileErr != "" {
				if _, ok := err.(*CompileError); !ok || !strings.Contains(err.Error(), tc.compileErr) {
					t.Errorf("want compile error containing %q, got %v", tc.compileErr, err)
				}
			} else if err != nil || !result.Success || result.Output != tc.output {
				t.Errorf("Eval = %+v, %v, want %q", result, err, tc.output)
			}
			if hostCalls != tc.hostCalls || applyCalls != tc.applyCalls {
				t.Errorf("HostFn and HostApply calls = %d, %d, want %d, %d", hostCalls, applyCalls, tc.hostCalls, tc.applyCalls)
			}
		})
	}
}

func TestTypedHostCalls(t *testing.T) {
	engine, err := New(WithOutput(nil))
	if err != nil {
		t.Fatal(err)
	}
	counter := &Counter{}
	if err := engine.RegisterMethod("HostAdd", counter, "Add"); err != nil {
		t.Fatal(err)
	}
	if err := engine.RegisterMethod("HostValue", counter, "GetValue"); err != nil {
		t.Fatal(err)
	}
	for name, fn := range map[string]any{
		"SetHost": func(v *float64, x float64) error { *v = x; return nil },
		"HostSum": func(n int64, items ...int64) (int64, error) {
			for _, i := range items {
				n += i
			}
			return n, nil
		},
		"HostArray":  func(items [][]int64) []int64 { return items[1] },
		"HostApply":  func(f func(int64) int64) int64 { return f(21) },
		"HostScores": func() map[string]int64 { return map[string]int64{"math": 42} },
		"ReadFloat":  func(scores map[string]float64) float64 { return scores["math"] },
		"ReadNested": func(scores map[string]map[string]int64) int64 { return scores["sub"]["math"] },
		"ReadBatch":  func(scores []map[string]int64) int64 { return scores[0]["math"] },
		"HostScale":  func(score *int64) { *score *= 2 },
		"HostRun": func(callbacks ...func(int64) int64) int64 {
			var n int64 = 21
			for _, f := range callbacks {
				n = f(n)
			}
			return n
		},
		"HostRead": func(scores map[string]int64) int64 { return scores["math"] },
		"Abs":      func(s string) string { return s + "!" },
		"Inc":      func(s string) { t.Fatalf("host Inc called with %q", s) },
	} {
		if err := engine.RegisterFunction(name, fn); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct{ name, source, want string }{
		{"method", `hOStAdd(5); PrintLn(HOSTVALUE());`, "5\n"},
		{"array slot and value widening", `var a: array of Float := [1.5]; var n:=42; setHOST(a[0],n); PrintLn(a[0]);`, "42\n"},
		{"variadic", `PrintLn(HostSum(3)); PrintLn(HostSum(10,11,21));`, "3\n42\n"},
		{"arrays", `var a := HostArray([[],[42]]); PrintLn(a[0]);`, "42\n"},
		{"lambda", `PrintLn(HostApply(lambda(x: Integer): Integer begin Result:=x*2; end));`, "42\n"},
		{"function pointer", `function Twice(x: Integer): Integer; begin Result:=x*2; end; PrintLn(HostApply(@Twice));`, "42\n"},
		{"map", `var scores := HostScores(); PrintLn(scores.math+1); PrintLn(HostRead(scores));`, "43\n42\n"},
		{"map value widening", `var s:=HostScores(); PrintLn(ReadFloat(s)); PrintLn(ReadFloat((math:5))); PrintLn(HostRead(s));`, "42\n5\n42\n"},
		{"nested map", `PrintLn(ReadNested((sub:(math:42))));`, "42\n"},
		{"array of maps", `PrintLn(ReadBatch([(math:42)]));`, "42\n"},
		{"array of returned maps", `PrintLn(ReadBatch([HostScores()]));`, "42\n"},
		{"array of records", `type S=record math:Integer;end; var score:S:=(math:42);PrintLn(ReadBatch([score]));`, "42\n"},
		{"map reassignment", `var s:=HostScores(); s:=(math:41); PrintLn(s.math);`, "41\n"},
		{"map field reference", `var s:=HostScores(); HostScale(s.math); PrintLn(s.math);`, "84\n"},
		{"variadic callbacks", `function Twice(x:Integer):Integer; begin Result:=x*2; end; PrintLn(HostRun()); PrintLn(HostRun(@Twice,@Twice));`, "21\n84\n"},
		{"record", `type TScore = record math: Integer; end; var s:TScore := (math:42); PrintLn(HostRead(s));`, "42\n"},
		{"record literal", `PrintLn(HostRead((math:42)));`, "42\n"},
		{"script wins", `function HostSum(s:String):String; begin Result:=s; end; PrintLn(HostSum('script'));`, "script\n"},
		{"special builtin wins", `var n:=41; Inc(n); PrintLn(n);`, "42\n"},
		{"host wins over builtin", `PrintLn(Abs('host'));`, "host!\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result, err := engine.Eval(tc.source)
			if err != nil || !result.Success || result.Output != tc.want {
				t.Fatalf("Eval = %+v, %v, want %q", result, err, tc.want)
			}
		})
	}
}

func TestTypedHostInvalidCalls(t *testing.T) {
	engine, err := New(WithOutput(nil))
	if err != nil {
		t.Fatal(err)
	}
	called := false
	counter := &Counter{}
	if err := engine.RegisterMethod("HostAdd", counter, "Add"); err != nil {
		t.Fatal(err)
	}
	for name, fn := range map[string]any{
		"HostFn":     func() int64 { called = true; return 123 },
		"HostWrite":  func(x *float64) error { called = true; *x = 99; return nil },
		"HostSum":    func(x int64, _ ...int64) (int64, error) { called = true; return x, nil },
		"HostArray":  func(a []int64) []int64 { called = true; return a },
		"HostApply":  func(func(int64) int64) { called = true },
		"HostScores": func() map[string]int64 { called = true; return nil },
		"HostRead":   func(map[string]string) { called = true },
	} {
		if err := engine.RegisterFunction(name, fn); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct{ name, source, want string }{
		{"extra", `HostFn(1);`, "No arguments expected"},
		{"missing", `HostAdd();`, "More arguments expected"},
		{"method", `HostAdd('bad');`, "Argument"},
		{"too many", `HostAdd(1,2);`, "Too many arguments"},
		{"result", `var s: String := HostFn();`, "Integer"},
		{"procedure", `var i: Integer := HostAdd(1);`, "no return type"},
		{"error procedure", `var f:=1.0; PrintLn(HostWrite(f));`, "expects type"},
		{"widened storage", `var i:=1; HostWrite(i);`, "Var-parameter"},
		{"constant", `const f=2.5; HostWrite(f);`, "Var-parameter"},
		{"temporary", `HostWrite(1.0);`, "Var-parameter"},
		{"variant", `var v: Variant := 1.0; HostWrite(v);`, "Var-parameter"},
		{"variadic fixed", `HostSum();`, "More arguments expected"},
		{"variadic tail", `HostSum(1,2,3,'bad');`, "Argument"},
		{"variadic result", `var b:Boolean := HostSum(1);`, "Integer"},
		{"array element", `HostArray(['bad']);`, "Integer"},
		{"array result", `var s: String := HostArray([1])[0];`, "Integer"},
		{"callback parameter", `HostApply(lambda(x:String):Integer begin Result:=1; end);`, "requires Integer"},
		{"callback result", `HostApply(lambda(x:Integer):String begin Result:='bad'; end);`, "expected return type Integer"},
		{"callback pointer", `function Wrong(n:String):Integer; begin Result:=1; end; HostApply(@Wrong);`, "More arguments expected"},
		{"map member", `var s:String := HostScores().math;`, "Integer"},
		{"map argument", `HostRead(HostScores());`, "Argument"},
		{"record argument", `type TScore = record math:Integer; end; var s:TScore; HostRead(s);`, "Argument"},
		{"record literal", `HostRead((math:1));`, "String"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := engine.Eval(tc.source)
			if _, ok := err.(*CompileError); !ok || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("want compile error containing %q, got %v", tc.want, err)
			}
			if err != nil && strings.Contains(err.Error(), "at 0:0") {
				t.Errorf("missing position: %v", err)
			}
			if called || counter.value != 0 {
				t.Fatal("invalid call reached Go")
			}
		})
	}
}

func TestTypedHostUnit(t *testing.T) {
	dir := t.TempDir()
	const unit = `unit U; interface function Answer: Integer; implementation function Answer: Integer; begin Result:=hostfn(); end; end.`
	if err := os.WriteFile(filepath.Join(dir, "U.dws"), []byte(unit), 0600); err != nil {
		t.Fatal(err)
	}
	engine, err := New(WithUnitSearchPaths(dir), WithOutput(nil))
	if err != nil {
		t.Fatal(err)
	}
	if err := engine.RegisterFunction("HostFn", func() int64 { return 123 }); err != nil {
		t.Fatal(err)
	}
	const script = "uses U; PrintLn(U.Answer());"
	result, err := engine.Eval(script)
	if err != nil || !result.Success || result.Output != "123\n" {
		t.Fatalf("Eval = %+v, %v", result, err)
	}
	invalid := strings.Replace(unit, "hostfn()", "hostfn(1)", 1)
	if err := os.WriteFile(filepath.Join(dir, "U.dws"), []byte(invalid), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := engine.Compile(script); err == nil || !strings.Contains(err.Error(), "No arguments expected") {
		t.Fatalf("expected unit host arity error, got %v", err)
	}
}

func TestTypedHostMissingMapKey(t *testing.T) {
	engine, err := New(WithOutput(nil))
	if err != nil {
		t.Fatal(err)
	}
	if err := engine.RegisterFunction("HostScores", func() map[string]int64 { return map[string]int64{"math": 42} }); err != nil {
		t.Fatal(err)
	}
	program, err := engine.Compile("PrintLn(HostScores().missing);")
	if err != nil {
		t.Fatal(err)
	}
	_, err = engine.Run(program)
	if _, ok := err.(*RuntimeError); !ok || !strings.Contains(err.Error(), "missing") {
		t.Fatalf("expected runtime error naming missing key, got %v", err)
	}
}

func TestTypedHostBindingMismatch(t *testing.T) {
	for _, tc := range []struct {
		compiled, running any
		name, source      string
	}{
		{name: "missing", source: "HostFn();", compiled: func() {}, running: nil},
		{name: "return", source: "PrintLn(HostFn());", compiled: func() int64 { return 123 }, running: func() string { return "wrong" }},
		{name: "argument", source: "HostFn(1);", compiled: func(int64) {}, running: func(float64) {}},
		{name: "value to var", source: "var i:=1; HostFn(i);", compiled: func(int64) {}, running: func(*int64) {}},
		{name: "var to value", source: "var i:=1; HostFn(i);", compiled: func(*int64) {}, running: func(int64) {}},
		{name: "variadic", source: "HostFn(1,2);", compiled: func(...int64) {}, running: func([]int64) {}},
		{name: "callback", source: "HostFn(lambda(x:Integer): Integer begin Result:=x; end);", compiled: func(func(int64) int64) {}, running: func(func(int64) string) {}},
		{name: "map", source: "PrintLn(HostFn().x);", compiled: func() map[string]int64 { return nil }, running: func() map[string]string { return nil }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var output bytes.Buffer
			calls := 0
			before := func() { calls++ }
			compiler := typedHostEngine(t, map[string]any{"BeforeRun": before, "HostFn": tc.compiled})
			program, err := compiler.Compile("PrintLn('before'); BeforeRun(); " + tc.source)
			if err != nil {
				t.Fatal(err)
			}
			runner := typedHostEngine(t, map[string]any{"BeforeRun": before})
			if tc.running != nil {
				if err := runner.RegisterFunction("HOSTFN", tc.running); err != nil {
					t.Fatal(err)
				}
			}
			runner.SetOutput(&output)
			_, err = runner.Run(program)
			if err == nil || !strings.Contains(err.Error(), "HostFn") || calls != 0 || output.Len() != 0 {
				t.Fatalf("Run error %v, calls %d, output %q", err, calls, output.String())
			}
		})
	}
}

func typedHostEngine(t *testing.T, functions map[string]any, opts ...Option) *Engine {
	t.Helper()
	engine, err := New(append(opts, WithOutput(nil))...)
	if err != nil {
		t.Fatal(err)
	}
	for name, fn := range functions {
		if err := engine.RegisterFunction(name, fn); err != nil {
			t.Fatal(err)
		}
	}
	return engine
}

func TestTypedHostCompatibleBindings(t *testing.T) {
	compiler := typedHostEngine(t, map[string]any{
		"HostFn": func() int64 { return 123 }, "Unused": func(int64) {},
		"LocalFn": func(int64) {}, "Inc": func(string) {},
	})
	program, err := compiler.Compile(`function LocalFn:String; begin Result:='local'; end;
 var n:=hostfn(); Inc(n); PrintLn(n); PrintLn(LocalFn());`)
	if err != nil {
		t.Fatal(err)
	}
	runner := typedHostEngine(t, map[string]any{
		"HOSTFN": func() int64 { return 41 }, "Unrelated": func() {},
		"LocalFn": func() {}, "Inc": func() {},
	})
	result, err := runner.Run(program)
	if err != nil || !result.Success || result.Output != "42\nlocal\n" {
		t.Fatalf("Run = %+v, %v", result, err)
	}
}

func TestTypedHostLateRegistration(t *testing.T) {
	for _, checked := range []bool{true, false} {
		calls := 0
		engine := typedHostEngine(t, nil, WithTypeCheck(checked))
		program, err := engine.Compile("PrintLn(Abs(-42));")
		if err != nil {
			t.Fatal(err)
		}
		if err := engine.RegisterFunction("ABS", func(int64) string { calls++; return "late" }); err != nil {
			t.Fatal(err)
		}
		result, err := engine.Run(program)
		if checked {
			if err == nil || !strings.Contains(err.Error(), "Abs") || calls != 0 {
				t.Errorf("checked Run = %+v, %v, calls %d", result, err, calls)
			}
		} else if err != nil || !result.Success || result.Output != "late\n" || calls != 1 {
			t.Errorf("unchecked Run = %+v, %v, calls %d", result, err, calls)
		}
	}
}

func TestTypedHostUnitBindings(t *testing.T) {
	dir := t.TempDir()
	const unit = `unit U; interface function Answer: Integer;
 implementation function Answer: Integer; begin Result:=HostFn(); end;
 initialization PrintLn('init'); HostInit(); end.`
	if err := os.WriteFile(filepath.Join(dir, "U.dws"), []byte(unit), 0600); err != nil {
		t.Fatal(err)
	}
	calls := 0
	initFn := func() { calls++ }
	answer := func() int64 { calls++; return 42 }
	compiler := typedHostEngine(t, map[string]any{"HostInit": initFn, "HostFn": answer}, WithUnitSearchPaths(dir))
	program, err := compiler.Compile("uses U; PrintLn(U.Answer());")
	if err != nil {
		t.Fatal(err)
	}
	for name, fn := range map[string]any{"HostFn": answer, "HostInit": initFn} {
		runner := typedHostEngine(t, map[string]any{name: fn})
		var output bytes.Buffer
		runner.SetOutput(&output)
		_, err := runner.Run(program)
		if err == nil || calls != 0 || output.Len() != 0 {
			t.Errorf("with only %s, error %v, calls %d, output %q", name, err, calls, output.String())
		}
	}
}

func TestTypedHostCastBinding(t *testing.T) {
	const prefix = "type Special=(A,B); HostProc(); "
	calls := 0
	before := func() { calls++ }
	compiler := typedHostEngine(t, map[string]any{"HostProc": before})
	cast, err := compiler.Compile(prefix + "PrintLn(Ord(Special(1)));")
	if err != nil {
		t.Fatal(err)
	}
	result, err := compiler.Run(cast)
	if err != nil || !result.Success || result.Output != "1\n" || calls != 1 {
		t.Fatalf("cast Run = %+v, %v, calls %d", result, err, calls)
	}
	calls = 0
	runner := typedHostEngine(t, map[string]any{
		"HostProc": before,
		"SPECIAL":  func(int64) string { calls++; return "host" },
	})
	if _, err := runner.Run(cast); err == nil || !strings.Contains(err.Error(), "Special") || calls != 0 {
		t.Fatalf("late cast shadow error %v, calls %d", err, calls)
	}
	if _, err := runner.Compile(prefix + "var n:Special:=Special(1);"); err == nil || calls != 0 {
		t.Fatalf("registered host result ignored, error %v, calls %d", err, calls)
	}
	result, err = runner.Eval(prefix + "var text:String:=Special(1); PrintLn(text);")
	if err != nil || !result.Success || result.Output != "host\n" || calls != 2 {
		t.Fatalf("registered host = %+v, %v, calls %d", result, err, calls)
	}
}

func TestTypedHostImplicitRecordMethod(t *testing.T) {
	const source = `type Rec=record
        function Special(n:Integer):Integer;begin Result:=n+1;end;
        function Test:Integer;begin Result:=Special(1);end;
    end; var r:Rec; HostProc(); PrintLn(r.Test());`
	calls := 0
	before := func() { calls++ }
	compiler := typedHostEngine(t, map[string]any{"HostProc": before})
	runner := typedHostEngine(t, map[string]any{"HostProc": before, "SPECIAL": func(int64) string { t.Fatal("host shadowed record method"); return "wrong" }})
	for _, engine := range []*Engine{compiler, runner} {
		program, err := engine.Compile(source)
		if err != nil {
			t.Fatal(err)
		}
		calls = 0
		result, err := runner.Run(program)
		if err != nil || !result.Success || result.Output != "2\n" || calls != 1 {
			t.Fatalf("Run = %+v, %v, calls %d", result, err, calls)
		}
	}
}
