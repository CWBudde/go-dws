package semantic

import (
	"math"
	"reflect"
	"testing"

	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
)

// Inspect the constant declaration produced by real source analysis: these
// values also feed array bounds, subsequent constants and default snapshots.
func TestConstantArithmetic_PrecisionAndNumericContracts(t *testing.T) {
	for _, tt := range []struct {
		want       interface{}
		expression string
	}{
		{int64(9007199254740993), "9007199254740993 + 0"},
		{int64(9007199254740993), "9007199254740991 + 2"},
		{int64(9007199254740993), "9007199254740993 - 0"},
		{int64(9000000006000000001), "3000000001 * 3000000001"},
		{int64(9223372036854775807), "9223372036854775807 - 0"},
		{int64(-9223372036854775806), "-9223372036854775807 + 1"},
		{int64(-9223372036854775808), "9223372036854775807 + 1"},
		{int64(math.MinInt64), "High(Integer) + 1"},
		{int64(math.MaxInt64), "Low(Integer) - 1"},
		{int64(1 << 40), "1 shl 40"},
		{int64(0), "17 shl 4294967296"},
		{int64(0), "17 shr 4294967296"},
		{int64(-1), "(-17) sar 4294967296"},
		{int64(4294967297), "Round(4294967296.75)"},
		{int64(4294967296), "Integer(4294967296.5)"},
		{float64(4294967296), "Float(4294967296)"},
		{float64(32), "Log2(4294967296)"},
		{int64(9007199254740993), "9007199254740993 div 1"},
		{int64(1), "9007199254740993 mod 2"},
		{int64(-4503599627370496), "-9007199254740993 div 2"},
		{int64(-1), "-9007199254740993 mod 2"},
		{int64(1), "9007199254740993 mod -2"},
		{float64(1.5), "1 + 0.5"},
		{float64(1.5), "0.5 + 1"},
		{float64(0.5), "1.5 - 1"},
		{float64(1.5), "1 * 1.5"},
		{float64(9007199254740992), "9007199254740993 + 0.0"},
		{float64(1.5), "3 / 2"},
		{int64(204), "Trunc(1024 / 5)"},
		{int64(-204), "tRuNc(-(1024 / 5))"},
		{int64(0), "Trunc(-0.75)"},
		{int64(-3), "Trunc(-3.75)"},
		{int64(9007199254740993), "Trunc(9007199254740993)"},
		{int64(2), "Round(2.5)"},
		{int64(-2), "Round(-2.5)"},
		{int64(4), "Round(3.5)"},
		{int64(-4), "Floor(-3.75)"},
		{int64(-3), "Ceil(-3.75)"},
		{float64(0), "5 mod 2.5"},
		{float64(1.5), "5.5 mod 2"},
		{float64(1.5), "5.5 mod 2.0"},
		{float64(-0.5), "(-5) mod 2.25"},
		{float64(1.5), "5.5 mod (-2)"},
		{float64(0), "(-5) mod 2.5"},
		{float64(0), "(0-5.0) mod 2.5"},
		{float64(1), "(5 mod 2.5) + 1"},
		{float64(-1), "(5 mod 2.5) - 1"},
		{float64(0), "(5 mod 2.5) * 2"},
		{float64(0), "(5 mod 2.5) mod 2"},
		{float64(2), "((5 mod 2.5) + 1) * 2"},
		{float64(0.5), "(5 mod 2.5) + 0.5"},
		{"ab", "'a' + 'b'"},
	} {
		t.Run(tt.expression, func(t *testing.T) {
			analyzer, err := analyzeSource(t, "const C = "+tt.expression+";")
			if err != nil {
				t.Fatalf("analysis: %v; complete diagnostics %v", err, analyzer.Errors())
			}
			symbol, ok := analyzer.GetSymbolTable().Resolve("C")
			if !ok || !reflect.DeepEqual(symbol.Value, tt.want) {
				t.Fatalf("constant declaration %+v; want %T(%v)", symbol, tt.want, tt.want)
			}
			if expected, floating := tt.want.(float64); floating {
				if value := symbol.Value.(float64); expected == 0 && math.Signbit(value) {
					t.Fatal("Float modulo retained negative zero")
				}
			}
		})
	}
}

