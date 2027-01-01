package dwscript

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func hostCalls(names ...string) Option {
	return WithCapabilities(Capabilities{HostCalls: names})
}

func requireHostError(t *testing.T, err error, name, reason string) {
	t.Helper()
	var re *RuntimeError
	if !errors.As(err, &re) || !strings.Contains(err.Error(), reason) || !strings.Contains(err.Error(), name) {
		t.Errorf("want %q for %s, got %v", reason, name, err)
	}
}

type hostCallCase struct {
	name, source, grant, registration, output string
}

func (tc hostCallCase) grants(allowed bool) []string {
	// Grant the script spellings and the other registrations of each Go
	// implementation. Only a grant for this exact registration may work.
	grants := []string{"Alias", "AddOne", "f"}
	switch {
	case allowed:
		return append(grants, tc.grant)
	case tc.registration == "Another" || tc.registration == "BumpAgain":
		return append(grants, "Direct", "Bump")
	default:
		return append(grants, "Another", "BumpAgain")
	}
}

func TestCapabilityHostIdentity(t *testing.T) {
	for _, tc := range []hostCallCase{
		{"function", "Print(dIrEcT());", "DIRECT", "Direct", "42"},
		{"other registration", "Print(AnOtHeR());", "another", "Another", "42"},
		{"method", "Bump(1);", "BuMP", "Bump", ""},
		{"method value", "BumpAgain(1);", "bumpAgain", "BumpAgain", ""},
		{"external", "function Alias: Integer; external 'dIreCT'; Print(Alias());", "direct", "Direct", "42"},
		{"external reference", "function Alias: Integer; external 'Direct'; type TFn=function:Integer; var f:TFn:=@Alias; Print(f());", "direct", "Direct", "42"},
		{"external method", "procedure AddOne(i: Integer); external 'BUMP'; AddOne(1);", "bump", "Bump", ""},
	} {
		for _, checked := range []bool{false, true} {
			for _, allowed := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/checked=%t/allowed=%t", tc.name, checked, allowed), func(t *testing.T) {
					tc.run(t, checked, allowed)
				})
			}
		}
	}
}

func (tc hostCallCase) run(t *testing.T, checked, allowed bool) {
	calls := 0
	f := func() int64 { calls++; return 42 }
	counter := &Counter{}
	e := typedHostEngine(t, map[string]any{"Direct": f, "Another": f, "BumpAgain": counter.Add}, WithTypeCheck(checked), hostCalls(tc.grants(allowed)...))
	if err := e.RegisterMethod("Bump", counter, "Add"); err != nil {
		t.Fatal(err)
	}
	p, err := e.Compile("Print('before');\n" + tc.source)
	if err != nil || calls != 0 || counter.value != 0 {
		t.Fatalf("Compile: %v, calls=%d, counter=%d", err, calls, counter.value)
	}
	r, err := e.Run(p)
	reached := int64(calls) + counter.value
	if allowed {
		if err != nil || r == nil || !r.Success || r.Output != "before"+tc.output || reached != 1 {
			t.Errorf("granted: %+v, %v, calls=%d", r, err, reached)
		}
		return
	}

	tc.checkDenial(t, r, err, reached, checked)
}

func (tc hostCallCase) checkDenial(t *testing.T, r *Result, err error, reached int64, checked bool) {
	requireHostError(t, err, tc.registration, "access denied")
	if err != nil && !strings.Contains(err.Error(), "line: 2, column:") {
		t.Errorf("want script position, got %v", err)
	}
	if reached != 0 || checked && r != nil || !checked && (r == nil || r.Success || r.Output != "before") {
		t.Errorf("denied: %+v, %v, calls=%d", r, err, reached)
	}
}

