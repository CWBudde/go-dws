package generics

import (
	"fmt"

	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
	"github.com/cwbudde/go-dws/pkg/token"
)

// DuplicateError points at a second generic declaration in the same scope.
type DuplicateError struct {
	Message string
	Pos     token.Position
}

func (e *DuplicateError) Error() string {
	return fmt.Sprintf("%s at %s", e.Message, e.Pos)
}

type templateScope struct {
	parent           *templateScope
	templates        map[string]templateInfo
	methods          map[string][]*ast.FunctionDecl
	duplicateMethods map[*ast.FunctionDecl]bool
	// A method cloned for a local argument can be emitted deeper than its
	// lexical parent. Track the active statement lists separately.
	enclosing *templateScope
	locals    map[string]bool
	out       []ast.Statement
}

func (s *templateScope) lookup(name string) (*templateScope, templateInfo) {
	key := ident.Normalize(name)
	for ; s != nil; s = s.parent {
		if tpl, ok := s.templates[key]; ok {
			return s, tpl
		}
	}
	return nil, templateInfo{}
}

func (s *templateScope) bindType(name string) {
	if s.parent == nil || name == "" {
		return
	}
	if s.locals == nil {
		s.locals = make(map[string]bool)
	}
	s.locals[ident.Normalize(name)] = true
}

// Emit in the outermost scope where both the template and all its arguments
// are available. An argument can be a previously specialized local template.
func (s *templateScope) destination(owner *templateScope, args []ast.TypeExpression) *templateScope {
	for ; s != nil && s != owner; s = s.enclosing {
		if len(s.locals) == 0 {
			continue
		}
		for _, arg := range args {
			local := false
			ast.Inspect(arg, func(node ast.Node) bool {
				switch n := node.(type) {
				case *ast.TypeAnnotation:
					local = local || s.locals[ident.Normalize(n.Name)]
				case *ast.Identifier:
					local = local || s.locals[ident.Normalize(n.Value)]
				}
				return !local
			})
			if local {
				return s
			}
		}
	}
	return owner
}

// A type section shares its enclosing scope. So does a group the parser made
// for hoisted declarations. The body of a repeat, except or else clause also
// takes its first token, so a leading "type" alone does not mark a section.
func sharedScope(block *ast.BlockStatement) bool {
	if block.SharesEnclosingScope || block.Token.Type != token.TYPE {
		return block.SharesEnclosingScope
	}
	for _, stmt := range block.Statements {
		if _, helper := stmt.(*ast.HelperDecl); !helper && declIdentifier(stmt) == nil {
			return false
		}
	}
	return true
}

// completesForward reports whether decl is the full definition of the class or
// interface that forward announced. It then replaces the forward template.
func completesForward(forward templateInfo, decl ast.Statement, params []string) bool {
	if len(forward.params) != len(params) {
		return false
	}
	switch f := forward.decl.(type) {
	case *ast.ClassDecl:
		d, ok := decl.(*ast.ClassDecl)
		return ok && f.IsForward && !d.IsForward
	case *ast.InterfaceDecl:
		d, ok := decl.(*ast.InterfaceDecl)
		return ok && f.IsForward && !d.IsForward
	}
	return false
}

// Collect before rewriting, including routines and unused method bodies.
// The visitor returned for a block applies only to its descendants.
type templateCollector struct {
	m     *monomorphizer
	scope *templateScope
}

func (c *templateCollector) Visit(node ast.Node) ast.Visitor {
	if c.m.err != nil {
		return nil
	}
	var stmts []ast.Statement
	switch n := node.(type) {
	case *ast.UnitDeclaration:
		return nil
	case *ast.ClassDecl:
		// Nested types have their own namespace. Validate the list without
		// registering its members for standalone specialization.
		var members templateScope
		c.m.err = members.collect(n.NestedTypes)
		return c
	case *ast.Program:
		stmts = n.Statements
	case *ast.BlockStatement:
		if sharedScope(n) {
			return c
		}
		scope := &templateScope{parent: c.scope}
		c.m.blocks[n] = scope
		c = &templateCollector{m: c.m, scope: scope}
		stmts = n.Statements
	default:
		return c
	}
	c.m.err = c.scope.collect(stmts)
	c.m.hasTemplates = c.m.hasTemplates || len(c.scope.templates) > 0
	return c
}

// Collect only declarations directly owned by a statement list. In particular,
// a class's nested types must never enter the surrounding template table.
func (s *templateScope) collect(stmts []ast.Statement) error {
	for _, stmt := range stmts {
		if block, ok := stmt.(*ast.BlockStatement); ok && sharedScope(block) {
			if err := s.collect(block.Statements); err != nil {
				return err
			}
			continue
		}
		if fn, base, ok := genericMethodImpl(stmt); ok {
			s.collectMethod(ident.Normalize(base), fn)
			continue
		}
		params := typeParamsOf(stmt)
		if len(params) == 0 {
			continue
		}
		name := declIdentifier(stmt)
		if name == nil {
			continue
		}
		key := ident.Normalize(name.Value)
		if earlier, exists := s.templates[key]; exists && !completesForward(earlier, stmt, params) {
			return &DuplicateError{Message: fmt.Sprintf("Name %q already exists", name.Value), Pos: name.Pos()}
		}
		if s.templates == nil {
			s.templates = make(map[string]templateInfo)
		}
		s.templates[key] = templateInfo{decl: stmt, params: params, constraints: typeConstraintsOf(stmt)}
	}
	return nil
}
