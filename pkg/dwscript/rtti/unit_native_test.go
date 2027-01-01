//go:build !js

package rtti_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/cwbudde/go-dws/pkg/dwscript"
	"github.com/cwbudde/go-dws/pkg/dwscript/rtti"
)

func compilerWithUnits(t *testing.T, dir string) *dwscript.Engine {
	t.Helper()
	compiler, err := dwscript.New(dwscript.WithCapabilities(dwscript.Capabilities{SourceRoots: []string{dir}}))
	if err != nil {
		t.Fatal(err)
	}
	if err = rtti.Register(compiler); err != nil {
		t.Fatal(err)
	}
	return compiler
}

func TestImportedAttributes(t *testing.T) {
	dir := t.TempDir()
	const unit = `unit Tags;
interface
const Caption='unit';
type MarkAttribute=class(TCustomAttribute)
 Text: String;
 constructor Create(s: String);
end;
type [Mark(Caption)] TBox<T> = class Field:T; end;
implementation
constructor MarkAttribute.Create(s:String); begin Text:=s; end;
end.`
	if err := os.WriteFile(filepath.Join(dir, "Tags.pas"), []byte(unit), 0600); err != nil {
		t.Fatal(err)
	}
	compiler := compilerWithUnits(t, dir)
	p, err := compiler.Compile(`uses Tags;
type TLocal=class end;
var a:=new TBox<Integer>;
var b:=new TBox<TLocal>;
procedure Show;
begin
 var Caption:='caller';
 var rows:=RTTIRawAttributes;
 PrintLn(Length(rows));
 for var i:=Low(rows) to High(rows) do begin
   PrintLn(rows[i].T=TypeOf(a.ClassType));
   PrintLn(rows[i].T=TypeOf(b.ClassType));
   PrintLn(MarkAttribute(rows[i].A).Text);
 end;
end;
Show;`)
	if err != nil {
		t.Fatal(err)
	}
	run := engine(t, true, "System.RTTI")
	for range 2 {
		out, err := run.Run(p)
		if err != nil || out.Output != "2\nTrue\nFalse\nunit\nFalse\nTrue\nunit\n" {
			t.Fatalf("got %+v, %v", out, err)
		}
	}
}

func TestPrivateTypesHaveSeparateIdentity(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"First", "Second"} {
		unit := `unit ` + name + `;
interface
function ` + name + `Class:TClass;
implementation
type MarkAttribute=class(TCustomAttribute)
 constructor Create; begin Print('` + name + `'); end;
end;
type [Mark] TItem=class end;
function ` + name + `Class:TClass; begin Result:=TItem; end;
end.`
		if err := os.WriteFile(filepath.Join(dir, name+".pas"), []byte(unit), 0600); err != nil {
			t.Fatal(err)
		}
	}
	compiler := compilerWithUnits(t, dir)
	p, err := compiler.Compile(`uses First, Second;
var a:=TypeOf(FirstClass());
var b:=TypeOf(SecondClass());
Print(a.Name=b.Name); Print(a<>b);
var rows:=RTTIRawAttributes;
Print(Length(rows)); Print(rows[0].T=b); Print(rows[1].T=a);`)
	if err != nil {
		t.Fatal(err)
	}
	out, err := engine(t, true, "System.RTTI").Run(p)
	// Independent units initialize in reverse uses order.
	if err != nil || out.Output != "TrueTrueSecondFirst2TrueTrue" {
		t.Fatalf("got %+v, %v", out, err)
	}
}

func TestPrivateMemberOwners(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"First", "Second"} {
		unit := `unit ` + name + `;
interface
function Make` + name + `:TObject;
implementation
type TItem=class
 published
   function Use(other:TItem):String; begin Result:='` + name + `'; end;
end;
function Make` + name + `:TObject; begin Result:=new TItem; end;
end.`
		if err := os.WriteFile(filepath.Join(dir, name+".pas"), []byte(unit), 0600); err != nil {
			t.Fatal(err)
		}
	}
	compiler := compilerWithUnits(t, dir)
	p, err := compiler.Compile(`uses First,Second;
var a:=MakeFirst;
var b:=MakeSecond;
var rows:=RTTIRawAttributes;
var m:=RTTIMethodAttribute(rows[0].A);
Print(m.Call(b,[b]));
try Print(m.Call(a,[b])); except on E:Exception do Print(' receiver'); end;
try Print(m.Call(b,[a])); except on E:Exception do Print(' argument'); end;`)
	if err != nil {
		t.Fatal(err)
	}
	out, err := engine(t, true, "System.RTTI").Run(p)
	if err != nil || out.Output != "Second receiver argument" {
		t.Fatalf("got %+v, %v", out, err)
	}
}

