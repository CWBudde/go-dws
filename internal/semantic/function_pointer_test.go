package semantic

import (
	"testing"

	"github.com/cwbudde/go-dws/internal/lexer"
	"github.com/cwbudde/go-dws/internal/parser"
)

// TestFunctionPointerTypeDeclaration tests valid function pointer type declarations.
func TestFunctionPointerTypeDeclaration(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{
			name: "simple function pointer",
			input: `
				type TComparator = function(a, b: Integer): Integer;
			`,
		},
		{
			name: "simple procedure pointer",
			input: `
				type TCallback = procedure(msg: String);
			`,
		},
		{
			name: "function pointer with no parameters",
			input: `
				type TGetter = function(): Integer;
			`,
		},
		{
			name: "procedure pointer with no parameters",
			input: `
				type TAction = procedure();
			`,
		},
		{
			name: "method pointer (of object)",
			input: `
				type TNotifyEvent = procedure(Sender: TObject) of object;
			`,
		},
		{
			name: "function pointer with multiple parameters",
			input: `
				type TProcessor = function(x, y, z: Integer): Boolean;
			`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := lexer.New(tt.input)
			p := parser.New(l)
			program := p.ParseProgram()
			if len(p.Errors()) != 0 {
				t.Fatalf("parser errors: %v", p.Errors())
			}

			a := NewAnalyzer()
			err := a.Analyze(program)
			if err != nil {
				t.Errorf("expected no semantic errors, got: %v", err)
			}
			if len(a.Errors()) != 0 {
				t.Errorf("expected no errors, got: %v", a.Errors())
			}
		})
	}
}

// TestFunctionPointerTypeDeclarationErrors tests invalid function pointer type declarations.
func TestFunctionPointerTypeDeclarationErrors(t *testing.T) {
	tests := []struct {
		name        string
		input       string
		expectedErr string
	}{
		{
			name: "duplicate parameter names",
			input: `
				type TBadFunc = function(x, x: Integer): Integer;
			`,
			expectedErr: "duplicate parameter name",
		},
		{
			name: "non-existent parameter type",
			input: `
				type TBadFunc = function(x: UnknownType): Integer;
			`,
			expectedErr: "unknown parameter type",
		},
		{
			name: "non-existent return type",
			input: `
				type TBadFunc = function(x: Integer): UnknownType;
			`,
			expectedErr: "unknown return type",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := lexer.New(tt.input)
			p := parser.New(l)
			program := p.ParseProgram()
			if len(p.Errors()) != 0 {
				t.Fatalf("parser errors: %v", p.Errors())
			}

			a := NewAnalyzer()
			err := a.Analyze(program)
			if err == nil {
				t.Errorf("expected semantic error containing '%s', got no error", tt.expectedErr)
				return
			}

			if !ErrorMatches(err.Error(), tt.expectedErr) {
				t.Errorf("expected error containing '%s', got: %v", tt.expectedErr, err)
			}
		})
	}
}

// TestAddressOfExpression tests valid address-of expressions.
func TestAddressOfExpression(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{
			name: "address of function",
			input: `
				function Add(a, b: Integer): Integer;
				begin
					Result := a + b;
				end;

				type TBinaryOp = function(x, y: Integer): Integer;
				var f: TBinaryOp;
				begin
					f := @Add;
				end.
			`,
		},
		{
			name: "address of procedure",
			input: `
				procedure PrintMsg(msg: String);
				begin
					PrintLn(msg);
				end;

				type TCallback = procedure(msg: String);
				var p: TCallback;
				begin
					p := @PrintMsg;
				end.
			`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := lexer.New(tt.input)
			p := parser.New(l)
			program := p.ParseProgram()
			if len(p.Errors()) != 0 {
				t.Fatalf("parser errors: %v", p.Errors())
			}

			a := NewAnalyzer()
			err := a.Analyze(program)
			if err != nil {
				t.Errorf("expected no semantic errors, got: %v", err)
			}
			if len(a.Errors()) != 0 {
				t.Errorf("expected no errors, got: %v", a.Errors())
			}
		})
	}
}

