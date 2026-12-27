package dwscript

import (
	"os"
	"path/filepath"
	"testing"
)

func checkUnitStorage(t *testing.T, units map[string]string, source, want string, checked bool) {
	t.Helper()
	dir := t.TempDir()
	for name, unit := range units {
		if err := os.WriteFile(filepath.Join(dir, name+".pas"), []byte(unit), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	engine, err := New(WithUnitSearchPaths(dir), WithOutput(nil), WithTypeCheck(checked))
	if err != nil {
		t.Fatal(err)
	}
	program, err := engine.Compile(source)
	if err != nil {
		t.Fatal(err)
	}
	for run := 1; run <= 2; run++ {
		result, err := engine.Run(program)
		if err != nil || result == nil || !result.Success || result.Output != want {
			t.Fatalf("run %d: result=%+v error=%v, want output %q", run, result, err, want)
		}
	}
}

func TestEngine_UnitExportedStorageNamespace(t *testing.T) {
	const unit = "unit JSON; interface var Value:=10; implementation end."
	checkUnitStorage(t, map[string]string{
		"JSON": unit,
	}, "uses JSON; JSON.Value:=11; PrintLn(JSON.Value);", "11\n", true)
	checkUnitStorage(t, map[string]string{
		"JSON":    unit,
		"Wrapper": "unit Wrapper; interface implementation uses JSON; end.",
	}, "uses Wrapper; PrintLn(JSON.Stringify(1));", "1\n", true)
}

func TestEngine_UnitExportedStorageCallback(t *testing.T) {
	checkUnitStorage(t, map[string]string{
		"Counter": "unit Counter; interface type TCallback=function: Integer; var Callback:TCallback; implementation end.",
	}, `uses Counter;
		function F: Integer; begin Result:=13 end;
		Counter.Callback:=@F; PrintLn(Counter.Callback());`, "13\n", true)
	checkUnitStorage(t, map[string]string{
		"Counter": "unit Counter; interface type TCallback=procedure(var n: Integer); var Callback:TCallback; var Value:=3; implementation end.",
	}, `uses Counter;
		procedure Update(var n: Integer); begin Inc(n); end;
		Counter.Callback:=@Update; Counter.Callback(Counter.Value); PrintLn(Counter.Value);`, "4\n", true)
}

func TestEngine_UnitExportedStorageContainers(t *testing.T) {
	checkUnitStorage(t, map[string]string{
		"State": `unit State;
			interface
			type TData = record n: Integer; end;
			var Rec: TData;
			var List: array of Integer;
			var Msg: String := 'unit';
			var Amount: Float;
			implementation
			end.`,
	}, `uses State;
		var Msg := 'program';
		var Amount := 'caller';
		State.Msg[1] := 'U';
		PrintLn(State.Msg);
		PrintLn(Msg);
		State.Amount := 2;
		State.Amount += 0.25;
		PrintLn(State.Amount);
		PrintLn(Amount);
		State.Rec.n := 17;
		PrintLn(State.Rec.n);
		State.List := [1,2,3];
		State.List[1] += 7;
		PrintLn(State.List[1]);
		State.List[1] := 12;
		PrintLn(State.List[1]);`, "Unit\nprogram\n2.25\ncaller\n17\n9\n12\n", true)
}

// Accessor expressions, field initializers and default arguments run in the
// importer, but their names belong to the unit that declares them.
func TestEngine_UnitExportedStorageDeclarations(t *testing.T) {
	units := map[string]string{
		"FirstUnit": `unit FirstUnit;
			interface
			const Step = 1;
			var Total := 10;
			type TBox = class
				Start: Integer := Total;
				property Current: Integer read (Total * Step) write (Total += Value * Step);
				procedure Show(n: Integer = Step);
			end;
			type TRec = record
				Start: Integer := Step;
				property Current: Integer read (Total) write (Total := Total * Value);
				class property Shared: Integer read (Total) write (Total -= Value * Step);
			end;
			type TBoxHelper = helper for TBox
				property Helped: Integer read (Total + Step) write (Total += Value * 100);
			end;
			procedure Show(n: Integer = Step);
			implementation
			procedure TBox.Show(n: Integer = Step); begin PrintLn(n); end;
			procedure Show(n: Integer = Step); begin PrintLn(n); end;
			end.`,
		"LastUnit": "unit LastUnit; interface const Step = 50; var Total := 1000; implementation end.",
	}
	const body = `
		var box := new TBox;
		PrintLn(box.Start);
		box.Current := 1; PrintLn(box.Current);
		var rec: TRec;
		PrintLn(rec.Start);
		rec.Current := 2; PrintLn(rec.Current);
		TRec.Shared := 1; PrintLn(TRec.Shared);
		box.Helped := 1; PrintLn(box.Helped);
		box.Show(); Show; Show(); FirstUnit.Show; FirstUnit.Show();
		PrintLn(FirstUnit.Total);`
	const want = "10\n11\n1\n22\n21\n122\n1\n1\n1\n1\n1\n121\n"
	for _, tc := range []struct{ name, source, tail string }{
		{"last import", "uses FirstUnit, LastUnit;" + body + "PrintLn(LastUnit.Total);", "1000\n"},
		{"first import", "uses LastUnit, FirstUnit;" + body + "PrintLn(LastUnit.Total);", "1000\n"},
		{"program shadow", "uses FirstUnit; const Step = 60; var Total := 2000;" + body + "PrintLn(Total);", "2000\n"},
		{"caller shadow", "uses FirstUnit; procedure Caller; begin const Step = 70; var Total := 3000;" + body + "PrintLn(Total); end; Caller;", "3000\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkUnitStorage(t, units, tc.source, want+tc.tail, true)
		})
	}
}

func TestEngine_UnitExportedStorageSwap(t *testing.T) {
	checkUnitStorage(t, map[string]string{
		"FirstUnit": "unit FirstUnit; interface var Value := 20; implementation end.",
		"LastUnit":  "unit LastUnit; interface var Value := 15; implementation end.",
	}, `uses FirstUnit, LastUnit;
		Swap(FirstUnit.Value, LastUnit.Value);
		PrintLn(FirstUnit.Value); PrintLn(LastUnit.Value);`, "15\n20\n", true)
}

func TestEngine_UnitExportedStorage(t *testing.T) {
	units := map[string]string{
		"FirstUnit": "unit FirstUnit; interface var Value := 20; implementation end.",
		"LastUnit":  "unit LastUnit; interface var Value := 15; implementation end.",
	}
	const read = `PrintLn(Value); PrintLn(FirstUnit.Value); PrintLn(LastUnit.Value);`
	const forward = "uses FirstUnit, LastUnit; "
	const reverse = "uses LastUnit, FirstUnit; "
	const bump = `procedure Bump(var n: Integer); begin n += 3; end; `
	for _, tc := range []struct{ name, source, want string }{
		{"qualified Inc", forward + read + `
			Inc(fIrStUnIt.vAlUe); PrintLn(FirstUnit.Value); PrintLn(LastUnit.Value);`, "15\n20\n15\n21\n15\n"},
		{"reversed imports", reverse + read + `
			Inc(Value); Dec(LastUnit.Value);` + read, "20\n20\n15\n21\n21\n14\n"},
		{"assignment", forward + `
			FirstUnit.Value := 7; LastUnit.Value += FirstUnit.Value;` + read + `
			Value := 4; Value += 2;` + read, "22\n7\n22\n6\n7\n6\n"},
		{"assignment from parameter", forward + `
			procedure AssignValue(Value: Integer);
			begin FirstUnit.Value := Value; FirstUnit.Value += Value; end;
			AssignValue(7);` + read, "15\n14\n15\n"},
		{"writable arguments", forward + bump + `
			Bump(FirstUnit.Value); Bump(Value); Bump(LastUnit.Value);` + read, "21\n23\n21\n"},
		{"reference alias", forward + `
			procedure Probe(var n: Integer);
			begin n := 40; Inc(FirstUnit.Value); PrintLn(n); end;
			Probe(FirstUnit.Value);` + read, "41\n15\n41\n15\n"},
		{"program shadow", forward + bump + `
			var Value := 100; Bump(Value); Bump(LastUnit.Value); Inc(FirstUnit.Value);` + read, "103\n21\n18\n"},
		{"caller shadows receiver and storage", forward + `
			procedure Update;
			begin Inc(FirstUnit.Value); Inc(Value); end;
			procedure Caller(FirstUnit: Integer);
			begin var Value := 50; Update(); PrintLn(FirstUnit); PrintLn(Value); end;
			Caller(40);` + read, "40\n50\n16\n21\n16\n"},
		{"parameter shadow", forward + `
			procedure Probe(Value: Integer);
			begin Inc(Value); Inc(LastUnit.Value); ` + read + `
			end;
			Probe(50);` + read, "51\n20\n16\n16\n20\n16\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkUnitStorage(t, units, tc.source, tc.want, true)
		})
	}
	t.Run("unchecked", func(t *testing.T) {
		checkUnitStorage(t, units, forward+`Inc(FirstUnit.Value); PrintLn(FirstUnit.Value); PrintLn(LastUnit.Value);`, "21\n15\n", false)
	})
}

