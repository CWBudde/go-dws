package generics

import (
	"slices"

	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// Collect only one body per written signature. Otherwise the same duplicate
// would be reported once per specialization and never for an unused template.
func (m *templateScope) collectMethod(base string, fn *ast.FunctionDecl) {
	if m.methods == nil {
		m.methods = make(map[string][]*ast.FunctionDecl)
	}
	for _, earlier := range m.methods[base] {
		if sameImplementationHeader(earlier, fn) {
			if m.duplicateMethods == nil {
				m.duplicateMethods = make(map[*ast.FunctionDecl]bool)
			}
			m.duplicateMethods[fn] = true
			return
		}
	}
	m.methods[base] = append(m.methods[base], fn)
}

func sameImplementationHeader(left, right *ast.FunctionDecl) bool {
	if left.Name == nil || right.Name == nil || !ident.Equal(left.Name.Value, right.Name.Value) ||
		left.IsClassMethod != right.IsClassMethod || len(left.ClassTypeParams) != len(right.ClassTypeParams) {
		return false
	}
	return slices.EqualFunc(left.Parameters, right.Parameters, func(a, b *ast.Parameter) bool {
		return a != nil && b != nil && a.Type != nil && b.Type != nil && ident.Equal(a.Type.String(), b.Type.String())
	})
}

func (m *monomorphizer) checkMethodHeader(fn *ast.FunctionDecl, params []string) {
	duplicate := m.duplicateMethods[fn]
	if !duplicate && slices.Equal(params, fn.ClassTypeParams) {
		return
	}
	m.emitCheck(fn.Pos(), &ast.GenericCheck{Method: &ast.GenericMethodCheck{
		Header: fn, Parameters: params, Duplicate: duplicate,
	}})
}
