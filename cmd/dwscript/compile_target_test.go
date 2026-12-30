package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cwbudde/go-dws/internal/backend"
)

func TestCompileTargetHelp(t *testing.T) {
	out, err := exec.CommandContext(t.Context(), testCLI(t), "compile", "--help").CombinedOutput()
	if err != nil {
		t.Fatalf("compile --help: %v, %s", err, out)
	}
	for _, want := range []string{"--target", "bytecode", ".dwc", "--target ir", ".ir", "--target js", ".js", "--target wasm", ".wasm.js", "Node.js 22"} {
		if !strings.Contains(string(out), want) {
			t.Errorf("compile --help missing %q in %s", want, out)
		}
	}
}

func TestCompileTargetBytecode(t *testing.T) {
	dir := t.TempDir()
	path := writeCompileFile(t, dir, "program.dws", "PrintLn(42);")
	output := filepath.Join(dir, "program.dwc")
	want := "Compiled " + path + " -> " + output + "\n"
	if got := checkCompileCLI(t, 0, want, "compile", path); got != "" {
		t.Errorf("default compile stderr = %q", got)
	}
	data, err := os.ReadFile(output)
	if err != nil || len(data) == 0 {
		t.Fatalf("reading default bytecode: %v, %d bytes", err, len(data))
	}
	writeCompileFile(t, dir, "program.dwc", "replace me")
	got := checkCompileCLI(t, 0, "", "compile", "--target", "bytecode", "--verbose", "--disassemble", path)
	if !strings.Contains(got, "Disassembled Bytecode") || !strings.Contains(got, "Bytecode written to "+output) {
		t.Errorf("bytecode stderr = %q", got)
	}
	if explicit, err := os.ReadFile(output); err != nil || !bytes.Equal(explicit, data) {
		t.Errorf("explicit bytecode differs from default: %v", err)
	}
}

func TestCompileTargetIR(t *testing.T) {
	dir := t.TempDir()
	path := writeCompileFile(t, dir, "program.dws", "\uFEFF{$INCLUDE loop.inc}")
	writeCompileFile(t, dir, "loop.inc", "for var n:=1 to 5 do PrintLn(n);")
	output := filepath.Join(dir, "program.ir")
	want := "Compiled " + path + " -> " + output + "\n"
	if got := checkCompileCLI(t, 0, want, "compile", path, "--target=ir"); got != "" {
		t.Errorf("compile stderr = %q", got)
	}
	dump, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{`func f0 "$program"() -> void`, " = phi ", "branch ", "call f", "builtin "} {
		if !strings.Contains(string(dump), part) {
			t.Errorf("IR missing %q in %s", part, dump)
		}
	}

	custom := filepath.Join(dir, "dump.txt")
	got := checkCompileCLI(t, 0, "", "compile", "--target", "ir", "-o", custom, "-v", path)
	if !strings.Contains(got, "IR written to "+custom) || strings.Contains(got, "Bytecode") {
		t.Errorf("verbose IR stderr = %q", got)
	}
	if data, err := os.ReadFile(custom); err != nil || !bytes.Equal(data, dump) {
		t.Errorf("custom output differs from default: %v, %s", err, data)
	}
	checkDirEntries(t, dir, "dump.txt", "loop.inc", "program.dws", "program.ir")
}

func TestCompileTargetJS(t *testing.T) {
	dir := t.TempDir()
	path := writeCompileFile(t, dir, "program.dws", "\uFEFF{$INCLUDE loop.inc}")
	writeCompileFile(t, dir, "Seed.pas", "unit Seed; interface implementation initialization PrintLn('init'); end.")
	writeCompileFile(t, dir, "loop.inc", "uses Seed; for var n:=1 to 3 do PrintLn(n);")
	output := filepath.Join(dir, "program.js")
	want := "Compiled " + path + " -> " + output + "\n"
	if got := checkCompileCLI(t, 0, want, "compile", path, "--target=js"); got != "" {
		t.Errorf("compile stderr = %q", got)
	}
	custom := filepath.Join(dir, "custom.mjs")
	got := checkCompileCLI(t, 0, "", "compile", "--target", "js", "-o", custom, "-v", path)
	if !strings.Contains(got, "JavaScript written to "+custom) || strings.Contains(got, "Bytecode") {
		t.Errorf("verbose JS stderr = %q", got)
	}
	checkNodeOutput(t, "init\n1\n2\n3\n", output, custom)
	checkDirEntries(t, dir, "Seed.pas", "custom.mjs", "loop.inc", "program.dws", "program.js")
}

