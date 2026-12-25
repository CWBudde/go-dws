package js_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/cwbudde/go-dws/internal/backend"
	"github.com/cwbudde/go-dws/internal/backend/js"
	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/pkg/token"
)

func TestEmit_StackTrace(t *testing.T) {
	dir := filepath.Join("..", "..", "..", "testdata", "fixtures", "SimpleScripts")
	src, err := os.ReadFile(filepath.Join(dir, "stacktrace.pas"))
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(filepath.Join(dir, "stacktrace.txt"))
	if err != nil {
		t.Fatal(err)
	}
	execute(t, emit(t, checked(t, string(src), "")), ".js", string(want), "")
}

func TestEmit_StackTraceRethrow(t *testing.T) {
	const src = `procedure Inner;
begin
  raise Exception.Create('boom')
end;
procedure Outer;
begin
  try Inner except raise end;
end;
try Outer except on e:Exception do PrintLn(e.StackTrace) end;`
	execute(t, emit(t, checked(t, src, "")), ".js", "Inner [line: 3, column: 19]\nOuter [line: 7, column: 7]\n [line: 9, column: 5]\n", "")
}

func TestEmit_StackTraceContract(t *testing.T) {
	const src = `procedure Check(x:Integer);
require x>0;
begin end;
procedure Outer;
begin
  Check(0)
end;
try Outer except on e:Exception do PrintLn(e.StackTrace) end;`
	execute(t, emit(t, checked(t, src, "")), ".js", "Outer [line: 6, column: 3]\n [line: 8, column: 5]\n", "")
}

func TestEmit_StackTraceCurrent(t *testing.T) {
	m := new(ir.Module)
	entry := ir.NewBuilder(m.AddFunction("entry", ir.Void).AddBlock("start"))
	f := m.AddFunction("outer", ir.Void)
	b := ir.NewBuilder(f.AddBlock("start"))
	trace := b.CallAt(token.Position{Line: 4, Column: 7}, intrinsic(m, "CurrentStackTrace", ir.String))
	b.Call(printer(m, ir.String), trace)
	b.Return(nil)
	entry.CallAt(token.Position{Line: 12, Column: 2}, f)
	entry.Return(nil)
	execute(t, emit(t, m), ".js", "outer [line: 4, column: 7]\n [line: 12, column: 2]", "")
}

func TestEmit_StackTraceSignature(t *testing.T) {
	m := new(ir.Module)
	ir.NewBuilder(m.AddFunction("entry", ir.Void).AddBlock("start")).Return(nil)
	intrinsic(m, "exception.stacktrace", ir.String, ir.String)
	if code, err := js.Emit(m); code != nil || !errors.Is(err, backend.ErrUnsupported) {
		t.Fatalf("invalid signature: %v", err)
	}
}
