package semantic

import (
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
)

func flagDeclaration(last int) string {
	names := make([]string, last+1)
	for i := range names {
		names[i] = fmt.Sprintf("F%d", i)
	}
	return "type TFlags = flags (\n" + strings.Join(names, ",\n") + ");\n"
}

func TestFlagEnumOrdinalWidth(t *testing.T) {
	program := parseProgram(t, flagDeclaration(62)+`
const First = TFlags.F0;
const Sign32 = TFlags.F31;
const Beyond32 = TFlags.f32;
const Last = TFlags.F62;
const Maximum = High(TFlags);`)
	a := NewAnalyzer()
	if err := a.Analyze(program); err != nil {
		t.Fatal(err)
	}
	info := a.GetSemanticInfo()
	enum, ok := info.GetResolvedType(program.Statements[0]).(*types.EnumType)
	if !ok || !enum.Flags || !enum.Scoped {
		t.Fatalf("missing flags metadata: %+v", enum)
	}
	if low, high, ok := types.OrdinalBounds(enum); !ok || low != 1 || high != 1<<62 {
		t.Errorf("ordinal bounds = (%d, %d, %v), want 1..2^62", low, high, ok)
	}
	for i, bit := range []int{0, 31, 32, 62} {
		checkFlagConstant(t, a, enum, program.Statements[i+1].(*ast.ConstDecl), bit)
	}
	if sym, ok := a.GetSymbolTable().Resolve("Maximum"); !ok || sym.Value != int64(1)<<62 {
		t.Errorf("High(TFlags) constant = %+v, want 2^62", sym)
	}
}

func checkFlagConstant(t *testing.T, a *Analyzer, enum *types.EnumType, decl *ast.ConstDecl, bit int) {
	t.Helper()
	name := fmt.Sprintf("F%d", bit)
	want := int64(1) << bit
	if got := enum.GetEnumValue(name); got != want || enum.GetEnumName(got) != name {
		t.Errorf("%s = %d (%s), want %d", name, got, enum.GetEnumName(got), want)
	}
	binding, ok := a.GetSemanticInfo().EnumElementBinding(decl.Value)
	if !ok || binding.EnumType != enum || binding.Name != name || binding.Ordinal != want {
		t.Errorf("%s binding = %+v, want %s = %d", decl.Name.Value, binding, name, want)
	}
	if sym, ok := a.GetSymbolTable().Resolve(decl.Name.Value); !ok || sym.Value != want {
		t.Errorf("%s constant = %+v, want %d", decl.Name.Value, sym, want)
	}
}

func TestFlagEnumOrdinalOverflow(t *testing.T) {
	a, err := analyzeSource(t, flagDeclaration(63))
	errs := a.StructuredErrors()
	if err == nil || len(errs) != 1 || errs[0].Message != "Enumeration element overflow" ||
		errs[0].Pos.Line != 65 || errs[0].Pos.Column != 1 {
		t.Fatalf("want one overflow at F63 (65:1), got %v", errs)
	}
}

func TestFlagEnumArrayBounds(t *testing.T) {
	// Analyze types only. No array is allocated, even at the limit.
	const arrayDecl = "type TArray = array[TFlags] of Integer;"
	expectNoErrors(t, flagDeclaration(20)+arrayDecl)
	expectNoErrors(t, "type T = (First = 0, Last = 1048576); type TArray = array[T] of Integer;")
	const limit = "Array flag index range exceeds 1048576 elements"
	expectError(t, flagDeclaration(21)+"type TAlias = TFlags; type TArray = array[TAlias] of Integer;", limit)
	for _, bit := range []int{21, 32, 45, 62} {
		t.Run(fmt.Sprintf("F%d", bit), func(t *testing.T) {
			want := limit
			if strconv.IntSize == 32 && bit >= 31 {
				want = fmt.Sprintf("Array bound %d is out of native integer range", int64(1)<<bit)
			}
			expectError(t, flagDeclaration(bit)+arrayDecl, want)
			explicit := fmt.Sprintf("type TArray = array[TFlags.F0..TFlags.F%d] of Integer;", bit)
			expectError(t, flagDeclaration(bit)+explicit, want)
		})
	}
}

func TestEnumAliasSetLiteral(t *testing.T) {
	const colors = "type TColor = (Red, Green); type TAlias = TColor; "
	flags := flagDeclaration(62) + "type TAlias = TFlags; "
	expectNoErrors(t, colors+"var s: set of TAlias := [Green];")
	expectNoErrors(t, flags+"var s: set of TAlias := [TFlags.f62];")
	expectNoErrors(t, flags+"var f: TAlias := TFlags.f31; var s: set of TAlias := [f, TFlags.f62];")
	expectError(t, colors+"type TOther = (Blue); var s: set of TAlias := [Blue];", "type mismatch in set literal")
}

func TestFlagEnumLocalDeclaration(t *testing.T) {
	program := parseProgram(t, "procedure P; begin\n"+flagDeclaration(62)+"const Top = TFlags.F62;\nPrintLn(Top); end;")
	a := NewAnalyzer()
	if err := a.Analyze(program); err != nil {
		t.Fatal(err)
	}
	proc := program.Statements[0].(*ast.FunctionDecl)
	decl := proc.Body.Statements[1].(*ast.ConstDecl)
	binding, ok := a.GetSemanticInfo().EnumElementBinding(decl.Value)
	if !ok || binding.Ordinal != 1<<62 {
		t.Errorf("local flag binding = %+v, want F62", binding)
	}
}