func TestCompileTargetJSVariantOwnership(t *testing.T) {
	dir := t.TempDir()
	path := writeCompileFile(t, dir, "values.dws", `
		type TBox = class(IInterface)
			destructor Destroy; override;
			begin PrintLn('drop') end;
		end;
		procedure Show(v: Variant);
		begin
			PrintLn(v);
		end;
		var i: IInterface;
		Show(i);
		i := new TBox;
		Show(i);
		i := nil;
		Show(Null);
		Show(JSON.Parse('null'));
		PrintLn('end');`)
	// Use a single program, without JS_CODEGEN or an expectation file.
	// The production emitter must preserve distinct nulls and cleanup.
	const want = "nil\nTInterfaceSymbol\ndrop\nNull\nnull\nend\n"
	checkCompileCLI(t, 0, want, "run", path)
	output := filepath.Join(dir, "values.js")
	checkCompileCLI(t, 0, "Compiled "+path+" -> "+output+"\n", "compile", "--target=js", path)
	checkNodeOutput(t, want, output)
}

func TestCompileTargetJSVariantInterfaceEquality(t *testing.T) {
	dir := t.TempDir()
	path := writeCompileFile(t, dir, "interface.dws", `
		type TDemo = class (IInterface) end;

		procedure Check(labelText: String; ok: Boolean);
		begin
		  if not ok then PrintLn(labelText);
		end;

		procedure Probe(v: Variant; empty: Boolean);
		begin
		  Check('Null', (v = Null) = empty);
		  Check('reversed Null', (Null <> v) <> empty);
		  Check('Unassigned', (v = Unassigned) = empty);
		  Check('JSON null', (v = JSON.Parse('null')) = empty);
		  Check('VarIsNull', not VarIsNull(v));
		  Check('VarIsClear', not VarIsClear(v));
		  Check('strict Null', not (v === Null));
		  Check('strict Unassigned', not (v === Unassigned));
		  Check('strict JSON null', not (v === JSON.Parse('null')));
		  Check('strict self', v === v);
		  Check('nil text', v <> 'nil');
		  Check('interface text', not ('TInterfaceSymbol' = v));
		end;

		var x: IInterface;
		Probe(x, True);
		var original := new TDemo;
		x := original;
		Probe(x, False);
		var a: Variant := x;
		var b: Variant := x;
		var c: Variant := original;
		x := new TDemo;
		var d: Variant := x;
		Check('same view', a = b);
		Check('strict same view', a === b);
		Check('view and instance', a = c);
		Check('instance and view', c = b);
		Check('strict view and instance', not (c === a));
		Check('different instances', a <> d);
		Check('reversed instances', not (d = b));
		PrintLn('done');`)
	const want = "done\n"
	checkCompileCLI(t, 0, want, "run", path)
	for _, target := range []string{"js", "wasm"} {
		t.Run(target, func(t *testing.T) {
			output := filepath.Join(dir, target+".js")
			checkCompileCLI(t, 0, "Compiled "+path+" -> "+output+"\n", "compile", "--target", target, "-o", output, path)
			checkNodeOutput(t, want, output)
		})
	}
}

