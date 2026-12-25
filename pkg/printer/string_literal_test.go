package printer_test

import (
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/dwscript"
	"github.com/cwbudde/go-dws/pkg/printer"
)

func TestStringLiteralRoundTrip(t *testing.T) {
	engine, err := dwscript.New(dwscript.WithOutput(nil))
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct{ name, literal, value string }{
		{"empty", `''`, ""},
		{"apostrophes", `'it''s Joe''''s'`, "it's Joe''s"},
		{"embedded quotes", `'say "hi"'`, `say "hi"`},
		{"consecutive quotes", `'""quoted""'`, `""quoted""`},
		{"Unicode", `'Grüße 世界 🌍'`, "Grüße 世界 🌍"},
		{"LF", "\"a\nb\"", "a\nb"},
		{"CRLF", "\"a\r\nb\"", "a\r\nb"},
		{"CR", `'a'#13'b'`, "a\rb"},
		{"leading LF", `#10'line'`, "\nline"},
		{"heredoc prefix", `'"'#10'line'`, "\"\nline"},
		{"embedded NUL", `'a'#0'b'`, "a\x00b"},
		{"singleton NUL", `''#0''`, "\x00"},
		{"codes next to digits and quotes", `#0'123"'#13#10'"4'#0`, "\x00123\"\r\n\"4\x00"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			original := checkStringProgram(t, engine, "PrintLn("+tt.literal+")", tt.value)
			for _, style := range []printer.Style{printer.StyleDetailed, printer.StyleCompact, printer.StyleMultiline} {
				t.Run(style.String(), func(t *testing.T) {
					p := printer.New(printer.Options{Style: style})
					got := p.Print(original)
					if strings.ContainsAny(got, "\x00\r\n") {
						t.Errorf("unescaped NUL or line break in %q", got)
					}
					reparsed := checkStringProgram(t, engine, got, tt.value)
					if again := p.Print(reparsed); again != got {
						t.Errorf("second print changed %q to %q", got, again)
					}
				})
			}
		})
	}
}

// Quoted field names and values must survive inside an anonymous record.
func TestAnonymousRecordStringLiterals(t *testing.T) {
	engine, err := dwscript.New(dwscript.WithOutput(nil))
	if err != nil {
		t.Fatal(err)
	}
	const source = `var r := record 'x "y"' := 'say "hi"'#0'2'; n := 1; end; PrintLn(r.n); PrintLn(JSON.Stringify(r));`
	want, err := engine.Eval(source)
	if err != nil {
		t.Fatal(err)
	}
	original, err := engine.Parse(source)
	if err != nil {
		t.Fatal(err)
	}
	for _, style := range []printer.Style{printer.StyleDetailed, printer.StyleCompact, printer.StyleMultiline} {
		t.Run(style.String(), func(t *testing.T) {
			p := printer.New(printer.Options{Style: style})
			got := p.Print(original)
			if strings.ContainsRune(got, '\x00') || !strings.Contains(got, `"x ""y"""`) || !strings.Contains(got, `"say ""hi"""#0"2"`) {
				t.Errorf("name or value not encoded in %q", got)
			}
			result, err := engine.Eval(got)
			if err != nil {
				t.Fatalf("run %q: %v", got, err)
			}
			if result.Output != want.Output {
				t.Errorf("run %q: got %q, want %q", got, result.Output, want.Output)
			}
			reparsed, err := engine.Parse(got)
			if err != nil {
				t.Fatal(err)
			}
			if again := p.Print(reparsed); again != got {
				t.Errorf("second print changed %q to %q", got, again)
			}
		})
	}
}

// The members of an anonymous record keep their accessors and bodies.
func TestAnonymousRecordMembers(t *testing.T) {
	engine, err := dwscript.New(dwscript.WithOutput(nil))
	if err != nil {
		t.Fatal(err)
	}
	const source = `var r := record F := 'a"b'; property P: String read F; ` +
		`function G: String; begin Result := F + '"'; end; end; PrintLn(r.P); PrintLn(r.G);`
	tree, err := engine.Parse(source)
	if err != nil {
		t.Fatal(err)
	}
	got := printer.Print(tree)
	result, err := engine.Eval(got)
	if err != nil {
		t.Fatalf("run %q: %v", got, err)
	}
	if want := "a\"b\na\"b\"\n"; result.Output != want {
		t.Errorf("run %q: got %q, want %q", got, result.Output, want)
	}
}

