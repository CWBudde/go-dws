package semantic

import (
	"testing"
)

// ============================================================================
// Expression Type Checking Tests
// ============================================================================

func TestArithmeticExpressions(t *testing.T) {
	tests := []struct {
		name  string
		input string
		valid bool
	}{
		{"integer addition", "var x := 3 + 5;", true},
		{"float addition", "var x := 3.14 + 2.86;", true},
		{"mixed addition", "var x := 3 + 2.5;", true}, // Integer + Float -> Float
		{"integer subtraction", "var x := 10 - 5;", true},
		{"integer multiplication", "var x := 4 * 5;", true},
		{"float division", "var x := 10.0 / 2.0;", true},
		{"string + number", "var x: String; x := 'hello' + 5;", false},
		{"number + string", "var x: Integer; x := 5 + 'hello';", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.valid {
				expectNoErrors(t, tt.input)
			} else {
				_, err := analyzeSource(t, tt.input)
				if err == nil {
					t.Errorf("expected error for: %s", tt.input)
				}
			}
		})
	}
}

func TestStringConcatenation(t *testing.T) {
	input := `var s := 'hello' + ' ' + 'world';`
	expectNoErrors(t, input)
}

func TestStringConcatenationError(t *testing.T) {
	input := `var s := 'hello' + 42;`
	expectError(t, input, "string concatenation requires both operands to be strings")
}

func TestIntegerOperations(t *testing.T) {
	input := `
		var a := 10 div 3;
		var b := 10 mod 3;
	`
	expectNoErrors(t, input)
}

func TestIntegerOperationsError(t *testing.T) {
	input := `var x := 3.14 div 2.0;`
	expectError(t, input, "requires integer operands")
}

func TestComparisonOperations(t *testing.T) {
	tests := []struct {
		name  string
		input string
		valid bool
	}{
		{"integer equality", "var b := 3 = 5;", true},
		{"integer inequality", "var b := 3 <> 5;", true},
		{"integer less than", "var b := 3 < 5;", true},
		{"integer greater than", "var b := 3 > 5;", true},
		{"string equality", "var b := 'a' = 'b';", true},
		{"string comparison", "var b := 'a' < 'b';", true},
		{"float comparison", "var b := 3.14 > 2.86;", true},
		{"mixed comparison", "var b := 3 < 2.5;", true}, // Integer vs Float
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.valid {
				expectNoErrors(t, tt.input)
			} else {
				_, err := analyzeSource(t, tt.input)
				if err == nil {
					t.Errorf("expected error for: %s", tt.input)
				}
			}
		})
	}
}

func TestLogicalOperations(t *testing.T) {
	input := `
		var a := true and false;
		var b := true or false;
		var c := true xor false;
		var d := not true;
	`
	expectNoErrors(t, input)
}

func TestLogicalOperationsError(t *testing.T) {
	// Test mixed type errors - logical operators require both operands to be same type
	tests := []struct {
		input string
		error string
	}{
		{"var x := 3 and true;", "Boolean, both Integer, or both the same enum type"},         // Mixed Integer/Boolean
		{"var x := false or 5;", "Boolean, both Integer, or both the same enum type"},         // Mixed Boolean/Integer
		{"var x := 'hello' or 'world';", "Boolean, both Integer, or both the same enum type"}, // Strings not supported
	}

	for _, tt := range tests {
		expectError(t, tt.input, tt.error)
	}
}

func TestUnaryOperations(t *testing.T) {
	input := `
		var a := -5;
		var b := +3.14;
		var c := not true;
	`
	expectNoErrors(t, input)
}

func TestUnaryOperationsError(t *testing.T) {
	tests := []struct {
		input string
		error string
	}{
		{"var x := -'hello';", "Numerical operand expected"},
		{"var x := not 'hello';", "Boolean or integer operand expected"}, // String not supported for NOT
	}

	for _, tt := range tests {
		expectError(t, tt.input, tt.error)
	}
}

// ============================================================================
// Character Literal Tests
// ============================================================================

func TestCharLiteralAsString(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{"char literal assignment to string", "var s: String := #65;"},
		{"char literal hex format", "var s: String := #$41;"},
		{"char literal CR", "var s: String := #13;"},
		{"char literal LF", "var s: String := #10;"},
		{"char literal inferred type", "var c := #65;"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			expectNoErrors(t, tt.input)
		})
	}
}