func TestCompileTargetWasm(t *testing.T) {
	dir := t.TempDir()
	path := writeCompileFile(t, dir, "program.dws", "for var n:=1 to 3 do PrintLn(n*n);")
	output := filepath.Join(dir, "program.wasm.js")
	want := "Compiled " + path + " -> " + output + "\n"
	if got := checkCompileCLI(t, 0, want, "compile", path, "--target=wasm"); got != "" {
		t.Errorf("compile stderr = %q", got)
	}
	script, err := os.ReadFile(output)
	if err != nil || !bytes.Contains(script, []byte("WebAssembly")) {
		t.Fatalf("expected a WebAssembly host script: %v, %d bytes", err, len(script))
	}
	custom := filepath.Join(dir, "custom.mjs")
	got := checkCompileCLI(t, 0, "", "compile", "--target", "wasm", "-o", custom, "-v", path)
	if !strings.Contains(got, "WebAssembly written to "+custom) || strings.Contains(got, "Bytecode") {
		t.Errorf("verbose wasm stderr = %q", got)
	}
	checkNodeOutput(t, "1\n4\n9\n", output, custom)
	checkDirEntries(t, dir, "custom.mjs", "program.dws", "program.wasm.js")
}

func checkNodeOutput(t *testing.T, want string, artifacts ...string) {
	t.Helper()
	for _, artifact := range artifacts {
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		out, err := exec.CommandContext(ctx, "node", artifact).CombinedOutput()
		cancel()
		if err != nil || string(out) != want {
			t.Errorf("node %s: %v, output %q, want %q", artifact, err, out, want)
		}
	}
}

func TestCompileTargetWasm_RuntimeError(t *testing.T) {
	dir := t.TempDir()
	path := writeCompileFile(t, dir, "program.dws", "Print(3); var zero:=0; Print(1 div zero);")
	output := filepath.Join(dir, "program.wasm.js")
	checkCompileCLI(t, 0, "Compiled "+path+" -> "+output+"\n", "compile", path, "--target=wasm")
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", output)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err == nil || cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != 1 || string(out) != "3" {
		t.Fatalf("node: %v, output %q, stderr %q", err, out, stderr.String())
	}
	var got backend.Failure
	want := backend.Failure{Message: "Division by zero", Line: 1, Column: 32}
	if err := json.Unmarshal(stderr.Bytes(), &got); err != nil || got != want {
		t.Fatalf("node error %q (%v), want %+v", stderr.String(), err, want)
	}
}

func TestCompileTargetErrors(t *testing.T) {
	for _, tc := range []struct {
		name, source, flags, message string
	}{
		{"unknown target", "PrintLn(1);", "--target unknown", `unknown compile target "unknown"`},
		{"empty target", "PrintLn(1);", "--target=", "unknown compile target"},
		{"bytecode lower", "PrintLn(1);\nvar ext: Integer external;", "--target bytecode", "main.dws:2:1: external variable not lowered"},
		{"js unchecked", "PrintLn(1);", "--target js --skip-type-check", "remove --skip-type-check"},
		{"js disassemble", "PrintLn(1);", "--target js --disassemble", "--disassemble requires --target bytecode"},
		{"js fatal", "PrintLn(1); {$FATAL 'stop'}", "--target js", "stop"},
		{"js semantic", "PrintLn(missing);", "--target js", `Unknown name "missing"`},
		{"js lower", "PrintLn(1);\nvar ext: Integer external;", "--target js", "main.dws:2:1: external variable not lowered"},
		{"wasm unchecked", "PrintLn(1);", "--target wasm --skip-type-check", "remove --skip-type-check"},
		{"wasm disassemble", "PrintLn(1);", "--target wasm --disassemble", "--disassemble requires --target bytecode"},
		{"wasm fatal", "PrintLn(1); {$FATAL 'stop'}", "--target wasm", "stop"},
		{"wasm semantic", "PrintLn(missing);", "--target wasm", `Unknown name "missing"`},
		{"wasm lower", "PrintLn(1);\nvar ext: Integer external;", "--target wasm", "main.dws:2:1: external variable not lowered"},
		{"unchecked", "PrintLn(1);", "--target ir --skip-type-check", "remove --skip-type-check"},
		{"disassemble", "PrintLn(1);", "--target ir --disassemble", "--disassemble requires --target bytecode"},
		{"fatal", "PrintLn(1); {$FATAL 'stop'}", "--target ir", "stop"},
		{"parse", "var s := 'a'#99999999'b';", "--target ir", "Invalid char constant"},
		{"semantic", "PrintLn(missing);", "--target ir", `Unknown name "missing"`},
		{"lower", "PrintLn(1);\nvar ext: Integer external;", "--target ir", "main.dws:2:1: external variable not lowered"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := writeCompileFile(t, dir, "main.dws", tc.source)
			args := append([]string{"compile", path}, strings.Fields(tc.flags)...)
			if got := checkCompileCLI(t, 1, "", args...); !strings.Contains(got, tc.message) {
				t.Errorf("stderr = %q, want %q", got, tc.message)
			}
			checkDirEntries(t, dir, "main.dws")
			out := writeCompileFile(t, dir, "old.txt", "previous")
			if got := checkCompileCLI(t, 1, "", append(args, "-o", out)...); !strings.Contains(got, tc.message) {
				t.Errorf("stderr with -o = %q, want %q", got, tc.message)
			}
			if data, err := os.ReadFile(out); err != nil || string(data) != "previous" {
				t.Errorf("existing output changed: %q, %v", data, err)
			}
		})
	}
}