// TestAddressOfExpressionErrors tests invalid address-of expressions.
func TestAddressOfExpressionErrors(t *testing.T) {
	tests := []struct {
		name        string
		input       string
		expectedErr string
	}{
		{
			name: "address of undefined function",
			input: `
				type TFunc = function(): Integer;
				var f: TFunc;
				begin
					f := @UndefinedFunc;
				end.
			`,
			expectedErr: "Unknown name",
		},
		{
			name: "address of variable (not a function)",
			input: `
				type TFunc = function(): Integer;
				var x: Integer;
				var f: TFunc;
				begin
					x := 42;
					f := @x;
				end.
			`,
			expectedErr: `unexpected "@"`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := lexer.New(tt.input)
			p := parser.New(l)
			program := p.ParseProgram()
			if len(p.Errors()) != 0 {
				t.Fatalf("parser errors: %v", p.Errors())
			}

			a := NewAnalyzer()
			err := a.Analyze(program)
			if err == nil {
				t.Errorf("expected semantic error containing '%s', got no error", tt.expectedErr)
				return
			}

			if !ErrorMatches(err.Error(), tt.expectedErr) {
				t.Errorf("expected error containing '%s', got: %v", tt.expectedErr, err)
			}
		})
	}
}

// TestFunctionPointerAssignment tests function pointer assignment compatibility.
func TestFunctionPointerAssignment(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{
			name: "compatible function pointer assignment",
			input: `
				function Add(a, b: Integer): Integer;
				begin
					Result := a + b;
				end;

				type TBinaryOp = function(x, y: Integer): Integer;
				var op: TBinaryOp;
				begin
					op := @Add;
				end.
			`,
		},
		{
			name: "compatible procedure pointer assignment",
			input: `
				procedure PrintMsg(msg: String);
				begin
					PrintLn(msg);
				end;

				type TCallback = procedure(s: String);
				var callback: TCallback;
				begin
					callback := @PrintMsg;
				end.
			`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := lexer.New(tt.input)
			p := parser.New(l)
			program := p.ParseProgram()
			if len(p.Errors()) != 0 {
				t.Fatalf("parser errors: %v", p.Errors())
			}

			a := NewAnalyzer()
			err := a.Analyze(program)
			if err != nil {
				t.Errorf("expected no semantic errors, got: %v", err)
			}
			if len(a.Errors()) != 0 {
				t.Errorf("expected no errors, got: %v", a.Errors())
			}
		})
	}
}

// TestFunctionPointerAssignmentErrors tests incompatible function pointer assignments.
func TestFunctionPointerAssignmentErrors(t *testing.T) {
	tests := []struct {
		name        string
		input       string
		expectedErr string
	}{
		{
			name: "incompatible parameter count",
			input: `
				function Add(a, b: Integer): Integer;
				begin
					Result := a + b;
				end;

				type TUnaryOp = function(x: Integer): Integer;
				var op: TUnaryOp;
				begin
					op := @Add;
				end.
			`,
			expectedErr: "incompatible types", // Generic assignment error
		},
		{
			name: "incompatible parameter types",
			input: `
				function ProcessInt(x: Integer): Integer;
				begin
					Result := x * 2;
				end;

				type TStringFunc = function(s: String): Integer;
				var f: TStringFunc;
				begin
					f := @ProcessInt;
				end.
			`,
			expectedErr: "incompatible types",
		},
		{
			name: "incompatible return types",
			input: `
				function GetInt(): Integer;
				begin
					Result := 42;
				end;

				type TStringGetter = function(): String;
				var getter: TStringGetter;
				begin
					getter := @GetInt;
				end.
			`,
			expectedErr: "incompatible types",
		},
		{
			name: "function vs procedure mismatch",
			input: `
				procedure DoNothing();
				begin
				end;

				type TIntFunc = function(): Integer;
				var f: TIntFunc;
				begin
					f := @DoNothing;
				end.
			`,
			expectedErr: "incompatible types",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := lexer.New(tt.input)
			p := parser.New(l)
			program := p.ParseProgram()
			if len(p.Errors()) != 0 {
				t.Fatalf("parser errors: %v", p.Errors())
			}

			a := NewAnalyzer()
			err := a.Analyze(program)
			if err == nil {
				t.Errorf("expected semantic error containing '%s', got no error", tt.expectedErr)
				return
			}

			if !ErrorMatches(err.Error(), tt.expectedErr) {
				t.Errorf("expected error containing '%s', got: %v", tt.expectedErr, err)
			}
		})
	}
}

