package frontend

import "testing"

func TestCompile_GenericConstraints(t *testing.T) {
	for _, name := range []string{"array1-2", "binop_constraint", "constraint1", "record_constraint1", "declaration_params_error1", "declaration_params_error2", "declaration_params_error3"} {
		t.Run(name, func(t *testing.T) {
			base := "../GenericsFail/" + name
			assertDiagnostics(t, fixtureSource(t, base+".pas"), "", fixtureExpectation(t, base+".txt"))
		})
	}
	t.Run("subclasses and record aliases", func(t *testing.T) {
		assertDiagnostics(t, `type TBase = class end;
type TChild = class(TBase) end;
type R = record X: Integer; end;
type A = R;
type Pair<T: TBase; U: record> = record X: T; Y: U; end;
var P: Pair<TChild,A>;`, "", nil)
	})
	t.Run("arity at closer before comments", func(t *testing.T) {
		assertDiagnostics(t, `type Pair<T,U> = record X: T; Y: U; end;
var P: Pair<Integer  > {comment};`, "", []string{
			`Syntax Error: Expected 2 parameters (instead of 1) [line: 2, column: 22]`,
		})
	})
	t.Run("repeated invalid argument", func(t *testing.T) {
		assertDiagnostics(t, `type Box<T: record> = array of T;
var A: Box<Integer>;
var B: Box<Integer>;`, "", []string{
			`Syntax Error: Incompatible parameter types - "record" expected (instead of "Integer") [line: 2, column: 11]`,
			`Syntax Error: Incompatible parameter types - "record" expected (instead of "Integer") [line: 3, column: 11]`,
		})
	})
}

func TestCompile_GenericConstruction(t *testing.T) {
	assertDiagnostics(t, `type Box<T> = class end;
var B := new Box<Integer,String>;`, "", []string{
		`Syntax Error: Expected 1 parameters (instead of 2) [line: 2, column: 32]`,
	})
	assertDiagnostics(t, `type Box<T> = class end;
var B := new Box;`, "", []string{
		`Syntax Error: Generic parameters list expected [line: 2, column: 14]`,
	})
}