func TestCompileTargetUnitErrorFile(t *testing.T) {
	dir := t.TempDir()
	unit := writeCompileFile(t, dir, "Gap.pas", `unit Gap; interface
function Host: Integer; external 'host';
procedure Run;
implementation
procedure Run; begin Host(); end;
end.`)
	path := writeCompileFile(t, dir, "main.dws", "uses Gap;\nRun;")
	want := "Error: " + unit + ":5:22: unit routine target not lowered\n"
	for _, target := range []string{"ir", "js", "wasm"} {
		if got := checkCompileCLI(t, 1, "", "compile", "--target", target, path); got != want {
			t.Errorf("%s stderr = %q, want %q", target, got, want)
		}
	}
}

func TestCompileTargetProtectsSource(t *testing.T) {
	for _, tc := range []struct {
		link                        func(string, string) error
		name, target, input, output string
	}{
		{nil, "inferred", "ir", "program.ir", ""},
		{nil, "bytecode explicit", "bytecode", "program.dws", "program.dws"},
		{os.Symlink, "bytecode inferred symlink", "bytecode", "program.dws", ""},
		{os.Link, "bytecode hardlink", "bytecode", "program.dws", "alias"},
		{nil, "explicit", "ir", "program.dws", "program.dws"},
		{os.Symlink, "inferred symlink", "ir", "program.dws", ""},
		{os.Symlink, "explicit symlink", "ir", "program.dws", "alias"},
		{os.Link, "hardlink", "ir", "program.dws", "alias"},
		{nil, "wasm explicit", "wasm", "program.dws", "program.dws"},
		{os.Symlink, "wasm inferred symlink", "wasm", "program.dws", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			const source = "PrintLn(42);"
			path := writeCompileFile(t, dir, tc.input, source)
			args := []string{"compile", "--target", tc.target, path}
			output := filepath.Join(dir, "program.ir")
			if tc.target == "bytecode" {
				output = filepath.Join(dir, "program.dwc")
			}
			if tc.target == "wasm" {
				output = filepath.Join(dir, "program.wasm.js")
			}
			if tc.output != "" {
				output = filepath.Join(dir, tc.output)
				args = append(args, "-o", output)
			}
			if tc.link != nil {
				if err := tc.link(path, output); err != nil {
					t.Skipf("cannot create link: %v", err)
				}
			}
			if got := checkCompileCLI(t, 1, "", args...); !strings.Contains(got, "overwrite source") {
				t.Errorf("stderr = %q", got)
			}
			if data, err := os.ReadFile(path); err != nil || string(data) != source {
				t.Errorf("source changed: %q, %v", data, err)
			}
		})
	}
}
