package evaluator

import (
	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/internal/property"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// uncheckedReceiverType inspects storage types, never executing a getter,
// index, lazy value or routine. In particular, reading the first element to
// discover an array's type would fail on an empty array and on custom bounds.
func (e *Evaluator) uncheckedReceiverType(expr ast.Expression, ctx *ExecutionContext) types.Type {
	switch node := expr.(type) {
	case *ast.GroupedExpression:
		return e.uncheckedReceiverType(node.Expression, ctx)
	case *ast.SelfExpression:
		self, _ := ctx.Env().Get("Self")
		return runtime.LanguageType(self)
	case *ast.Identifier:
		return e.uncheckedNamedType(node.Value, ctx)
	case *ast.CallExpression:
		if id, ok := node.Function.(*ast.Identifier); ok {
			return e.uncheckedNamedType(id.Value, ctx)
		}
	case *ast.IndexExpression:
		return e.uncheckedIndexResult(node, ctx)
	case *ast.MemberAccessExpression:
		typ, _ := e.uncheckedMemberType(node.Object, node.Member, ctx)
		return typ
	case *ast.MethodCallExpression:
		typ, _ := e.uncheckedMemberType(node.Object, node.Method, ctx)
		return typ
	}
	return nil
}

// One group can belong to a named indexer or to the value on its left.
// Keep the result's declared type, including for a default property, so
// looking up the next member does not require executing the first getter.
func (e *Evaluator) uncheckedIndexResult(index *ast.IndexExpression, ctx *ExecutionContext) types.Type {
	root, indices := propertyIndexGroup(index)
	var typ types.Type
	var named bool
	switch v := root.(type) {
	case *ast.MemberAccessExpression:
		typ, named = e.uncheckedMemberType(v.Object, v.Member, ctx)
	case *ast.MethodCallExpression:
		typ, named = e.uncheckedMemberType(v.Object, v.Method, ctx)
	case *ast.Identifier:
		if binding := uncheckedRecordMember(v, indices, ctx); binding != nil {
			return types.GetUnderlyingType(binding.Property.Type)
		}
		typ = e.uncheckedNamedType(v.Value, ctx)
	default:
		typ = e.uncheckedReceiverType(root, ctx)
	}
	if named {
		return typ
	}
	switch owner := typ.(type) {
	case *types.RecordType:
		if p := property.RecordMember(owner, ""); p != nil {
			return types.GetUnderlyingType(p.Type)
		}
	case *types.ClassType:
		if p := defaultClassProperty(owner); p != nil {
			return types.GetUnderlyingType(p.Type)
		}
	default:
		return arrayElementAfter(typ, len(indices))
	}
	return nil
}

func arrayElementAfter(typ types.Type, count int) types.Type {
	for range count {
		switch array := typ.(type) {
		case *types.ArrayType:
			typ = types.GetUnderlyingType(array.ElementType)
		case *types.AssociativeArrayType:
			typ = types.GetUnderlyingType(array.ElementType)
		default:
			return nil
		}
	}
	return typ
}

// An explicit call and a parameterless member read can both supply the
// result used as the next receiver. Inspect the declared return type so
// the call runs only when the ordinary evaluation reaches it.
func (e *Evaluator) uncheckedMemberType(object ast.Expression, member *ast.Identifier, ctx *ExecutionContext) (types.Type, bool) {
	if member == nil {
		return nil, false
	}
	name := member.Value
	switch owner := e.uncheckedReceiverType(object, ctx).(type) {
	case *types.RecordType:
		if prop := owner.GetProperty(name); prop != nil {
			return types.GetUnderlyingType(prop.Type), prop.IsIndexed
		}
		if method := owner.GetMethod(name); method != nil {
			return types.GetUnderlyingType(method.ReturnType), false
		}
		return types.GetUnderlyingType(owner.GetFieldType(name)), false
	case *types.ClassType:
		if prop, ok := owner.GetProperty(name); ok && prop != nil {
			return types.GetUnderlyingType(prop.Type), prop.IsIndexed
		}
		if field, ok := owner.GetField(name); ok {
			return types.GetUnderlyingType(field), false
		}
		if e.typeSystem == nil {
			return nil, false
		}
		class := e.lookupVisibleClass(owner.Name, ctx)
		if class == nil {
			return nil, false
		}
		method := class.LookupMethod(name)
		if method == nil {
			method = class.LookupClassMethod(name)
		}
		if method != nil {
			if method.ReturnType != nil {
				return types.GetUnderlyingType(method.ReturnType), false
			}
			return e.uncheckedRoutineResult(runtime.MethodDeclaration(method), ctx), false
		}
	}
	return nil, false
}

// Preserve the declared aggregate type of a var parameter. Discovering it
// by dereferencing the argument could access a stale array element, or run
// a getter before we even know whether this expression is a property.
func (e *Evaluator) uncheckedReferenceType(param *ast.Parameter, arg Value, ctx *ExecutionContext) Value {
	if !param.ByRef || e.SemanticInfo() != nil || e.typeSystem == nil {
		return arg
	}
	ref, ok := arg.(ReferenceAccessor)
	if !ok {
		return arg
	}
	annotation, ok := param.Type.(*ast.TypeAnnotation)
	if !ok || annotation == nil || annotation.InlineType != nil {
		return arg
	}
	typ, err := e.ResolveTypeFromAnnotation(annotation, ctx)
	if err != nil {
		return arg
	}
	switch types.GetUnderlyingType(typ).(type) {
	case *types.RecordType, *types.ArrayType, *types.AssociativeArrayType:
		return &methodArgumentReference{ReferenceAccessor: ref, argumentType: typ}
	}
	return arg
}

func (e *Evaluator) uncheckedNamedType(name string, ctx *ExecutionContext) types.Type {
	if class := ctx.Env().DeclaredClass(name); class != nil {
		return class.GetClassType()
	}
	if value, found := ctx.Env().Get(name); found {
		if ref, ok := value.(*methodArgumentReference); ok {
			return types.GetUnderlyingType(ref.argumentType)
		}
		typ := types.GetUnderlyingType(runtime.LanguageType(value))
		if pointer, ok := typ.(*types.FunctionPointerType); ok {
			return types.GetUnderlyingType(pointer.ReturnType)
		}
		if callable, ok := value.(FunctionPointerCallable); ok {
			if decl, ok := callable.GetFunctionDecl().(*ast.FunctionDecl); ok {
				return e.uncheckedRoutineResult(decl, ctx)
			}
		}
		return typ
	}
	if e.typeSystem == nil {
		return nil
	}
	declarations := e.typeSystem.LookupFunctions(name)
	if local := e.lookupLocalFunctions(name, ctx); local != nil {
		declarations = local.Decls
	}
	if len(declarations) == 1 {
		return e.uncheckedRoutineResult(declarations[0], ctx)
	}
	return nil
}

func (e *Evaluator) uncheckedRoutineResult(decl *ast.FunctionDecl, ctx *ExecutionContext) types.Type {
	if decl == nil {
		return nil
	}
	if annotation, ok := decl.ReturnType.(*ast.TypeAnnotation); ok && annotation != nil && annotation.InlineType == nil {
		if typ, err := e.ResolveTypeFromAnnotation(annotation, ctx); err == nil {
			return types.GetUnderlyingType(typ)
		}
	}
	return nil
}

// uncheckedPropertyClass prefers the slot's declared class over the
// dynamic object. Self is lexical even when a descendant hides the name.
func (e *Evaluator) uncheckedPropertyClass(receiver ast.Expression, ctx *ExecutionContext) runtime.IClassInfo {
	if class := uncheckedReceiverClass(receiver, ctx.Env()); class != nil {
		return class
	}
	switch node := receiver.(type) {
	case *ast.Identifier:
		if value, ok := ctx.Env().Get(node.Value); ok {
			if meta, ok := value.(ClassMetaValue); ok {
				return meta.GetClassInfo()
			}
		}
	case *ast.CallExpression:
		if id, ok := node.Function.(*ast.Identifier); ok && len(node.Arguments) == 1 {
			if class := e.lookupVisibleClass(id.Value, ctx); class != nil {
				return class
			}
		}
	}
	switch t := e.uncheckedReceiverType(receiver, ctx).(type) {
	case *types.ClassType:
		return e.lookupVisibleClass(t.Name, ctx)
	case *types.ClassOfType:
		if t.ClassType != nil {
			return e.lookupVisibleClass(t.ClassType.Name, ctx)
		}
	}
	return nil
}

// An actual local or parameter hides the implicit member. Stop at this
// method's parameter frame, before the receiver and enclosing module.
func uncheckedMethodOwner(name string, ctx *ExecutionContext) runtime.IClassInfo {
	method, frame := ctx.Env().MethodFrame()
	if method == nil {
		return nil
	}
	if name != "" {
		for scope := ctx.Env(); scope != nil; scope = scope.Outer() {
			if _, found := scope.GetLocal(name); found {
				return nil
			}
			if scope == frame {
				break
			}
		}
	}
	return method.Owner
}

func propertyCallArgs(root ast.Expression) ([]ast.Expression, bool) {
	switch v := root.(type) {
	case *ast.MethodCallExpression:
		return v.Arguments, true
	case *ast.CallExpression:
		return v.Arguments, true
	case *ast.InheritedExpression:
		return v.Arguments, v.IsCall
	}
	return nil, false
}

// uncheckedPropertySite reconstructs only the syntax that owns this
// access. Later groups and calls belong to the result.
func (e *Evaluator) uncheckedPropertySite(root ast.Expression, ctx *ExecutionContext) (*ast.PropertyBinding, runtime.IClassInfo) {
	var site *ast.MemberAccessExpression
	switch v := root.(type) {
	case *ast.MemberAccessExpression:
		site = v
	case *ast.MethodCallExpression:
		if v.Truncated {
			return nil, nil
		}
		site = &ast.MemberAccessExpression{BaseNode: v.BaseNode, Object: v.Object, Member: v.Method}
	case *ast.Identifier:
		return e.uncheckedImplicitSite(v, v.BaseNode, false, ctx)
	case *ast.CallExpression:
		if member, ok := v.Function.(*ast.Identifier); ok {
			return e.uncheckedImplicitSite(member, v.BaseNode, false, ctx)
		}
	case *ast.InheritedExpression:
		if !v.Truncated {
			return e.uncheckedImplicitSite(v.Method, v.BaseNode, true, ctx)
		}
	}
	if site == nil || site.Object == nil || site.Member == nil {
		return nil, nil
	}
	if class := e.uncheckedPropertyClass(site.Object, ctx); class != nil {
		return &ast.PropertyBinding{Read: site, Mode: ast.PropertyReadExplicit}, class
	}
	return nil, nil
}

func (e *Evaluator) uncheckedImplicitSite(name *ast.Identifier, base ast.BaseNode, inherited bool, ctx *ExecutionContext) (*ast.PropertyBinding, runtime.IClassInfo) {
	if name == nil {
		return nil, nil
	}
	var class runtime.IClassInfo
	mode := ast.PropertyReadImplicit
	if inherited {
		mode = ast.PropertyReadInherited
		if owner := uncheckedMethodOwner("", ctx); owner != nil {
			class = owner.GetParent()
		}
	} else {
		class = uncheckedMethodOwner(name.Value, ctx)
		if class != nil && e.lookupLocalFunctions(name.Value, ctx) != nil {
			return nil, nil
		}
	}
	if class == nil {
		return nil, nil
	}
	site := &ast.MemberAccessExpression{BaseNode: base, Object: &ast.SelfExpression{BaseNode: base}, Member: name}
	return &ast.PropertyBinding{Read: site, Mode: mode}, class
}

// A helper method or scalar property can itself return an indexable value.
// It hides the class's named indexer, even for the ordinary obj.P[i] form.
func (e *Evaluator) uncheckedHelperMember(class runtime.IClassInfo, name string, ctx *ExecutionContext) (HelperInfo, *types.PropertyInfo, bool) {
	if isCurrentHelperMethod(ctx, name) {
		return nil, nil, false
	}
	key := ident.Normalize(name)
	for current := class; current != nil; current = current.GetParent() {
		for _, helper := range e.orderedHelpersForLookup(ctx, e.typeSystem.LookupHelpers(current.GetName())) {
			if helper == nil || helperIsBuiltin(helper) {
				continue
			}
			if prop, owner, found := helper.GetProperty(key); found && prop != nil {
				return owner, prop, true
			}
			if e.findHelperMethodInHelper(helper, key) != nil {
				return nil, nil, true
			}
		}
	}
	return nil, nil, false
}

func (e *Evaluator) uncheckedNamedProperty(root ast.Expression, ctx *ExecutionContext) (*ast.PropertyBinding, Value) {
	b, class := e.uncheckedPropertySite(root, ctx)
	if b == nil {
		return nil, nil
	}
	name := b.Read.Member.Value
	if b.Mode == ast.PropertyReadExplicit {
		if h, prop, found := e.uncheckedHelperMember(class, name, ctx); found {
			if h == nil {
				return nil, nil
			}
			b.Property, b.Owner = prop, h.Name
			b.Helper = &types.HelperType{Name: h.Name, TargetType: h.TargetType, Decl: h.Declaration}
			return b, nil
		}
	}
	caller := uncheckedMethodOwner("", ctx)
	key := ident.Normalize(name)
	var hidden bool
	for owner := class; owner != nil; owner = owner.GetParent() {
		typ := owner.GetClassType()
		if typ == nil {
			continue
		}
		minimum := uncheckedVisibility(caller, owner, b.Mode == ast.PropertyReadInherited && owner == class)
		for declared, prop := range typ.Properties {
			if prop != nil && ident.Equal(declared, name) {
				if prop.Visibility < int(minimum) {
					hidden = true
					continue
				}
				b.Property, b.Owner, b.DeclaringClass = prop, typ.Name, typ
				return b, nil
			}
		}
		if hidesProperty(owner.GetMetadata(), key, minimum) {
			return nil, nil
		}
	}
	// Falling through to dynamic lookup would expose the hidden declaration.
	if hidden {
		return nil, e.newError(b.Read.Member, `Member symbol "%s" is not visible from this scope`, name)
	}
	return nil, nil
}

func uncheckedVisibility(caller, owner runtime.IClassInfo, inherited bool) ast.Visibility {
	if caller == owner || inherited {
		return ast.VisibilityPrivate
	}
	for c := caller; c != nil; c = c.GetParent() {
		if c == owner {
			return ast.VisibilityProtected
		}
	}
	return ast.VisibilityPublic
}

func hidesProperty(m *runtime.ClassMetadata, key string, minimum ast.Visibility) bool {
	if m == nil {
		return false
	}
	for _, method := range []*runtime.MethodMetadata{m.Methods[key], m.ClassMethods[key]} {
		if decl := runtime.MethodDeclaration(method); decl != nil && decl.Visibility >= minimum {
			return true
		}
	}
	if field := m.Fields[key]; field != nil {
		switch field.Visibility {
		case runtime.FieldVisibilityPrivate:
			return minimum == ast.VisibilityPrivate
		case runtime.FieldVisibilityProtected:
			return minimum <= ast.VisibilityProtected
		}
		return true
	}
	return false
}

func (e *Evaluator) uncheckedDefaultProperty(root ast.Expression, index *ast.IndexExpression, ctx *ExecutionContext) (*ast.PropertyBinding, Value) {
	for owner := e.uncheckedPropertyClass(root, ctx); owner != nil; owner = owner.GetParent() {
		typ := owner.GetClassType()
		if typ == nil {
			continue
		}
		for _, prop := range typ.Properties {
			if prop == nil || !prop.IsDefault || !prop.IsIndexed {
				continue
			}
			if prop.Visibility < int(uncheckedVisibility(uncheckedMethodOwner("", ctx), owner, false)) {
				return nil, e.newError(index, `Member symbol "%s" is not visible from this scope`, prop.Name)
			}
			member := &ast.Identifier{BaseNode: index.BaseNode, Value: prop.Name}
			return &ast.PropertyBinding{
				Property: prop, Owner: typ.Name, DeclaringClass: typ,
				Read: &ast.MemberAccessExpression{BaseNode: index.BaseNode, Object: root, Member: member},
			}, nil
		}
	}
	return nil, nil
}

func (e *Evaluator) uncheckedPropertyBinding(expr ast.Expression, stmt *ast.AssignmentStatement, ctx *ExecutionContext) (*ast.PropertyBinding, Value) {
	if e.typeSystem == nil || ctx == nil || ctx.Env() == nil {
		return nil, nil
	}
	root := expr
	var indices []ast.Expression
	index, indexed := expr.(*ast.IndexExpression)
	if indexed {
		root, indices = propertyIndexGroup(index)
	}
	b, failure := e.uncheckedNamedProperty(root, ctx)
	if failure != nil {
		return nil, failure
	}
	if indexed && (b == nil || !b.Property.IsIndexed) {
		b, failure = e.uncheckedDefaultProperty(root, index, ctx)
		if failure != nil {
			return nil, failure
		}
	} else if b != nil {
		if failure := e.checkUncheckedCall(b, root, stmt); failure != nil {
			return nil, failure
		}
	}
	if b == nil {
		return nil, nil
	}
	b.Indices = indices
	return e.uncheckedPropertyMethods(b, stmt, ctx)
}

func (e *Evaluator) uncheckedPropertyMethods(b *ast.PropertyBinding, stmt *ast.AssignmentStatement, ctx *ExecutionContext) (*ast.PropertyBinding, Value) {
	if b.Helper != nil {
		return b, nil
	}
	var failure Value
	b.Method, failure = e.uncheckedAccessorMethod(b, stmt, ctx)
	if failure == nil && stmt != nil && compoundAssignment(stmt) {
		b.Getter, failure = e.uncheckedAccessorMethod(b, nil, ctx)
	}
	return b, failure
}

func (e *Evaluator) checkUncheckedCall(b *ast.PropertyBinding, root ast.Expression, stmt *ast.AssignmentStatement) Value {
	prop := b.Property
	args, called := propertyCallArgs(root)
	if called && !prop.IsReintroduce {
		if _, callback := types.GetUnderlyingType(prop.Type).(*types.FunctionPointerType); !callback || stmt != nil || prop.IsIndexed {
			return e.newError(b.Read.Member, "Not a method")
		}
	} else if len(args) != 0 {
		return e.newError(b.Read.Member, "property '%s' takes no call arguments", prop.Name)
	}
	return nil
}

func (e *Evaluator) uncheckedAccessorMethod(b *ast.PropertyBinding, stmt *ast.AssignmentStatement, ctx *ExecutionContext) (*ast.PropertyMethodBinding, Value) {
	prop, indices := b.Property, b.Indices
	name, owner, kind := prop.ReadSpec, prop.ReadOwner, prop.ReadKind
	if stmt != nil {
		name, owner, kind = prop.WriteSpec, prop.WriteOwner, prop.WriteKind
	}
	if kind != types.PropAccessMethod {
		return nil, nil
	}
	class := e.lookupVisibleClass(owner, ctx)
	if class == nil {
		return nil, e.newError(b.Read.Member, "property accessor owner '%s' not found", owner)
	}
	method := class.LookupMethod(name)
	if method == nil {
		method = class.LookupClassMethod(name)
	}
	decl := runtime.MethodDeclaration(method)
	if decl == nil {
		return nil, e.newError(b.Read.Member, "property accessor '%s' not found", name)
	}
	call := property.Method(class.GetClassType(), name, prop, indices, stmt, len(decl.Parameters), func(i int) ast.Expression {
		return decl.Parameters[i].DefaultValue
	})
	if call == nil {
		return nil, e.newError(b.Read.Member, "missing property method metadata")
	}
	if prop.IsIndexed && len(indices) == 0 && len(call.Arguments) < len(decl.Parameters) {
		return nil, e.newError(b.Read.Member, "indexed property '%s' requires index arguments", prop.Name)
	}
	return call, nil
}
