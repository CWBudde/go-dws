package lower_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/frontend"
	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/internal/lower"
	"github.com/cwbudde/go-dws/internal/semantic"
	"github.com/cwbudde/go-dws/pkg/ast"
)

func checked(t *testing.T, src string) *frontend.Result {
	t.Helper()
	r := frontend.Compile(src, "test.pas", semantic.HintsLevelPedantic)
	if r.HasFatalDiagnostics() || !r.SemanticSuccessful {
		t.Fatalf("compile: %v", r.Diagnostics)
	}
	return r
}

func verified(t *testing.T, r *frontend.Result) *ir.Module {
	t.Helper()
	m, err := lower.Lower(r)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	if err := ir.Verify(m); err != nil {
		t.Fatal(err)
	}
	if len(m.Functions) == 0 || m.Functions[0].Name != "$program" || m.Functions[0].Return != ir.Void {
		t.Fatalf("bad entry: %s", ir.Dump(m))
	}
	return m
}

func TestLower_RejectsIncompletePrograms(t *testing.T) {
	bad := frontend.Compile("PrintLn(missing);", "bad.pas", semantic.HintsLevelPedantic)
	for _, r := range []*frontend.Result{nil, {}, bad, {Program: &ast.Program{}, SemanticInfo: ast.NewSemanticInfo()}} {
		if m, err := lower.Lower(r); m != nil || err == nil {
			t.Errorf("incomplete input: got %v, %v", m, err)
		}
	}
	r := checked(t, "PrintLn(1);\ntry PrintLn(2) finally PrintLn(3) end;")
	m, err := lower.Lower(r)
	var unsupported *lower.UnsupportedError
	if m != nil || !errors.As(err, &unsupported) || unsupported.Pos.Line != 2 || unsupported.Construct != "TryStatement" {
		t.Fatalf("expected positioned unsupported error without module, got %v, %v", m, err)
	}
}

func TestLower_CheckedPrograms(t *testing.T) {
	tests := []struct {
		name, src string
		want      []string
	}{
		{"step", `for var n:=1 to 5 step 2 do begin if n=3 then continue; PrintLn(n) end;`, []string{"const 2", "phi", "add", "le"}},
		{"scalar casts", `type Count = Integer; PrintLn(Count(1.5)); PrintLn(Boolean(0.25));`, []string{"convert", "ne"}},
		{"implicit", `function F: Integer; begin Result:=7 end; PrintLn(F);`, []string{"call f1"}},
		{"case", `var i := 1; case i of 2, 4..6: PrintLn(0); else PrintLn(1); end;`, []string{"branch", "eq", "ge", "le"}},
		{"membership", `PrintLn(2 not in [1, 3..4]);`, []string{"not", "phi", "ge"}},
		{"coalesce", `PrintLn(0.0 ?? 1); PrintLn(False implies True);`, []string{"phi", "branch", "convert"}},
		{"increment", `var n:=1; PrintLn(Inc(n)); PrintLn(Dec(n, 2));`, []string{"add", "sub", "call"}},
		{"folded", `PrintLn(Declared('Integer'));`, []string{"const true"}},
		{"math", `PrintLn(Log2(256));`, []string{"builtin", "log2", "convert"}},
		{"empty", "", []string{"return"}},
		{"values", `const n = 9007199254740993; var x : Float := n; x += 2.5; PrintLn(x / 2);`, []string{"const 9007199254740993", "convert", "add", "div", "store", "load"}},
		{"scopes", `type Count = Integer; var n : Count; begin var n := 1; PrintLn(n) end; PrintLn(n);`, []string{"global g0", "alloc", "const 0"}},
		{"if", `var a := 1; if a > 0 then a := 2 else a := 3; PrintLn(if a = 2 then 'y' else 'n');`, []string{"branch", "phi", "gt", "eq"}},
		{"logic", `function Side: Boolean; begin Result:=True end; PrintLn(False and Side()); PrintLn(True or Side());`, []string{"branch", "phi", "call f1"}},
		{"loops", `var n:=1; while n<4 do begin Inc(n); if n=2 then continue; if n=3 then break end; repeat Dec(n) until n=0; for var i:=3 downto 1 do PrintLn(i);`, []string{"lt", "eq", "ge", "sub"}},
		{"recursive", `function F(n: Integer): Integer; begin if n=0 then exit(1); Result:=n*F(n-1) end; PrintLn(F(4));`, []string{"call f1", "return", "mul"}},
		{"default and var", `procedure Add(var n: Integer; d: Integer=3); begin n+=d end; var i := 1; Add(i); PrintLn(i);`, []string{"const 3", "call f1", "add"}},
		{"builtin", `var s := 'a' + 'b'; PrintLn(IntToStr(Length(s)));`, []string{"len", "add", "builtin"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := checked(t, tt.src)
			got := ir.Dump(verified(t, r))
			if got != ir.Dump(verified(t, r)) {
				t.Fatalf("non-deterministic dump: %s", got)
			}
			for _, part := range tt.want {
				if !strings.Contains(got, part) {
					t.Errorf("missing %q in %s", part, got)
				}
			}
		})
	}
}

