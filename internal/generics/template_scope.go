package generics

import (
	"encoding/binary"
	"fmt"
	"slices"
	"strings"

	"github.com/cwbudde/go-dws/internal/genericname"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
	"github.com/cwbudde/go-dws/pkg/token"
)

// DuplicateError points at a second generic declaration in the same scope.
type DuplicateError struct {
	Unit    *ast.UnitDeclaration
	Message string
	Pos     token.Position
}

func (e *DuplicateError) Error() string {
	return fmt.Sprintf("%s at %s", e.Message, e.Pos)
}

type templateScope struct {
	unit             *unitScopes
	section          *ast.BlockStatement
	imports          map[string]*templateScope
	importedUnits    []*templateScope
	parent           *templateScope
	templates        map[string]templateInfo
	methods          map[string][]*ast.FunctionDecl
	duplicateMethods map[*ast.FunctionDecl]bool
	// A method cloned for a local argument can be emitted deeper than its
	// lexical parent. Track the active statement lists separately.
	enclosing *templateScope
	locals    map[string]bool
	out       []ast.Statement
	order     int
	id        uint64
}

func (s *templateScope) lookup(name string) (*templateScope, templateInfo) {
	key := ident.Normalize(name)
	for scope := s; scope != nil; scope = scope.parent {
		if tpl, ok := scope.templates[key]; ok {
			return scope, tpl
		}
	}
	for ; s != nil; s = s.parent {
		if owner := s.imports[key]; owner != nil {
			if i := strings.LastIndexByte(key, '.'); i >= 0 {
				key = key[i+1:]
			}
			return owner, owner.templates[key]
		}
	}
	return nil, templateInfo{}
}

func (s *templateScope) bindType(name string) {
	if name == "" {
		return
	}
	if s.locals == nil {
		s.locals = make(map[string]bool)
	}
	s.locals[ident.Normalize(name)] = true
}

// Emit where both the template and its arguments are available. The first
// importer may own the emitted declaration, but only the argument declarations
// determine identity. Record the declaring scopes in argument order, using
// compact IDs so a long unit name cannot multiply the cost of a long argument.
func (m *monomorphizer) destination(owner *templateScope, args []ast.TypeExpression, key *specializationKey) *templateScope {
	target := owner
	var scopes []byte
	var canonical []ast.TypeExpression
	for i, arg := range args {
		ast.Inspect(arg, func(node ast.Node) bool {
			var name string
			switch n := node.(type) {
			case *ast.TypeAnnotation:
				name = n.Name
			case *ast.Identifier:
				name = n.Value
			default:
				return true
			}
			var src *templateScope
			target, src = m.output.argumentBinding(ident.Normalize(name), owner, target)
			scopes = binary.AppendUvarint(scopes, m.argumentID(src))
			if node == arg {
				canonical = src.canonicalArgument(args, canonical, i, name)
			}
			return true
		})
	}
	if canonical != nil {
		key.name = ident.Normalize(ast.MangleGenericName(declName(key.decl), canonical))
	}
	key.argumentScopes = string(scopes)
	if owner.unit != nil && owner != owner.unit.public && target.unit != owner.unit {
		target = target.implementation()
	}
	return target
}

// A qualified name and its directly imported spelling designate one type.
// Only change the cache key. The original source still needs visibility checks.
func (s *templateScope) canonicalArgument(args, canonical []ast.TypeExpression, index int, name string) []ast.TypeExpression {
	if s == nil || s.unit == nil || !strings.Contains(name, ".") {
		return canonical
	}
	short, ok := strings.CutPrefix(ident.Normalize(name), ident.Normalize(s.unit.decl.Name.Value)+".")
	if !ok {
		return canonical
	}
	if canonical == nil {
		canonical = slices.Clone(args)
	}
	canonical[index] = &ast.TypeAnnotation{Name: short}
	return canonical
}

func (m *monomorphizer) argumentID(src *templateScope) uint64 {
	if src == nil {
		return 0
	}
	if src.id == 0 {
		m.nextScopeID++
		src.id = m.nextScopeID
	}
	return src.id
}

// A local argument keeps the specialization inside its scope. A generated
// argument already carries its own unique ID, independent of its emission site.
func (s *templateScope) argumentBinding(name string, owner, target *templateScope) (*templateScope, *templateScope) {
	inside := true
	for scope := s; scope != nil; scope = scope.enclosing {
		inside = inside && scope != target
		src := scope.argumentSource(name)
		if src == nil {
			continue
		}
		if inside && !owner.seesArgument(name, src) {
			target = scope
		}
		if genericname.IsLocal(name) {
			return target, nil
		}
		return target, src
	}
	return target, nil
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
		if s.unit != nil && s.parent != nil {
			// Public names cannot be redeclared by the implementation. That
			// includes a forward: importers specialize the public template.
			if public, exists := s.parent.templates[key]; exists {
				message := fmt.Sprintf("Name %q already exists", name.Value)
				if completesForward(public, stmt, params) {
					message = fmt.Sprintf("Generic type %q must be completed in the interface section", name.Value)
				}
				return &DuplicateError{Message: message, Pos: name.Pos()}
			}
		}
		if s.templates == nil {
			s.templates = make(map[string]templateInfo)
		}
		s.templates[key] = templateInfo{decl: stmt, params: params, constraints: typeConstraintsOf(stmt)}
	}
	return nil
}