func TestCapabilityHostShadowing(t *testing.T) {
	for _, checked := range []bool{true, false} {
		t.Run(fmt.Sprintf("checked=%t", checked), func(t *testing.T) {
			calls := 0
			e := typedHostEngine(t, map[string]any{"HostFn": func() int64 { calls++; return 1 }}, WithTypeCheck(checked), hostCalls())
			for _, src := range []string{
				"function hostfn: Integer; begin Result:=7 end; Print(HostFn());",
				"var hostfn:=7; Print(HostFn);",
				"function HostFn: Integer; begin Result:=7 end; type TFn=function: Integer; var f: TFn := @HOSTFN; Print(f());",
			} {
				if r, err := e.Eval(src); err != nil || r == nil || r.Output != "7" || calls != 0 {
					t.Errorf("%s: %+v, %v, calls %d", src, r, err, calls)
				}
			}
			p, err := e.Compile("Print(Abs(-2));")
			if err != nil {
				t.Fatal(err)
			}
			if err := e.RegisterFunction("ABS", func(int64) int64 { calls++; return 3 }); err != nil {
				t.Fatal(err)
			}
			r, err := e.Run(p)
			if checked {
				requireHostError(t, err, "Abs", "shadows a compiled call")
			} else {
				requireHostError(t, err, "ABS", "access denied")
			}
			if calls != 0 || r != nil && r.Success {
				t.Errorf("late binding reached Go: %+v, calls %d", r, calls)
			}
		})
	}
}

func TestCapabilityHostCallbacks(t *testing.T) {
	const wrap = "function Wrap: Integer; begin Result:=Inner() end; Print(Apply(@Wrap));"
	const alias = "function Wrap: Integer; external 'Inner'; Print(Apply(@Wrap));"
	for _, tc := range []struct{ name, source string }{
		{"wrapper", wrap}, {"external", alias}, {"lambda", "Print(Apply(lambda(): Integer begin Result:=Inner() end));"},
	} {
		for _, checked := range []bool{true, false} {
			for _, grants := range [][]string{{"inner"}, {"apply"}, {"ApPLy", "inNeR"}} {
				t.Run(fmt.Sprintf("%s/checked=%t/%s", tc.name, checked, strings.Join(grants, "+")), func(t *testing.T) {
					checkCallbackGrants(t, tc.source, checked, grants)
				})
			}
		}
	}
}

func checkCallbackGrants(t *testing.T, source string, checked bool, grants []string) {
	var inner, apply int
	e := typedHostEngine(t, map[string]any{
		"Inner": func() int64 { inner++; return 42 },
		"Apply": func(f func() int64) int64 { apply++; return f() },
	}, WithTypeCheck(checked), hostCalls(grants...))
	r, err := e.Eval(source)
	if len(grants) == 2 {
		if err != nil || r == nil || r.Output != "42" || inner != 1 || apply != 1 {
			t.Errorf("granted: %+v, %v, inner=%d, apply=%d", r, err, inner, apply)
		}
		return
	}
	wantApply := 0
	name := "Apply"
	if grants[0] == "apply" {
		name = "Inner"
		if !checked {
			wantApply++
		}
	}
	requireHostError(t, err, name, "access denied")
	if inner != 0 || apply != wantApply || r != nil && r.Success {
		t.Errorf("denied: %+v, %v, inner=%d, apply=%d", r, err, inner, apply)
	}
}

func TestCapabilityHostPreflight(t *testing.T) {
	for _, tc := range []struct{ name, src string }{
		{"direct", "Print(HostFn());"},
		{"dead branch", "if False then Print(HostFn());"},
		{"declared alias", "function Alias: Integer; external 'HostFn'; Print(Alias());"},
		{"bare external", "function HostFn: Integer; external; Print(HostFn());"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			before := func() { calls++ }
			target := func() int64 { calls++; return 2 }
			c := typedHostEngine(t, map[string]any{"BeforeRun": before, "HostFn": target})
			p, err := c.Compile("Print('start'); BeforeRun(); " + tc.src)
			if err != nil {
				t.Fatal(err)
			}
			for _, bad := range []struct {
				fn   any
				want string
			}{{target, "access denied"}, {nil, "not registered"}, {func() string { calls++; return "wrong" }, "incompatible signature"}} {
				names := []string{"BeforeRun"}
				if bad.want != "access denied" {
					names = append(names, "HostFn")
				}
				e := typedHostEngine(t, map[string]any{"BeforeRun": before}, hostCalls(names...))
				if bad.fn != nil {
					if err := e.RegisterFunction("HostFn", bad.fn); err != nil {
						t.Fatal(err)
					}
				}
				var b bytes.Buffer
				e.SetOutput(&b)
				calls = 0
				r, err := e.Run(p)
				requireHostError(t, err, "HostFn", bad.want)
				if r != nil || b.Len() != 0 || calls != 0 {
					t.Errorf("%s: %+v %v, output=%q calls=%d", bad.want, r, err, b.String(), calls)
				}
			}
		})
	}
}