func TestLower_StaticOverload(t *testing.T) {
	r := checked(t, `procedure WriteN(n: Integer); overload; begin PrintLn('int') end;
 procedure WriteN(n: Float); overload; begin PrintLn('float') end;
 WriteN(1); WriteN(1.5);`)
	m := verified(t, r)
	var calls []*ir.Function
	for _, in := range m.Functions[0].Blocks[0].Instrs {
		if in.Op == ir.OpCall {
			calls = append(calls, in.Callee)
		}
	}
	if len(calls) != 2 || calls[0] != m.Functions[1] || calls[1] != m.Functions[2] {
		t.Fatalf("wrong static targets: %s", ir.Dump(m))
	}
}

func TestLower_ForScope(t *testing.T) {
	// Both forms have a loop-local binding in the evaluator. Even a break
	// or empty range must leave the outer variable untouched.
	for _, src := range []string{
		`var n:=42; for n:=1 to 5 do break; PrintLn(n);`,
		`var n:=42; for n:=5 to 1 do PrintLn(n); PrintLn(n);`,
		`var n:=42; for var i:=1 to 1 do continue; PrintLn(n);`,
		`var n:=42; for n:=1 to n do break; PrintLn(n);`,
	} {
		m := verified(t, checked(t, src))
		if len(m.Globals) != 1 {
			t.Fatalf("expected one outer variable: %s", ir.Dump(m))
		}
		var stores, reads int
		for _, block := range m.Functions[0].Blocks {
			globals := make(map[*ir.Value]bool)
			for _, in := range block.Instrs {
				switch in.Op {
				case ir.OpGlobal:
					globals[in.Result] = true
				case ir.OpStore:
					if globals[in.Args[0]] {
						stores++
					}
				case ir.OpLoad:
					if globals[in.Args[0]] {
						reads++
					}
				}
			}
		}
		if stores != 1 || reads != 1 {
			t.Errorf("outer storage was clobbered: %s", ir.Dump(m))
		}
	}
}

func TestLower_FunctionResultAlias(t *testing.T) {
	// A bare function name denotes Result even with a same-named parameter.
	alias := verified(t, checked(t, "function P(P:Integer): Integer; begin Result:=P*2 end; PrintLn(P(7));"))
	for _, in := range alias.Functions[1].Blocks[0].Instrs {
		if in.Op == ir.OpLoad && in.Args[0].Name != "Result" {
			t.Errorf("read the parameter instead of the function result: %s", ir.Dump(alias))
		}
	}
	m := verified(t, checked(t, `function F: Integer; begin F:=3; Result:=F+2 end; PrintLn(F);`))
	var result *ir.Value
	for _, in := range m.Functions[1].Blocks[0].Instrs {
		switch in.Op {
		case ir.OpAlloc:
			result = in.Result
		case ir.OpStore, ir.OpLoad:
			if in.Args[0] != result || result == nil {
				t.Fatalf("expected shared result storage: %s", ir.Dump(m))
			}
		case ir.OpCall:
			t.Fatalf("bare result read made a recursive call: %s", ir.Dump(m))
		}
	}
}

func TestLower_ConditionalDeclarations(t *testing.T) {
	for _, stmt := range []string{
		"if True then var x:=1",
		"while False do var x:=1",
		"case 1 of 1: var x:=1; end",
	} {
		r := checked(t, "function F: Integer; begin\n"+stmt+"; Result:=x end; PrintLn(F);")
		var gap *lower.UnsupportedError
		if got, err := lower.Lower(r); got != nil || !errors.As(err, &gap) || gap.Pos.Line != 2 {
			t.Errorf("%s: expected positioned error, got %v, %v", stmt, got, err)
		}
	}
}

func TestLower_BareType(t *testing.T) {
	for _, name := range []string{"Integer", "String", "Boolean", "Float", "Variant"} {
		r := checked(t, "PrintLn("+name+");")
		var gap *lower.UnsupportedError
		if got, err := lower.Lower(r); got != nil || !errors.As(err, &gap) || gap.Pos.Column != 9 {
			t.Errorf("%s: expected positioned error, got %v, %v", name, got, err)
		}
	}
}