// TestFunctionPointerCall tests valid function pointer calls.
func TestFunctionPointerCall(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{
			name: "function pointer call with correct arguments",
			input: `
				function Add(a, b: Integer): Integer;
				begin
					Result := a + b;
				end;

				type TBinaryOp = function(x, y: Integer): Integer;
				var op: TBinaryOp;
				var result: Integer;
				begin
					op := @Add;
					result := op(5, 3);
				end.
			`,
		},
		{
			name: "procedure pointer call",
			input: `
				procedure PrintMsg(msg: String);
				begin
					PrintLn(msg);
				end;

				type TCallback = procedure(s: String);
				var callback: TCallback;
				begin
					callback := @PrintMsg;
					callback('Hello');
				end.
			`,
		},
		{
			name: "function pointer call with no arguments",
			input: `
				function GetAnswer(): Integer;
				begin
					Result := 42;
				end;

				type TGetter = function(): Integer;
				var getter: TGetter;
				var answer: Integer;
				begin
					getter := @GetAnswer;
					answer := getter();
				end.
			`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := lexer.New(tt.input)
			p := parser.New(l)
			program := p.ParseProgram()
			if len(p.Errors()) != 0 {
				t.Fatalf("parser errors: %v", p.Errors())
			}

			a := NewAnalyzer()
			err := a.Analyze(program)
			if err != nil {
				t.Errorf("expected no semantic errors, got: %v", err)
			}
			if len(a.Errors()) != 0 {
				t.Errorf("expected no errors, got: %v", a.Errors())
			}
		})
	}
}

// TestFunctionPointerCallErrors tests invalid function pointer calls.
func TestFunctionPointerCallErrors(t *testing.T) {
	tests := []struct {
		name        string
		input       string
		expectedErr string
	}{
		{
			name: "wrong number of arguments",
			input: `
				function Add(a, b: Integer): Integer;
				begin
					Result := a + b;
				end;

				type TBinaryOp = function(x, y: Integer): Integer;
				var op: TBinaryOp;
				var result: Integer;
				begin
					op := @Add;
					result := op(5);
				end.
			`,
			expectedErr: "More arguments expected",
		},
		{
			name: "wrong argument types",
			input: `
				function Add(a, b: Integer): Integer;
				begin
					Result := a + b;
				end;

				type TBinaryOp = function(x, y: Integer): Integer;
				var op: TBinaryOp;
				var result: Integer;
				begin
					op := @Add;
					result := op('hello', 3);
				end.
			`,
			expectedErr: `Argument 0 expects type "Integer" instead of "String"`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := lexer.New(tt.input)
			p := parser.New(l)
			program := p.ParseProgram()
			if len(p.Errors()) != 0 {
				t.Fatalf("parser errors: %v", p.Errors())
			}

			a := NewAnalyzer()
			err := a.Analyze(program)
			if err == nil {
				t.Errorf("expected semantic error containing '%s', got no error", tt.expectedErr)
				return
			}

			if !ErrorMatches(err.Error(), tt.expectedErr) {
				t.Errorf("expected error containing '%s', got: %v", tt.expectedErr, err)
			}
		})
	}
}

// TestFunctionPointerTypeInference tests that function pointer types are correctly inferred.
func TestFunctionPointerTypeInference(t *testing.T) {
	input := `
		function Multiply(a, b: Integer): Integer;
		begin
			Result := a * b;
		end;

		type TBinaryOp = function(x, y: Integer): Integer;
		var op: TBinaryOp;
		var x: Integer;
		var y: Integer;
		var result: Integer;
		begin
			op := @Multiply;
			x := 5;
			y := 3;
			result := op(x, y);
		end.
	`

	l := lexer.New(input)
	p := parser.New(l)
	program := p.ParseProgram()
	if len(p.Errors()) != 0 {
		t.Fatalf("parser errors: %v", p.Errors())
	}

	a := NewAnalyzer()
	err := a.Analyze(program)
	if err != nil {
		t.Errorf("expected no semantic errors, got: %v", err)
	}
	if len(a.Errors()) != 0 {
		t.Errorf("expected no errors, got: %v", a.Errors())
	}

	// Verify that the function pointer type was registered
	if _, exists := a.functionPointers["TBinaryOp"]; !exists {
		t.Errorf("expected function pointer type 'TBinaryOp' to be registered")
	}
}