func TestCapabilityHostReferences(t *testing.T) {
	grants := []string{"HostFn"}
	calls := 0
	e := typedHostEngine(t, map[string]any{
		"HostFn": func() int64 { calls++; return 42 },
		"Other":  func() int64 { calls++; return 7 },
	}, hostCalls(grants...))
	grants[0] = "Other"
	const overloaded = "function Alias(i: Integer): Integer; overload; begin Result:=i; end; function Alias: Integer; overload; external "
	for _, tc := range []struct {
		source, output string
		calls          int
	}{
		{"function Unused: Integer; external 'Other'; Print(HOSTFN());", "42", 1},
		{"function Alias: Integer; external 'HostFn'; Print(Alias);", "42", 1},
		{overloaded + "'Other'; Print(Alias(9));", "9", 0},
		{overloaded + "'HostFn'; Print(Alias());", "42", 1},
	} {
		calls = 0
		r, err := e.Eval(tc.source)
		if err != nil || r == nil || r.Output != tc.output || calls != tc.calls {
			t.Errorf("%s: %+v, %v, calls=%d", tc.source, r, err, calls)
		}
	}
	for _, source := range []string{
		"Print(Other());",
		"function Alias: Integer; external 'Other'; Print(Alias);",
		"function Alias: Integer; external 'Other'; type TFn=function:Integer; var f:TFn:=@Alias;",
		overloaded + "'Other'; Print(Alias());",
	} {
		calls = 0
		r, err := e.Eval(source)
		requireHostError(t, err, "Other", "access denied")
		if r != nil || calls != 0 {
			t.Errorf("%s: %+v, %v, calls=%d", source, r, err, calls)
		}
	}
	calls = 0
	_, err := e.Compile("type TFn=function:Integer; var f:TFn:=@HostFn;")
	var ce *CompileError
	if !errors.As(err, &ce) || !strings.Contains(err.Error(), "Unknown name") || calls != 0 {
		t.Fatalf("direct host address: %v, calls=%d", err, calls)
	}
}

func TestCapabilityHostDeclaredSignature(t *testing.T) {
	const source = `type TIntArray = array of Integer;
		function Sum(xs: TIntArray): Integer; external 'GoSum';
		Print(Sum([2,3]));`
	calls := 0
	fn := func(values []int64) int64 { calls++; return values[0] + values[1] }
	c := typedHostEngine(t, map[string]any{"GoSum": fn})
	p, err := c.Compile(source)
	if err != nil {
		t.Fatal(err)
	}
	checkHostRun(t, c, p, "5")
	e := typedHostEngine(t, map[string]any{"GoSum": fn}, hostCalls("GoSum"))
	checkHostRun(t, e, p, "5")
	if calls != 2 {
		t.Errorf("calls=%d, want 2", calls)
	}
	other := typedHostEngine(t, map[string]any{"GoSum": func(...int64) int64 { calls++; return 0 }}, hostCalls("GoSum"))
	r, err := other.Run(p)
	requireHostError(t, err, "GoSum", "incompatible signature")
	if r != nil || calls != 2 {
		t.Errorf("changed binding invoked: %+v, calls=%d", r, calls)
	}
}

func TestCapabilityHostErrorOrder(t *testing.T) {
	f := func() { t.Fatal("denied call reached Go") }
	e := typedHostEngine(t, map[string]any{"Late": f, "Early": f}, hostCalls())
	p, err := e.Compile("Early();\nLate();")
	if err != nil {
		t.Fatal(err)
	}
	for range 64 {
		_, err = e.Run(p)
		if err == nil || !strings.Contains(err.Error(), "Early") || !strings.Contains(err.Error(), "line: 1, column: 1") {
			t.Fatalf("want first denied binding in source order, got %v", err)
		}
	}
}

