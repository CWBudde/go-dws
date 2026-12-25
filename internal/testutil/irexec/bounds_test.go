package irexec_test

import (
	"errors"
	"testing"

	"github.com/cwbudde/go-dws/internal/frontend"
	"github.com/cwbudde/go-dws/internal/lower"
	"github.com/cwbudde/go-dws/internal/semantic"
	"github.com/cwbudde/go-dws/pkg/dwscript"
)

func TestBoundOperandBinding(t *testing.T) {
	const limits = "9223372036854775807\n-9223372036854775808\n"
	for _, tc := range []struct{ name, source, want string }{
		{"type", "PrintLn(High(Integer)); PrintLn(Low(iNtEgEr));", limits},
		{"variable", "var integer := 'abc'; PrintLn(High(integer)); PrintLn(Low(INTEGER));", "3\n1\n"},
		{"constant", "const InTeGer = 'xy'; PrintLn(High(Integer)); PrintLn(Low(Integer));", "2\n1\n"},
		{"other scalar names", `var float:='abc'; var boolean:='de'; var string:='f';
PrintLn(High(Float), High(Boolean), High(String));`, "321\n"},
		{"parameter", `procedure P(integer: String);
begin PrintLn(High(Integer)); PrintLn(Low(integer)) end;
P(''); P('abc'); PrintLn(High(Integer)); PrintLn(Low(Integer));`, "0\n1\n3\n1\n" + limits},
		{"integer expression", `function F: Integer;
begin PrintLn('unexpected'); Result := 0 end;
PrintLn(High(F())); PrintLn(Low(F()));`, limits},
		{"string expression", `function S: String;
begin Print('call '); Result := 'abc' end;
PrintLn(High(S())); PrintLn(Low(S()));`, "call 3\ncall 1\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			engine, err := dwscript.New(dwscript.WithOutput(nil))
			if err != nil {
				t.Fatal(err)
			}
			result, err := engine.Eval(tc.source)
			if err != nil {
				t.Fatal(err)
			}
			if result.Output != tc.want {
				t.Errorf("evaluator output %q, want %q", result.Output, tc.want)
			}
			p := compile(t, lowerSource(t, tc.source))
			got, err := p.Run(t.Context(), "")
			if err != nil || got.Failure != nil || got.Output != tc.want {
				t.Errorf("IR output %q, failure %+v, error %v, want %q", got.Output, got.Failure, err, tc.want)
			}
		})
	}
}

func TestUnsupportedBoundOperand(t *testing.T) {
	for _, fn := range []string{"Low", "High"} {
		src := "var integer := True;\nPrintLn(" + fn + "(Integer));"
		r := frontend.Compile(src, "test.pas", semantic.HintsLevelPedantic)
		if r.HasFatalDiagnostics() || !r.SemanticSuccessful {
			t.Fatalf("compile: %v", r.Diagnostics)
		}
		m, err := lower.Lower(r)
		var gap *lower.UnsupportedError
		if m != nil || !errors.As(err, &gap) || gap.Pos.Line != 2 || gap.Pos.Column != 9 {
			t.Errorf("%s: expected positioned rejection without a module, got module %t, %v", fn, m != nil, err)
		}
	}
}