func TestEngine_UnitExportedStorageLifecycle(t *testing.T) {
	units := map[string]string{
		"FirstUnit": `unit FirstUnit; interface
var Value := 20;
var Original := Value;
procedure Advance;
implementation
var Delta := Value - 17;
procedure Advance; begin Value += Delta; end;
initialization Inc(Value); PrintLn(Value);
finalization PrintLn(Value);
end.`,
		"LastUnit": `unit LastUnit; interface
var Value := 15;
procedure DoubleValue;
implementation
procedure DoubleValue; begin Value := Value * 2; end;
initialization Dec(Value); PrintLn(Value);
finalization PrintLn(Value);
end.`,
	}
	const source = `uses FirstUnit, LastUnit;
var Value := 100;
procedure Caller(Value: Integer);
begin
  FirstUnit.Advance();
  DoubleValue();
  PrintLn(Value);
end;
Caller(50);
PrintLn(Original);
PrintLn(FirstUnit.Value);
PrintLn(LastUnit.Value);
PrintLn(Value);`
	// Independent units initialize right to left and finalize in reverse.
	const want = "14\n21\n50\n20\n24\n28\n100\n24\n28\n"
	checkUnitStorage(t, units, source, want, true)
}

func TestEngine_UnitExportedStorageThroughDependency(t *testing.T) {
	units := map[string]string{
		"FirstUnit": "unit FirstUnit; interface var Value := 20; implementation end.",
		"LastUnit":  "unit LastUnit; interface var Value := 15; implementation end.",
		"Consumer": `unit Consumer; interface
procedure Update;
implementation
uses FirstUnit;
var Start := Value;
procedure Add(var n: Integer); begin n += 3; end;
procedure Update;
begin
  PrintLn(Start);
  Value := Value + 1;
  Inc(Value);
  Add(Value);
  PrintLn(Value);
end;
end.`,
	}
	// Consumer sees FirstUnit.Value. The program resolves Value to LastUnit,
	// and neither binding should consult the caller's parameter.
	const source = `uses FirstUnit, LastUnit, Consumer;
procedure Caller(Value: Integer);
begin Update(); PrintLn(Value); end;
Caller(50);
PrintLn(Value); PrintLn(FirstUnit.Value); PrintLn(LastUnit.Value);`
	checkUnitStorage(t, units, source, "20\n25\n50\n15\n25\n15\n", true)
}