func TestConstantArithmetic_NamedWidth(t *testing.T) {
	const source = "const Wide = 9007199254740993; const D = (Wide - 1) div 4294967296;"
	a, err := analyzeSource(t, source)
	if err != nil {
		t.Fatal(err)
	}
	if d, ok := a.symbols.Resolve("D"); !ok || d.Value != int64(2097152) {
		t.Fatalf("unexpected named constant: %+v", d)
	}
	program := parseProgram(t, "const Bound = Wide div 4294967296;")
	value, err := a.evaluateConstantInt(program.Statements[0].(*ast.ConstDecl).Value)
	if err != nil || value != 2097152 {
		t.Fatalf("integer bound = %d, %v", value, err)
	}
}

func TestConstantArithmetic_MixedCompositionTypeAndIntegerSyntaxDomain(t *testing.T) {
	for _, tt := range []struct {
		expression string
		want       float64
	}{{"5 mod 2.5", 0}, {"(5 mod 2.5) + 1", 1}} {
		t.Run(tt.expression, func(t *testing.T) {
			source := "const C = " + tt.expression + ";"
			analyzer, err := analyzeSource(t, source)
			if err != nil {
				t.Fatalf("complete diagnostics: %v", analyzer.Errors())
			}
			symbol, ok := analyzer.GetSymbolTable().Resolve("C")
			if !ok || !symbol.Type.Equals(types.FLOAT) || !reflect.DeepEqual(symbol.Value, tt.want) {
				t.Fatalf("mixed modulo declaration: %+v", symbol)
			}
			program := parseProgram(t, source)
			declaration := program.Statements[0].(*ast.ConstDecl)
			_, err = NewAnalyzer().evaluateConstantInt(declaration.Value)
			if err == nil || err.Error() != "expression is not a compile-time constant integer" {
				t.Fatalf("original integer-only syntax domain: %v", err)
			}
		})
	}
}

func TestConstantArithmetic_ZeroAndRejectedOperandContracts(t *testing.T) {
	for _, tt := range []struct{ expression, want, diagnostic string }{
		{"9007199254740993 div 0", "division by zero", "Constant expression expected at 1:28"},
		{"9007199254740993 mod 0", "modulo by zero", "Constant expression expected at 1:28"},
		{"1 / 0", "division by zero", "Constant expression expected at 1:13"},
		{"1 div 0.5", "division by zero", "Syntax Error: Invalid Operands at 1:13"},
		{"1.5 / 0", "division by zero", "Constant expression expected at 1:15"},
		{"(5 mod 2.5) div 0", "division by zero", "Syntax Error: Invalid Operands at 1:23"},
		{"(5 mod 2.5) mod 0", "modulo by zero", "Constant expression expected at 1:23"},
		{"5.5 mod 0", "modulo by zero", "Constant expression expected at 1:15"},
	} {
		t.Run(tt.expression, func(t *testing.T) {
			program := parseProgram(t, "const C = "+tt.expression+";")
			declaration := program.Statements[0].(*ast.ConstDecl)
			_, err := NewAnalyzer().evaluateConstant(declaration.Value)
			if err == nil || err.Error() != tt.want {
				t.Fatalf("constant failure: %v; want %q", err, tt.want)
			}
			analyzer, err := analyzeSource(t, "const C = "+tt.expression+";")
			if err == nil || !reflect.DeepEqual(analyzer.Errors(), []string{tt.diagnostic}) {
				t.Fatalf("complete source diagnostics: %v", analyzer.Errors())
			}
		})
	}
	analyzer, err := analyzeSource(t, "const C = 5.5 div 2;")
	if err == nil || !reflect.DeepEqual(analyzer.Errors(), []string{"Syntax Error: Invalid Operands at 1:15"}) {
		t.Fatalf("mixed Float div diagnostics: %v", analyzer.Errors())
	}
}

func TestConstantArithmetic_TruncRejectsVariable(t *testing.T) {
	analyzer, err := analyzeSource(t, "var v := 3.75; const C = Trunc(v);")
	if err == nil || !reflect.DeepEqual(analyzer.Errors(), []string{"Constant expression expected at 1:26"}) {
		t.Fatalf("complete diagnostics: %v", analyzer.Errors())
	}
}
