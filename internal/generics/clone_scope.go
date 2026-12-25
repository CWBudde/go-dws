package generics

import (
	"maps"

	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// A local value can hide T in an expression while T in a type annotation
// still names the template parameter. Scopes are passed by value and share
// their maps until a declaration actually shadows a type parameter.
type cloneScope struct {
	types, expressions map[string]ast.TypeExpression
	budget             *nameBudget
	unitAnchor         *ast.GenericCheck
	// localTypes are declared by the template or method itself. They only
	// exist in the clone, so the source unit cannot supply them.
	localTypes map[string]bool
}

func (s *cloneScope) bindLocalType(name string) {
	if s.unitAnchor == nil || name == "" {
		return
	}
	names := maps.Clone(s.localTypes)
	if names == nil {
		names = make(map[string]bool)
	}
	names[ident.Normalize(name)] = true
	s.localTypes = names
}

func (s *cloneScope) bindLocalTypes(stmts []ast.Statement) {
	for _, stmt := range stmts {
		if block, ok := stmt.(*ast.BlockStatement); ok && sharedScope(block) {
			s.bindLocalTypes(block.Statements)
			continue
		}
		s.bindLocalType(declName(stmt))
	}
}

func withoutParam(params map[string]ast.TypeExpression, name string) map[string]ast.TypeExpression {
	key := ident.Normalize(name)
	if _, ok := params[key]; ok {
		params = maps.Clone(params)
		delete(params, key)
	}
	return params
}

func (s *cloneScope) bindValue(name *ast.Identifier) {
	if name != nil {
		s.expressions = withoutParam(s.expressions, name.Value)
	}
}

func (s *cloneScope) bindParameters(params []*ast.Parameter) {
	for _, param := range params {
		if param != nil {
			s.bindValue(param.Name)
		}
	}
}

// enter applies bindings for this node's children. A loop's initializer
// or collection still sees the outer scope, so return that field separately.
func (s *cloneScope) enter(node any) *ast.Expression {
	switch n := node.(type) {
	case *ast.ClassDecl:
		s.bindMembers(n)
	case *ast.RecordDecl:
		s.bindMembers(n)
	case *ast.FunctionDecl:
		s.bindValue(n.Name)
		s.bindParameters(n.Parameters)
		if n.ReturnType != nil {
			s.expressions = withoutParam(s.expressions, "Result")
		}
	case *ast.LambdaExpression:
		s.bindParameters(n.Parameters)
		s.expressions = withoutParam(s.expressions, "Result")
	case *ast.PropertyDecl:
		s.bindParameters(n.IndexParams)
	case *ast.RecordPropertyDecl:
		s.bindParameters(n.IndexParams)
	case *ast.ExceptionHandler:
		s.bindValue(n.Variable)
	case *ast.ForStatement:
		s.bindValue(n.Variable)
		return &n.Start
	case *ast.ForInStatement:
		s.bindValue(n.Variable)
		return &n.Collection
	}
	return nil
}

// Only the owner's direct members are visible throughout its methods.
func (s *cloneScope) bindMembers(owner ast.Statement) {
	if class, ok := owner.(*ast.ClassDecl); ok {
		s.bindLocalTypes(class.NestedTypes)
	}
	ast.Inspect(owner, func(node ast.Node) bool {
		switch n := node.(type) {
		case *ast.FieldDecl:
			s.bindValue(n.Name)
		case *ast.FunctionDecl:
			s.bindValue(n.Name)
		case *ast.ConstDecl:
			s.bindValue(n.Name)
		case *ast.PropertyDecl:
			s.bindValue(n.Name)
		case *ast.RecordPropertyDecl:
			s.bindValue(n.Name)
		}
		return node == owner
	})
}

// Inside a specialized method, a nested template and its implementations
// introduce their own parameters. Only free names refer to the enclosing type.
func (s *cloneScope) bindTemplate(stmt ast.Statement) {
	params := typeParamsOf(stmt)
	if fn, _, ok := genericMethodImpl(stmt); ok {
		params = fn.ClassTypeParams
	}
	for _, param := range params {
		s.types = withoutParam(s.types, param)
		s.expressions = withoutParam(s.expressions, param)
	}
}

// Bind locals after cloning their initializer. A synthetic declaration group
// shares its scope with the following statements, unlike a begin/end block.
func (s *cloneScope) bindDeclaration(stmt ast.Statement) {
	switch n := stmt.(type) {
	case *ast.VarDeclStatement:
		for _, name := range n.Names {
			s.bindValue(name)
		}
	case *ast.ConstDecl:
		s.bindValue(n.Name)
	case *ast.FunctionDecl:
		s.bindValue(n.Name)
	case *ast.BlockStatement:
		if sharedScope(n) {
			for _, child := range n.Statements {
				s.bindDeclaration(child)
			}
		}
	default:
		if name := declName(stmt); name != "" {
			s.bindLocalType(name)
			s.types = withoutParam(s.types, name)
			s.expressions = withoutParam(s.expressions, name)
		}
	}
}
