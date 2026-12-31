package semantic

import (
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
	"github.com/cwbudde/go-dws/pkg/token"
)

// Consume one group of brackets. A second group indexes the returned value.
func (a *Analyzer) analyzeIndexedCompatibilityRead(expr *ast.IndexExpression) (types.Type, bool) {
	root, nodes := propertyIndexNodes(expr)
	switch call := root.(type) {
	case *ast.Identifier:
		if a.indexedAssignmentTarget == expr {
			return nil, false
		}
		return a.analyzeImplicitPropertyCompatibilityRead(nil, call, nodes)
	case *ast.InheritedExpression:
		if a.currentClass == nil || a.currentHelperType != nil {
			return nil, false
		}
		return a.analyzeInheritedPropertyRead(call, a.currentClass.Parent, nodes)
	case *ast.CallExpression:
		name, ok := call.Function.(*ast.Identifier)
		if !ok || call.Token.Type != token.RPAREN {
			return nil, false
		}
		return a.analyzeImplicitPropertyCompatibilityRead(call, name, nodes)
	case *ast.MethodCallExpression:
		if call.Truncated || len(call.Arguments) != 0 {
			return nil, false
		}
		class, prop, metaclass, ok := a.calledPropertyReceiver(call, true)
		if !ok || (prop.IsReintroduce && call.FirstArgumentToken.Type != token.RPAREN) {
			return nil, false
		}
		return a.resolvePropertyRead(explicitPropertyRead(call, class, prop, metaclass, nodes)), true
	default:
		return nil, false
	}
}

func indexedPropertyArguments(nodes []*ast.IndexExpression) []ast.Expression {
	if len(nodes) == 1 && nodes[0].Empty {
		return nil
	}
	indices := make([]ast.Expression, len(nodes))
	for i, node := range nodes {
		indices[len(nodes)-1-i] = node.Index
	}
	return indices
}

// A routine or callback before a dot or bracket can supply a structured
// receiver. Only commit the implicit call when this property owns the group.
func (a *Analyzer) indexTypePreview(expr ast.Expression, typ types.Type) types.Type {
	if result := implicitValueContextType(typ); result != nil {
		return result
	}
	return a.implicitCallTypePreview(expr, typ)
}

func (a *Analyzer) classIndexReceiver(expr ast.Expression, typ types.Type) types.Type {
	if result := a.implicitStructuredReceiver(expr, typ); result != typ {
		return result
	}
	return a.applyImplicitCallType(expr, typ)
}

// namedClassIndex resolves a member before considering the default property
// on its result. Probes from interface and record lookup must not re-read it.
func (a *Analyzer) namedClassIndex(root ast.Expression) (*ast.MemberAccessExpression, *types.PropertyInfo) {
	member, ok := a.indexPropertyMember(root)
	if !ok {
		return nil, nil
	}
	typ := a.indexReceiverPreview(member.Object)
	class, _ := propertyIndexClassReceiver(typ)
	if class == nil || a.hasHelperMethod(typ, member.Member.Value) != nil {
		return nil, nil
	}
	prop := visibleClassProperty(class, member.Member.Value)
	if prop == nil || !prop.IsIndexed {
		return nil, nil
	}
	return member, prop
}

func (a *Analyzer) analyzeClassIndexRead(expr *ast.IndexExpression) (types.Type, bool) {
	if a.indexedAssignmentTarget == expr {
		return nil, false
	}
	r, ok := a.classIndexRequest(expr)
	if !ok {
		return nil, false
	}
	if r.class == nil {
		return nil, true
	}
	if a.rejectUnusedProperty(expr, r.prop, r.read.Member.Pos(), indexedPropertyArguments(r.nodes)...) {
		return r.prop.Type, true
	}
	return a.resolvePropertyRead(r), true
}

func (a *Analyzer) classIndexRequest(expr *ast.IndexExpression) (propertyRequest, bool) {
	root, nodes := propertyIndexNodes(expr)
	member, prop := a.namedClassIndex(root)
	first := nodes[len(nodes)-1]
	if member == nil {
		typ := a.indexReceiverPreview(root)
		class, meta := propertyIndexClassReceiver(typ)
		if class == nil || meta {
			return propertyRequest{}, false
		}
		prop = a.getDefaultClassProperty(class)
		if prop == nil || !prop.IsIndexed {
			return propertyRequest{}, false
		}
		member = &ast.MemberAccessExpression{
			BaseNode: first.BaseNode, Object: root,
			Member: &ast.Identifier{BaseNode: first.BaseNode, Value: prop.Name},
		}
	}
	receiver := a.classIndexReceiver(member.Object, a.analyzeIndexBase(member.Object))
	class, meta := propertyIndexClassReceiver(receiver)
	if class == nil {
		return propertyRequest{}, true
	}
	return propertyRequest{
		root: root, read: member, mode: ast.PropertyReadExplicit, class: class, prop: prop,
		nodes: nodes, afterName: first.Token.Pos, metaclass: meta,
	}, true
}

