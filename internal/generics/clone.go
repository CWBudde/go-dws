package generics

import (
	"reflect"
	"strings"

	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// typeParamsOf returns the generic type-parameter names declared by stmt, or nil
// if stmt is not a generic template.
func typeParamsOf(stmt ast.Statement) []string {
	switch d := stmt.(type) {
	case *ast.ClassDecl:
		return d.TypeParams
	case *ast.RecordDecl:
		return d.TypeParams
	case *ast.InterfaceDecl:
		return d.TypeParams
	case *ast.ArrayDecl:
		return d.TypeParams
	case *ast.TypeDeclaration:
		return d.TypeParams
	default:
		return nil
	}
}

// isTemplateDecl reports whether stmt is a generic template declaration.
func isTemplateDecl(stmt ast.Statement) bool {
	return len(typeParamsOf(stmt)) > 0
}

// genericMethodImpl reports whether stmt is an out-of-line implementation of a
// generic type's method, such as `function TTest<T>.Test(v : T) : T; begin ... end;`,
// and returns the declaration together with the base type name it implements.
func genericMethodImpl(stmt ast.Statement) (fn *ast.FunctionDecl, base string, ok bool) {
	fn, isFunc := stmt.(*ast.FunctionDecl)
	// fn == nil guards a typed nil: a *ast.FunctionDecl(nil) stored in an
	// ast.Statement satisfies the assertion, and every field access then faults.
	// The parser no longer produces one, but this walks whatever it is handed.
	if !isFunc || fn == nil || fn.ClassName == nil || len(fn.ClassTypeParams) == 0 {
		return nil, "", false
	}
	return fn, fn.ClassName.Value, true
}

// declName returns the declared type name for a type declaration statement.
func declName(stmt ast.Statement) string {
	if name := declIdentifier(stmt); name != nil {
		return name.Value
	}
	return ""
}

func declIdentifier(stmt ast.Statement) *ast.Identifier {
	switch d := stmt.(type) {
	case *ast.ClassDecl:
		return d.Name
	case *ast.RecordDecl:
		return d.Name
	case *ast.InterfaceDecl:
		return d.Name
	case *ast.ArrayDecl:
		return d.Name
	case *ast.TypeDeclaration:
		return d.Name
	case *ast.EnumDecl:
		return d.Name
	case *ast.SetDecl:
		return d.Name
	}
	return nil
}

// specializeDecl finalizes a cloned template as a concrete declaration: it sets
// the declaration's name to the mangled specialized name and clears its type
// parameters so downstream phases treat it as an ordinary type.
func specializeDecl(stmt ast.Statement, mangled string) {
	switch d := stmt.(type) {
	case *ast.ClassDecl:
		setIdentValue(d.Name, mangled)
		d.TypeParams = nil
	case *ast.RecordDecl:
		setIdentValue(d.Name, mangled)
		d.TypeParams = nil
	case *ast.InterfaceDecl:
		setIdentValue(d.Name, mangled)
		d.TypeParams = nil
	case *ast.ArrayDecl:
		setIdentValue(d.Name, mangled)
		d.TypeParams = nil
	case *ast.TypeDeclaration:
		setIdentValue(d.Name, mangled)
		d.TypeParams = nil
	}
}

func setIdentValue(id *ast.Identifier, value string) {
	if id != nil {
		id.Value = value
	}
}

// A caller-specific clone has two environments. The substitution carries
// its caller's types. Other type names belong to the template or method.
func (m *monomorphizer) specializationScope(decl ast.Statement, subst map[string]ast.TypeExpression, budget *nameBudget) cloneScope {
	scope := cloneScope{types: subst, expressions: subst, budget: budget}
	if m.leavesUnit() {
		scope.unitAnchor = m.unitAnchor(decl)
	}
	return scope
}

// leavesUnit reports whether the template being specialized comes from a unit
// other than the one that receives the concrete declaration.
func (m *monomorphizer) leavesUnit() bool {
	return m.unit != nil && m.output.sourceUnit() != m.unit.decl
}

func (s cloneScope) clone(v reflect.Value) reflect.Value {
	switch v.Kind() {
	case reflect.Pointer:
		if v.IsNil() {
			return v
		}
		cp := reflect.New(v.Elem().Type())
		cp.Elem().Set(s.clone(v.Elem()))
		if len(s.types) > 0 {
			s.applyTypeRefs(cp.Interface())
		}
		return cp

	case reflect.Interface:
		if v.IsNil() {
			return v
		}
		inner := s.clone(v.Elem())
		// Bare expressions can denote types (Default(T), T(x), T.Create).
		// Declarations and selectors such as o.T are concrete *Identifier
		// fields and never pass through an expression slot.
		if id, ok := inner.Interface().(*ast.Identifier); ok {
			s.substituteIdent(id, s.expressions)
		}
		out := reflect.New(v.Type()).Elem()
		out.Set(inner)
		return out

	case reflect.Slice:
		return s.cloneSlice(v)

	case reflect.Map:
		if v.IsNil() {
			return v
		}
		cp := reflect.MakeMapWithSize(v.Type(), v.Len())
		iter := v.MapRange()
		for iter.Next() {
			cp.SetMapIndex(iter.Key(), s.clone(iter.Value()))
		}
		return cp

	case reflect.Struct:
		return s.cloneStruct(v)

	default:
		return v
	}
}

func (s cloneScope) cloneSlice(v reflect.Value) reflect.Value {
	if v.IsNil() {
		return v
	}
	cp := reflect.MakeSlice(v.Type(), v.Len(), v.Cap())
	stmts, statementList := v.Interface().([]ast.Statement)
	for i := 0; i < v.Len(); i++ {
		child := s
		if statementList && len(s.types) > 0 {
			child.bindTemplate(stmts[i])
		}
		cp.Index(i).Set(child.clone(v.Index(i)))
		if statementList && len(s.types) > 0 {
			s.bindDeclaration(stmts[i])
		}
	}
	return cp
}

func (s cloneScope) cloneStruct(v reflect.Value) reflect.Value {
	outer := s
	var initializer *ast.Expression
	if len(s.types) > 0 && v.CanAddr() {
		initializer = s.enter(v.Addr().Interface())
	}
	cp := reflect.New(v.Type()).Elem()
	for i := 0; i < v.NumField(); i++ {
		f := v.Field(i)
		if !f.CanInterface() {
			continue // skip unexported fields (not part of the decl tree)
		}
		scope := s
		if initializer != nil && f.Addr().Interface() == initializer {
			scope = outer
		}
		cp.Field(i).Set(scope.clone(f))
	}
	return cp
}

// A few type references are stored as identifiers instead of TypeAnnotations.
// Only rewrite those specific fields, never every identifier of a given spelling.
func (s cloneScope) applyTypeRefs(node any) {
	switch n := node.(type) {
	case *ast.TypeAnnotation:
		s.bindTypeAnnotation(n)
	case *ast.NewExpression:
		s.substituteIdent(n.ClassName, s.types)
	case *ast.NewArrayExpression:
		s.substituteIdent(n.ElementTypeName, s.types)
	case *ast.RecordLiteralExpression:
		s.substituteIdent(n.TypeName, s.types)
	case *ast.ClassDecl:
		s.bindAncestor(n.Parent)
		for _, iface := range n.Interfaces {
			s.bindAncestor(iface)
		}
	case *ast.InterfaceDecl:
		s.bindAncestor(n.Parent)
	}
}

// An ancestor belongs to the unit of its template unless it names a type
// parameter, even if the caller declares or passes a type of the same name.
func (s cloneScope) bindAncestor(id *ast.Identifier) {
	if id == nil || len(id.TypeArgs) != 0 {
		return
	}
	key := ident.Normalize(id.Value)
	if _, ok := s.types[key]; ok {
		s.substituteIdent(id, s.types)
	} else if s.unitAnchor != nil && !s.localTypes[key] {
		s.unitAnchor.UnitNames = append(s.unitAnchor.UnitNames, id)
	}
}

func (s cloneScope) bindTypeAnnotation(n *ast.TypeAnnotation) {
	if len(n.TypeArgs) != 0 {
		return
	}
	if arg, ok := s.types[ident.Normalize(n.Name)]; ok {
		if s.budget.allows(arg, n.Pos()) {
			applyTypeArg(n, arg)
		}
		return
	}
	if s.unitAnchor != nil && n.Name != "" && n.InlineType == nil && !s.localTypes[ident.Normalize(n.Name)] {
		n.UnitBound = true
		s.unitAnchor.UnitTypes = append(s.unitAnchor.UnitTypes, n)
	}
}

func (s cloneScope) substituteIdent(id *ast.Identifier, subst map[string]ast.TypeExpression) {
	if id != nil && len(id.TypeArgs) == 0 {
		if arg, ok := subst[ident.Normalize(id.Value)]; ok && s.budget.allows(arg, id.Pos()) {
			id.Value = renderTypeName(arg)
		}
	}
}

// applyTypeArg replaces the type named by a type parameter with the concrete
// type argument, preserving any nested generic arguments so they can be
// specialized in turn.
func applyTypeArg(node *ast.TypeAnnotation, arg ast.TypeExpression) {
	cloned := cloneScope{}.clone(reflect.ValueOf(arg)).Interface()
	if ta, ok := cloned.(*ast.TypeAnnotation); ok {
		// A constraint on a nested parameter belongs at the concrete
		// argument supplied by the caller, even across a unit boundary.
		if node.ArgumentSeparator.IsValid() && ta.ArgumentSeparator.IsValid() {
			node.ArgumentSeparator = ta.ArgumentSeparator
		}
		node.Name = ta.Name
		node.TypeArgs = ta.TypeArgs
		node.InlineType = ta.InlineType
		return
	}
	if te, ok := cloned.(ast.TypeExpression); ok {
		node.Name = ""
		node.TypeArgs = nil
		node.InlineType = te
	}
}

// renderTypeName renders a type argument to its canonical name for substitution
// into identifier positions such as Default(T) or a type cast T(x).
func renderTypeName(arg ast.TypeExpression) string {
	if arg == nil {
		return ""
	}
	return strings.TrimSpace(arg.String())
}
