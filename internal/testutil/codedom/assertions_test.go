package codedom

import (
	_ "embed"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/cwbudde/go-dws/internal/lexer"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// The manifest pins the ordinal and source, not a second copy of the
// answer. Read every expected outline from the upstream assertion itself.
//
//go:embed testdata/compact.txt
var compactNames string

// Compare selection statements after lexing. Commented-out calls must
// not count, and a change to the deletion loop changes the population.
func checkSetup(unit string) error {
	_, setup, ok := strings.Cut(unit, "procedure TCodeDOMTests.SetUp;")
	setup, _, end := strings.Cut(setup, "procedure TCodeDOMTests.TearDown;")
	if !ok || !end {
		return fmt.Errorf("UCodeDOMTests: missing SetUp")
	}
	toks := pascalTokens(setup)
	if filter := pascalTokens("const cFilter = '*.pas';"); len(toks) < len(filter) || !slices.Equal(toks[:len(filter)], filter) {
		return fmt.Errorf("UCodeDOMTests: unexpected file filter")
	}
	start := slices.Index(toks, "FDOMTests")
	if start < 0 {
		return fmt.Errorf("UCodeDOMTests: missing driver selection")
	}
	var want strings.Builder
	want.WriteString(`FDOMTests := TStringList.Create;
   CollectFiles(basePath + 'DOMParser' + PathDelim, cFilter, FDOMTests);
   FTests := TStringList.Create;`)
	for _, folder := range strings.Fields(folders) {
		fmt.Fprintf(&want, "CollectFiles(basePath + '%s' + PathDelim, cFilter, FTests);", folder)
	}
	want.WriteString("for var i := FTests.Count-1 downto 0 do begin ")
	for _, name := range excluded {
		fmt.Fprintf(&want, "if StrEndsWith(FTests[i], '%s') then FTests.Delete(i);", path.Base(name))
	}
	want.WriteString("end; end;")
	return checkNames("SetUp token", toks[start:], pascalTokens(want.String()))
}

func pascalTokens(code string) []string {
	l := lexer.New(code, lexer.WithRawComments())
	var list []string
	for tok := l.NextToken(); tok.Type != lexer.EOF; tok = l.NextToken() {
		if tok.Type != lexer.COMMENT {
			list = append(list, code[tok.Pos.Offset:tok.End().Offset])
		}
	}
	return list
}

// DUnit only runs published methods. The two file-driven methods must
// also visit every selected index and read the corresponding file.
func checkMethods(unit string, methods []string) error {
	tokens := pascalTokens(unit)
	start := slices.Index(tokens, "published")
	if start < 0 {
		return fmt.Errorf("UCodeDOMTests: missing published section")
	}
	tokens = tokens[start+1:]
	end := slices.Index(tokens, "end")
	if end < 0 {
		return fmt.Errorf("UCodeDOMTests: incomplete published section")
	}
	var want []string
	for _, name := range methods {
		want = append(want, "procedure", name, ";")
	}
	if err := checkNames("published", tokens[:end], want); err != nil {
		return err
	}
	tokens = tokens[end+1:]
	for _, loop := range []struct{ method, list string }{
		{"ParsePascal", "FDOMTests"}, {"ParseWithoutErrors", "FTests"},
	} {
		i := slices.Index(tokens, loop.method)
		if i < 0 {
			return fmt.Errorf("UCodeDOMTests: missing %s", loop.method)
		}
		header := pascalTokens(fmt.Sprintf(`%s; begin for var i := 0 to %s.Count-1 do begin
			var code := LoadTextFromFile(%s[i]);`, loop.method, loop.list, loop.list))
		if err := checkNames(loop.method+" token", tokens[i:min(i+len(header), len(tokens))], header); err != nil {
			return err
		}
	}
	return nil
}

// Read the small, closed CheckEquals(string [+ string], ToOutline(string))
// grammar. The lexer decodes doubled quotes and adjacent #10 pieces without
// running the test unit, including files or interpreting directives.
func assertions(unit string) ([]example, error) {
	if err := checkSetup(unit); err != nil {
		return nil, err
	}
	_, tail, ok := strings.Cut(unit, "procedure TCodeDOMTests.ParseWithoutErrors;")
	tail, _, end := strings.Cut(tail, "\ninitialization")
	if !ok || !end {
		return nil, fmt.Errorf("UCodeDOMTests: missing compact section")
	}
	const header = "procedure TCodeDOMTests."
	seen := map[string]bool{}
	methods := []string{"ParsePascal", "ParseWithoutErrors"}
	var out []example
	var names []string
	for _, body := range strings.Split(tail, header)[1:] {
		name, body, ok := strings.Cut(body, ";")
		if !ok || seen[ident.Normalize(name)] {
			return nil, fmt.Errorf("malformed or duplicate compact test %q", name)
		}
		seen[ident.Normalize(name)] = true
		methods = append(methods, name)
		entries, err := method(name, body)
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			names = append(names, fmt.Sprintf("%s %q", e.name, e.source))
		}
		out = append(out, entries...)
	}
	if err := checkMethods(unit, methods); err != nil {
		return nil, err
	}
	if err := checkNames("compact", names, lines(compactNames)); err != nil {
		return nil, err
	}
	return out, nil
}

func method(name, body string) ([]example, error) {
	l := lexer.New(body, lexer.WithRawComments())
	if l.NextToken().Type != lexer.BEGIN {
		return nil, fmt.Errorf("%s: expected begin", name)
	}
	var out []example
	for {
		tok := l.NextToken()
		if tok.Type == lexer.END {
			break
		}
		if tok.Literal != "CheckEquals" || l.NextToken().Type != lexer.LPAREN {
			return nil, fmt.Errorf("%s: expected CheckEquals, got %v", name, tok)
		}
		d, err := assertion(l, fmt.Sprintf("%s/%d", name, len(out)+1))
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	if l.NextToken().Type != lexer.SEMICOLON || len(out) == 0 {
		return nil, fmt.Errorf("%s: missing assertions or terminator", name)
	}
	return out, nil
}

func assertion(l *lexer.Lexer, name string) (example, error) {
	d := example{name: name}
	for {
		tok := l.NextToken()
		if tok.Type != lexer.STRING {
			return d, fmt.Errorf("%s: expected string, got %v", name, tok)
		}
		d.want += tok.Literal
		sep := l.NextToken()
		if sep.Type == lexer.COMMA {
			break
		}
		if sep.Type != lexer.PLUS {
			return d, fmt.Errorf("%s: unexpected %v", name, sep)
		}
	}
	if l.NextToken().Literal != "ToOutline" || l.NextToken().Type != lexer.LPAREN {
		return d, fmt.Errorf("%s: expected ToOutline", name)
	}
	source := l.NextToken()
	if source.Type != lexer.STRING || l.NextToken().Type != lexer.RPAREN || l.NextToken().Type != lexer.RPAREN ||
		l.NextToken().Type != lexer.SEMICOLON || len(l.Errors()) > 0 {
		return d, fmt.Errorf("%s: malformed assertion near %v", name, source)
	}
	d.source = source.Literal
	return d, nil
}
