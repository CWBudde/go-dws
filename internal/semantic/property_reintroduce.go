package semantic

import (
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
	"github.com/cwbudde/go-dws/pkg/token"
)

func (a *Analyzer) propertyVisibility(class *types.ClassType) int {
	if a.checkVisibility(class, int(ast.VisibilityPrivate), "", "") {
		return int(ast.VisibilityPrivate)
	}
	if a.checkVisibility(class, int(ast.VisibilityProtected), "", "") {
		return int(ast.VisibilityProtected)
	}
	return int(ast.VisibilityPublic)
}

// FindStructMember retries without access restrictions only when nothing
// visible matched. Keep that declaration to diagnose the rest of the access.
func (a *Analyzer) visibleClassProperty(class *types.ClassType, name string) *types.PropertyInfo {
	if class == nil {
		return nil
	}
	prop, other := classMemberAtVisibility(class, name, a.propertyVisibility(class))
	if prop == nil && other == "" {
		prop, _ = classMemberAtVisibility(class, name, -1)
	}
	return prop
}

func (a *Analyzer) checkPropertyVisibility(class *types.ClassType, prop *types.PropertyInfo, name *ast.Identifier) bool {
	if prop.Visibility == int(ast.VisibilityPublic) || class == nil {
		return true
	}
	minimum := a.propertyVisibility(class)
	if minimum == int(ast.VisibilityPrivate) && classPropertyOwner(class, prop) != class {
		minimum = int(ast.VisibilityProtected)
	}
	if prop.Visibility < minimum {
		a.addStructuredError(NewVisibilityScopeError(name.Pos(), name.Value))
		return false
	}
	return true
}

// A dotted name belongs to the nearest applicable helper before ordinary
// member lookup. A helper method can return an indexable value of its own.
func (a *Analyzer) classPropertyMember(receiver types.Type, name string) (*types.PropertyInfo, *types.HelperType) {
	class, meta := propertyIndexClassReceiver(receiver)
	if class == nil {
		return nil, nil
	}
	if meta && !a.hasAnyHelperMember(receiver, name) {
		receiver = class
	}
	helpers := a.getHelpersForType(receiver)
	key := ident.Normalize(name)
	for i := len(helpers) - 1; i >= 0; i-- {
		h := helpers[i]
		if prop, owner, ok := h.GetProperty(key); ok {
			return prop, owner
		}
		if _, _, ok := h.GetMethod(key); ok || h.ClassVars[key] != nil || h.ClassConstTypes[key] != nil {
			return nil, nil
		}
	}
	return a.visibleClassProperty(class, name), nil
}

// implicitPropertyMethodScope ignores synthesized fields/class variables so the
// ordinary class hierarchy can decide whether they hide a property. Real local
// bindings and parameters still stop the lookup.
func (a *Analyzer) implicitPropertyMethodScope(name string) *SymbolTable {
	for scope := a.symbols; scope != nil; scope = scope.outer {
		if sym, local := scope.findLocal(name); local && !sym.methodScopeMember {
			return nil
		}
		if scope.classMethodOwner != nil {
			if scope.classMethodOwner == a.currentClass {
				return scope
			}
			return nil
		}
	}
	return nil
}

func classPropertyOwner(class *types.ClassType, prop *types.PropertyInfo) *types.ClassType {
	for current := class; current != nil; current = current.Parent {
		for _, candidate := range current.Properties {
			if candidate == prop {
				return current
			}
		}
	}
	return nil
}

func (a *Analyzer) inheritedPropertyHasClassReader(prop *types.PropertyInfo) bool {
	if prop.ReadStorage == types.PropStorageConstant || prop.ReadStorage == types.PropStorageClassVar {
		return true
	}
	if prop.ReadKind == types.PropAccessExpression {
		return prop.IsClassProperty
	}
	if prop.ReadKind == types.PropAccessMethod {
		for current := a.currentClass; current != nil; current = current.Parent {
			if ident.Equal(current.Name, prop.ReadOwner) {
				return current.ClassMethodFlags[ident.Normalize(prop.ReadSpec)]
			}
		}
	}
	return false
}

// propertyRequest describes a named property after lexical lookup. The
// parser represents one comma-separated group as nested indices, outermost
// first. A later bracket group belongs to the result of this read.
type propertyRequest struct {
	root                      ast.Expression
	read                      *ast.MemberAccessExpression
	class                     *types.ClassType
	helper                    *types.HelperType
	prop                      *types.PropertyInfo
	nodes                     []*ast.IndexExpression
	paren                     token.Position
	afterName                 token.Position
	mode                      ast.PropertyReadMode
	called, metaclass, static bool
}

