package dwscript

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func unitEngine(t *testing.T, opts ...Option) *Engine {
	t.Helper()
	e, err := New(append([]Option{WithOutput(nil)}, opts...)...)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func installUnit(t *testing.T, e *Engine, u HostUnit) {
	t.Helper()
	if err := e.RegisterUnit(u); err != nil {
		t.Fatalf("register %s: %v", u.Name, err)
	}
}

func hostOutput(t *testing.T, e *Engine, source, want string) {
	t.Helper()
	p, err := e.Compile(source)
	if err != nil {
		t.Fatalf("compile %q: %v", source, err)
	}
	for range 2 {
		r, err := e.Run(p)
		if err != nil || !r.Success || r.Output != want {
			t.Fatalf("run %q: %+v, %v, want %q", source, r, err, want)
		}
	}
}

func noHostCompile(t *testing.T, e *Engine, source string) {
	t.Helper()
	if p, err := e.Compile(source); err == nil || p != nil {
		t.Errorf("compiled %q", source)
	}
}

func unitGrants(names ...string) Option { return WithCapabilities(Capabilities{HostUnits: names}) }

func testMathUnit(implicit bool, offset int64) HostUnit {
	return HostUnit{Name: "My.Math", Implicit: implicit, Source: `unit My.Math;
 interface
 function Twice(n:Integer): Integer; external 'GoDouble';
 function Answer: Integer;
 implementation
 function Hidden: Integer; external;
 function Answer: Integer; begin Result:=Twice(Hidden()); end;
 end.`, Bindings: map[string]any{"goDouble": func(n int64) int64 { return n*2 + offset }, "HIDDEN": func() int64 { return 21 }}}
}

func TestRegisterHostUnit(t *testing.T) {
	for _, implicit := range []bool{false, true} {
		e := unitEngine(t, WithCapabilities(Capabilities{HostUnits: []string{"mY.matH"}, HostCalls: []string{"Ordinary"}}))
		if err := e.RegisterFunction("Ordinary", func() int64 { return 7 }); err != nil {
			t.Fatal(err)
		}
		hostOutput(t, e, "PrintLn(Ordinary());", "7\n")
		noHostCompile(t, e, "uses My.Math; PrintLn(Twice(2));")
		unit := testMathUnit(implicit, 0)
		installUnit(t, e, unit)
		clear(unit.Bindings)
		if implicit {
			hostOutput(t, e, "PrintLn(Answer);", "42\n")
		} else {
			noHostCompile(t, e, "PrintLn(Answer);")
		}
		hostOutput(t, e, "uses my.Math; PrintLn(TWICE(3)); PrintLn(Answer); PrintLn(Ordinary());", "6\n42\n7\n")
		for _, source := range []string{"Hidden();", "GoDouble(2);", "My.Math.Hidden();", "Twice();", "Twice('bad');"} {
			noHostCompile(t, e, "uses My.Math; "+source)
		}
	}
}

func TestHostUnitAtomicRegistration(t *testing.T) {
	for _, tc := range []struct {
		change func(*HostUnit)
		name   string
	}{
		{func(u *HostUnit) { u.Name = "" }, "empty"},
		{func(u *HostUnit) { u.Name = "My.Math; Print(1)" }, "invalid"},
		{func(u *HostUnit) { u.Name = "system"; u.Source = "unit System; end." }, "builtin"},
		{func(u *HostUnit) { u.Name = "Other" }, "wrong unit"},
		{func(u *HostUnit) { u.Bindings["Extra"] = func() {} }, "undeclared"},
		{func(u *HostUnit) { delete(u.Bindings, "HIDDEN") }, "missing"},
		{func(u *HostUnit) { u.Bindings["Hidden"] = func() int64 { return 5 } }, "duplicate"},
		{func(u *HostUnit) { u.Bindings["goDouble"] = func(int64) string { return "" } }, "type"},
		{func(u *HostUnit) { u.Bindings["goDouble"] = func(*int64) int64 { return 0 } }, "mode"},
		{func(u *HostUnit) { u.Bindings["HIDDEN"] = (func() int64)(nil) }, "nil"},
		{func(u *HostUnit) { u.Source = "unit My.Math; interface function Bad(; end." }, "syntax"},
		{func(u *HostUnit) { u.Source = strings.Replace(u.Source, "Twice(Hidden())", "Missing()", 1) }, "invalid body"},
		{func(u *HostUnit) { u.Source = strings.Replace(u.Source, "interface", "interface {$I unwanted.inc}", 1) }, "include"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := unitEngine(t, unitGrants("My.Math"))
			bad := testMathUnit(true, 1)
			tc.change(&bad)
			if err := e.RegisterUnit(bad); err == nil {
				t.Fatal("broken unit installed")
			}
			noHostCompile(t, e, "uses My.Math; Print(Answer);")
			noHostCompile(t, e, "GoDouble(3);")
			installUnit(t, e, testMathUnit(true, 0))
			dup := testMathUnit(true, 1)
			dup.Name = "MY.math"
			if err := e.RegisterUnit(dup); err == nil {
				t.Fatal("case-only duplicate installed")
			}
			hostOutput(t, e, "Print(Answer);", "42")
		})
	}
}