func TestPrivateEventSignature(t *testing.T) {
	dir := t.TempDir()
	for name, src := range map[string]string{
		"First": `unit First;
interface
function MakeSource:TObject;
function Good:Variant;
procedure Invoke;
implementation
type TItem=class end;
type TEvent=procedure(item:TItem);
type TSource=class published Change:TEvent; end;
var Source:TSource;
procedure Accept(item:TItem); begin Print('first'); end;
function Good:Variant; begin Result:=Variant(@Accept); end;
function MakeSource:TObject; begin Source:=new TSource; Result:=Source; end;
procedure Invoke; begin Source.Change(new TItem); end;
end.`,
		"Second": `unit Second;
interface
function Wrong:Variant;
implementation
type TItem=class end;
procedure Other(item:TItem); begin Print('second');end;
function Wrong:Variant; begin Result:=Variant(@Other);end;
end.`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name+".pas"), []byte(src), 0600); err != nil {
			t.Fatal(err)
		}
	}
	compiler := compilerWithUnits(t, dir)
	p, err := compiler.Compile(`uses First, Second;
var x:=MakeSource();
var rows:=RTTIRawAttributes;
var p:=RTTIPropertyAttribute(rows[0].A);
p.Setter(x,Good()); Invoke;
try p.Setter(x,Wrong()); except on E:Exception do Print('rejected'); end;
Invoke;`)
	if err != nil {
		t.Fatal(err)
	}
	out, err := engine(t, true, "System.RTTI").Run(p)
	if err != nil || out.Output != "firstrejectedfirst" {
		t.Fatalf("got %+v, %v", out, err)
	}
}

func TestUnitEventBinding(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"First", "Second"} {
		src := `unit ` + name + `;
interface
function ` + name + `Handler:Variant;
implementation
procedure Handle(n:Integer); begin Print('` + name + `'); Print(n); end;
function ` + name + `Handler:Variant; begin Result:=Variant(@Handle);end;
end.`
		if err := os.WriteFile(filepath.Join(dir, name+".pas"), []byte(src), 0600); err != nil {
			t.Fatal(err)
		}
	}
	compiler := compilerWithUnits(t, dir)
	p, err := compiler.Compile(`uses First,Second;
type TEvent=procedure(n:Integer);
type T=class published Change:TEvent; end;
var x:=new T;
var rows:=RTTIRawAttributes;
var p:=RTTIPropertyAttribute(rows[0].A);
p.Setter(x,FirstHandler()); x.Change(1);
p.Setter(x,SecondHandler()); x.Change(2);`)
	if err != nil {
		t.Fatal(err)
	}
	out, err := engine(t, true, "System.RTTI").Run(p)
	if err != nil || out.Output != "First1Second2" {
		t.Fatalf("got %+v, %v", out, err)
	}
}

func TestRTTIUnitInitialization(t *testing.T) {
	dir := t.TempDir()
	const src = `unit Early;
interface
type [TCustomAttribute] TFirst=class end;
implementation
initialization
  Print(Length(RTTIRawAttributes));
end.`
	if err := os.WriteFile(filepath.Join(dir, "Early.pas"), []byte(src), 0600); err != nil {
		t.Fatal(err)
	}
	compiler := compilerWithUnits(t, dir)
	p, err := compiler.Compile(`uses Early;
type [TCustomAttribute] TSecond=class end;
var rows:=RTTIRawAttributes;
for var i:=Low(rows) to High(rows) do Print(rows[i].T.Name);`)
	if err != nil {
		t.Fatal(err)
	}
	out, err := engine(t, true, "System.RTTI").Run(p)
	if err != nil || out.Output != "1TFirstTSecond" {
		t.Fatalf("got %+v, %v", out, err)
	}
}
