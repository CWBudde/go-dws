package printer

import (
	"cmp"
	"slices"

	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/token"
)

// The parser expands a comma group into parameters sharing one type node.
// Rely on that source identity, not equality of the type names. Separate
// groups may repeat a type with different passing modes.
func (p *Printer) printParameters(params []*ast.Parameter, open, closing string) {
	if len(params) == 0 {
		return
	}
	p.write(open)
	for len(params) > 0 {
		first := params[0]
		size := 1
		for size < len(params) && sameParameterGroup(first, params[size]) {
			size++
		}
		p.printParameterGroup(params[:size])
		params = params[size:]
		if len(params) > 0 {
			p.write(";")
			p.space()
		}
	}
	p.write(closing)
}

func sameParameterGroup(a, b *ast.Parameter) bool {
	return a.Type != nil && a.Type == b.Type && a.Type.Pos().IsValid() &&
		a.IsConst == b.IsConst && a.ByRef == b.ByRef && a.IsLazy == b.IsLazy &&
		a.DefaultValue == nil && b.DefaultValue == nil
}

func (p *Printer) printTypeParameters(names []string) {
	if len(names) == 0 {
		return
	}
	p.write("<")
	for i, name := range names {
		if i > 0 {
			p.write(",")
			p.space()
		}
		p.write(name)
	}
	p.write(">")
}

func (p *Printer) printTypeArguments(args []ast.TypeExpression) {
	if len(args) == 0 {
		return
	}
	p.write("<")
	for i, arg := range args {
		if i > 0 {
			p.write(",")
			p.space()
		}
		p.printDWScript(arg)
	}
	p.write(">")
}

// AST declarations are grouped by kind. Put them back in lexical order so
// accessors precede their properties and visibility changes remain in scope.
// A synthetic tree without positions retains its insertion order.
type declarationMember struct {
	emit    func()
	pos     token.Position
	section bool
}
type declarationMembers []declarationMember

func (m *declarationMembers) add(node ast.Node, emit func()) {
	*m = append(*m, declarationMember{pos: node.Pos(), emit: emit})
}

func (p *Printer) printMembers(members declarationMembers, sections []ast.RecordVisibilitySection, inline bool) {
	for _, section := range sections {
		members = append(members, declarationMember{pos: section.Pos, emit: func() { p.write(section.Specifier) }, section: true})
	}
	slices.SortStableFunc(members, func(a, b declarationMember) int {
		return cmp.Compare(a.pos.Offset, b.pos.Offset)
	})
	for _, member := range members {
		if !inline {
			p.writeIndent()
		}
		member.emit()
		if !member.section {
			p.write(";")
		}
		if inline {
			p.space()
		} else {
			p.newline()
		}
	}
}

func (p *Printer) addRecordMembers(members *declarationMembers, methods []*ast.FunctionDecl, properties []ast.RecordPropertyDecl) {
	for _, method := range methods {
		members.add(method, func() { p.printFunctionDecl(method) })
	}
	for i := range properties {
		prop := &properties[i]
		members.add(prop, func() { p.printRecordPropertyDecl(prop) })
	}
}

func (p *Printer) printClassMembers(cd *ast.ClassDecl) {
	var members declarationMembers
	for _, constant := range cd.Constants {
		members.add(constant, func() { p.printConstDecl(constant) })
	}
	for fields := cd.Fields; len(fields) > 0; {
		// In a comma group the parser shares one constructor list. Keep
		// that group intact without merging separately written attributes.
		first := fields[0]
		if first.AutoPropertyBacking {
			fields = fields[1:]
			continue
		}
		n := 1
		for n < len(fields) && len(first.Name.Attributes) > 0 && len(fields[n].Name.Attributes) > 0 &&
			first.Name.Attributes[0] == fields[n].Name.Attributes[0] {
			n++
		}
		rest := fields[1:n]
		members.add(first, func() { p.printMemberField(first, first.IsClassVar, len(cd.VisibilitySections) > 0, rest...) })
		fields = fields[n:]
	}
	for _, prop := range cd.Properties {
		members.add(prop, func() { p.printPropertyDecl(prop) })
	}
	for _, method := range []*ast.FunctionDecl{cd.Constructor, cd.Destructor} {
		if method != nil {
			members.add(method, func() { p.printFunctionDecl(method) })
		}
	}
	for _, method := range cd.Methods {
		members.add(method, func() { p.printFunctionDecl(method) })
	}
	for _, op := range cd.Operators {
		members.add(op, func() { p.printOperatorDecl(op) })
	}
	p.printMembers(members, cd.VisibilitySections, false)
}

func (p *Printer) printMemberField(field *ast.FieldDecl, classVar, sections bool, rest ...*ast.FieldDecl) {
	p.printAttributes(field.Name)
	if sections {
		// The actual section keyword is emitted once at its source position.
		public := *field
		public.Visibility = ast.VisibilityPublic
		field = &public
	}
	if classVar {
		p.write("class var")
		p.requiredSpace()
	}
	p.printFieldDecl(field, rest)
}

func (p *Printer) printRecordBody(rd *ast.RecordDecl) {
	p.write("record")
	p.newline()
	p.incIndent()
	var members declarationMembers
	for _, constant := range rd.Constants {
		members.add(constant, func() {
			if constant.IsClassConst {
				p.write("class")
				p.requiredSpace()
			}
			p.printConstDecl(constant)
		})
	}
	for _, field := range rd.ClassVars {
		members.add(field, func() { p.printMemberField(field, true, len(rd.VisibilitySections) > 0) })
	}
	for _, field := range rd.Fields {
		members.add(field, func() { p.printMemberField(field, false, len(rd.VisibilitySections) > 0) })
	}
	p.addRecordMembers(&members, rd.Methods, rd.Properties)
	p.printMembers(members, rd.VisibilitySections, false)
	p.decIndent()
	p.writeIndent()
	p.write("end")
}