// TestMultipleFunctionPointerTypes tests using multiple function pointer types.
func TestMultipleFunctionPointerTypes(t *testing.T) {
	input := `
		type TComparator = function(a, b: Integer): Integer;
		type TCallback = procedure(msg: String);
		type TGetter = function(): Boolean;

		function Compare(x, y: Integer): Integer;
		begin
			if x < y then Result := -1
			else if x > y then Result := 1
			else Result := 0;
		end;

		procedure Notify(s: String);
		begin
			PrintLn(s);
		end;

		function IsReady(): Boolean;
		begin
			Result := true;
		end;

		var cmp: TComparator;
		var cb: TCallback;
		var getter: TGetter;
		begin
			cmp := @Compare;
			cb := @Notify;
			getter := @IsReady;
		end.
	`

	l := lexer.New(input)
	p := parser.New(l)
	program := p.ParseProgram()
	if len(p.Errors()) != 0 {
		t.Fatalf("parser errors: %v", p.Errors())
	}

	a := NewAnalyzer()
	err := a.Analyze(program)
	if err != nil {
		t.Errorf("expected no semantic errors, got: %v", err)
	}
	if len(a.Errors()) != 0 {
		t.Errorf("expected no errors, got: %v", a.Errors())
	}

	// Verify all function pointer types were registered
	expectedTypes := []string{"TComparator", "TCallback", "TGetter"}
	for _, typeName := range expectedTypes {
		if _, exists := a.functionPointers[typeName]; !exists {
			t.Errorf("expected function pointer type '%s' to be registered", typeName)
		}
	}
}

// TestFunctionPointerVarDeclaration tests declaring variables with function pointer types.
func TestFunctionPointerVarDeclaration(t *testing.T) {
	input := `
		type TFunc = function(x: Integer): Integer;
		var f: TFunc;
		begin
		end.
	`

	l := lexer.New(input)
	p := parser.New(l)
	program := p.ParseProgram()
	if len(p.Errors()) != 0 {
		t.Fatalf("parser errors: %v", p.Errors())
	}

	a := NewAnalyzer()
	err := a.Analyze(program)
	if err != nil {
		t.Errorf("expected no semantic errors, got: %v", err)
	}
	if len(a.Errors()) != 0 {
		t.Errorf("expected no errors, got: %v", a.Errors())
	}

	// Verify the variable was registered with the correct type
	sym, ok := a.symbols.Resolve("f")
	if !ok {
		t.Errorf("expected variable 'f' to be in symbol table")
	}
	// The type should be a TypeAlias that wraps a FunctionPointerType
	if sym != nil && sym.Type != nil {
		// Just verify it's not nil - detailed type checking is done in other tests
		if sym.Type.TypeKind() != "FUNCTION_POINTER" && sym.Type.TypeKind() != "TYPE_ALIAS" {
			t.Errorf("expected variable 'f' to have function pointer or alias type, got: %s", sym.Type.TypeKind())
		}
	}
}

// ============================================================================
// ============================================================================

// TestImplicitFunctionToPointerConversion tests that functions are implicitly
// converted to function pointers when used as values (without @ operator).
func TestImplicitFunctionToPointerConversion(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{
			name: "pass function as argument without @ operator",
			input: `
				type TFnType = function(x: Float): Float;

				function First(f: TFnType): Float;
				begin
					Result := f(1.0) + 2.0;
				end;

				function Second(f: Float): Float;
				begin
					Result := f / 2.0;
				end;

				var result: Float;
				begin
					result := First(Second);
				end.
			`,
		},
		{
			name: "assign function to function pointer variable without @ operator",
			input: `
				function Add(a, b: Integer): Integer;
				begin
					Result := a + b;
				end;

				type TBinaryOp = function(x, y: Integer): Integer;
				var op: TBinaryOp;
				begin
					op := Add;
				end.
			`,
		},
		{
			name: "assign procedure to procedure pointer variable without @ operator",
			input: `
				procedure PrintMsg(msg: String);
				begin
					PrintLn(msg);
				end;

				type TCallback = procedure(s: String);
				var callback: TCallback;
				begin
					callback := PrintMsg;
				end.
			`,
		},
		{
			name: "pass multiple functions as arguments",
			input: `
				type TFunc = function(x: Integer): Integer;

				function Apply(f: TFunc; g: TFunc; value: Integer): Integer;
				begin
					Result := f(g(value));
				end;

				function Double(x: Integer): Integer;
				begin
					Result := x * 2;
				end;

				function Increment(x: Integer): Integer;
				begin
					Result := x + 1;
				end;

				var result: Integer;
				begin
					result := Apply(Double, Increment, 5);
				end.
			`,
		},
		{
			name: "function pointer with no parameters",
			input: `
				function GetAnswer(): Integer;
				begin
					Result := 42;
				end;

				type TGetter = function(): Integer;
				var getter: TGetter;
				begin
					getter := GetAnswer;
				end.
			`,
		},
		{
			name: "inline function pointer type",
			input: `
				function Add(a, b: Integer): Integer;
				begin
					Result := a + b;
				end;

				var op: function(x, y: Integer): Integer;
				begin
					op := Add;
				end.
			`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := lexer.New(tt.input)
			p := parser.New(l)
			program := p.ParseProgram()
			if len(p.Errors()) != 0 {
				t.Fatalf("parser errors: %v", p.Errors())
			}

			a := NewAnalyzer()
			err := a.Analyze(program)
			if err != nil {
				t.Errorf("expected no semantic errors, got: %v", err)
			}
			if len(a.Errors()) != 0 {
				t.Errorf("expected no errors, got: %v", a.Errors())
			}
		})
	}
}

