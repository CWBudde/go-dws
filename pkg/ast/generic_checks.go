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
	Method      *GenericMethodCheck
	Constraints []GenericConstraint
	Arguments   []TypeExpression
	Expected    int
}

// GenericMethodCheck retains an out-of-line method header that needs checking
// even when its generic owner has no concrete specializations.
type GenericMethodCheck struct {
	Header     *FunctionDecl
	Parameters []string
	Duplicate  bool
}