func TestCapabilityHostLazyPreflight(t *testing.T) {
	calls := 0
	fn := func(i int64) int64 { calls++; return i }
	registered := map[string]any{"GoValue": fn}
	e := typedHostEngine(t, registered, hostCalls("GoValue"))
	const source = "function Alias(lazy i: Integer): Integer; external 'GoValue'; Print('before'); Print(Alias(42));"
	p, err := e.Compile(source)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	e.SetOutput(&out)
	r, err := e.Run(p)
	requireHostError(t, err, "GoValue", "incompatible signature")
	if r != nil || calls != 0 || out.Len() != 0 {
		t.Errorf("lazy preflight: %+v, %v, calls=%d, output=%q", r, err, calls, out.String())
	}
	// Without a policy the declared external continues to resolve at the call.
	r, err = typedHostEngine(t, registered).Run(p)
	if r == nil || r.Output != "before" || err == nil || calls != 0 {
		t.Errorf("default: %+v, %v, calls=%d", r, err, calls)
	}
	r, err = e.Eval(strings.Replace(source, "lazy ", "", 1))
	if err != nil || r == nil || r.Output != "before42" || calls != 1 {
		t.Errorf("by value: %+v, %v, calls=%d", r, err, calls)
	}
}

func TestCapabilityHostRecordMaps(t *testing.T) {
	const simple = "type TR = record x: Integer; end;"
	const mixed = "type TR = record x: Integer; labelText: String; end;"
	const nested = "type TInner = record x: Integer; end; type TR = record child: TInner; end;"
	const decl = "function Alias(i: TR): Integer; external 'GoValue'; var a: TR; "
	const call = "Print('before'); Print(Alias(a));"
	calls := 0
	integer := func(v map[string]int64) int64 { calls++; return v["x"] }
	dynamic := func(v map[string]any) int64 { calls++; return v["x"].(int64) }
	child := func(v map[string]map[string]int64) int64 { calls++; return v["child"]["x"] }
	for _, tc := range []struct {
		fn           any
		name, source string
		ok           bool
	}{
		{integer, "integer", simple + decl + "a.x := 42;" + call, true},
		{dynamic, "dynamic", mixed + decl + "a.x := 42; a.labelText := 'text';" + call, true},
		{child, "nested", nested + decl + "a.child.x := 42;" + call, true},
		{integer, "mixed types", mixed + decl + "a.x := 42; a.labelText := 'text';" + call, false},
		{integer, "nested mismatch", nested + decl + "a.child.x := 42;" + call, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			hosts := map[string]any{"GoValue": tc.fn}
			compiler := typedHostEngine(t, hosts)
			p, err := compiler.Compile(tc.source)
			if err != nil {
				t.Fatal(err)
			}
			calls = 0
			runner := typedHostEngine(t, hosts, hostCalls("GoValue"))
			if tc.ok {
				checkHostRun(t, compiler, p, "before42")
				checkHostRun(t, runner, p, "before42")
				if calls != 2 {
					t.Errorf("calls=%d, want two", calls)
				}
				return
			}
			r, err := runner.Run(p)
			requireHostError(t, err, "GoValue", "incompatible signature")
			if r != nil || calls != 0 {
				t.Errorf("mismatch: %+v, %v, calls=%d", r, err, calls)
			}
		})
	}
}

func TestCapabilityHostMapSignatureChange(t *testing.T) {
	const source = "type TR = record x: Integer; end; var a: TR; a.x := 42; Print(GoValue(a));"
	calls := 0
	compiler := typedHostEngine(t, map[string]any{
		"GoValue": func(m map[string]int64) int64 { calls++; return m["x"] },
	}, hostCalls("GoValue"))
	p, err := compiler.Compile(source)
	if err != nil {
		t.Fatal(err)
	}
	checkHostRun(t, compiler, p, "42")
	runner := typedHostEngine(t, map[string]any{
		"GoValue": func(map[string]any) int64 { calls++; return 0 },
	}, hostCalls("GoValue"))
	r, err := runner.Run(p)
	requireHostError(t, err, "GoValue", "incompatible signature")
	if r != nil || calls != 1 {
		t.Errorf("changed registration: %+v, %v, calls=%d", r, err, calls)
	}
}