func (r propertyRequest) index() *ast.IndexExpression {
	if len(r.nodes) == 0 {
		return nil
	}
	return r.nodes[0]
}

func explicitPropertyRead(call *ast.MethodCallExpression, class *types.ClassType, prop *types.PropertyInfo, metaclass bool, nodes []*ast.IndexExpression) propertyRequest {
	return propertyRequest{
		root: call, class: class, prop: prop, nodes: nodes, mode: ast.PropertyReadExplicit,
		read:   &ast.MemberAccessExpression{BaseNode: call.BaseNode, Object: call.Object, Member: call.Method},
		called: true, paren: call.ParenPos, metaclass: metaclass,
	}
}

// A plain callback owns its own parentheses. A reintroduced property
// consumes the first pair before a possible argument list on its result.
// A declared index group can also be absent when accessor defaults suffice.
func propertyConsumesCall(prop *types.PropertyInfo, indexed bool) bool {
	if prop == nil {
		return false
	}
	if indexed {
		return prop.IsIndexed
	}
	return prop.IsReintroduce || (!prop.IsIndexed && !isFunctionPointerType(prop.Type))
}

func (a *Analyzer) analyzePropertyCompatibilityRead(call *ast.MethodCallExpression, receiver, preview types.Type) (types.Type, bool) {
	class, meta := propertyIndexClassReceiver(preview)
	prop, helper := a.classPropertyMember(preview, call.Method.Value)
	if !propertyConsumesCall(prop, false) || (len(call.Arguments) > 0 && prop.IsIndexed) {
		return nil, false
	}
	a.classIndexReceiver(call.Object, receiver)
	r := explicitPropertyRead(call, class, prop, meta, nil)
	r.helper = helper
	return a.resolvePropertyRead(r), true
}

func (a *Analyzer) analyzeImplicitPropertyCompatibilityRead(call *ast.CallExpression, name *ast.Identifier, nodes []*ast.IndexExpression) (types.Type, bool) {
	r, ok := a.implicitPropertyRequest(call, name, nodes)
	if !ok {
		return nil, false
	}
	return a.resolvePropertyRead(r), true
}

func (a *Analyzer) implicitPropertyRequest(call *ast.CallExpression, name *ast.Identifier, nodes []*ast.IndexExpression) (propertyRequest, bool) {
	if a.currentClass == nil {
		return propertyRequest{}, false
	}
	scope := a.implicitPropertyMethodScope(name.Value)
	if scope == nil || a.hasHelperMethod(a.currentImplicitSelfType(), name.Value) != nil {
		return propertyRequest{}, false
	}
	prop := a.visibleClassProperty(a.currentClass, name.Value)
	if call != nil && call.Truncated && !canRecoverPropertyCall(prop, call.Interruption) {
		return propertyRequest{}, false
	}
	// Without parentheses this resolver handles named indexers, including
	// a completely omitted group when the method has trailing defaults.
	if !propertyConsumesCall(prop, call == nil || len(nodes) > 0) {
		return propertyRequest{}, false
	}
	r := propertyRequest{
		root: name, class: a.currentClass, prop: prop, nodes: nodes, mode: ast.PropertyReadImplicit,
		read:      &ast.MemberAccessExpression{BaseNode: name.BaseNode, Object: &ast.SelfExpression{BaseNode: name.BaseNode}, Member: name},
		metaclass: a.inClassMethod, static: scope.classMethodStatic, afterName: name.NextTokenPos,
	}
	if call != nil {
		r.root, r.called, r.paren = call, true, call.ParenPos
		if len(call.Arguments) != 0 && !call.Truncated {
			if !reintroducedCallback(prop) {
				return propertyRequest{}, false
			}
			// A nonempty call retains the opening parenthesis on its
			// identifier, including the record-literal lookahead path.
			r.paren = name.NextTokenPos
		}
		if !r.paren.IsValid() {
			return propertyRequest{}, false
		}
		r.read.BaseNode = call.BaseNode
	} else if len(nodes) > 0 {
		r.afterName = nodes[len(nodes)-1].Token.Pos
	}
	return r, true
}

