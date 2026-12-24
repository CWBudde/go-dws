package interp

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/lexer"
	"github.com/cwbudde/go-dws/internal/parser"
)

// TestInterfaceReferenceTests runs all ported DWScript interface tests from testdata/interfaces/.
func TestInterfaceReferenceTests(t *testing.T) {
	interfaceDir := filepath.Join("../../testdata", "interfaces")
	pasFiles, err := filepath.Glob(filepath.Join(interfaceDir, "*.pas"))
	if err != nil {
		t.Fatal(err)
	}
	if len(pasFiles) == 0 {
		t.Fatalf("no interface reference scripts in %s", interfaceDir)
	}

	// Only these declaration-only scripts ship without a .txt file.
	// They must parse and execute without emitting even a blank line.
	silent := map[string]bool{
		"declare_emtpy_interface":          true, //nolint:misspell // Match the upstream .pas filename.
		"declare_interface":                true,
		"implement_interface1":             true,
		"interface_inheritance_declare":    true,
		"interface_inheritance_declare_ex": true,
	}

	for _, pasFile := range pasFiles {
		testName := strings.TrimSuffix(filepath.Base(pasFile), ".pas")
		t.Run(testName, func(t *testing.T) {
			source, err := os.ReadFile(pasFile)
			if err != nil {
				t.Fatal(err)
			}
			program := parseProgram(t, string(source))
			txtFile := strings.TrimSuffix(pasFile, ".pas") + ".txt"
			expected, err := os.ReadFile(txtFile)
			if err != nil && (!silent[testName] || !os.IsNotExist(err)) {
				t.Fatalf("reading expected output: %v", err)
			}

			var buf bytes.Buffer
			result := New(&buf).Eval(program)
			actual := buf.String()
			if isError(result) {
				if !bytes.Contains(expected, []byte("Errors >>>>")) {
					t.Fatalf("unexpected runtime error: %s", result.String())
				}
				actual = "Errors >>>>\n" + FormatRuntimeErrorValue(result) + "\nResult >>>>\n" + actual
			}
			if silent[testName] && actual != "" {
				t.Fatalf("expected no output, got %q", actual)
			}
			if normalizeOutput(actual) != normalizeOutput(string(expected)) {
				t.Errorf("output mismatch:\nExpected:\n%s\nActual:\n%s", expected, actual)
			}
		})
	}
}

// normalizeOutput normalizes output for comparison by trimming whitespace
func normalizeOutput(s string) string {
	// Trim trailing whitespace from each line and overall string
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " \t\r")
	}
	result := strings.Join(lines, "\n")
	return strings.TrimSpace(result)
}

// TestInterfaceDeclarationBasics tests basic interface declaration from reference tests
// Based on: declare_interface.pas, declare_empty_interface.pas
func TestInterfaceDeclarationBasics(t *testing.T) {
	tests := []struct {
		name   string
		source string
		error  bool
	}{
		{
			name: "simple interface declaration",
			source: `
				type
					IMyInterface = interface
						procedure DoSomething;
					end;
			`,
			error: false,
		},
		{
			name: "empty interface",
			source: `
				type
					IEmpty = interface
					end;
			`,
			error: false,
		},
		{
			name: "interface with multiple methods",
			source: `
				type
					ICounter = interface
						procedure Increment;
						function GetValue: Integer;
						procedure SetValue(v: Integer);
					end;
			`,
			error: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := lexer.New(tt.source)
			p := parser.New(l)
			program := p.ParseProgram()

			if len(p.Errors()) > 0 {
				if !tt.error {
					t.Errorf("Unexpected parse errors: %v", p.Errors())
				}
				return
			}

			if tt.error {
				t.Error("Expected parse error but got none")
				return
			}

			interp := New(nil)
			result := interp.Eval(program)

			if result != nil && result.Type() == "ERROR" {
				t.Errorf("Unexpected runtime error: %v", result.String())
			}
		})
	}
}

