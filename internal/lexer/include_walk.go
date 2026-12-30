package lexer

// IncludeDirective describes an active file splice or location macro.
// Start and End are byte offsets in the current parent file.
type IncludeDirective struct {
	Name, Macro       string
	Start, End, Depth int
	Filtered, Once    bool
}

// WalkIncludes visits active directives once in source order. The visitor
// returns the text to scan in place of each file directive. This shares the
// conditional compiler and declaration state across the file boundary, while
// avoiding parser lookahead and rewinds in source-to-source transformations.
func WalkIncludes(input string, defines []string, filterScript bool, visit func(IncludeDirective) (string, error)) error {
	l := New(input, WithDefines(defines...), WithFilterScript(filterScript))
	var failure error
	l.visitInclude = func(d IncludeDirective) (string, error) {
		text, err := visit(d)
		if err != nil {
			failure = err
		}
		return text, err
	}
	for {
		if l.NextToken().Type == EOF {
			return failure
		}
	}
}

func (l *Lexer) visitFile(name, content string, start Position) {
	l.visitSource(IncludeDirective{
		Name: extractIncludeArg(content), Start: start.Offset,
		Filtered: name == "f" || name == "filter", Once: name == "include_once",
	})
}

func (l *Lexer) visitSource(d IncludeDirective) {
	d.End = l.position
	d.Depth = len(l.includeStack)
	source, err := l.visitInclude(d)
	if err != nil {
		l.stopped = true
		return
	}
	if source != "" && d.Macro == "" {
		l.enterInclude(source, d.Name, d.Name)
	}
}