func (a *Analyzer) analyzeInheritedPropertyRead(expr *ast.InheritedExpression, parent *types.ClassType, nodes []*ast.IndexExpression) (types.Type, bool) {
	r, ok := a.inheritedPropertyRequest(expr, parent, nodes)
	if !ok {
		return nil, false
	}
	// With no compatibility pair the parentheses invoke the getter's
	// result. The inherited lookup still owns the getter itself.
	if expr.IsCall && !r.prop.IsIndexed && !r.prop.IsReintroduce && isFunctionPointerType(r.prop.Type) {
		r.called = false
		pointer := a.resolvePropertyRead(r)
		return a.storedMemberCall(expr, expr.Method, expr.Arguments, pointer), true
	}
	return a.resolvePropertyRead(r), true
}

func reintroducedCallback(prop *types.PropertyInfo) bool {
	return prop.IsReintroduce && !prop.IsIndexed && isFunctionPointerType(prop.Type)
}

func (a *Analyzer) inheritedPropertyRequest(expr *ast.InheritedExpression, parent *types.ClassType, nodes []*ast.IndexExpression) (propertyRequest, bool) {
	if expr.Method == nil {
		return propertyRequest{}, false
	}
	prop, _ := classMemberAtVisibility(parent, expr.Method.Value, int(ast.VisibilityPrivate))
	if prop == nil || (len(nodes) > 0 && !prop.IsIndexed) {
		return propertyRequest{}, false
	}
	if expr.Truncated && !canRecoverPropertyCall(prop, expr.Interruption) {
		return propertyRequest{}, false
	}
	if !expr.Truncated && len(expr.Arguments) != 0 && (prop.IsIndexed || !isFunctionPointerType(prop.Type)) {
		return propertyRequest{}, false
	}
	r := propertyRequest{
		root: expr, class: parent, prop: prop, nodes: nodes, mode: ast.PropertyReadInherited,
		read:   &ast.MemberAccessExpression{BaseNode: expr.BaseNode, Object: &ast.SelfExpression{BaseNode: expr.BaseNode}, Member: expr.Method},
		called: expr.IsCall, paren: expr.ParenPos, afterName: expr.AfterNamePos, metaclass: a.inClassMethod,
	}
	if prop.IsIndexed {
		if a.inheritedIndexRecovery != nil && a.inheritedIndexRecovery.expression == expr || a.isInheritedIndexWriteTarget(r.index(), expr) {
			return propertyRequest{}, false
		}
		if a.inStaticMethod() {
			return propertyRequest{}, false
		}
	}
	return r, true
}

// The closest method supplies Self even inside a nested routine.
func (a *Analyzer) inStaticMethod() bool {
	for scope := a.symbols; scope != nil; scope = scope.outer {
		if scope.classMethodOwner != nil {
			return scope.classMethodStatic
		}
	}
	return false
}

// checkPropertyCall preserves the diagnostic order of ReadName, ReadInherited
// and ReadPropertyExpr. Visibility precedes matching the spelling, then
// deprecation precedes consuming compatibility parentheses.
func (a *Analyzer) checkPropertyCall(r propertyRequest) {
	name, prop := r.read.Member, r.prop
	if r.mode != ast.PropertyReadInherited {
		if r.helper == nil {
			a.checkPropertyVisibility(r.class, prop, name)
		}
		a.addIdentifierCaseHint(name, prop.Name)
	}
	if r.static {
		pos := r.paren
		if prop.IsIndexed {
			pos = name.Token.Pos
		}
		a.addPunctuationStop(pos, "Object reference needed to read/write an object field")
	}
	a.warnDeprecatedPropertyUsage(prop, name.Token.Pos)
	if !r.called {
		return
	}
	if !prop.IsReintroduce {
		if prop.ReadKind == types.PropAccessNone {
			a.addStructuredError(NewWriteOnlyPropertyError(name.Token.Pos, prop.Name))
		} else if prop.IsIndexed {
			params := prop.IndexParamTypes
			if r.mode == ast.PropertyReadInherited {
				params = a.getIndexedPropertyParamTypes(prop, r.class)
			}
			a.addMemberCallCountError(&types.FunctionType{Parameters: params}, 0, name.Token.Pos)
		}
		a.addPunctuationStop(r.paren, "Not a method")
	}
	a.addPropertyBracketHint(prop, r.paren)
}

func (r propertyRequest) diagnosticPosition() token.Position {
	if r.prop.IsReintroduce && (r.called || r.prop.IsIndexed || r.mode == ast.PropertyReadInherited) {
		if r.called {
			return previousColumn(r.root.End())
		}
		return r.afterName
	}
	return r.read.Member.Token.Pos
}