func TestHostUnitDependencies(t *testing.T) {
	e := unitEngine(t, unitGrants("FirstUnit", "NextUnit"))
	first := HostUnit{Name: "FirstUnit", Source: `unit FirstUnit; interface
 function Value: Integer; implementation function Value: Integer; external;
 initialization Print('A'); finalization Print('a'); end.`, Bindings: map[string]any{"Value": func() int64 { return 42 }}}
	next := HostUnit{Name: "NextUnit", Source: `unit NextUnit; interface
 function GetIt:Integer; implementation uses firstunit;
 function GetIt:Integer; begin Result:=Value; end;
 initialization Print('B'); finalization Print('b'); end.`}
	if err := e.RegisterUnit(next); err == nil {
		t.Fatal("installed before dependency")
	}
	installUnit(t, e, first)
	installUnit(t, e, next)
	noHostCompile(t, e, "uses NextUnit; Print(Value);")
	hostOutput(t, e, "uses NextUnit; Print(NextUnit.GetIt());", "AB42ba")
	hostOutput(t, e, "uses FirstUnit,NextUnit; Print(FirstUnit.Value);", "AB42ba")
}

func TestHostUnitExecutingEngine(t *testing.T) {
	e := unitEngine(t)
	installUnit(t, e, testMathUnit(false, 0))
	p, err := e.Compile("uses My.Math; Print('before'); Print(Answer);")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name                    string
		want                    string
		install, grant, changed bool
	}{
		{"no installation", "not registered", false, true, false},
		{"not granted", "denied", true, false, false},
		{"other source", "incompatible", true, true, true},
		{"replacement", "", true, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			caps := Capabilities{HostCalls: []string{"GoDouble", "Hidden"}}
			if tc.grant {
				caps.HostUnits = []string{"My.Math"}
			}
			r := unitEngine(t, WithOutput(&buf), WithCapabilities(caps))
			if tc.install {
				u := testMathUnit(false, 5)
				if tc.changed {
					u.Source = strings.Replace(u.Source, "Twice(Hidden())", "Twice(1)", 1)
				}
				installUnit(t, r, u)
			}
			out, err := r.Run(p)
			if tc.want == "" {
				if err != nil || buf.String() != "before47" {
					t.Fatalf("replacement: %v %q", err, buf.String())
				}
			} else {
				var runtimeErr *RuntimeError
				if !errors.As(err, &runtimeErr) || !strings.Contains(err.Error(), tc.want) || out != nil || buf.Len() != 0 {
					t.Errorf("got %+v, %v %q", out, err, buf.String())
				}
			}
		})
	}
}