func checkStringProgram(t *testing.T, engine *dwscript.Engine, source, value string) *ast.Program {
	t.Helper()
	tree, err := engine.Parse(source)
	if err != nil {
		t.Fatalf("parse %q: %v", source, err)
	}
	var values []string
	ast.Inspect(tree, func(n ast.Node) bool {
		if literal, ok := n.(*ast.StringLiteral); ok {
			values = append(values, literal.Value)
		}
		return true
	})
	if len(values) != 1 || values[0] != value {
		t.Fatalf("parse %q: got string literals %q, want one with value %q", source, values, value)
	}
	result, err := engine.Eval(source)
	if err != nil {
		t.Fatalf("run %q: %v", source, err)
	}
	if want := value + "\n"; result.Output != want {
		t.Errorf("run %q: got %q, want %q", source, result.Output, want)
	}
	return tree
}

func TestDeclarationStringLiterals(t *testing.T) {
	engine, err := dwscript.New(dwscript.WithOutput(nil))
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct{ name, source, want string }{
		{"export", `procedure P; export 'a'#0'b'; begin end; P;`, `export "a"#0"b"`},
		{"empty export", `procedure P; export ''; begin end; P;`, `export ''`},
		{"leading apostrophe", `procedure P; export "'start"; begin end; P;`, `export "'start"`},
		{"external routine", `procedure P; external 'a'#0'b'; PrintLn(1);`, `external "a"#0"b"`},
		{"final external routine", `procedure P; external 'a'#0'b';`, `external "a"#0"b";`},
		{"deprecation", `procedure P; deprecated 'it''s old'; begin end; P;`, `deprecated 'it''s old'`},
		{"export deprecation", `procedure P; export; deprecated 'old'#13#10'2'; begin end; P;`, `deprecated "old"#13""#10"2"`},
		{"external class", `type T = class external 'can''t' end; PrintLn(1);`, `external 'can''t'`},
		{"external variable", `var x: Integer external 'can''t'; PrintLn(1);`, `Integer external 'can''t'`},
		{"final external variable", `var x: Integer external 'can''t';`, `Integer external 'can''t';`},
		{"unit deprecation", `unit U deprecated ''#0''; interface implementation end.`, `deprecated ""#0""`},
		{"property description", `type T = class F: Integer; property P: Integer read F description 'say "hi"'#0'2'; end; PrintLn(1);`, `description "say ""hi"""#0"2"`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			original, err := engine.Parse(tt.source)
			if err != nil {
				t.Fatal(err)
			}
			got := printer.Print(original)
			if strings.ContainsRune(got, '\x00') || !strings.Contains(got, tt.want) {
				t.Errorf("printed %q, want %q and no raw NUL", got, tt.want)
			}
			reparsed, err := engine.Parse(got)
			if err != nil {
				t.Fatalf("reparse %q: %v", got, err)
			}
			before, after := declarationString(t, original), declarationString(t, reparsed)
			if before != after {
				t.Errorf("declaration string changed from %q to %q", before, after)
			}
			if again := printer.Print(reparsed); again != got {
				t.Errorf("second print changed %q to %q", got, again)
			}
		})
	}
}

func declarationString(t *testing.T, program *ast.Program) string {
	t.Helper()
	switch decl := program.Statements[0].(type) {
	case *ast.FunctionDecl:
		if decl.IsDeprecated {
			return decl.DeprecatedMessage
		}
		return decl.ExternalName
	case *ast.ClassDecl:
		if len(decl.Properties) != 0 {
			return decl.Properties[0].Description
		}
		return decl.ExternalName
	case *ast.VarDeclStatement:
		return decl.ExternalName
	case *ast.UnitDeclaration:
		return decl.DeprecatedMessage
	default:
		t.Fatalf("unexpected declaration %T", decl)
		return ""
	}
}
