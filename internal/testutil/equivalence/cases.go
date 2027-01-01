// Package equivalence provides scripts and expected outcomes for the Go API,
// CLI and compiler backends. See docs/decisions/compiler-backends.md#running-backend-fixtures.
package equivalence

// Case describes one operation. Compile once where supported and execute
// twice, checking Output, Failure and Write independently on each run.
type Case struct {
	Units                map[string]string // Additional unit files required by the compiler.
	Failure              *Diagnostic       // Nil means successful compilation and execution.
	Write                *FileWrite        // Non-nil requires a writable host filesystem.
	Name, Source, Output string
}

// FileWrite specifies the script's observable host mutation relative to a
// private working directory. Compilation must leave the file unchanged.
type FileWrite struct {
	Name, Contents string
}

// Diagnostic is the single expected error in the main source.
type Diagnostic struct {
	Phase, Message string
	Line, Column   int
}

// Error phases distinguish frontend rejections from execution failures.
const (
	Parsing      = "parsing"
	TypeChecking = "type checking"
	Runtime      = "runtime"
)

// Cases returns shared operations for the evaluator and compiled targets.
func Cases() []Case {
	cases := append(ScalarCases(), CompositeDefaults()...)
	cases = append(cases, OverloadReferences()...)
	cases = append(cases, ConstructorSelections()...)
	cases = append(cases, HelperOwners()...)
	cases = append(cases, HelperRanking()...)
	cases = append(cases, HelperArguments()...)
	cases = append(cases, CallableMembers()...)
	cases = append(cases, PropertyCases()...)
	cases = append(cases, PropertyCompounds()...)
	cases = append(cases, QualifiedBuiltins()...)
	return append(cases,
		Case{
			Name: "sizeof/upstream",
			Source: `Print(SizeOf(1));
Print(SizeOf("hello"));
var t : array [0..1] of Integer;
Print(SizeOf(t));`,
			Output: "112",
		},
		Case{
			Name: "sizeof/layout",
			Source: `type TR = record A: Integer; B: array [2..3] of Integer; end;
var r: TR;
const N = SizeOf(r);
Print(N); Print(SizeOf(r.B));`,
			Output: "32",
		},
		Case{
			Name: "callback/unit-address",
			Units: map[string]string{
				"Linked.pas": `unit Linked;
interface procedure Show;
implementation
procedure Show; begin Print('called '); end;
initialization Print('init ');
finalization Print('final');
end.`,
			},
			Source: "uses Linked; var cb: procedure := @Show; cb();",
			Output: "init called final",
		},
		Case{
			Name: "callback/cleanup",
			Source: `type TNext = function(n: Integer): Integer;
function Next(n: Integer): Integer; begin Print('called '); Result:=n+1; end;
var f: TNext := @Next;
try
   PrintLn(f(41));
finally
   PrintLn('released');
end;`,
			Output: "called 42\nreleased\n",
		},
		Case{
			Name: "callback-nil/function",
			Source: `type T = function: TObject;
var calls := 0;
function Get: TObject; begin Inc(calls); Result := nil; end;
var f: T := @Get;
Print(Assigned(f)); Print(calls);
Print(f = nil); Print(calls);
Print((f) <> nil); Print(calls);
Print(f() = nil); Print(calls);
f := nil; Print(Assigned(f)); Print(calls);`,
			Output: "True0True1False2True3False3",
		},
		Case{
			Name: "callback-nil/element",
			Source: `type T = function: TObject;
function F: TObject; begin Print("called"); Result := nil; end;
function I: Integer; begin Print("I"); Result := 0; end;
var a: array of T := [@F];
Print(Assigned(a[0])); Print(a[I()] = nil); Print(a[0] <> nil); Print(a[0]() = nil);
var b: array [0..0] of T;
try Print(b[0] = nil); except on E: Exception do Print(E.Message); end;`,
			Output: "TrueIcalledTruecalledFalsecalledTrueFunction pointer is nil [line: 7, column: 15]",
		},
		Case{
			Name: "callback-nil/method",
			Source: `type T = function: TObject of object;
var calls := 0;
type TObj = class
  function Get: TObject;
end;
function TObj.Get: TObject; begin Inc(calls); Result := Self; end;
var obj := TObj.Create;
var f: T := @obj.Get;
Print(Assigned(f)); Print(calls);
Print(f = nil); Print(calls);
Print(f <> nil); Print(calls);
Print(f() = nil); Print(calls);
f := nil; Print(Assigned(f)); Print(calls);`,
			Output: "True0False1True2False3False3",
		},
		Case{
			Name: "callback-nil/array",
			Source: `type TItems = array of Integer;
type TGet = function: TItems;
var calls := 0;
function Get: TItems;
begin Inc(calls); if calls > 2 then Result := [42]; end;
var f: TGet := @Get;
Print(f = nil); Print(nil <> f);
Print(f <> nil); Print(nil = f); Print(calls);`,
			Output: "TrueFalseTrueFalse4",
		},
		Case{
			Name: "contracts/invariants-field",
			Source: `type T = class Invariants: Integer; end;
var x := T.Create; x.Invariants := 42; Print(x.Invariants);`,
			Output: "42",
		},
		Case{
			Name: "construction/early",
			Source: `var c := TC.Create;
type TB = class procedure Go; virtual; abstract; end;
type TC = class(TB) end;`,
			Failure: &Diagnostic{TypeChecking, "Error: Trying to create an instance of an abstract class", 1, 13},
		},
		Case{
			Name: "construction/dynamic",
			Source: `type TB = class procedure Go; virtual; abstract; end;
type TC = class(TB) end;
type TD = class(TC) procedure Go; override; begin Print("ok"); end; end;
var m: class of TC := TD;
var c := new m;
c.Go;
m := TC;
try m.Create; Print("created"); except on E: Exception do Print(E.Message); end;`,
			Output: "okTrying to create an instance of an abstract class [line: 8, column: 5]",
		},
		Case{
			Name: "construction/unit",
			Units: map[string]string{"Factory.pas": `unit Factory;
interface
type TBase = class end;
type TKind = class of TBase;
procedure Make(k: TKind);
implementation
procedure Make(k: TKind);
begin
  try var obj := new k; Print(obj.ClassName);
  except on E: Exception do Print("reject"); end;
end;
end.`},
			Source: `uses Factory;
type TAbstract = class abstract(TBase) end;
type TConcrete = class(TAbstract) end;
type TUnfinished = class(TBase) procedure Go; virtual; abstract; end;
Make(TAbstract); Make(TConcrete); Make(TUnfinished);`,
			Output: "rejectTConcretereject",
		},
		Case{
			Name: "callback-nil/unassigned",
			Source: `type T = function: TObject;
var f: T;
try Print(f = nil); except on E: Exception do Print(E.Message); end;
try Print(f() <> nil); except on E: Exception do Print(E.Message); end;
Print(Assigned(f));`,
			Output: "Function pointer is nil [line: 3, column: 13]Function pointer is nil [line: 4, column: 12]False",
		},
	)
}

