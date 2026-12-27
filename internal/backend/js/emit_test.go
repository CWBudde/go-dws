package js_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cwbudde/go-dws/internal/backend"
	"github.com/cwbudde/go-dws/internal/backend/js"
	"github.com/cwbudde/go-dws/internal/frontend"
	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/internal/lower"
	"github.com/cwbudde/go-dws/internal/semantic"
)

func checked(t *testing.T, src, dir string) *ir.Module {
	t.Helper()
	opts := frontend.Options{Filename: "main.dws", HintsLevel: semantic.HintsLevelDisabled}
	if dir != "" {
		opts.UnitSearchPaths = []string{dir}
	}
	r := frontend.CompileWithOptions(src, opts)
	if r.HasFatalDiagnostics() {
		t.Fatal(r.Diagnostics)
	}
	m, err := lower.Lower(r)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func emit(t *testing.T, m *ir.Module) string {
	t.Helper()
	before := ir.Dump(m)
	code, err := js.Emit(m)
	if err != nil {
		t.Fatal(err)
	}
	again, err := js.Emit(m)
	if err != nil || !bytes.Equal(again, code) || ir.Dump(m) != before {
		t.Fatalf("unstable emission or changed input: %v", err)
	}
	return string(code)
}

func execute(t *testing.T, code, ext, output, diagnostic string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "example"+ext)
	if err := os.WriteFile(path, []byte(code), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	var out, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, "node", path)
	cmd.Stdout, cmd.Stderr = &out, &stderr
	err := cmd.Run()
	wantExit := 0
	if diagnostic != "" {
		wantExit = 1
	}
	if (err != nil && diagnostic == "") || cmd.ProcessState.ExitCode() != wantExit || out.String() != output || stderr.String() != diagnostic {
		t.Fatalf("node: %v, stdout %q, stderr %q; want exit %d, stdout %q, stderr %q", err, out.String(), stderr.String(), wantExit, output, diagnostic)
	}
}

func TestEmit_Programs(t *testing.T) {
	for _, tc := range []struct{ name, src, want string }{
		{"empty", "", ""},
		{"Unicode pattern syntax", "var aⸯ := 3; PrintLn(aⸯ);", "3\n"},
		{"short circuit", `function Side: Boolean; begin Print('side'); Result:=True end;
 PrintLn(False and Side()); PrintLn(True or Side()); PrintLn(True and Side());`, "False\nTrue\nsideTrue\n"},
		{"alias", `procedure Bump(var a,b:Integer; d:Integer=3); begin a+=d; b+=a end;
 var i:=1; Bump(i,i); PrintLn(i);`, "8\n"},
		{"recursion", `function Factorial(n:Integer):Integer; begin if n=0 then exit(1); Result:=n*Factorial(n-1) end; PrintLn(Factorial(8));`, "40320\n"},
		{"overloads", `procedure Say(x: Integer); overload; begin Print('I') end;
 procedure Say(x: Float); overload; begin Print('F') end; Say(1); Say(2.5);`, "IF"},
		{"loops", `var n:=0; repeat Inc(n) until n=2; while n>0 do begin
 for var i:=4 downto 1 do begin if i=3 then continue; if i=1 then break; Print(i) end; Dec(n) end;`, "4242"},
		{"boundary", `var n:=9223372036854775807; Inc(n); PrintLn(n); PrintLn(9007199254740993);`, "-9223372036854775808\n9007199254740993\n"},
		{"snapshot", `var n:=1; function Modify: Integer; begin n:=4; Result:=3 end; PrintLn(n+Modify()); PrintLn(n);`, "4\n4\n"},
		{"utf16", `PrintLn(Length('A😀B')); PrintLn(Copy('A😀B',2,2));`, "4\n😀\n"},
	} {
		t.Run(tc.name, func(t *testing.T) { execute(t, emit(t, checked(t, tc.src, "")), ".js", tc.want, "") })
	}
}

func TestEmit_BoxedNumericConversions(t *testing.T) {
	const src = `type T=class end;
var o:=new T;
var v:Variant:=o;
try PrintLn(Integer(v)) except on e:Exception do PrintLn(e.Message) end;
try PrintLn(Float(v)) except on e:Exception do PrintLn(e.Message) end;
PrintLn(VarToFloatDef(v,1.5));`
	const want = "cannot cast OBJECT to Integer [line: 4, column: 13]\n" +
		"cannot cast OBJECT to Float [line: 5, column: 13]\n1.5\n"
	execute(t, emit(t, checked(t, src, "")), ".js", want, "")
}

