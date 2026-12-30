package dwscript_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/pkg/dwscript"
)

func TestCompileNamed(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "lib"), 0o700); err != nil {
		t.Fatal(err)
	}
	const source = `uses Numbers; PrintLn({$I %MAINFILE%}); {$I 'lib/first.inc'}`
	files := map[string]string{
		"Numbers.dws":    "PrintLn('ignore file on disk');",
		"Numbers.pas":    "unit Numbers; interface function Answer: Integer; implementation function Answer: Integer; begin Result:=42 end; end.",
		"lib/first.inc":  "{$INCLUDE_ONCE 'answer.inc'} {$INCLUDE_ONCE 'answer.inc'}",
		"lib/answer.inc": "PrintLn(Answer());",
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	ast, err := dwscript.New(dwscript.WithOutput(nil))
	if err != nil {
		t.Fatal(err)
	}
	vm, err := dwscript.New(dwscript.WithOutput(nil), dwscript.WithCompileMode(dwscript.CompileModeBytecode))
	if err != nil {
		t.Fatal(err)
	}
	name := filepath.Join(dir, "Numbers.dws")
	programs := make([]*dwscript.Program, 0, 2)
	for _, engine := range []*dwscript.Engine{ast, vm} {
		program, err := engine.CompileNamed(name, source)
		if err != nil {
			t.Fatal(err)
		}
		programs = append(programs, program)
	}
	for file := range files {
		if err := os.Remove(filepath.Join(dir, file)); err != nil {
			t.Fatal(err)
		}
	}
	// Running a checked AST program on the VM may trigger delayed lowering.
	// Every input needed to do that must already belong to the program.
	for _, program := range programs {
		for _, engine := range []*dwscript.Engine{ast, vm} {
			for range 2 {
				checkNamedOutput(t, engine, program, name+"\n42\n")
			}
		}
	}
}

func TestCompileNamedSourceLookup(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	if err := os.WriteFile("neighbor.inc", []byte("PrintLn('included');"), 0o600); err != nil {
		t.Fatal(err)
	}
	lib := t.TempDir()
	for path, body := range map[string]string{".": "wrong", lib: "explicit"} {
		unit := "unit U; interface implementation initialization PrintLn('" + body + "'); end."
		if err := os.WriteFile(filepath.Join(path, "U.pas"), []byte(unit), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, mode := range []dwscript.CompileMode{dwscript.CompileModeAST, dwscript.CompileModeBytecode} {
		t.Run(mode.String(), func(t *testing.T) {
			e, err := dwscript.New(dwscript.WithOutput(nil), dwscript.WithUnitSearchPaths(lib), dwscript.WithCompileMode(mode))
			if err != nil {
				t.Fatal(err)
			}
			const src = "uses U; {$include 'neighbor.inc'} PrintLn('main');"
			for name, want := range map[string]string{"app.dws": "explicit\nincluded\nmain\n", "<eval>": "explicit\nmain\n", "": "explicit\nmain\n"} {
				p, err := e.CompileNamed(name, src)
				if err != nil {
					t.Fatal(err)
				}
				checkNamedOutput(t, e, p, want)
			}
			if got, err := e.Eval(src); err != nil || got == nil || got.Output != "explicit\nmain\n" {
				t.Errorf("unnamed source: %+v, %v", got, err)
			}
			checkMissingInclude(t, e)
		})
	}
}

func checkNamedOutput(t *testing.T, e *dwscript.Engine, p *dwscript.Program, want string) {
	t.Helper()
	got, err := e.Run(p)
	if err != nil || got == nil || !got.Success || got.Output != want {
		t.Fatalf("run = %+v, %v, want output %q", got, err, want)
	}
}

func checkMissingInclude(t *testing.T, e *dwscript.Engine) {
	t.Helper()
	p, err := e.CompileNamed("app.dws", "PrintLn('before');\n{$I 'missing.inc'}")
	var problem *dwscript.CompileError
	if p != nil || !errors.As(err, &problem) || len(problem.Errors) == 0 || problem.Errors[0].Line != 2 || !strings.Contains(err.Error(), "missing.inc") {
		t.Errorf("missing include: program %v, error %v", p, err)
	}
}
