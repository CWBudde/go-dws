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

// GenericMethodCheck retains an out-of-line method header that needs checking
// even when its generic owner has no concrete specializations.
type GenericMethodCheck struct {
	Header     *FunctionDecl
	Parameters []string
	Duplicate  bool
}