// TestInterfaceInheritanceBasics tests interface inheritance from reference tests
// Based on: interface_inheritance_declare.pas, interface_inheritance_declare_ex.pas
func TestInterfaceInheritanceBasics(t *testing.T) {
	source := `
		type
			IBase = interface
				procedure BaseMethod;
			end;

		type
			IDerived = interface(IBase)
				procedure DerivedMethod;
			end;
	`

	l := lexer.New(source)
	p := parser.New(l)
	program := p.ParseProgram()

	if len(p.Errors()) > 0 {
		t.Fatalf("Parse errors: %v", p.Errors())
	}

	interp := New(nil)
	result := interp.Eval(program)

	if result != nil && result.Type() == "ERROR" {
		t.Fatalf("Runtime error: %v", result.String())
	}

	// Verify both interfaces were registered
	if interp.lookupInterfaceInfo("ibase") == nil {
		t.Error("IBase interface should be registered")
	}

	if interp.lookupInterfaceInfo("iderived") == nil {
		t.Error("IDerived interface should be registered")
	}

	// Verify inheritance relationship
	derived := interp.lookupInterfaceInfo("iderived")
	if derived.Parent == nil {
		t.Fatal("IDerived should have parent interface")
	}

	if derived.Parent.Name != "IBase" {
		t.Errorf("Parent name = %s, want IBase", derived.Parent.Name)
	}

	// Verify method inheritance
	if !derived.HasMethod("DerivedMethod") {
		t.Error("IDerived should have DerivedMethod")
	}

	if !derived.HasMethod("BaseMethod") {
		t.Error("IDerived should inherit BaseMethod from IBase")
	}
}

// TestInterfaceImplementation tests class implementing interfaces from reference tests
// Based on: implement_interface1.pas
func TestInterfaceImplementation(t *testing.T) {
	source := `
		type
			IMyInterface = interface
				procedure DoSomething;
			end;

		type
			TMyClass = class(TObject, IMyInterface)
				procedure DoSomething; begin end;
			end;
	`

	l := lexer.New(source)
	p := parser.New(l)
	program := p.ParseProgram()

	if len(p.Errors()) > 0 {
		t.Fatalf("Parse errors: %v", p.Errors())
	}

	interp := New(nil)
	result := interp.Eval(program)

	if result != nil && result.Type() == "ERROR" {
		t.Fatalf("Runtime error: %v", result.String())
	}

	// Verify interface was registered
	iface := interp.lookupInterfaceInfo("imyinterface")
	if iface == nil {
		t.Fatal("IMyInterface should be registered")
	}

	// Verify class was registered
	class := mustLookupTestClass(t, interp, "TMyClass")

	// Verify class implements interface
	if !classImplementsInterface(class, iface) {
		t.Error("TMyClass should implement IMyInterface")
	}
}

// TestInterfaceMultipleImplementation tests class implementing multiple interfaces
// Based on: interface_multiple.pas
func TestInterfaceMultipleImplementation(t *testing.T) {
	source := `
		type
			IIntfA = interface
				procedure A;
			end;

		type
			IIntfB = interface
				procedure B;
			end;

		type
			TImpAB = class(TObject, IIntfA, IIntfB)
				procedure A; begin end;
				procedure B; begin end;
			end;
	`

	l := lexer.New(source)
	p := parser.New(l)
	program := p.ParseProgram()

	if len(p.Errors()) > 0 {
		t.Fatalf("Parse errors: %v", p.Errors())
	}

	interp := New(nil)
	result := interp.Eval(program)

	if result != nil && result.Type() == "ERROR" {
		t.Fatalf("Runtime error: %v", result.String())
	}

	// Verify all interfaces were registered
	ifaceA := interp.lookupInterfaceInfo("iintfa")
	if ifaceA == nil {
		t.Fatal("IIntfA should be registered")
	}

	ifaceB := interp.lookupInterfaceInfo("iintfb")
	if ifaceB == nil {
		t.Fatal("IIntfB should be registered")
	}

	// Verify class implements both interfaces
	class := mustLookupTestClass(t, interp, "TImpAB")
	if !classImplementsInterface(class, ifaceA) {
		t.Error("TImpAB should implement IIntfA")
	}

	if !classImplementsInterface(class, ifaceB) {
		t.Error("TImpAB should implement IIntfB")
	}
}
