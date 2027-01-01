package js_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/backend"
	"github.com/cwbudde/go-dws/internal/backend/js"
	"github.com/cwbudde/go-dws/internal/fixtureconfig"
	"github.com/cwbudde/go-dws/internal/frontend"
	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/internal/lower"
)

func linkHarness(t *testing.T, src string, opts js.Options) string {
	t.Helper()
	r := fixtureconfig.AnalyzeJavaScript("SimpleScripts/link.pas", src)
	if r.HasFatalDiagnostics() {
		t.Fatal(r.DiagnosticStrings())
	}
	m, err := lower.JavaScript(r)
	if err != nil {
		t.Fatal(err)
	}
	before := ir.Dump(m.Module)
	code, err := js.EmitHarness(m, opts)
	if err != nil {
		t.Fatal(err)
	}
	if before != ir.Dump(m.Module) {
		t.Fatal("harness linking changed the module")
	}
	return string(code)
}

func containsSymbols(t *testing.T, code string, keep, drop []string) {
	t.Helper()
	for _, name := range keep {
		if !strings.Contains(code, name) {
			t.Errorf("dropped %q", name)
		}
	}
	for _, name := range drop {
		if strings.Contains(code, name) {
			t.Errorf("retained %q", name)
		}
	}
}

// Port of TJSSmartLinkerTests in testdata/fixtures/UJSSmartLinkerTests.pas.
// Keep its source controls separate from the extra calls that prove execution.
func TestSmartLink_Upstream(t *testing.T) {
	opts := js.Options{SmartLink: true}
	t.Run("ClassSimple", func(t *testing.T) {
		const src = `type TClass1 = class
c1:string;
end;
type TClass2 = class
c2:string;
end;
var A : TClass1;`
		code := linkHarness(t, src, opts)
		containsSymbols(t, code, nil, []string{"TClass2"})
		execute(t, code, ".js", "", "")
		live := linkHarness(t, src+" A:=new TClass1; A.c1:='live'; Print(A.c1);", opts)
		containsSymbols(t, live, []string{"TClass1"}, []string{"TClass2"})
		execute(t, live, ".js", "live", "")
	})
	t.Run("AliasedRecord", func(t *testing.T) {
		const src = `type TRec = record
x:Integer;
end;
type TAlias = TRec;
var A, B : TAlias;
a:=B;`
		code := linkHarness(t, src, opts)
		containsSymbols(t, code, []string{"TRec"}, nil)
		execute(t, code, ".js", "", "")
		live := linkHarness(t, src+" B.x:=42; A:=B; B.x:=0; Print(A.x);", opts)
		execute(t, live, ".js", "42", "")
	})
	t.Run("UnusedRecord", func(t *testing.T) {
		const src = `type TRec = record
x:Integer;
procedure Test; begin end;
end;
procedure Bogus(p : TRec);
var r : TRec;
begin end`
		r := fixtureconfig.AnalyzeJavaScript("SimpleScripts/link.pas", src)
		if !strings.Contains(strings.Join(r.HintStrings(), "\n"), `Variable "r" declared but not used [line: 6, column: 5]`) {
			t.Errorf("missing unused-variable hint: %v", r.DiagnosticStrings())
		}
		code := linkHarness(t, src, opts)
		containsSymbols(t, code, nil, []string{"TRec", "fn_Bogus", "function $make"})
		execute(t, code, ".js", "", "")
	})
	t.Run("AnonymousProc", func(t *testing.T) {
		const src = `procedure Marker(i : Integer); begin  end;
procedure Test1; begin Marker(123); end;
procedure Test2; begin Marker(456); end;
procedure Test3; begin Marker(789); end;
var a external "abc" : Variant := class
field := procedure begin Test1 end;
end;
var b : Variant := class
field := procedure begin Test3 end;
end;`
		code := linkHarness(t, src, opts)
		containsSymbols(t, code, []string{"fn_Test1", "fn_Test3", "123n", "789n"}, []string{"fn_Test2", "456n"})
		execute(t, code, ".js", "", "")
		calls := strings.Replace(src, "begin  end", "begin PrintLn(i); end", 1) + " asm abc.field(); (@b).field(); end;"
		execute(t, linkHarness(t, calls, opts), ".mjs", "123\n789\n", "")
	})
}

func TestSmartLink_TypeGraph(t *testing.T) {
	m := checked(t, `type TDead = class
 procedure Unused; virtual; begin Print('unreachable-method'); end;
 destructor Destroy; override; begin Print('unreachable-finalizer'); end;
end;
type TDeadRecord = record n:Integer; end;
type TLiveRecord = record x: Integer; end;
type TWrapper = record items:array[1..2] of TLiveRecord; end;
procedure UnusedBody;
begin
 var o:=new TDead;
 var r:TDeadRecord;
 o.Unused;
 PrintLn(r.n);
end;
var w:TWrapper;
w.items[1].x:=42;
PrintLn(w.items[1].x);`, "")
	plain := emit(t, m)
	dead := []string{"TDead", "unreachable-method", "unreachable-finalizer", "fn_UnusedBody"}
	containsSymbols(t, plain, dead, nil)
	linked := emitWith(t, m, js.Options{SmartLink: true})
	containsSymbols(t, linked, []string{"TWrapper", "TLiveRecord"}, append(dead, "TDeadRecord"))
	execute(t, linked, ".js", "42\n", "")
}

