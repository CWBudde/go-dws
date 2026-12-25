package ast

import "github.com/cwbudde/go-dws/pkg/token"

// GenericConstraint associates a constraint with a zero-based type parameter.
type GenericConstraint struct {
	Name      string
	Pos       token.Position
	Parameter int
}

// GenericCheck retains a declaration or use for checking in its source scope
// after specialization removes the corresponding generic syntax.
type GenericCheck struct {
	// TemplateUnit identifies the declaring unit of an imported template.
	TemplateUnit string
	// UnitTypes links lexical type references to the original declaration.
	UnitTypes []*TypeAnnotation
	// UnitNames links ancestor and interface names, which are identifiers
	// rather than type annotations, to the original declaration.
	UnitNames []*Identifier
	// UnitDecls anchors declarations specialized for a caller's local type.
	UnitDecls []GenericUnitDecl
	// UnitMethods anchors out-of-line specializations at the original method.
	UnitMethods []GenericUnitMethod
	Method      *GenericMethodCheck
	Constraints []GenericConstraint
	Arguments   []TypeExpression
	Expected    int
}

// GenericUnitMethod records a concrete method and the caller's type arguments.
// Its body retains access to the declaring unit's private implementation.
type GenericUnitMethod struct {
	Method    *FunctionDecl
	Arguments []TypeExpression
}

// GenericUnitDecl records a concrete type emitted outside the unit of its
// template, and the caller's type arguments. Every other name written in it,
// including those in inline methods, belongs to the declaring unit.
type GenericUnitDecl struct {
	Decl      Statement
	Arguments []TypeExpression
}

// InlineBodies returns the bodies written inside the declaration.
func (d GenericUnitDecl) InlineBodies() []*BlockStatement {
	var methods []*FunctionDecl
	switch decl := d.Decl.(type) {
	case *ClassDecl:
		methods = decl.Methods
		if decl.Constructor != nil {
			methods = append(methods[:len(methods):len(methods)], decl.Constructor)
		}
	case *RecordDecl:
		methods = decl.Methods
	}
	var bodies []*BlockStatement
	for _, method := range methods {
		if method != nil && method.Body != nil {
			bodies = append(bodies, method.Body)
		}
	}
	return bodies
}

// GenericMethodCheck retains an out-of-line method header that needs checking
// even when its generic owner has no concrete specializations.
type GenericMethodCheck struct {
	Header     *FunctionDecl
	Parameters []string
	Duplicate  bool
}
