package evaluator

import (
	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// methodArgumentReference retains the selected signature's type independently
// of the referenced storage. A later argument may resize the array before
// dispatch, but a stale reference must fail only when the method accesses it.
type methodArgumentReference struct {
	ReferenceAccessor
	argumentType types.Type
}

func (*methodArgumentReference) ValueKind() runtime.ValueKind { return runtime.KindReference }

// ManagesStorage preserves the underlying setter's ownership policy when
// a method parameter adds type information to a live reference.
func (r *methodArgumentReference) ManagesStorage() bool {
	return managesStorage(r.ReferenceAccessor)
}

// CaptureOwner forwards lifetime through the method's typed var wrapper.
func (r *methodArgumentReference) CaptureOwner() Value {
	if ref, ok := r.ReferenceAccessor.(interface{ CaptureOwner() Value }); ok {
		return ref.CaptureOwner()
	}
	return nil
}

func managesStorage(ref any) bool {
	storage, ok := ref.(interface{ ManagesStorage() bool })
	return ok && storage.ManagesStorage()
}

// prepareMethodArguments resolves checked overloads and methods requiring references
// before evaluating their arguments. Dispatch still owns execution, including
// virtual and statically bound method selection.
func (e *Evaluator) prepareMethodArguments(obj Value, node *ast.MethodCallExpression, ctx *ExecutionContext) (*ast.FunctionDecl, []Value, bool, error) {
	declarations := e.methodArgumentDeclarations(obj, node, ctx)
	return e.prepareMethodReferences(node.Method.Value, declarations, node.Arguments, node, ctx)
}

func (e *Evaluator) prepareMethodReferences(name string, declarations []*ast.FunctionDecl, arguments []ast.Expression, node ast.Node, ctx *ExecutionContext) (*ast.FunctionDecl, []Value, bool, error) {
	if !e.needsMethodPreparation(declarations, node) {
		return nil, nil, false, nil
	}
	selected, prepared, err := e.prepareRoutineCall(name, declarations, arguments, node, ctx)
	if err != nil {
		return nil, nil, true, err
	}
	if err := e.attachReferenceTypes(selected, prepared, ctx); err != nil {
		return nil, nil, true, err
	}
	return selected, prepared, true, nil
}

func (e *Evaluator) needsMethodPreparation(declarations []*ast.FunctionDecl, node ast.Node) bool {
	if _, bound := e.overloadBinding(node); bound {
		return len(declarations) > 0
	}
	// An interface call can have a single checked signature even when its
	// implementing class declares several overloads.
	if call, ok := node.(*ast.MethodCallExpression); ok && call != nil && len(declarations) == 1 {
		if signature, ok := e.resolvedSemanticType(call.Method).(*types.FunctionType); ok && signature != nil {
			return hasVarOrLazyParams(declarations[0])
		}
	}
	hasVar := false
	for _, declaration := range declarations {
		for _, parameter := range declaration.Parameters {
			hasVar = hasVar || parameter.ByRef
		}
	}
	return hasVar
}

func (e *Evaluator) attachReferenceTypes(selected *ast.FunctionDecl, prepared []Value, ctx *ExecutionContext) error {
	for index, argument := range prepared {
		if index >= len(selected.Parameters) || !selected.Parameters[index].ByRef {
			continue
		}
		reference, ok := argument.(ReferenceAccessor)
		if !ok {
			continue
		}
		argumentType, err := e.ResolveTypeFromAnnotation(selected.Parameters[index].Type, ctx)
		if err != nil {
			return err
		}
		prepared[index] = &methodArgumentReference{ReferenceAccessor: reference, argumentType: argumentType}
	}
	return nil
}

// methodArgumentDeclarations collects the signatures visible to method dispatch.
func (e *Evaluator) methodArgumentDeclarations(obj Value, node *ast.MethodCallExpression, ctx *ExecutionContext) []*ast.FunctionDecl {
	var methods []*runtime.MethodMetadata
	name := node.Method.Value
	if cast, ok := obj.(TypeCastAccessor); ok {
		obj = cast.GetWrappedValue()
	}
	switch receiver := obj.(type) {
	case NilAccessor:
		if class := e.staticClassInfoForNilReceiver(obj, node.Object); class != nil {
			methods = class.GetMethodOverloads(name)
		}
	case InterfaceInstanceValue:
		if underlying := receiver.GetUnderlyingObjectValue(); underlying != nil {
			return e.methodArgumentDeclarations(underlying, node, ctx)
		}
	case *runtime.RecordTypeValue:
		return receiver.ClassMethodOverloads[ident.Normalize(name)]
	case *runtime.RecordValue:
		return receiver.GetRecordMethodOverloads(name)
	case *runtime.ObjectInstance:
		if receiver.Class != nil {
			if _, method := e.staticallyDispatchedMethod(receiver.Class, name, len(node.Arguments), node, ctx); method != nil {
				methods = []*runtime.MethodMetadata{method}
			} else {
				methods = append(methods, receiver.Class.GetMethodOverloads(name)...)
				methods = append(methods, receiver.Class.GetClassMethodOverloads(name)...)
			}
		}
	case ClassMetaValue:
		if class := receiver.GetClassInfo(); class != nil {
			// Use the constructor set execution selects from, so preparation
			// cannot bind references for a hidden ancestor constructor.
			methods = append(methods, visibleConstructorOverloads(class, name)...)
			methods = append(methods, class.GetClassMethodOverloads(name)...)
		}
	}
	return e.boundMethodDeclarations(node, methods, ctx)
}

func (e *Evaluator) boundMethodDeclarations(node ast.Node, methods []*runtime.MethodMetadata, ctx *ExecutionContext) []*ast.FunctionDecl {
	var declarations []*ast.FunctionDecl
	for _, method := range e.boundMethodOverloads(node, methods, ctx) {
		if declaration := runtime.MethodDeclaration(method); declaration != nil {
			declarations = append(declarations, declaration)
		}
	}
	return declarations
}

// evalInheritedMethodCall captures storage using the lexical parent's declarations
// before evaluating arguments. Invoke the selected body directly so a virtual
// override on Self cannot intercept the inherited call.
func (e *Evaluator) evalInheritedMethodCall(self Value, node *ast.InheritedExpression, ctx *ExecutionContext) (Value, bool) {
	parent, _ := e.inheritedBaseClass(ctx)
	if parent == nil {
		return nil, false
	}
	name := node.Method.Value
	meta, classCall := self.(ClassMetaValue)
	var methods []*runtime.MethodMetadata
	if !classCall {
		methods = parent.GetMethodOverloads(name)
	}
	if len(methods) == 0 {
		methods = parent.GetClassMethodOverloads(name)
	}
	declarations := e.boundMethodDeclarations(node, methods, ctx)
	selected, args, handled, err := e.prepareMethodReferences(name, declarations, node.Arguments, node, ctx)
	if !handled {
		return nil, false
	}
	if ctx.Exception() != nil {
		return e.nilValue(), true
	}
	if err != nil {
		return e.newError(node, "%s", err.Error()), true
	}
	// Resolve metadata against the parent. Looking up the declaration on
	// Self by name and parameter types would select the override again.
	method := classMethodMetadata(parent, selected)
	if classCall {
		return e.executeClassMethodDirect(meta, method, args, node, ctx), true
	}
	return e.executeObjectMethodDirect(self, method, args, node, ctx), true
}

// evalBareInherited forwards the current parameter slots to the overridden
// method. Read the override's parameter names (which may differ from the
// parent's) and preserve references and lazy thunks without evaluating them.
func (e *Evaluator) evalBareInherited(self Value, name string, node *ast.InheritedExpression, ctx *ExecutionContext) Value {
	class := e.declaringClassOfCurrentMethod(ctx)
	current := runtime.MethodDeclaration(e.checkedReceiverMethod(class, name, node, ctx))
	if current == nil {
		return e.newError(node, "no current declaration for inherited %s", name)
	}
	parent := e.checkedReceiverMethod(class.GetParent(), name, node, ctx)
	if parent == nil {
		return e.newError(node, "no parent declaration for inherited %s", name)
	}
	args := make([]Value, len(current.Parameters))
	for i, parameter := range current.Parameters {
		value, ok := ctx.Env().Get(parameter.Name.Value)
		if !ok {
			return e.newError(node, "missing parameter %s for inherited %s", parameter.Name.Value, name)
		}
		args[i] = value
	}
	if meta, ok := self.(ClassMetaValue); ok {
		return e.executeClassMethodDirect(meta, parent, args, node, ctx)
	}
	return e.executeObjectMethodDirect(self, parent, args, node, ctx)
}
