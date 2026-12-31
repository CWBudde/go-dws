package dwscript

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
)

func TestSubrangeAssignment(t *testing.T) {
	const declaration = "type T = 1..10;\n"
	for _, n := range []int64{0, 1, 10, 11, 4294967297, -4294967295} {
		number := strconv.FormatInt(n, 10)
		for _, src := range []struct{ name, before, value, after, frame string }{
			{"literal", "", number, "", ""},
			{"constant", "const K = " + number + " + 1 - 1;\n", "K", "", ""},
			{"parameter", "procedure Apply(i: Integer);\nbegin\n", "i", "end; Apply(" + number + ");", " in Apply"},
			{"variable", "var i: Integer := " + number + ";\n", "i", "", ""},
		} {
			for _, operation := range []string{"initialize", "assign"} {
				t.Run(src.name+"/"+operation+"/"+number, func(t *testing.T) {
					before := declaration + src.before
					store := "var v: T := "
					onSuccess, after := "    Print(v);\n", ""
					if operation == "assign" {
						before += "  var v: T := 5;\n"
						store, onSuccess, after = "v := ", "", "  Print(v);\n"
					}
					script := before + "  try\n    " + store + src.value + ";\n" + onSuccess +
						"  except on E: Exception do Print(E.Message); end;\n" + after + src.after
					want := number
					if n < 1 || n > 10 {
						line := strings.Count(before, "\n") + 2
						want = fmt.Sprintf("value %d is out of range for type T (1..10)%s [line: %d, column: 5]", n, src.frame, line)
						if operation == "assign" {
							want += "5"
						}
					}
					checkBothModesOutput(t, script, want)
				})
			}
		}
	}
}

func TestSubrangeStorage(t *testing.T) {
	const decl = "type T = 1..10;\n"
	const message = "value 11 is out of range for type T (1..10)"
	const apply = ` v: T;
  procedure Apply; begin
    v := 5;
    try
      v := 11;
    except on E: Exception do Print(E.Message); end;
    Print(v);
  end;
end;
`
	for _, tt := range []struct{ name, source, want string }{
		{"default", `var x: T; Print(x);`, "1"},
		{"aggregate defaults", `type A = T;
type R = record v: A; end;
type C = class v: A; end;
var rec: R; var obj := C.Create;
var fixed: array [1..2] of T; var growing: array of T;
growing.SetLength(1);
Print(rec.v); Print(obj.v); Print(fixed[1]); Print(growing[0]);`, "1111"},
		{"class variable", `type C = class class var v: T; end;
Print(C.v); C.v := 5;
try
  C.v := 11;
except on E: Exception do Print(E.Message); end;
Print(C.v);`, "1" + message + " [line: 5, column: 3]5"},
		{"implicit object field", "type C = class" + apply + "C.Create.Apply;",
			message + " in C.Apply [line: 6, column: 7]5"},
		{"implicit record field", "type R = record" + apply + "var rec: R; rec.Apply;",
			message + " in R.Apply [line: 6, column: 7]5"},
		{"integer copy", `var x: T := 5; var y: Integer := x;
var z: Integer; z := x; x := 6;
Print(y); Print(z); y := 11; z := 12; Print(x); Print(y); Print(z);`, "5561112"},
		{"inferred copy", `var x: T := 5; var y := x;
x := 6; Print(y); y := 7; Print(x);`, "56"},
		{"reference", `procedure SetIt(var v: T);
begin
  v := 10;
  v := 11;
end;
var x: T := 5;
try SetIt(x); except on E: Exception do Print(E.Message); end;
Print(x);`, message + " in SetIt [line: 5, column: 3]10"},
		{"value parameter", `procedure SetIt(v: T);
begin
  v := 10;
  try
    v := 11;
  except on E: Exception do Print(E.Message); end;
  Print(v);
end;
var x: T := 5; SetIt(x); Print(x); SetIt(1);`,
			message + " in SetIt [line: 6, column: 5]105" + message + " in SetIt [line: 6, column: 5]10"},
		{"integer parameter", `procedure SetIt(v: Integer); begin v := 11; Print(v); end;
var x: T := 5; SetIt(x); Print(x);`, "115"},
		{"reject before entering body", `procedure Apply(v: T);
begin Print(v); end;
try
  Apply(11);
except on E: Exception do Print(E.Message); end;
Apply(10);`, message + " in Apply [line: 5, column: 3]10"},
		{"record field", `type R = record v: T; end;
var x: R; x.v := 5;
try
  x.v := 11;
except on E: Exception do Print(E.Message); end;
Print(x.v);`, message + " [line: 5, column: 3]5"},
		{"object field", `type C = class v: T; end;
var x := C.Create; x.v := 5;
try
  x.v := 11;
except on E: Exception do Print(E.Message); end;
Print(x.v);`, message + " [line: 5, column: 3]5"},
		{"array element", `var a: array [1..2] of T; a[1] := 5;
try
  a[1] := 11;
except on E: Exception do Print(E.Message); end;
Print(a[1]);`, message + " [line: 4, column: 3]5"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			checkBothModesOutput(t, decl+tt.source, tt.want)
		})
	}
}
