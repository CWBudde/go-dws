package js_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/backend"
	"github.com/cwbudde/go-dws/internal/backend/js"
	"github.com/cwbudde/go-dws/internal/ir"
)

func TestInlineMagics_Calls(t *testing.T) {
	m := checked(t, `
var i := -7;
var s := '2A';
PrintLn(Odd(i)); PrintLn(Abs(i));
PrintLn(Floor(i)); PrintLn(Ceil(i + 0.25));
PrintLn(HexToInt(s));`, "")
	for _, enabled := range []bool{false, true} {
		src := emitWith(t, m, js.Options{InlineMagics: enabled})
		_, body, ok := strings.Cut(src, "function $program()")
		if !ok {
			t.Fatal("missing entry")
		}
		for _, call := range []string{"$mathOdd(", "$mathAbsInt(", "$mathFloor(", "$mathCeil("} {
			if strings.Contains(body, call) == enabled {
				t.Errorf("inline=%t, unexpected presence of %q", enabled, call)
			}
		}
		for _, direct := range []string{"& 1n", "< 0n ?", "Math.floor(", "Math.ceil(", "BigInt(parseInt("} {
			if strings.Contains(body, direct) != enabled {
				t.Errorf("inline=%t, unexpected presence of %q", enabled, direct)
			}
		}
		execute(t, src, ".js", "True\n7\n-7\n-6\n42\n", "")
	}
}

func TestInlineMagics_Effects(t *testing.T) {
	m := checked(t, `
var calls := 0;
function Next: Integer;
begin Inc(calls); Print(calls); Result := -calls; end;
function Hex: String;
begin Inc(calls); Print(calls); Result := 'FF'; end;
PrintLn(Abs(Next()));
PrintLn(Odd(Next()));
PrintLn(Floor(Next()));
PrintLn(HexToInt(Hex()));
PrintLn(calls);
var s: Variant := '2a';
PrintLn(HexToInt(String(s)));
PrintLn(HexToInt('FFFFFFFFFFFFF'));
PrintLn(HexToInt('7FFFFFFFFFFFFFFF'));
PrintLn(HexToInt(' 0xA '));
PrintLn(HexToInt('$FF'));
PrintLn(Abs(Low(Integer)));`, "")
	const want = "11\n2False\n3-3\n4255\n4\n42\n4503599627370495\n9223372036854775807\n10\n255\n-9223372036854775808\n"
	for _, optimize := range []bool{false, true} {
		for _, inline := range []bool{false, true} {
			execute(t, emitWith(t, m, js.Options{Optimize: optimize, InlineMagics: inline}), ".mjs", want, "")
		}
	}
}

func TestInlineMagics_CheckedHex(t *testing.T) {
	for _, bad := range []string{"JKL", "1FQ", "", "8000000000000000"} {
		m := checked(t, "PrintLn('before');\nPrintLn(HexToInt('"+bad+"'));", "")
		want := "{\"message\":\"\\\"" + bad + "\\\" is not a valid hexadecimal number\",\"line\":2,\"column\":9}\n"
		for _, opts := range []js.Options{{}, {InlineMagics: true}, {InlineMagics: true, Optimize: true}} {
			execute(t, emitWith(t, m, opts), ".js", "before\n", want)
		}
	}
}

func TestInlineMagics_HostBindings(t *testing.T) {
	// A host function named parseInt is also a valid external. Inlining
	// HexToInt must not redirect the compiler's conversion to that function.
	const src = `asm
  function parseInt() { return 7; }
  const Math = {floor() { return 10; }, ceil() { return 11; }};
  function $i64() { return 99n; }
end;
function ReadHost:Integer; external 'parseInt';
PrintLn(ReadHost());
PrintLn(HexToInt('2A'));
PrintLn(Floor(3.2));
PrintLn(Ceil(3.2));
PrintLn(Abs(-6));
PrintLn('Keep "parseInt" $i64 Math.floor');`
	for _, opts := range []js.Options{{}, {InlineMagics: true}, {InlineMagics: true, Optimize: true, Obfuscate: true, SmartLink: true}} {
		execute(t, linkHarness(t, src, opts), ".mjs", "7\n42\n3\n4\n6\nKeep \"parseInt\" $i64 Math.floor\n", "")
	}
}

func TestInlineMagics_Typed(t *testing.T) {
	// Inline selection cannot turn a malformed signature into a valid call.
	m := new(ir.Module)
	b := ir.NewBuilder(m.AddFunction("entry", ir.Void).AddBlock("start"))
	b.Call(intrinsic(m, "HexToInt", ir.Int, ir.Bool), b.Const(ir.Bool, true))
	b.Return(nil)
	if code, err := js.EmitWithOptions(m, js.Options{InlineMagics: true}); code != nil || !errors.Is(err, backend.ErrUnsupported) {
		t.Fatalf("accepted unexpected intrinsic: %v", err)
	}
}
