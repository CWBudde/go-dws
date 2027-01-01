package hosttest

import (
	"testing"

	"github.com/cwbudde/go-dws/pkg/dwscript/inifiles"
)

func runIniFile(d driver) result {
	e, err := offline([]string{"System.IniFiles"})
	if err != nil {
		return result{d.name, unavailable, err.Error()}
	}
	if err := inifiles.Register(e); err != nil {
		return result{d.name, unavailable, err.Error()}
	}
	return execute(d, e)
}

func TestIniFileDrivers(t *testing.T) {
	t.Run("control", func(t *testing.T) {
		if got := runIniFile(driver{source: `var names:array of String:=['a','b']; Print(names.Join(','));`, want: "a,b"}); got.state != matched {
			t.Fatalf("%s: %s", got.state, got.detail)
		}
	})
	for _, name := range []string{"memory", "erase_delete"} {
		t.Run(name, func(t *testing.T) {
			if got := runIniFile(fixture(t, "IniFileLib/"+name)); got.state != matched {
				t.Fatalf("%s: %s", got.state, got.detail)
			}
		})
	}
}

func TestIniFileEdits(t *testing.T) {
	for _, tc := range []struct{ name, source, want string }{
		{"empty", `var a:=TIniFile.CreateInMemory('');
 PrintLn(a.ReadSections.Length); PrintLn(a.ReadSectionNames('none').Length);
 PrintLn(a.ReadString('missing','key','default')); a.EraseSection('missing');
 a.DeleteKey('new','name'); Print(a.ToString='');`, "0\n0\ndefault\nTrue"},
		{"updates", `var a:=TIniFile.CreateInMemory('[One]'#13'k=A'#13#10'other=B'#10'[last]');
 a.WriteString('ONE','k','C=D'); a.WriteString('one','empty','');
 PrintLn(a.ReadString('one','K','miss')); PrintLn(a.ReadString('ONE','empty','miss')='');
 PrintLn(a.ReadSections.Join(',')); PrintLn(a.ReadSectionNames('one').Join(','));
 Print(a.ToString='[One]'#13#10'k=C=D'#13#10'other=B'#13#10'empty='#13#10#13#10'[last]'#13#10#13#10);`,
			"C=D\nTrue\nOne,last\nk,other,empty\nTrue"},
		{"removal", `var a:=TIniFile.CreateInMemory('[a]'#10'x=1'#10'[b]'#10'y=2');
 a.DeleteKey('A','X'); a.DeleteKey('a','x');
 PrintLn(a.ReadSectionNames('a').Length); PrintLn(a.ReadSections.Join(','));
 PrintLn(a.ToString='[a]'#13#10#13#10'[b]'#13#10'y=2'#13#10#13#10);
 a.EraseSection('A'); a.EraseSection('a'); a.WriteString('a','z','3');
 PrintLn(a.ReadSections.Join(',')); Print(a.ReadString('a','x','gone'));`, "0\na,b\nTrue\nb,a\ngone"},
		{"instances", `var a:=TIniFile.CreateInMemory('[s]'#10'key=old');
 var b:=TIniFile.CreateInMemory(a.ToString);
 var sections:=a.ReadSections; var keys:=b.ReadSectionNames('s');
 sections[0]:='bad'; keys[0]:='bad'; a.WriteString('s','key','new');
 PrintLn(b.ReadString('s','key')); PrintLn(a.ReadString('s','key'));
 PrintLn(a.ReadSections[0]); PrintLn(b.ReadSectionNames('s')[0]);
 b.EraseSection('s'); PrintLn(b.ToString=''); Print(a.ToString='[s]'#13#10'key=new'#13#10#13#10);`,
			"old\nnew\ns\nkey\nTrue\nTrue"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := runIniFile(driver{source: tc.source, want: tc.want}); got.state != matched {
				t.Fatalf("%s: %s", got.state, got.detail)
			}
		})
	}
}