// ScalarCases also run on the scalar-only IR test executor.
func ScalarCases() []Case {
	const next = `var i := 7;
function Next: Integer; begin Inc(i); Result := i; end;`
	const counterOutput = "8\n42\n9\n"
	const floatParam = "procedure P(var v: Float); begin v := 1.5; end;\n"
	reject := Diagnostic{TypeChecking, "Argument 0 (v) cannot be passed as Var-parameter", 3, 3}
	return []Case{
		{
			Name: "sizeof/unevaluated",
			Source: next + `
const N = SizeOf(Next()) + 1;
Print(N); Print(SizeOf(Next())); Print(i); Print(Next());`,
			Output: "2178",
		},
		{
			Name:    "sizeof/missing",
			Source:  `Print(SizeOf(Missing));`,
			Failure: &Diagnostic{TypeChecking, `Unknown name "Missing"`, 1, 14},
		},
		{
			Name:    "callback-nil/procedure",
			Source:  `var f: procedure; Print(f <> nil);`,
			Failure: &Diagnostic{TypeChecking, "Syntax Error: Invalid Operands", 1, 27},
		},
		// TestEngine_SliceBounds
		{Name: "copy/global", Source: "Print(Copy('abcd', 2, High(Integer)));", Output: "bcd"},
		{Name: "copy/method", Source: "Print('abcd'.Copy(2, High(Integer)));", Output: "bcd"},
		// TestRoutineDeclarationScope
		{
			Name: "counter/script",
			Source: next + `
procedure Caller; begin var i := 42; PrintLn(Next()); PrintLn(i); end;
Caller; PrintLn(Next());`,
			Output: counterOutput,
		},
		{
			Name:  "counter/unit",
			Units: map[string]string{"Counter.dws": "unit Counter; interface function Next: Integer; implementation\n" + next + "\nend."},
			Source: `uses Counter;
procedure Caller; begin var i := 42; PrintLn(Counter.Next()); PrintLn(i); end;
Caller; PrintLn(Counter.Next());`,
			Output: counterOutput,
		},
		// Declaring units retain distinct cells even when a caller
		// shadows both names or passes the same qualified slot twice.
		{
			Name: "storage/unit",
			Units: map[string]string{
				"FirstUnit.pas": "unit FirstUnit; interface var Value:=20; implementation end.",
				"LastUnit.pas":  "unit LastUnit; interface var Value:=15; implementation end.",
			},
			Source: `uses FirstUnit, LastUnit;
procedure Add(var a,b:Integer); begin Inc(a); b+=a end;
procedure Caller; begin
  var Value:=99;
  Add(FirstUnit.Value, FirstUnit.Value);
  Inc(LastUnit.Value);
  PrintLn(Value);
end;
PrintLn(Value); Caller; PrintLn(FirstUnit.Value); PrintLn(LastUnit.Value);`,
			Output: "15\n99\n42\n16\n",
		},
		// A public initializer reads exports declared before it.
		{
			Name: "storage/unit-initializer",
			Units: map[string]string{
				"SeedUnit.pas": "unit SeedUnit; interface const Base=3; var First:=Base+1; var Second:=First*2; implementation end.",
			},
			Source: "uses SeedUnit; SeedUnit.First:=1; PrintLn(Second);",
			Output: "8\n",
		},
		// TestWritableArgumentCompatibility
		{
			Name:   "var/direct",
			Source: "procedure P(var v: Integer); begin v := 9; end;\nvar n: Integer := 7;\nP(n); PrintLn(n);",
			Output: "9\n",
		},
		{
			Name:   "var/boxed",
			Source: "procedure P(var v: Variant); begin v := 9; end;\nvar n: Variant := 7;\nP(n); PrintLn(n);",
			Output: "9\n",
		},
		{Name: "var/reject-direct", Source: floatParam + "var n: Integer := 7;\nP(n);", Failure: &reject},
		{Name: "var/reject-boxed", Source: floatParam + "var n: Variant := 7;\nP(n);", Failure: &reject},
		// TestRun_EmbeddedNUL
		{Name: "nul/escaped", Source: "PrintLn('a'#0'b');", Output: "a\x00b\n"},
		{
			Name:    "nul/raw",
			Source:  "PrintLn(1);\x00PrintLn(2);",
			Failure: &Diagnostic{Parsing, "Unexpected NUL byte", 1, 12},
		},
		// checkOutputRuns
		{
			Name:    "output/before-error",
			Source:  "Print(3); var zero := 0; Print(1 div zero);",
			Output:  "3",
			Failure: &Diagnostic{Runtime, "Division by zero", 1, 34},
		},
		// smoke-programs.mjs uses /42 on a virtual filesystem.
		{
			Name:   "output/host-write",
			Source: "SaveTextToFile('42', 'ran'); PrintLn(42);",
			Output: "42\n",
			Write:  &FileWrite{"42", "ran"},
		},
		{
			Name:    "output/host-write-before-error",
			Source:  "Print(3); SaveTextToFile('42','ran'); var zero:=0; Print(1 div zero);",
			Output:  "3",
			Write:   &FileWrite{"42", "ran"},
			Failure: &Diagnostic{Runtime, "Division by zero", 1, 60},
		},
	}
}
