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
