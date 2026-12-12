package interp

import (
	"path/filepath"
	"testing"

	"github.com/cwbudde/go-dws/internal/fixtureconfig"
)

func TestGroupedReceiver_ArrayProperties(t *testing.T) {
	path := filepath.Join(fixturesRoot, "ArrayPass", "array_properties2.pas")
	result, detail := runFixtureTest(path, false, fixtureconfig.HintsLevel("ArrayPass"))
	if result != testResultPassed {
		t.Fatalf("%v: %s", result, detail)
	}
}

func TestBareFunctionReceiver_WriteOnlyProperty(t *testing.T) {
	for _, receiver := range []string{"Make", "Make()", "(Make())"} {
		t.Run(receiver, func(t *testing.T) {
			assertOutput(t, runQuickwinScript(t, `
var calls := 0;
type TTarget = class
  procedure SetValue(value: Integer);
  begin PrintLn(value); end;
  property Prop: Integer write SetValue;
end;
var target := TTarget.Create;
function Make: TTarget;
begin calls += 1; Result := target; end;
`+receiver+`.Prop := 42;
PrintLn(calls);
`), "42\n1\n")
		})
	}
}

func TestBareFunctionReceiver_PropertyAccessValidation(t *testing.T) {
	for _, receiver := range []string{"Make", "Make()", "(Make())"} {
		for _, test := range []struct{ operation, want string }{
			{"PrintLn(" + receiver + ".OnlyWrite);", "Cannot read a write only property"},
			{receiver + ".OnlyWrite += 1;", "Cannot read a write only property"},
			{receiver + ".OnlyRead := 1;", "Cannot set a value for a read-only property"},
		} {
			t.Run(test.operation, func(t *testing.T) {
				assertCompileError(t, `
type TTarget = class
  Value: Integer;
  procedure SetValue(value: Integer); begin end;
  property OnlyWrite: Integer write SetValue;
  property OnlyRead: Integer read Value;
end;
function Make: TTarget;
begin Result := TTarget.Create; end;
`+test.operation, test.want)
			})
		}
	}
}

func TestGroupedReceiver_IndexedPropertyReadOnce(t *testing.T) {
	assertOutput(t, runQuickwinScript(t, `
type TTarget = class
  procedure SetValue(v: Integer); begin PrintLn(v); end;
  property Prop: Integer write SetValue;
end;
type TSource = class
  function Get(i: Integer): TTarget;
  begin PrintLn(i); Result := TTarget.Create; end;
  property Items[i: Integer]: TTarget read Get;
end;
function Make: TSource;
begin PrintLn('receiver'); Result := TSource.Create; end;
function Next: Integer;
begin PrintLn('index'); Result := 7; end;
(Make()).Items[Next()].Prop := 42;
`), "receiver\nindex\n7\n42\n")
}

func TestClassStorage_Fixtures(t *testing.T) {
	for _, name := range []string{"class_const_as_prop", "class_var_as_prop", "class_property"} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(fixturesRoot, "SimpleScripts", name+".pas")
			result, detail := runFixtureTest(path, false, fixtureconfig.HintsLevel("SimpleScripts"))
			if result != testResultPassed {
				t.Fatalf("%v: %s", result, detail)
			}
		})
	}
}

func TestClassStorage_DeclaringClass(t *testing.T) {
	assertOutput(t, runQuickwinScript(t, `
type TBase = class
 class var Store: Integer;
 property P: Integer read Store write Store;
end;
type TChild = class(TBase)
 class var Store: Integer;
end;
var obj := TChild.Create;
TChild.Store := 12;
TChild.P := 42;
PrintLn(TBase.Store);
PrintLn(obj.P);
obj.P := 8;
PrintLn(TBase.P);
PrintLn(TChild.Store);
`), "42\n42\n8\n12\n")
}

func TestClassStorage_MixedAccessors(t *testing.T) {
	const prefix = `
type TBase = class
 class var Store: Integer;
 Field: Integer;
 property A: Integer read Store write Field;
 property B: Integer read Field write Store;
end;`
	assertOutput(t, runQuickwinScript(t, prefix+`
var obj := TBase.Create;
TBase.B := 42;
obj.A := 7;
PrintLn(TBase.A);
PrintLn(obj.B);
`), "42\n7\n")
	for _, stmt := range []string{"TBase.A := 7;", "PrintLn(TBase.B);"} {
		assertCompileError(t, prefix+stmt, "Object reference needed")
	}
}

func TestClassStorage_CaptureClassSetterReceiver(t *testing.T) {
	assertOutput(t, runQuickwinScript(t, `
type TBase = class
 class procedure SetValue(v: Integer); virtual; begin PrintLn(v); end;
 property P: Integer write SetValue;
end;
var obj := TBase.Create;
function Next: Integer;
begin PrintLn('rhs'); Result := 7; end;
function Pick: TBase;
begin PrintLn('receiver'); Result := obj; end;
Pick().P := Next();
obj := nil;
try
 obj.P := Next();
except
 PrintLn('nil');
end;
`), "receiver\nrhs\n7\nnil\n")
}
