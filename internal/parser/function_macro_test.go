package parser

import (
	"slices"
	"testing"

	"github.com/cwbudde/go-dws/internal/lexer"
	"github.com/cwbudde/go-dws/pkg/ast"
)

func TestParse_FunctionMacro(t *testing.T) {
	for _, tc := range []struct {
		name, source string
		want         []string
	}{
		{"main and routine", `
 PrintLn({$I %FUNCTION%});
 procedure Run;
 const Name = {$I %FUNCTION%};
 begin PrintLn('*Main*', {$INCLUDE %function%}); end;
 PrintLn({$I %FUNCTION%});`, []string{"*Main*", "Run", "*Main*", "Run", "*Main*"}},
		{"methods", `
 type T = class
   procedure Show; begin PrintLn({$I %FUNCTION%}); end;
   method Later;
 end;
 method T.Later; begin PrintLn({$I %FUNCTION%}); end;
 type R = record procedure Show; begin PrintLn({$I %FUNCTION%}); end; end;
 type H = helper for Integer procedure Show; begin PrintLn({$I %FUNCTION%}); end; end;`, []string{"T.Show", "T.Later", "R.Show", "H.Show"}},
		{"local routine", `
 unit U; interface procedure Outer; implementation
 procedure Outer;
 procedure Inner; begin PrintLn({$I %FUNCTION%}); end;
 begin PrintLn({$I %FUNCTION%}); end;
 end.`, []string{"Inner", "Outer"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := New(lexer.New(tc.source))
			program := p.ParseProgram()
			checkParserErrors(t, p)
			var got []string
			ast.Inspect(program, func(n ast.Node) bool {
				if str, ok := n.(*ast.StringLiteral); ok {
					got = append(got, str.Value)
					if str.Token.Type != lexer.STRING || str.Token.Literal != str.Value {
						t.Errorf("inconsistent string token %+v for %q", str.Token, str.Value)
					}
				}
				return true
			})
			if !slices.Equal(got, tc.want) {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}
