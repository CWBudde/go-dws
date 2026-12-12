package frontend

import "testing"

func TestCompile_ArrayDimensionTypes(t *testing.T) {
	t.Run("unterminated associative dimension", func(t *testing.T) {
		const fixture = "../AssociativeFail/syntax1"
		assertDiagnostics(t, fixtureSource(t, fixture+".pas"), "", fixtureExpectation(t, fixture+".txt"))
	})
	t.Run("ordinal type before missing dimension", func(t *testing.T) {
		assertDiagnostics(t, "var a: array[Boolean, ] of Integer; Unknown;", "", []string{
			`Syntax Error: Expression expected [line: 1, column: 23]`,
		})
	})
	t.Run("invalid type at comma across comments", func(t *testing.T) {
		assertDiagnostics(t, "var a: array[String {index}\n  , 1..2] of Integer;", "", []string{
			`Syntax Error: Bound isn't of an ordinal type [line: 2, column: 3]`,
		})
	})
	t.Run("invalid type in last dimension", func(t *testing.T) {
		assertDiagnostics(t, "var a: array[1..2,Integer] of Integer;", "", []string{
			`Syntax Error: Bound isn't of an ordinal type [line: 1, column: 26]`,
		})
	})
	t.Run("constant needs a range", func(t *testing.T) {
		assertDiagnostics(t, "const N = 2;\nvar a: array[N, ] of Integer;", "", []string{
			`Syntax Error: ".." expected [line: 2, column: 15]`,
		})
	})
	t.Run("enum before and after a range", func(t *testing.T) {
		assertDiagnostics(t, fixtureSource(t, "../ArrayPass/array_static_enum_index.pas"), "", nil)
	})
	t.Run("separate and combined dimensions", func(t *testing.T) {
		assertDiagnostics(t, `var a: array[Integer] of array[String] of Integer;
var b: array[Boolean, 1..2, Boolean] of Integer;
b[False, 1, True] := a[3]['key'];`, "", nil)
	})
}

func TestCompile_NamedArrayDimensions(t *testing.T) {
	assertDiagnostics(t, fixtureSource(t, "../SimpleScripts/const_array4.pas"), "", nil)
	assertDiagnostics(t, `type TAxis = (X, Y);
type Grid = array[TAxis, Boolean] of Integer;
var G: Grid;
G[X,True] := 3;
PrintLn(G[Y,False]);`, "", nil)
}

func TestCompile_StaticArrayBounds(t *testing.T) {
	assertDiagnostics(t, fixtureSource(t, "array_static_bounds.pas"), "", fixtureExpectation(t, "array_static_bounds.txt"))
	assertDiagnostics(t, `var i: Integer;
type Grid = array[1..3, {second}
  i..4] of Boolean;
var a: array[1.. {upper}
  '2'] of Integer;
var b: array[3.. 1] of Integer;`, "", []string{
		`Syntax Error: Bound isn't a constant expression [line: 2, column: 23]`,
		`Syntax Error: Bound isn't of an ordinal type [line: 4, column: 16]`,
		`Syntax Error: Lower bound is greater than upper bound [line: 6, column: 16]`,
	})
}