// TestImplicitFunctionToPointerConversionErrors tests error cases where
// implicit conversion should fail due to signature mismatches.
func TestImplicitFunctionToPointerConversionErrors(t *testing.T) {
	tests := []struct {
		name        string
		input       string
		expectedErr string
	}{
		{
			name: "incompatible parameter count",
			input: `
				type TUnaryOp = function(x: Integer): Integer;

				function Add(a, b: Integer): Integer;
				begin
					Result := a + b;
				end;

				var op: TUnaryOp;
				begin
					op := Add;
				end.
			`,
			expectedErr: "incompatible types",
		},
		{
			name: "incompatible parameter types",
			input: `
				type TStringFunc = function(s: String): Integer;

				function ProcessInt(x: Integer): Integer;
				begin
					Result := x * 2;
				end;

				var f: TStringFunc;
				begin
					f := ProcessInt;
				end.
			`,
			expectedErr: "incompatible types",
		},
		{
			name: "incompatible return types",
			input: `
				type TFunc = function(x: Integer): String;

				function Double(x: Integer): Integer;
				begin
					Result := x * 2;
				end;

				var f: TFunc;
				begin
					f := Double;
				end.
			`,
			expectedErr: "incompatible types",
		},
		{
			name: "function vs procedure mismatch",
			input: `
				type TFunc = function(x: Integer): Integer;

				procedure DoSomething(x: Integer);
				begin
					PrintLn(x);
				end;

				var f: TFunc;
				begin
					f := DoSomething;
				end.
			`,
			expectedErr: "Assignment's right-side-argument has no return type",
		},
		{
			name: "passing wrong function signature as argument",
			input: `
				type TFunc = function(x: Float): Float;

				function Apply(f: TFunc): Float;
				begin
					Result := f(1.0);
				end;

				function WrongFunc(x: Integer): Integer;
				begin
					Result := x;
				end;

				var result: Float;
				begin
					result := Apply(WrongFunc);
				end.
			`,
			// The unusable argument is reported once; its fallback type is not
			// checked against the parameter again.
			expectedErr: "More arguments expected",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := lexer.New(tt.input)
			p := parser.New(l)
			program := p.ParseProgram()
			if len(p.Errors()) != 0 {
				t.Fatalf("parser errors: %v", p.Errors())
			}

			a := NewAnalyzer()
			err := a.Analyze(program)
			if err == nil {
				t.Errorf("expected semantic error containing '%s', got no error", tt.expectedErr)
				return
			}

			if !ErrorMatches(err.Error(), tt.expectedErr) {
				t.Errorf("expected error containing '%s', got: %v", tt.expectedErr, err)
			}
		})
	}
}

// TestBothExplicitAndImplicitConversion tests that both @ operator and implicit
// conversion work correctly in the same program.
func TestBothExplicitAndImplicitConversion(t *testing.T) {
	input := `
		type TBinaryOp = function(x, y: Integer): Integer;

		function Add(a, b: Integer): Integer;
		begin
			Result := a + b;
		end;

		function Sub(a, b: Integer): Integer;
		begin
			Result := a - b;
		end;

		var op1, op2: TBinaryOp;
		begin
			op1 := @Add;     // Explicit with @
			op2 := Sub;      // Implicit without @
		end.
	`

	l := lexer.New(input)
	p := parser.New(l)
	program := p.ParseProgram()
	if len(p.Errors()) != 0 {
		t.Fatalf("parser errors: %v", p.Errors())
	}

	a := NewAnalyzer()
	err := a.Analyze(program)
	if err != nil {
		t.Errorf("expected no semantic errors, got: %v", err)
	}
	if len(a.Errors()) != 0 {
		t.Errorf("expected no errors, got: %v", a.Errors())
	}
}

