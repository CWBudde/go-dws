package semantic

import (
	"github.com/cwbudde/go-dws/internal/property"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// Keep the public declaration separate from the method it exposes. A
// promotion or forwarding property can belong to a different class.
func (a *Analyzer) propertyBinding(r propertyRequest, indices []ast.Expression, stmt *ast.AssignmentStatement) *ast.PropertyBinding {
	owner := classPropertyOwner(r.class, r.prop)
	binding := &ast.PropertyBinding{
		Read: r.read, Property: r.prop, DeclaringClass: owner, Indices: indices, Mode: r.mode,
	}
	if r.helper != nil {
		binding.Helper = r.helper
		binding.Owner = r.helper.Name
		a.semanticInfo.SetHelperReceiver(r.read.Member, r.helper.TargetType)
		return binding
	}
	if owner != nil {
		binding.Owner = owner.Name
	}
	binding.Method = a.propertyMethodBinding(r, indices, stmt)
	if stmt != nil && isCompoundAssignment(stmt) && !a.dwscriptCompatibility {
		binding.Getter = a.propertyMethodBinding(r, indices, nil)
	}
	return binding
}

func (a *Analyzer) propertyAccessor(r propertyRequest, write bool) *types.FunctionType {
	if r.helper == nil {
		return a.propertyClassAccessor(r.class, r.prop, write)
	}
	name := r.prop.ReadSpec
	if write {
		name = r.prop.WriteSpec
	}
	sig, _, _ := r.helper.GetMethod(name)
	return sig
}

func (a *Analyzer) propertyMethodBinding(r propertyRequest, indices []ast.Expression, stmt *ast.AssignmentStatement) *ast.PropertyMethodBinding {
	prop := r.prop
	kind, class, name := prop.ReadKind, prop.ReadOwner, prop.ReadSpec
	if stmt != nil {
		kind, class, name = prop.WriteKind, prop.WriteOwner, prop.WriteSpec
	}
	if kind != types.PropAccessMethod {
		return nil
	}
	owner := r.class
	for ; owner != nil; owner = owner.Parent {
		if ident.Equal(owner.Name, class) {
			break
		}
	}
	if owner == nil {
		return nil
	}
	sig := a.propertyClassAccessor(r.class, prop, stmt != nil)
	if sig == nil {
		return nil
	}
	return property.Method(owner, name, prop, indices, stmt, len(sig.Parameters), func(i int) ast.Expression {
		if i >= len(sig.DefaultValues) {
			return nil
		}
		expr, ok := sig.DefaultValues[i].(ast.Expression)
		if !ok || expr == nil {
			return nil
		}
		return a.semanticInfo.ParameterDefault(expr)
	})
}

// Save plain accesses as well as calls. Resolving the same name against the
// runtime class could select a different nonvirtual getter or storage slot.
// External and synthesized declarations have their own runtime protocols.
func (a *Analyzer) bindScalarProperty(target ast.Expression, class *types.ClassType, prop *types.PropertyInfo, stmt *ast.AssignmentStatement) {
	if prop.IsIndexed || class.IsExternal || prop.ReadOwner == "" {
		return
	}
	r := propertyRequest{root: target, class: class, prop: prop}
	switch v := target.(type) {
	case *ast.MemberAccessExpression:
		r.mode, r.read = ast.PropertyReadExplicit, v
	case *ast.Identifier:
		r.mode = ast.PropertyReadImplicit
		r.read = &ast.MemberAccessExpression{BaseNode: v.BaseNode, Object: &ast.SelfExpression{BaseNode: v.BaseNode}, Member: v}
	default:
		return
	}
	binding := a.propertyBinding(r, nil, stmt)
	if stmt != nil {
		a.semanticInfo.SetPropertyWrite(target, binding)
	} else {
		a.semanticInfo.SetPropertyRead(target, binding)
	}
}

// Resolve a lexical property before probing a default indexer on its value.
func (a *Analyzer) analyzePropertyTarget(stmt *ast.AssignmentStatement) bool {
	root := stmt.Target
	var nodes []*ast.IndexExpression
	if index, ok := root.(*ast.IndexExpression); ok {
		root, nodes = propertyIndexNodes(index)
	}
	var r propertyRequest
	var ok bool
	switch v := root.(type) {
	case *ast.Identifier:
		r, ok = a.implicitPropertyRequest(nil, v, nodes)
	case *ast.CallExpression:
		if name, named := v.Function.(*ast.Identifier); named {
			r, ok = a.implicitPropertyRequest(v, name, nodes)
		}
	case *ast.MethodCallExpression:
		if !v.Truncated && len(v.Arguments) == 0 {
			r, ok = a.calledPropertyReceiver(v, nodes)
		}
	case *ast.InheritedExpression:
		if a.currentClass != nil && a.currentHelperType == nil {
			r, ok = a.inheritedPropertyRequest(v, a.currentClass.Parent, nodes)
		}
	}
	if ok {
		if r.called && !r.prop.IsReintroduce {
			a.addStructuredError(NewInvalidInstructionError(r.read.Member.Pos()))
			a.addPunctuationStop(r.paren, "Not a method")
			return true
		}
		a.resolvePropertyWrite(r, stmt)
	}
	return ok
}

// ReadPropertyWriteExpr consumes indices and the operator before checking
// writer access. The method checks the whole list after reading the RHS.
func (a *Analyzer) resolvePropertyWrite(r propertyRequest, stmt *ast.AssignmentStatement) {
	a.checkPropertyCall(r)
	prop, pos := r.prop, r.diagnosticPosition()
	indices := indexedPropertyArguments(r.nodes)
	if index := r.index(); index != nil {
		a.semanticInfo.MarkResolvedIndexedProperty(index)
	}
	args, stopped := a.readPropertyIndexArguments(prop, indices, r.index())
	if stopped {
		return
	}
	compound := a.checkPropertyAssignmentOperator(stmt)
	switch {
	case prop.WriteKind == types.PropAccessNone:
		a.addStructuredError(NewReadOnlyPropertyError(pos, prop.Name))
		return
	case compound && prop.ReadKind == types.PropAccessNone:
		a.addStructuredError(NewWriteOnlyPropertyError(pos, prop.Name))
		return
	case r.metaclass && !prop.ClassWriter && !prop.IsClassProperty:
		a.addStructuredError(NewPropertyWriteShouldBeStaticMethodError(pos))
		a.addStructuredError(NewClassMethodOrConstructorExpectedError(pos))
		return
	}
	value, stopped := a.readPropertyAssignmentValue(stmt, prop.Type)
	if stopped {
		return
	}
	if compound {
		if value != nil {
			a.isCompoundOperatorValid(stmt, prop.Type, value)
		}
		value = prop.Type
	}
	mark := len(a.errors)
	a.checkWriterArguments(r, stmt, args, value)
	// A setter can accept an abbreviated list even when the getter
	// lacks a corresponding default. Check both without rereading indices.
	if compound && len(indices) < len(prop.IndexParamTypes) && !a.errorsSince(mark) {
		a.checkPropertyReadArguments(prop, args, a.propertyAccessor(r, false), pos)
	}
	a.semanticInfo.SetResolvedType(stmt.Target, prop.Type)
	a.semanticInfo.SetPropertyWrite(stmt.Target, a.propertyBinding(r, indices, stmt))
}

func (a *Analyzer) checkWriterArguments(r propertyRequest, stmt *ast.AssignmentStatement, args []propertyIndexArgument, value types.Type) {
	prop := r.prop
	signature := a.propertyAccessor(r, true)
	if prop.IsIndexed && r.mode == ast.PropertyReadExplicit && !r.called && !prop.HasIndexValue && !setterValueByRef(signature) && a.checkValueIndices(prop, args) {
		// Preserve the usual index and assignment diagnostics for value slots.
		if value != nil && !a.canAssign(value, prop.Type) {
			a.reportAssignmentTypeMismatch(allocationMismatchPos(stmt.Value, stmt.Token.Pos), stmt.Token.Pos, value, prop.Type)
		}
	} else {
		a.checkPropertyWriteArguments(stmt, prop, args, value, signature, r.diagnosticPosition())
	}
}

func setterValueByRef(signature *types.FunctionType) bool {
	if signature == nil {
		return false
	}
	i := len(signature.Parameters) - 1
	return i >= 0 && i < len(signature.VarParams) && signature.VarParams[i]
}