func (a *Analyzer) resolvePropertyRead(r propertyRequest) types.Type {
	a.checkPropertyCall(r)
	prop := r.prop
	target := r.root
	result := prop.Type
	var indices []ast.Expression
	if prop.IsIndexed && r.index() == nil && !r.called && a.rejectUnusedProperty(target, prop, r.read.Member.Pos()) {
		return prop.Type
	}
	if interrupted := r.interruptedPropertyArgument(); interrupted != nil {
		a.recoverPropertyArgument(r, interrupted)
	} else if pos := r.unexpectedCallArgument(); pos.IsValid() {
		a.reportMissingPropertyCloser(pos, a.inTruncatedArgument)
		if isFunctionPointerType(prop.Type) {
			return nil
		}
	}
	switch {
	case prop.ReadKind == types.PropAccessNone:
		return a.recoverWriteOnlyRead(r)
	case prop.IsIndexed:
		indices = indexedPropertyArguments(r.nodes)
		if !a.checkIndexedCompatibilityArguments(r, indices) {
			return nil
		}
		if r.index() != nil {
			target = r.index()
			a.semanticInfo.MarkResolvedIndexedProperty(r.index())
		}
	case r.metaclass:
		return a.resolveMetaclassPropertyRead(r)
	}
	a.semanticInfo.SetPropertyRead(target, a.propertyBinding(r, indices, nil))
	return result
}

// ReadPropertyExpr consumes the first pair before ReadSymbol considers
// calling a returned function. Its closing parenthesis must be immediate.
func (r propertyRequest) unexpectedCallArgument() token.Position {
	if !r.called || r.prop.IsIndexed {
		return token.Position{}
	}
	switch call := r.root.(type) {
	case *ast.MethodCallExpression:
		if call.FirstArgumentToken.Type != token.RPAREN {
			return call.FirstArgumentToken.Pos
		}
	case *ast.CallExpression:
		if len(call.Arguments) != 0 {
			return expressionStart(call.Arguments[0])
		}
	case *ast.InheritedExpression:
		if len(call.Arguments) != 0 {
			return expressionStart(call.Arguments[0])
		}
	}
	return token.Position{}
}

func (a *Analyzer) resolveMetaclassPropertyRead(r propertyRequest) types.Type {
	prop := r.prop
	classReader := prop.ClassReader
	if r.mode == ast.PropertyReadExplicit && !classReader && prop.ReadKind == types.PropAccessMethod {
		a.addStructuredError(NewPropertyReadShouldBeStaticMethodError(r.diagnosticPosition()))
		a.addStructuredError(NewClassMethodOrConstructorExpectedError(r.diagnosticPosition()))
		return nil
	}
	if r.mode == ast.PropertyReadInherited {
		classReader = a.inheritedPropertyHasClassReader(prop)
	}
	if !classReader {
		a.addStructuredError(NewObjectReferenceNeededError(r.read.Member.Token.Pos))
		if r.mode == ast.PropertyReadImplicit {
			return nil
		}
		return prop.Type
	}
	a.semanticInfo.SetPropertyRead(r.root, a.propertyBinding(r, nil, nil))
	return prop.Type
}

func (a *Analyzer) recoverWriteOnlyRead(r propertyRequest) types.Type {
	name := r.prop.Name
	if !r.prop.IsIndexed && r.mode == ast.PropertyReadImplicit {
		name = r.read.Member.Value
	}
	a.addStructuredError(NewWriteOnlyPropertyError(r.diagnosticPosition(), name))
	if r.index() == nil {
		if r.mode == ast.PropertyReadImplicit {
			return nil
		}
		return r.prop.Type
	}
	if inherited, ok := r.root.(*ast.InheritedExpression); ok {
		previous := a.inheritedIndexRecovery
		a.inheritedIndexRecovery = &inheritedIndexRecovery{expression: inherited, result: r.prop.Type}
		defer func() { a.inheritedIndexRecovery = previous }()
		return a.analyzeIndexExpression(r.index())
	}
	a.addStructuredError(NewGenericError(r.nodes[len(r.nodes)-1].Token.Pos, "Array expected"))
	return r.prop.Type
}

// ReadName stops on an implicit property when a static method has no Self.
// An ordinary class method still has a metaclass Self and can recover.
func (a *Analyzer) reportImplicitPropertyReceiverError(name *ast.Identifier) {
	diagnostic := NewObjectReferenceNeededError(name.Token.Pos)
	if scope := a.implicitPropertyMethodScope(name.Value); scope != nil && scope.classMethodStatic {
		a.addCompilerStop(diagnostic)
		return
	}
	a.addStructuredError(diagnostic)
}