func TestLower_IntegerDivideAssign(t *testing.T) {
	m := verified(t, checked(t, "var i:=9007199254740993; i /= 1; PrintLn(i);"))
	got := ir.Dump(m)
	if !strings.Contains(got, "intdiv") || strings.Contains(got, "convert") {
		t.Errorf("expected exact integer division: %s", got)
	}
}

func TestLower_DivisionPositions(t *testing.T) {
	m := verified(t, checked(t, "var a:=0;\n\na := 1 div a;\na := 1 mod a;\nvar f:=1.0;\nf /= a;\nf := f / a;"))
	want := map[ir.Op][2]int{
		ir.OpIntDiv: {3, 8}, ir.OpMod: {4, 8}, ir.OpCheckedDiv: {6, 3}, ir.OpDiv: {7, 8},
	}
	for _, in := range m.Functions[0].Blocks[0].Instrs {
		if pos, ok := want[in.Op]; ok {
			if in.Pos.Line != pos[0] || in.Pos.Column != pos[1] {
				t.Errorf("%s at %s, want %v", in.Op, in.Pos, pos)
			}
			delete(want, in.Op)
		}
	}
	if len(want) != 0 {
		t.Errorf("missing division operations %v: %s", want, ir.Dump(m))
	}
}

func TestLower_UsesRecordedSelection(t *testing.T) {
	r := checked(t, `procedure P(a: Integer); overload; begin end;
 procedure P(a: Float); overload; begin end; P(1); P(1.0);`)
	first := r.Program.Statements[2].(*ast.ExpressionStatement).Expression.(*ast.CallExpression)
	second := r.Program.Statements[3].(*ast.ExpressionStatement).Expression
	binding, ok := r.SemanticInfo.GetOverload(second)
	if !ok {
		t.Fatal("missing overload selection")
	}
	// A valid widening choice must prevail even when another overload
	// would match the literal exactly.
	r.SemanticInfo.SetOverload(first, binding)
	m := verified(t, r)
	instrs := m.Functions[0].Blocks[0].Instrs
	if instrs[1].Op != ir.OpConvert || instrs[2].Callee != m.Functions[2] {
		t.Fatalf("re-selected overload: %s", ir.Dump(m))
	}
	// A new call site without metadata cannot guess a target.
	first.Function = &ast.Identifier{Value: "P"}
	var gap *lower.UnsupportedError
	if got, err := lower.Lower(r); got != nil || !errors.As(err, &gap) || gap.Construct != "missing static overload" {
		t.Fatalf("unbound selection: %v, %v", got, err)
	}
}

func TestLower_ShortCircuitEdges(t *testing.T) {
	r := checked(t, `function Side: Boolean; begin Result:=True end;
 PrintLn(False and Side());`)
	m := verified(t, r)
	entry := m.Functions[0].Blocks[0]
	if entry.Term.Kind != ir.Branch || len(entry.Term.Targets) != 2 {
		t.Fatalf("missing conditional branch: %s", ir.Dump(m))
	}
	// False AND must reach the join without invoking Side.
	var rhs, join *ir.Block
	for _, block := range entry.Term.Targets {
		if len(block.Phis) != 0 {
			join = block
		} else {
			rhs = block
		}
	}
	if rhs == nil || join == nil || rhs.Term.Kind != ir.Jump || rhs.Term.Targets[0] != join {
		t.Fatalf("expected a conditional right-hand side: %s", ir.Dump(m))
	}
	if len(rhs.Instrs) != 1 || rhs.Instrs[0].Callee != m.Functions[1] {
		t.Fatalf("right operand evaluated outside branch: %s", ir.Dump(m))
	}
	for _, input := range join.Phis[0].Inputs {
		if input.From == rhs && input.Value != rhs.Instrs[0].Result {
			t.Fatalf("wrong incoming value: %s", ir.Dump(m))
		}
	}
}

func TestLower_ByReferenceAndDefault(t *testing.T) {
	m := verified(t, checked(t, `procedure P(var value: Integer; delta: Float=2);
 begin value+=Round(delta) end; var n:=1; P(n);`))
	entry := m.Functions[0].Blocks[0]
	defs := map[*ir.Value]*ir.Instr{}
	for _, in := range entry.Instrs {
		if in.Op == ir.OpCall && in.Callee == m.Functions[1] {
			addr, widen := defs[in.Args[0]], defs[in.Args[1]]
			if addr == nil || addr.Global != m.Globals[0] || widen == nil || widen.Op != ir.OpConvert || defs[widen.Args[0]].Literal != int64(2) {
				t.Fatalf("expected global address and widened default: %s", ir.Dump(m))
			}
			return
		}
		defs[in.Result] = in
	}
	t.Fatalf("missing call: %s", ir.Dump(m))
}