func TestHostUnitGrantSnapshot(t *testing.T) {
	for _, names := range [][]string{{""}, {"bad..unit"}, {" MyUnit"}, {"MyUnit."}, {"My.Math", "my.MATH"}} {
		if _, err := New(unitGrants(names...)); err == nil {
			t.Errorf("accepted %q", names)
		}
	}
	names := []string{"My.Math"}
	e := unitEngine(t, unitGrants(names...))
	names[0] = "Other"
	installUnit(t, e, testMathUnit(true, 0))
	hostOutput(t, e, "Print(Answer);", "42")
}

func TestHostUnitBindingsAreLocal(t *testing.T) {
	e := unitEngine(t)
	if err := e.RegisterFunction("GoDouble", func(int64) int64 { return 10 }); err != nil {
		t.Fatal(err)
	}
	installUnit(t, e, testMathUnit(true, 0))
	hostOutput(t, e, "PrintLn(GoDouble(4)); PrintLn(Twice(4));", "10\n8\n")
	hostOutput(t, e, "function Alias(n: Integer): Integer; external 'GoDouble'; PrintLn(Alias(4));", "10\n")
	noHostCompile(t, e, "Print(Hidden());")
}

func TestHostUnitImportsAndModes(t *testing.T) {
	e := unitEngine(t, unitGrants("My.Math", "Test.Delegate"))
	installUnit(t, e, testMathUnit(true, 1))
	installUnit(t, e, HostUnit{Name: "Test.Delegate", Source: `unit Test.Delegate; interface function Twice(n:Integer):Integer; external; implementation end.`,
		Bindings: map[string]any{"Twice": func(n int64) int64 { return 100 + n }}})
	hostOutput(t, e, "uses Test.Delegate; Print(My.Math.Twice(3)); Print(Test.Delegate.Twice(4));", "7104")
	hostOutput(t, e, "type F=function(n:Integer):Integer; var fptr:F:=@Twice; Print(fptr(3));", "7")
	p, err := e.CompileTemplate("<?pas= Answer ?>", TemplateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if r, err := e.Run(p); err != nil || r.Output != "43" {
		t.Fatalf("template %+v %v", r, err)
	}
	if err := unitEngine(t, WithTypeCheck(false)).RegisterUnit(testMathUnit(false, 0)); err == nil {
		t.Fatal("unchecked registration permitted")
	}
	vm := unitEngine(t, WithCompileMode(CompileModeBytecode))
	installUnit(t, vm, testMathUnit(false, 0))
	noHostCompile(t, vm, "uses My.Math; Print(Answer);")
	hostOutput(t, vm, "Print(1);", "1")
}

func TestHostUnitRequiresDependencyGrants(t *testing.T) {
	var buf bytes.Buffer
	e := unitEngine(t, unitGrants("NeedsMath"), WithOutput(&buf))
	installUnit(t, e, testMathUnit(false, 0))
	installUnit(t, e, HostUnit{Name: "NeedsMath", Source: `unit NeedsMath; interface uses My.Math; implementation initialization PrintLn(Answer); end.`})
	p, err := e.Compile("uses NeedsMath; PrintLn('main');")
	if err != nil {
		t.Fatal(err)
	}
	out, err := e.Run(p)
	if out != nil || err == nil || !strings.Contains(err.Error(), "My.Math") || buf.Len() != 0 {
		t.Fatalf("got %+v, %v, %q", out, err, buf.String())
	}
}

func TestHostUnitExternalDefaults(t *testing.T) {
	e := unitEngine(t, unitGrants("Bound"))
	installUnit(t, e, HostUnit{Name: "Bound", Source: `unit Bound; interface
 function Add(n:Integer=5):Integer;
 procedure DoubleIt(var n:Integer); external;
 implementation
 function Add(n:Integer):Integer; external;
 end.`, Bindings: map[string]any{"Add": func(n int64) int64 { return n + 1 }, "DoubleIt": func(n *int64) { *n *= 2 }}})
	hostOutput(t, e, "uses Bound; var i:=Add(); DoubleIt(i); Print(i);", "12")
}