func (a *Analyzer) addPropertyBracketHint(prop *types.PropertyInfo, pos token.Position) {
	a.addHintAt(pos, "Property %q reintroduced a method, you should remove empty brackets () [line: %d, column: %d]", prop.Name, pos.Line, pos.Column)
}

func indexedCompatibilityClassReader(class *types.ClassType, prop *types.PropertyInfo) bool {
	if prop.ReadKind == types.PropAccessExpression {
		return prop.IsClassProperty
	}
	for current := class; current != nil; current = current.Parent {
		if ident.Equal(current.Name, prop.ReadOwner) {
			return current.ClassMethodFlags[ident.Normalize(prop.ReadSpec)]
		}
	}
	return false
}

// calledPropertyReceiver must analyze the receiver to classify the
// member. When the member is no compatibility candidate, the analyzed type is
// handed to the ordinary method-call path instead of being analyzed again.
func (a *Analyzer) calledPropertyReceiver(call *ast.MethodCallExpression, indexed bool) (*types.ClassType, *types.PropertyInfo, bool, bool) {
	if a.isNamespaceReceiver(call.Object) {
		return nil, nil, false, false
	}
	analyzed := a.analyzeProbedReceiver(call.Object)
	objectType := a.indexTypePreview(call.Object, analyzed)
	resolved := types.GetUnderlyingType(objectType)
	class, ok := resolved.(*types.ClassType)
	metaclass := false
	if meta, isMeta := resolved.(*types.ClassOfType); isMeta {
		class, ok, metaclass = meta.ClassType, true, true
	}
	var prop *types.PropertyInfo
	if ok && a.hasHelperMethod(objectType, call.Method.Value) == nil {
		prop = visibleClassProperty(class, call.Method.Value)
	}
	if !propertyConsumesCall(prop, indexed) {
		if a.probedReceivers == nil {
			a.probedReceivers = make(map[ast.Expression]types.Type)
		}
		a.probedReceivers[call.Object] = analyzed
		return nil, nil, false, false
	}
	a.classIndexReceiver(call.Object, analyzed)
	return class, prop, metaclass, true
}

// isNamespaceReceiver mirrors the receivers analyzeMethodCallExpression
// resolves as namespaces before analyzing them as expressions.
func (a *Analyzer) isNamespaceReceiver(object ast.Expression) bool {
	if _, unit := a.unitReceiver(object); unit != nil {
		return true
	}
	return a.isJSONNamespace(object) || a.isDefaultNamespace(object)
}

// analyzeProbedReceiver consumes a receiver type a speculative probe already
// analyzed, and otherwise analyzes the receiver.
func (a *Analyzer) analyzeProbedReceiver(object ast.Expression) types.Type {
	if typ, ok := a.probedReceivers[object]; ok {
		delete(a.probedReceivers, object)
		return typ
	}
	return a.analyzeExpression(object)
}

func (a *Analyzer) checkIndexedCompatibilityArguments(r propertyRequest, indices []ast.Expression) bool {
	class, prop, pos := r.class, r.prop, r.diagnosticPosition()
	args, stopped := a.readPropertyIndexArguments(prop, indices, r.index())
	if stopped {
		return false
	}
	if r.metaclass && !indexedCompatibilityClassReader(class, prop) {
		readerError := NewPropertyReadShouldBeStaticMethodError(pos)
		readerError.AfterChildren = true
		a.addStructuredError(readerError)
		classError := NewClassMethodOrConstructorExpectedError(pos)
		classError.AfterChildren = true
		a.addStructuredError(classError)
	}
	if r.mode == ast.PropertyReadExplicit && !r.called && !prop.HasIndexValue && a.checkValueIndices(prop, args) {
		return true
	}
	a.checkPropertyReadArguments(prop, args, a.propertyClassAccessor(class, prop, false), pos)
	return true
}

type inheritedIndexRecovery struct {
	expression *ast.InheritedExpression
	result     types.Type
}

func (a *Analyzer) isInheritedIndexWriteTarget(expr *ast.IndexExpression, inherited *ast.InheritedExpression) bool {
	for target := a.indexedAssignmentTarget; target != nil; {
		if target == expr || (expr == nil && target.Left == inherited) {
			return true
		}
		inner, ok := target.Left.(*ast.IndexExpression)
		if !ok {
			break
		}
		target = inner
	}
	return false
}
