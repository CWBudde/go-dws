package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func checkBytecodeIs(t *testing.T, source, want string) {
	t.Helper()
	for _, vm := range []bool{false, true} {
		output, err := captureRun(t, source, nil, func() { bytecodeMode = vm })
		if err != nil || output != want {
			t.Errorf("run (bytecode=%v): output %q, error %v", vm, output, err)
		}
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "input.dws")
	if err := os.WriteFile(path, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	savedOutput, savedSkip, savedDisassemble, savedVerbose := outputFile, skipTypeCheck, disassemble, compileVerbose
	t.Cleanup(func() {
		outputFile, skipTypeCheck, disassemble, compileVerbose = savedOutput, savedSkip, savedDisassemble, savedVerbose
	})
	outputFile, skipTypeCheck, disassemble, compileVerbose = "", false, false, false
	if err := compileScript(nil, []string{path}); err != nil {
		t.Fatal(err)
	}
	output, err := captureRun(t, "", []string{filepath.Join(dir, "input.dwc")}, nil)
	if err != nil || output != want {
		t.Errorf("precompiled: output %q, error %v", output, err)
	}
}

func TestBytecodeCLI_ClassIsExpressions(t *testing.T) {
	t.Run("class reference is not evaluated", func(t *testing.T) {
		checkBytecodeIs(t, "var Obj := TObject.Create; function Target: TClass; begin PrintLn('oops'); end; PrintLn(Obj is (Target()));", "True\n")
	})
	for _, rhs := range []string{"Meta", "(Meta)", "System.TObject", "Target()", "(Target())"} {
		t.Run(rhs, func(t *testing.T) {
			checkBytecodeIs(t, "var Obj: TObject; var Meta: TClass; function Target: TClass; begin end; PrintLn(Obj is "+rhs+");", "False\n")
		})
	}
	for _, name := range []string{"SameText", "StrBeginsWith"} {
		t.Run("shadow "+name, func(t *testing.T) {
			checkBytecodeIs(t, "function "+name+": TClass; begin end; var Obj: TObject; PrintLn(Obj is ("+name+"()));", "False\n")
		})
	}
}

func TestBytecodeCLI_BooleanIsExpressions(t *testing.T) {
	t.Run("boolean value is evaluated", func(t *testing.T) {
		checkBytecodeIs(t, "function Check: Boolean; begin PrintLn('called'); Result:=True; end; PrintLn(True is Check);", "called\nTrue\n")
	})
	t.Run("boolean", func(t *testing.T) {
		checkBytecodeIs(t, "var B: Boolean := false; PrintLn(false is B); PrintLn(true is False); PrintLn(true is (1 = 1));", "True\nFalse\nTrue\n")
	})
	for _, tt := range []struct{ name, source string }{
		{"unary", "PrintLn(true is (not false));"},
		{"nested unary", "PrintLn(false is (not (not false)));"},
		{"cast call", "PrintLn(true is (Boolean(1)));"},
		{"builtin call", "PrintLn(true is (StrBeginsWith('abc', 'a')));"},
		{"unary call", "PrintLn(true is (not Boolean(0)));"},
		{"routine call", "function Check: Boolean; begin end; PrintLn(false is (Check()));"},
		{"implicit call", "function Check: Boolean; begin end; PrintLn(false is (Check));"},
	} {
		t.Run(tt.name, func(t *testing.T) { checkBytecodeIs(t, tt.source, "True\n") })
	}
}

func TestBytecodeCLI_UncheckedImplicitRoutineIsRejected(t *testing.T) {
	output, err := captureRun(t, "function Check: Boolean; begin end; PrintLn(false is (Check));", nil, func() { bytecodeMode = true; typeCheck = false })
	if err == nil || !strings.Contains(err.Error(), "remove --type-check=false") || output != "" {
		t.Fatalf("implicit routine compiled: output %q; error %v", output, err)
	}
}
