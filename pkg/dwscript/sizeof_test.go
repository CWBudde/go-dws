package dwscript

import (
	"fmt"
	"strings"
	"testing"
)

func TestSizeOfSpecial(t *testing.T) {
	// TCornerCasesTests.SizeOfSpecial measures Variant slots.
	const upstream = `Print(SizeOf(1));
Print(SizeOf("hello"));
var t : array [0..1] of Integer;
Print(SizeOf(t));`
	for _, tt := range []struct{ name, source, want string }{
		{"upstream", upstream, "112"},
		{"unevaluated", `var calls := 0;
function F: Integer; begin Inc(calls); Result := 9 end;
Print(sIzEoF(F())); Print(calls); Print(F()); Print(calls);`, "1091"},
		{"control", `var t: array [0..1] of Integer; Print(Length(t));`, "2"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			checkSizeOfOutput(t, tt.source, tt.want)
		})
	}
}

func TestSizeOfUncheckedNeverEvaluates(t *testing.T) {
	engine, err := New(WithOutput(nil), WithTypeCheck(false))
	if err != nil {
		t.Fatal(err)
	}
	result, err := engine.Eval(`function F: Integer; begin Print('called'); Result := 1 end;
Print(SizeOf(F()));`)
	if err == nil || !strings.Contains(err.Error(), "SizeOf requires a statically checked operand") || result == nil || result.Output != "" {
		t.Fatalf("run = %+v, error = %v", result, err)
	}
}

func TestSizeOfComposite(t *testing.T) {
	for _, tt := range []struct{ name, source, want string }{
		{"record and aliases", `type TNumbers = array [-1..0] of Integer;
type TPair = TNumbers;
type TData = record
  I: Integer;
  Pair: TPair;
  class var Shared: Integer;
end;
type TAlias = TData;
var v: TAlias;
Print(SizeOf(v)); Print(SizeOf(v.Pair)); Print(SizeOf(TData));`, "321"},
		{"nested and empty instance layout", `type TEmpty = record class var ID: Integer; end;
type TCell = record B: Boolean; F: Float; end;
type TGrid = record
  Empty: TEmpty;
  Rows: array [2..4] of array [8..9] of TCell;
end;
var grid: TGrid;
Print(SizeOf(grid.Empty)); Print(SizeOf(grid)); Print(SizeOf(grid.Rows[2]));`, "0124"},
		{"set boundaries", `type E63 = (A0, A62 = 62);
type E64 = (B0, B63 = 63);
type E65 = (C0, C64 = 64);
type ESparse = (D62 = 62, D63);
type TAlias = E64;
var s: set of E63; var t: set of TAlias; var u: set of E65; var v: set of ESparse;
Print(SizeOf(s)); Print(SizeOf(t)); Print(SizeOf(u)); Print(SizeOf(v));`, "1222"},
		{"references", `type TFoo = class X,Y: Integer; end;
type IFoo = interface end;
var obj: TFoo; var intf: IFoo; var a: array of Integer;
var m: array [String] of Integer;
var v: Variant;
Print(SizeOf(obj)); Print(SizeOf(TFoo)); Print(SizeOf(intf));
Print(SizeOf(a)); Print(SizeOf(m)); Print(SizeOf(v)); Print(SizeOf(nil));`, "1111111"},
		{"function result and reference", `type TData = record A,B: Integer; end;
function GetData: TData; begin Print('called'); end;
var f := @GetData;
Print(SizeOf(GetData())); Print(SizeOf(GetData)); Print(SizeOf(@GetData)); Print(SizeOf((f)));`, "2212"},
		{"static and dynamic", `var a: array of String := ['a', 'b', 'c'];
Print(SizeOf(a)); Print(SizeOf(['a', 'b', 'c'])); Print(SizeOf(a[99]));`, "131"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			checkSizeOfOutput(t, tt.source, tt.want)
		})
	}
}

func checkSizeOfOutput(t *testing.T, source, want string) {
	t.Helper()
	for _, strict := range []bool{false, true} {
		t.Run(fmt.Sprintf("compatibility=%t", strict), func(t *testing.T) {
			engine, err := New(WithOutput(nil), WithDWScriptCompatibility(strict))
			if err != nil {
				t.Fatal(err)
			}
			program, err := engine.Compile(source)
			if err != nil {
				t.Fatal(err)
			}
			result, err := engine.Run(program)
			if err != nil {
				t.Fatal(err)
			}
			if !result.Success || result.Output != want {
				t.Fatalf("run = %+v, want output %q", result, want)
			}
		})
	}
}
