package frontend

import "github.com/cwbudde/go-dws/pkg/ast"

// Use node identity instead of a line range. An include, an imported unit
// and the main source can all have declarations at the same coordinates.
func (r *Result) collectSourceContexts() {
	r.SourceContexts = make(map[ast.Node]ast.Node)
	v := contextVisitor{owners: r.SourceContexts}
	ast.Walk(v, r.Program)
	for _, unit := range r.unitOrder {
		ast.Walk(v, unit.Declaration)
	}
}

type contextVisitor struct {
	owner  ast.Node
	owners map[ast.Node]ast.Node
}

func (v contextVisitor) Visit(n ast.Node) ast.Visitor {
	if n == nil {
		return nil
	}
	if v.owner != nil {
		v.owners[n] = v.owner
	}
	switch n.(type) {
	case *ast.Program, *ast.UnitDeclaration, *ast.BlockStatement, *ast.FunctionDecl,
		*ast.ClassDecl, *ast.RecordDecl, *ast.InterfaceDecl, *ast.HelperDecl, *ast.LambdaExpression:
		v.owner = n
	}
	return v
}
