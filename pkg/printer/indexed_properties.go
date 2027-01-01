package printer

import "github.com/cwbudde/go-dws/pkg/ast"

func (p *Printer) printIndexExpression(ie *ast.IndexExpression) {
	indices := []ast.Expression{ie.Index}
	first := ie
	for first.CommaPos.Line != 0 {
		inner, ok := first.Left.(*ast.IndexExpression)
		if !ok {
			break
		}
		indices = append(indices, inner.Index)
		first = inner
	}
	p.printReceiver(first.Left)
	p.write("[")
	if ie.Empty {
		p.write("]")
		return
	}
	for i := len(indices) - 1; i >= 0; i-- {
		if i < len(indices)-1 {
			p.write(",")
			p.space()
		}
		p.printDWScript(indices[i])
	}
	p.write("]")
}

func (p *Printer) printPropertyDecl(pd *ast.PropertyDecl) {
	p.printAttributes(pd.Name)
	if pd.IsClassProperty {
		p.write("class")
		p.space()
	}
	p.write("property")
	p.space()
	p.printDWScript(pd.Name)
	if pd.IsPromotion {
		return
	}
	p.printParameters(pd.IndexParams, "[", "]")
	p.write(":")
	p.space()
	p.printDWScript(pd.Type)
	if pd.IndexValue != nil {
		p.requiredSpace()
		p.write("index")
		p.requiredSpace()
		p.printDWScript(pd.IndexValue)
	}

	if !pd.IsAutoProperty && pd.ReadSpec != nil {
		p.space()
		p.write("read")
		p.space()
		p.printDWScript(pd.ReadSpec)
	}

	if !pd.IsAutoProperty && pd.WriteSpec != nil {
		p.space()
		p.write("write")
		p.space()
		p.printDWScript(pd.WriteSpec)
	} else if pd.WriteStmt != nil {
		p.space()
		p.write("write")
		p.space()
		p.write("(")
		if pd.WriteSourceExpression != nil {
			p.printDWScript(pd.WriteSourceExpression)
		} else {
			p.printDWScript(pd.WriteStmt)
		}
		p.write(")")
	}

	if pd.DefaultValue != nil {
		p.space()
		p.write("default")
		p.space()
		p.printDWScript(pd.DefaultValue)
	}

	if pd.HasDescription {
		p.space()
		p.write("description")
		p.requiredSpace()
		p.printStringLiteral(pd.Description)
	}

	if pd.IsReintroduce {
		p.space()
		p.write("reintroduce")
	}

	if pd.IsDefault {
		p.write(";")
		p.space()
		p.write("default")
	}
}
