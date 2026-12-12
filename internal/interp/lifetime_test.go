package interp

import (
	"bytes"
	"path/filepath"
	"testing"

	"github.com/cwbudde/go-dws/internal/fixtureconfig"
)

func TestLifetime_DeclarationVsAssignmentParityForMethodPointers(t *testing.T) {
	input := `
		type TIntFunc = function: Integer;

		type TBox = class
			Value: Integer;
			function GetValue: Integer;
			begin
				Result := Value;
			end;
		end;

		function CallTwice(fn: TIntFunc): Integer;
		begin
			Result := fn() + fn();
		end;

		var box := TBox.Create;
		box.Value := 21;

		var declFn: TIntFunc := @box.GetValue;
		var assignFn: TIntFunc;
		assignFn := @box.GetValue;

		PrintLn(CallTwice(declFn));
		PrintLn(CallTwice(assignFn));
	`

	var out bytes.Buffer
	interp := New(&out)
	result := interpret(interp, input)

	if isError(result) {
		t.Fatalf("interpreter error: %s", result.String())
	}

	expected := "42\n42\n"
	if out.String() != expected {
		t.Fatalf("wrong output. expected=%q, got=%q", expected, out.String())
	}
}

func TestLifetime_InterfaceAcrossNestedScopes(t *testing.T) {
	input := `
		type
			IMyInterface = interface
				procedure A;
			end;

		type
			TMyImplementation = class(TObject, IMyInterface)
				procedure A; begin PrintLn('A'); end;
				destructor Destroy; override; begin PrintLn('Destroy'); end;
			end;

		procedure UseIntf(intf: IMyInterface);
		begin
			intf.A;
		end;

		function MakeIntf: IMyInterface;
		begin
			var local: IMyInterface;
			local := TMyImplementation.Create;
			UseIntf(local);
			Result := local;
		end;

		var ref: IMyInterface;
		ref := MakeIntf;
		UseIntf(ref);
		PrintLn('---');
		ref := nil;
		PrintLn('end');
	`

	var out bytes.Buffer
	interp := New(&out)
	result := interpret(interp, input)

	if isError(result) {
		t.Fatalf("interpreter error: %s", result.String())
	}

	expected := "A\nA\n---\nDestroy\nend\n"
	if out.String() != expected {
		t.Fatalf("wrong output. expected=%q, got=%q", expected, out.String())
	}
}

func TestLifetime_ClearReferenceFixtures(t *testing.T) {
	for _, name := range []string{"clear_ref_in_constructor assignment", "clear_ref_in_destructor", "clear_ref_in_static_method", "clear_ref_in_virtual_method"} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(fixturesRoot, "SimpleScripts", name+".pas")
			if got, detail := runFixtureTest(path, false, fixtureconfig.HintsLevel("SimpleScripts")); got != testResultPassed {
				t.Fatal(detail)
			}
		})
	}
}

func TestLifetime_ObjectResults(t *testing.T) {
	const prelude = `
 type TItem = class
   Tag: String;
   destructor Destroy; override; begin PrintLn('drop '+Tag); end;
 end;
 var shared := TItem.Create;
 shared.Tag := 'shared';
 function Borrow: TItem; begin result := shared; end;
 function ViaExit: TItem; begin Exit(shared); end;
 function ViaName: TItem; begin ViaName := shared; end;
 function Make: TItem; begin Result := TItem.Create; Result.Tag := 'new'; end;
 `
	for _, tc := range []struct{ name, body, want string }{
		{"discard", "Borrow; Borrow(); ViaExit; ViaName; PrintLn(shared.Tag); shared := nil; PrintLn('done');", "shared\ndrop shared\ndone\n"},
		{"alias", "var other := Borrow; shared := nil; PrintLn(other.Tag); other := nil; PrintLn('done');", "shared\ndrop shared\ndone\n"},
		{"discard fresh", "Make(); PrintLn('done'); shared.Free;", "drop new\ndone\ndrop shared\n"},
		{"stored fresh", "var item := Make(); PrintLn(item.Tag); item := nil; PrintLn('done'); shared.Free;", "new\ndrop new\ndone\ndrop shared\n"},
		{"explicit free", "var other := shared; shared.Free; PrintLn('done');", "drop shared\ndone\n"},
		{"reverse order", "var second := Make(); PrintLn('done');", "done\ndrop new\ndrop shared\n"},
		{"program end", "var other := shared; PrintLn('done');", "done\ndrop shared\n"},
	} {
		t.Run(tc.name, func(t *testing.T) { assertOutput(t, runQuickwinScript(t, prelude+tc.body), tc.want) })
	}
}