func TestEmit_InvalidDates(t *testing.T) {
	const src = `try PrintLn(YearOf(200000000.0)) except on e:Exception do PrintLn(e.Message) end;
try PrintLn(DateToISO8601(200000000.0)) except on e:Exception do PrintLn(e.Message) end;
try PrintLn(DateTimeToISO8601(0.0/0.0)) except on e:Exception do PrintLn(e.Message) end;
try PrintLn(YearOf(0.0/0.0)) except on e:Exception do PrintLn(e.Message) end;
try PrintLn(DayOfYear(-99974431.0)) except on e:Exception do PrintLn(e.Message) end;`
	const want = "Invalid date/time [line: 1, column: 13]\nInvalid date/time [line: 2, column: 13]\n" +
		"Invalid date/time [line: 3, column: 13]\nInvalid date/time [line: 4, column: 13]\n" +
		"Invalid date/time [line: 5, column: 13]\n"
	execute(t, emit(t, checked(t, src, "")), ".js", want, "")
}

func TestEmit_Names(t *testing.T) {
	src := `function switch(process: Integer): Integer;
 begin Result:=process+1 end;
 var let:=2; PrintLn(switch(let));`
	code := emit(t, checked(t, src, ""))
	for _, want := range []string{"  function fn_switch(v_process) {", "    g_let.value = 2n;", "  function $program() {"} {
		if !strings.Contains(code, want) {
			t.Errorf("missing readable line %q", want)
		}
	}
	execute(t, code, ".cjs", "3\n", "")
	execute(t, code, ".mjs", "3\n", "")
}

func TestEmit_Units(t *testing.T) {
	dir := t.TempDir()
	for name, src := range map[string]string{
		"Seed": `unit Seed; interface function GetSeed:Integer; implementation
 function GetSeed:Integer; begin Result:=6 end; initialization Print('seed '); end.`,
		"Counter": `unit Counter; interface uses Seed; function Next:Integer; implementation
 var i:Integer; function Next:Integer; begin Inc(i); Result:=i end;
 initialization Print('init '); i:=Seed.GetSeed(); end.`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name+".pas"), []byte(src), 0600); err != nil {
			t.Fatal(err)
		}
	}
	src := `uses Seed, Counter; var i:=42; PrintLn(Counter.Next()); PrintLn(i); PrintLn(Next());`
	execute(t, emit(t, checked(t, src, dir)), ".js", "seed init 7\n42\n8\n", "")
}

func TestEmit_RejectsInvalidOrUnsupported(t *testing.T) {
	bad := new(ir.Module)
	bad.AddFunction("main", ir.Void)
	for _, m := range []*ir.Module{nil, {}, bad} {
		if out, err := js.Emit(m); err == nil || out != nil || errors.Is(err, backend.ErrUnsupported) {
			t.Errorf("invalid input: %q, %v", out, err)
		}
	}
	for _, gap := range []string{"unused intrinsic", "invalid object builtin"} {
		m := new(ir.Module)
		ir.NewBuilder(m.AddFunction("entry", ir.Void).AddBlock("start")).Return(nil)
		if gap == "invalid object builtin" {
			intrinsic(m, "object.classname", ir.String, ir.String)
		} else {
			m.AddFunction("unknown", ir.Void).Builtin = true
		}
		if out, err := js.Emit(m); !errors.Is(err, backend.ErrUnsupported) || out != nil {
			t.Errorf("%s: %q, %v", gap, out, err)
		}
	}
}

func TestEmit_RecursionLimit(t *testing.T) {
	const src = `var level:=0;
 procedure Recur; begin Inc(level); Recur end;
 procedure EarlyReturn; begin Exit end;
 for var i:=1 to 1030 do EarlyReturn;
 for var j:=1 to 2 do begin
   level:=0;
   try
     Recur;
   except
     on e: Exception do begin
       PrintLn(e.ClassName);
       PrintLn(e.Message);
       PrintLn(level);
     end;
   end;
 end;`
	const want = "EScriptStackOverflow\nMaximal recursion exceeded (1024)\n1024\n"
	execute(t, emit(t, checked(t, src, "")), ".js", want+want, "")
}
