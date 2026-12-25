package printer

import (
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/token"
)

// printAnonymousRecord prints `record name := value; ... end`. A field name
// written as a string literal stays quoted because it need not be a valid
// identifier.
func (p *Printer) printAnonymousRecord(are *ast.AnonymousRecordExpression) {
	p.write("record")
	p.requiredSpace()
	for _, field := range are.Fields {
		if field.Name != nil {
			if field.Name.Token.Type == token.STRING {
				p.printStringLiteral(field.Name.Value)
			} else {
				p.printDWScript(field.Name)
			}
			p.space()
			p.write(":=")
			p.space()
		}
		p.printDWScript(field.Value)
		p.write(";")
		p.space()
	}
	for i := range are.Properties {
		p.printRecordPropertyDecl(&are.Properties[i])
		p.write(";")
		p.space()
	}
	for _, method := range are.Methods {
		p.printFunctionDecl(method)
		p.write(";")
		p.space()
	}
	p.write("end")
}
