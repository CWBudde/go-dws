package dwscript

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestRoutineDeclarationScope(t *testing.T) {
	dir := t.TempDir()
	const unit = `unit Counter; interface function Next: Integer;
			implementation
			var i := 7;
			function Next: Integer; begin Inc(i); Result := i; end;
			end.`
	if err := os.WriteFile(filepath.Join(dir, "Counter.dws"), []byte(unit), 0600); err != nil {
		t.Fatal(err)
	}
	const shared = `unit Shared;
			var sharedValue := 7;
			function ReadShared: Integer; begin Result := sharedValue; end;`
	if err := os.WriteFile(filepath.Join(dir, "Shared.dws"), []byte(shared), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, source, want string }{
		{"bare procedure", `
			var i := 7;
			procedure SetGlobal; begin i := 9; end;
			procedure Caller; begin var i := 8; SetGlobal; PrintLn(i); end;
			Caller; PrintLn(i);`, "8\n9\n"},
		{"recursive calls", `
			var i := 7;
			procedure Recur(n: Integer);
			begin
			  if n = 0 then i := 9 else begin var i := n; Recur(n-1); PrintLn(i); end;
			end;
			Recur(2); PrintLn(i);`, "1\n2\n9\n"},
		{"nested capture", `
			procedure Outer(n: Integer);
			begin
			  var i := n;
			  procedure Bump; begin Inc(i); end;
			  procedure Caller; begin var i := 8; Bump; PrintLn(i); end;
			  if n > 0 then Outer(n-1);
			  Caller; PrintLn(i);
			end;
			Outer(1);`, "8\n1\n8\n2\n"},
		{"method", `
			var i := 7;
			type T = class
			  Value: Integer;
			  procedure AssignGlobal; begin i := Value; end;
			end;
			procedure Caller; begin var i := 8; var obj := T.Create; obj.Value := 9; obj.AssignGlobal; PrintLn(i); end;
			Caller; PrintLn(i);`, "8\n9\n"},
		{"record method", `
			var i := 7;
			type T = record
			  Value: Integer;
			  procedure AssignGlobal; begin i := Value; end;
			end;
			procedure Caller; begin var i := 8; var obj: T; obj.Value := 9; obj.AssignGlobal; PrintLn(i); end;
			Caller; PrintLn(i);`, "8\n9\n"},
		{"helper method", `
			var i := 7;
			type T = helper for Integer
			  procedure AssignGlobal; begin i := Self; end;
			end;
			procedure Caller; begin var i := 8; var x := 9; x.AssignGlobal; PrintLn(i); end;
			Caller; PrintLn(i);`, "8\n9\n"},
		{"nested callback", `
			type Callback = procedure;
			procedure Invoke(cb: Callback); begin var i := 8; cb(); PrintLn(i); end;
			procedure Outer;
			begin
			  var i := 7;
			  procedure SetValue; begin i := 9; end;
			  Invoke(SetValue);
			  PrintLn(i);
			end;
			Outer;`, "8\n9\n"},
		{"sectionless unit", `
			uses Shared;
			procedure Caller; begin var sharedValue := 42; PrintLn(Shared.ReadShared()); PrintLn(sharedValue); end;
			Caller;`, "7\n42\n"},
		{"unit", `
			uses Counter;
			procedure Caller; begin var i := 42; PrintLn(Counter.Next()); PrintLn(i); end;
			Caller; PrintLn(Counter.Next());`, "8\n42\n9\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var output bytes.Buffer
			engine, err := New(WithOutput(&output), WithUnitSearchPaths(dir))
			if err != nil {
				t.Fatal(err)
			}
			program, err := engine.Compile(tc.source)
			if err != nil {
				t.Fatal(err)
			}
			for run := 1; run <= 2; run++ {
				output.Reset()
				if _, err := engine.Run(program); err != nil {
					t.Fatalf("run %d: %v", run, err)
				}
				if got := output.String(); got != tc.want {
					t.Errorf("run %d output = %q, want %q", run, got, tc.want)
				}
			}
		})
	}
}