func TestSmartLink_UnitLifecycle(t *testing.T) {
	dir := t.TempDir()
	const unit = `unit Linked;
interface
procedure Show;
implementation
procedure Show; begin Print('called '); end;
procedure Hidden; begin Print('hidden-unit'); end;
initialization Print('init ');
finalization Print('final ');
end.`
	if err := os.WriteFile(filepath.Join(dir, "Linked.pas"), []byte(unit), 0600); err != nil {
		t.Fatal(err)
	}
	m := checked(t, `uses Linked;
type TLease = class(IInterface)
 constructor Create; begin Print('new '); end;
 destructor Destroy; override; begin Print('drop'); end;
end;
var lease: IInterface := new TLease;
var cb: procedure := @Show;
cb();`, dir)
	code := emitWith(t, m, js.Options{SmartLink: true})
	containsSymbols(t, code, []string{"fn_Show", "TLease"}, []string{"hidden-unit"})
	execute(t, code, ".js", "init new called final drop", "")
}

func TestSmartLink_EmbeddedReference(t *testing.T) {
	const code = `procedure Live; begin PrintLn('called'); end;
procedure Dead; begin PrintLn('dead-asm'); end;
asm @Live(); end;`
	src := linkHarness(t, code, js.Options{SmartLink: true})
	containsSymbols(t, src, []string{"fn_Live"}, []string{"fn_Dead", "dead-asm"})
	execute(t, src, ".js", "called\n", "")
}

func TestSmartLink_Storage(t *testing.T) {
	m := new(ir.Module)
	b := ir.NewBuilder(m.AddFunction("entry", ir.Void).AddBlock("start"))
	m.AddGlobal("unused", ir.Int)
	dead := m.AddType(ir.TypeDef{Kind: ir.RecordType, Name: "Unused"})
	live := m.AddType(ir.TypeDef{Kind: ir.RecordType, Name: "Used"})
	addr := m.AddType(ir.TypeDef{Kind: ir.AddressType, Elem: live})
	b.Global(m.AddGlobal("kept", live), addr)
	b.Return(nil)
	code := emitWith(t, m, js.Options{SmartLink: true})
	containsSymbols(t, code, []string{"g_kept", fmt.Sprintf("$make%d", live)}, []string{"g_unused", fmt.Sprintf("$make%d", dead)})
}

func TestSmartLink_TerminalSeparator(t *testing.T) {
	const proc = "procedure P; begin end"
	if !frontend.CompileWithOptions(proc, frontend.Options{}).HasFatalDiagnostics() {
		t.Fatal("ordinary syntax changed")
	}
	for _, src := range []string{proc, proc + ";", proc + "; P;"} {
		if r := fixtureconfig.AnalyzeJavaScript("SimpleScripts/link.pas", src); r.HasFatalDiagnostics() {
			t.Errorf("%q: %v", src, r.DiagnosticStrings())
		}
	}
	r := fixtureconfig.AnalyzeJavaScript("SimpleScripts/link.pas", proc+" P;")
	if !r.HasFatalDiagnostics() {
		t.Fatal("missing separator between statements was accepted")
	}
}

func TestSmartLink_Dispatch(t *testing.T) {
	m := checked(t, `type IReader = interface function Value: Integer; end;
type TBase = class(TObject, IReader)
  function Value: Integer; virtual; begin Result:=40 end;
end;
type TChild = class(TBase)
  function Value: Integer; override; begin Result:=inherited Value+2 end;
end;
var o: TBase := new TChild;
var i: IReader := o;
PrintLn(i.Value);
PrintLn(o.Value);
PrintLn(o.ClassName);`, "")
	code := emitWith(t, m, js.Options{SmartLink: true})
	containsSymbols(t, code, []string{"TBase", "TChild", ".methods.set(", ".interfaces.set("}, nil)
	execute(t, code, ".js", "42\n42\nTChild\n", "")
}

func TestSmartLink_OversizedLayout(t *testing.T) {
	for _, used := range []bool{false, true} {
		m := new(ir.Module)
		b := ir.NewBuilder(m.AddFunction("start", ir.Void).AddBlock("entry"))
		a := m.AddType(ir.TypeDef{Kind: ir.ArrayType, Len: 1 << 32, Elem: ir.Int})
		g := m.AddGlobal("tooLarge", a)
		if used {
			b.Global(g, m.AddType(ir.TypeDef{Kind: ir.AddressType, Elem: a}))
		}
		b.Return(nil)
		code, err := js.EmitWithOptions(m, js.Options{SmartLink: true})
		if used {
			if code != nil || !errors.Is(err, backend.ErrUnsupported) {
				t.Fatalf("reachable oversized array emitted: %v", err)
			}
		} else if err != nil || len(code) == 0 {
			t.Fatalf("unreachable array blocked linking: %v", err)
		}
	}
}

func TestSmartLink_NativeTypeTest(t *testing.T) {
	// The external constructor is referenced only by the integer type ID in
	// the "is" test. Dropping its class row would change instanceof to false.
	const source = `type TList = class external 'Array' end;
type TOther = class external 'Date' end;
var x: TObject;
asm @x=[]; end;
PrintLn(x is TList);`
	code := linkHarness(t, source, js.Options{SmartLink: true})
	containsSymbols(t, code, []string{"TList"}, []string{"TOther"})
	execute(t, code, ".js", "True\n", "")
}
