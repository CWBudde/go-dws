package semantic

import (
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
	"github.com/cwbudde/go-dws/pkg/token"
)

// analyzeIndexedCompatibilityRead recognizes one declared bracket group after
// an explicitly named empty compatibility call. Later bracket groups index the
// returned value, so they must pass through the ordinary recursive index path.
func (a *Analyzer) analyzeIndexedCompatibilityRead(expr *ast.IndexExpression) (types.Type, bool) {
	nodes := []*ast.IndexExpression{expr}
	root := expr.Left
	for nodes[len(nodes)-1].CommaPos.Line != 0 {
		inner, ok := root.(*ast.IndexExpression)
		if !ok {
			return nil, false
		}
		nodes = append(nodes, inner)
		root = inner.Left
	}
	switch call := root.(type) {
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
		class, prop, metaclass, ok := a.indexedCompatibilityReceiver(call)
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

// indexedCompatibilityReceiver must analyze the receiver to classify the
// member. When the member is no compatibility candidate, the analyzed type is
// handed to the ordinary method-call path instead of being analyzed again.
func (a *Analyzer) indexedCompatibilityReceiver(call *ast.MethodCallExpression) (*types.ClassType, *types.PropertyInfo, bool, bool) {
	if a.isNamespaceReceiver(call.Object) {
		return nil, nil, false, false
	}
	analyzed := a.analyzeExpression(call.Object)
	objectType := a.implicitCallTypePreview(call.Object, analyzed)
	resolved := types.GetUnderlyingType(objectType)
	class, ok := resolved.(*types.ClassType)
	metaclass := false
	if meta, isMeta := resolved.(*types.ClassOfType); isMeta {
		class, ok, metaclass = meta.ClassType, true, true
	}
	var prop *types.PropertyInfo
	if ok && a.hasHelperMethod(objectType, call.Method.Value) == nil {
		prop = propertyForCompatibilityCall(class, call.Method.Value)
	}
	if prop == nil || !prop.IsIndexed || isFunctionPointerType(prop.Type) {
		if a.probedReceivers == nil {
			a.probedReceivers = make(map[ast.Expression]types.Type)
		}
		a.probedReceivers[call.Object] = analyzed
		return nil, nil, false, false
	}
	a.applyImplicitCallType(call.Object, analyzed)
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

func (a *Analyzer) checkIndexedCompatibilityArguments(class *types.ClassType, prop *types.PropertyInfo, indices []ast.Expression, pos token.Position, metaclass bool, list *ast.IndexExpression) bool {
	args, stopped := a.readPropertyIndexArguments(prop, indices, list)
	if stopped {
		return false
	}
	if metaclass && !indexedCompatibilityClassReader(class, prop) {
		readerError := NewPropertyReadShouldBeStaticMethodError(pos)
		readerError.AfterChildren = true
		a.addStructuredError(readerError)
		classError := NewClassMethodOrConstructorExpectedError(pos)
		classError.AfterChildren = true
		a.addStructuredError(classError)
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