// TestAddressOfBuiltinOptionalArity ensures a pointer to a builtin with
// optional parameters keeps the required arity callable. Expanding the nominal
// signature to every optional parameter would reject `f('a', 'abc')` even
// though Pos itself accepts two arguments.
func TestAddressOfBuiltinOptionalArity(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{
			name: "pointer to Pos called with required arguments",
			input: `
				var f := @Pos;
				begin
					PrintLn(f('a', 'abc'));
				end.
			`,
		},
		{
			name: "pointer to Pos called with the optional argument",
			input: `
				var f := @Pos;
				begin
					PrintLn(f('a', 'abca', 2));
				end.
			`,
		},
		{
			name: "pointer to Trim called with required arguments",
			input: `
				var f := @Trim;
				begin
					PrintLn(f('  x  '));
				end.
			`,
		},
		{
			name: "pointer to IntToHex called with all arguments",
			input: `
				var f := @IntToHex;
				begin
					PrintLn(f(5, 1));
				end.
			`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := lexer.New(tt.input)
			p := parser.New(l)
			program := p.ParseProgram()
			if len(p.Errors()) != 0 {
				t.Fatalf("parser errors: %v", p.Errors())
			}

			a := NewAnalyzer()
			if err := a.Analyze(program); err != nil {
				t.Errorf("expected no semantic errors, got: %v", err)
			}
			if len(a.Errors()) != 0 {
				t.Errorf("expected no errors, got: %v", a.Errors())
			}
		})
	}
}

// TestAddressOfBuiltinArityErrors ensures the relaxed arity range for builtin
// pointers still rejects calls outside it.
func TestAddressOfBuiltinArityErrors(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{
			name: "too few arguments for Pos pointer",
			input: `
				var f := @Pos;
				begin
					PrintLn(f('a'));
				end.
			`,
		},
		{
			name: "too many arguments for Pos pointer",
			input: `
				var f := @Pos;
				begin
					PrintLn(f('a', 'abc', 1, 2));
				end.
			`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := lexer.New(tt.input)
			p := parser.New(l)
			program := p.ParseProgram()
			if len(p.Errors()) != 0 {
				t.Fatalf("parser errors: %v", p.Errors())
			}

			a := NewAnalyzer()
			_ = a.Analyze(program)
			if len(a.Errors()) == 0 {
				t.Error("expected a semantic error for the invalid argument count, got none")
			}
		})
	}
}

// TestFunctionPointerValueSemantics covers a function-pointer variable used as a
// value: taking its address is the identity, and nil is assignable to it.
func TestFunctionPointerValueSemantics(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{
			name: "address-of a function-pointer variable",
			input: `
				type TOnF = procedure(response: Integer);
				procedure Show(response: Integer); begin PrintLn(response); end;
				var f : TOnF;
				f := @Show;
				var g : TOnF;
				g := @f;
			`,
		},
		{
			name: "function-pointer variable as an argument via address-of",
			input: `
				type TOnF = procedure(response: Integer);
				type TC = class function Go(a : TOnF) : Integer; begin Result := 1; end; end;
				var f : TOnF;
				var c := new TC;
				PrintLn(c.Go(@f));
			`,
		},
		{
			name: "nil assigned to a function-pointer variable",
			input: `
				type TOnF = procedure(response: Integer);
				var f : TOnF;
				f := nil;
			`,
		},
		{
			name: "nil passed for a function-pointer parameter",
			input: `
				type TOnF = procedure(response: Integer);
				type TC = class function Go(a : TOnF) : Integer; begin Result := 1; end; end;
				var c := new TC;
				PrintLn(c.Go(nil));
			`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := analyzeSource(t, tt.input); err != nil {
				t.Errorf("Expected no errors, got: %v", err)
			}
		})
	}
}

// TestAddressOfNonCallableStillRejected guards that the function-pointer
// identity case did not loosen the error for a genuinely non-callable symbol.
func TestAddressOfNonCallableStillRejected(t *testing.T) {
	input := `
		var x : Integer;
		var y := @x;
	`
	analyzer, err := analyzeSource(t, input)
	if err == nil {
		t.Fatal("Expected an error for taking the address of an Integer variable")
	}
	found := false
	for _, errMsg := range analyzer.Errors() {
		if containsString(errMsg, `unexpected "@"`) {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("Expected an unexpected '@' error, got: %v", analyzer.Errors())
	}
}
