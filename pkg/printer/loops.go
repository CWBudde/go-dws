package printer

import "github.com/cwbudde/go-dws/pkg/ast"

func (p *Printer) printRepeatStatement(rs *ast.RepeatStatement) {
	p.write("repeat")
	p.newline()
	p.incIndent()

	// The parser groups zero or multiple statements in a block without an
	// end token. Its first statement may itself be an explicit begin...end.
	body := []ast.Statement{rs.Body}
	if block, ok := rs.Body.(*ast.BlockStatement); ok && rs.UntilPos.IsValid() && !block.EndPos.IsValid() {
		body = block.Statements
	}
	for i, stmt := range body {
		p.writeIndent()
		p.printDWScript(stmt)
		if i < len(body)-1 || rs.HasTrailingSemicolon {
			p.write(";")
		}
		p.newline()
	}
	if len(body) == 0 && rs.HasTrailingSemicolon {
		p.writeIndent()
		p.write(";")
		p.newline()
	}
	p.decIndent()
	p.writeIndent()
	p.write("until")
	p.space()
	p.printDWScript(rs.Condition)
}

func (p *Printer) printForStatement(fs *ast.ForStatement) {
	p.printForVariable(fs.Variable, fs.InlineVar)
	p.write(":=")
	p.space()
	p.printDWScript(fs.Start)
	p.space()
	p.write(fs.Direction.String())
	p.space()
	p.printDWScript(fs.EndValue)
	p.printForBody(fs.Step, fs.Body)
}

func (p *Printer) printForInStatement(fis *ast.ForInStatement) {
	p.printForVariable(fis.Variable, fis.InlineVar)
	p.write("in")
	p.space()
	p.printDWScript(fis.Collection)
	p.printForBody(fis.Step, fis.Body)
}

func (p *Printer) printForVariable(variable *ast.Identifier, inline bool) {
	p.write("for")
	p.space()
	if inline {
		p.write("var")
		p.space()
	}
	p.printDWScript(variable)
	p.space()
}

func (p *Printer) printForBody(step ast.Expression, body ast.Statement) {
	if step != nil {
		p.space()
		p.write("step")
		p.space()
		p.printDWScript(step)
	}
	p.space()
	p.write("do")
	p.newline()
	p.incIndent()
	p.writeIndent()
	p.printDWScript(body)
	p.decIndent()
}