func TestCharLiteralInStringConcatenation(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{"concat char and string", "var s: String := 'Hello' + #65;"},
		{"concat string and char", "var s: String := #65 + 'Hello';"},
		{"concat multiple chars", "var s: String := #13 + #10;"},
		{"concat char between strings", "var s: String := 'Line1' + #13 + #10 + 'Line2';"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			expectNoErrors(t, tt.input)
		})
	}
}

func TestCharLiteralInComparison(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{"char equality", "var b := #65 = #65;"},
		{"char with string", "var b := #65 = 'A';"},
		{"string with char", "var b := 'A' = #65;"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			expectNoErrors(t, tt.input)
		})
	}
}

// ============================================================================
// Format Built-in Function Tests
// ============================================================================

func TestFormatBuiltInFunction(t *testing.T) {
	// Test valid Format calls with a declared array variable
	input := `
		type TIntArray = array [0..10] of Integer;
		var arr: TIntArray;
		var result: String;
		begin
			result := Format('Hello %d', arr);
		end;
	`
	expectNoErrors(t, input)
}

func TestFormatWrongNumberOfArguments(t *testing.T) {
	tests := []struct {
		input string
		error string
	}{
		{`var result := Format('test');`, "More arguments expected"},
		{`var result := Format('test', arr, 123);`, "Too many arguments"},
	}

	for _, test := range tests {
		expectError(t, test.input, test.error)
	}
}

func TestFormatWrongArgumentTypes(t *testing.T) {
	tests := []struct {
		input string
		error string
	}{
		{
			`var result := Format(42, arr);`, // First arg not string
			"Format() expects string as first argument",
		},
		{
			`var result := Format('test', 42);`, // Second arg not array
			"Format() expects array as second argument",
		},
	}

	for _, tt := range tests {
		expectError(t, tt.input, tt.error)
	}
}

// ============================================================================
// Context-Aware Expression Analysis Tests
// ============================================================================

func TestNilLiteralContextInference(t *testing.T) {
	tests := []struct {
		name  string
		input string
		valid bool
	}{
		{
			name: "nil to class variable",
			input: `
				type TMyClass = class
					Field: Integer;
				end;
				var obj: TMyClass;
				begin
					obj := nil;
				end;
			`,
			valid: true,
		},
		{
			name: "nil in class variable declaration",
			input: `
				type TMyClass = class
					Field: Integer;
				end;
				var obj: TMyClass := nil;
			`,
			valid: true,
		},
		{
			name: "nil to interface variable",
			input: `
				type IMyInterface = interface
					procedure DoSomething;
				end;
				var intf: IMyInterface;
				begin
					intf := nil;
				end;
			`,
			valid: true,
		},
		{
			name:  "nil inference without type annotation should fail",
			input: `var obj := nil;`,
			valid: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.valid {
				expectNoErrors(t, tt.input)
			} else {
				_, err := analyzeSource(t, tt.input)
				if err == nil {
					t.Errorf("expected error for: %s", tt.input)
				}
			}
		})
	}
}

func TestIntegerLiteralToFloatContextInference(t *testing.T) {
	tests := []struct {
		name  string
		input string
		valid bool
	}{
		{
			name:  "integer literal to float variable",
			input: `var x: Float := 42;`,
			valid: true,
		},
		{
			name: "integer literal to float in assignment",
			input: `
				var x: Float;
				begin
					x := 10;
				end;
			`,
			valid: true,
		},
		{
			name: "integer literal to float function parameter",
			input: `
				function TestFunc(x: Float): Float;
				begin
					Result := x * 2.0;
				end;
				var result := TestFunc(5);
			`,
			valid: true,
		},
		{
			name: "integer literal to float return value",
			input: `
				function GetFloat: Float;
				begin
					Result := 42;
				end;
			`,
			valid: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.valid {
				expectNoErrors(t, tt.input)
			} else {
				_, err := analyzeSource(t, tt.input)
				if err == nil {
					t.Errorf("expected error for: %s", tt.input)
				}
			}
		})
	}
}

func TestCallExpressionWithContext(t *testing.T) {
	// Test that call expressions can be analyzed with expected type context
	// This is currently a wrapper for future overload resolution
	input := `
		function GetValue: Integer;
		begin
			Result := 42;
		end;
		var x: Integer := GetValue();
	`
	expectNoErrors(t, input)
}
