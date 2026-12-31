package semantic

import (
	"fmt"

	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
	"github.com/cwbudde/go-dws/pkg/token"
)

// classVarMismatch enforces the reverse type check in DWScript's
// TypeCheckArguments. A callee could write any instance of the declared
// class into the caller's slot, so a subclass slot cannot be widened.
func classVarMismatch(actual, expected types.Type) bool {
	want, class := types.GetUnderlyingType(expected).(*types.ClassType)
	if !class {
		return false
	}
	got, class := types.GetUnderlyingType(actual).(*types.ClassType)
	return class && !want.Equals(got)
}

// SetVariablesAsVarOnly enables the upstream coVariablesAsVarOnly rule
// for declared var parameters. Intrinsics have their own storage rules.
func (a *Analyzer) SetVariablesAsVarOnly(enabled bool) {
	a.variablesAsVarOnly = enabled
}

func (a *Analyzer) projectedArgument(arg ast.Expression) bool {
	switch e := arg.(type) {
	case *ast.GroupedExpression:
		return a.projectedArgument(e.Expression)
	case *ast.IndexExpression:
		return true
	case *ast.MemberAccessExpression:
		return a.semanticInfo.UnitReceiver(e.Object) == ""
	}
	return false
}

// checkVarParameter checks storage after ordinary value compatibility.
// A conversion produces a value, even if its operand was a variable.
func (a *Analyzer) checkVarParameter(index int, name string, arg ast.Expression, actual, expected types.Type, pos token.Position) {
	// A compatible @Routine supplies a fresh writable function reference.
	// Restrict this exception to declared routine parameters, so Inc and
	// untyped storage checks still require an actual variable.
	if types.IsPointerType(expected) && types.IsPointerType(actual) && isRoutineAddress(arg) {
		return
	}
	if classVarMismatch(actual, expected) {
		// DWScript checks the reverse class assignment separately, then
		// still diagnoses a missing variable for a temporary object.
		a.addArgumentTypeError(index, semanticTypeNameForDiagnostic(expected), actual, pos)
	} else if !types.SameStorageType(actual, expected) {
		a.addVarArgumentError(index, name, pos)
		return
	}
	// DWScript TypeCheckArguments exempts records, including aliases.
	// Their inline storage can be passed without rebinding a reference.
	_, record := types.GetUnderlyingType(actual).(*types.RecordType)
	if a.variablesAsVarOnly && !record && a.projectedArgument(arg) && a.isWritableVarArgument(arg, actual) {
		// Preserve the diagnostic spelling emitted by DWScript.
		a.addStructuredError(&SemanticError{
			Type: ErrorVarArgument, Pos: pos, Severity: SeverityError, AfterChildren: true,
			Message: "Only a variable can be be passed as Var-parameter",
		})
		return
	}
	a.checkVarArgument(index, name, arg, actual, pos)
}

// isRoutineAddress reports whether arg is written as @Routine.
func isRoutineAddress(arg ast.Expression) bool {
	for {
		group, ok := arg.(*ast.GroupedExpression)
		if !ok {
			break
		}
		arg = group.Expression
	}
	_, address := arg.(*ast.AddressOfExpression)
	return address
}

// checkVarArgument preserves the parameter's declared name and the written
// argument's position. Constants and read-only bindings are data expressions,
// but cannot provide writable storage to a var parameter.
func (a *Analyzer) checkVarArgument(index int, name string, arg ast.Expression, argType types.Type, pos token.Position) bool {
	if group, ok := arg.(*ast.GroupedExpression); ok {
		return a.checkVarArgument(index, name, group.Expression, argType, pos)
	}
	if member, ok := arg.(*ast.MemberAccessExpression); ok && a.classPropertyVarTarget(member) {
		// ReadPropertyWriteExpr expects an assignment here. Its recovery
		// value has the property's type but cannot supply a variable slot.
		a.addStructuredError(NewInvalidInstructionError(member.Member.Pos()))
	} else if a.isWritableVarArgument(arg, argType) {
		a.markVarArgumentWritten(arg)
		// Passing the control variable itself by reference can rebind it.
		// A member or index reached through that variable cannot.
		if id, ok := arg.(*ast.Identifier); ok {
			if sym, found := a.symbols.Resolve(id.Value); found && sym.IsLoopVariable {
				a.warnForLoopVariableAssignment(pos)
			}
		}
		return true
	}
	a.addVarArgumentError(index, name, pos)
	return false
}

func (a *Analyzer) addVarArgumentError(index int, name string, pos token.Position) {
	a.addStructuredError(&SemanticError{
		Type:          ErrorVarArgument,
		Message:       fmt.Sprintf("Argument %d (%s) cannot be passed as Var-parameter", index, name),
		Pos:           pos,
		Severity:      SeverityError,
		AfterChildren: true,
	})
}

// classPropertyVarTarget distinguishes a bare class property from a field
// or a property used as the receiver of another access. Callable properties
// follow the ordinary read path in ReadPropertyWriteExpr.
func (a *Analyzer) classPropertyVarTarget(expr *ast.MemberAccessExpression) bool {
	receiver := a.implicitCallTypePreview(expr.Object, a.semanticInfo.GetResolvedType(expr.Object))
	class, _ := propertyIndexClassReceiver(receiver)
	if class == nil {
		return false
	}
	prop := a.visibleClassProperty(class, expr.Member.Value)
	if prop == nil {
		return false
	}
	_, callable := types.GetUnderlyingType(prop.Type).(*types.FunctionType)
	return !callable && !a.constructedVarReceiver(expr.Object)
}

// constructedVarReceiver preserves go-dws's captured property references on
// fresh instances. The evaluator binds this receiver once for read and write.
func (a *Analyzer) constructedVarReceiver(receiver ast.Expression) bool {
	var owner ast.Expression
	var name string
	switch expr := receiver.(type) {
	case *ast.NewExpression:
		return true
	case *ast.GroupedExpression:
		return a.constructedVarReceiver(expr.Expression)
	case *ast.CallExpression:
		return a.constructedVarReceiver(expr.Function)
	case *ast.MemberAccessExpression:
		owner, name = expr.Object, expr.Member.Value
	case *ast.MethodCallExpression:
		owner, name = expr.Object, expr.Method.Value
	default:
		return false
	}
	class, _ := propertyIndexClassReceiver(a.semanticInfo.GetResolvedType(owner))
	_, constructor := class.GetConstructor(name)
	return constructor
}

func (a *Analyzer) isWritableVarArgument(arg ast.Expression, argType types.Type) bool {
	switch expr := arg.(type) {
	case *ast.GroupedExpression:
		return a.isWritableVarArgument(expr.Expression, argType)
	case *ast.SelfExpression:
		// Record instance methods receive Self by reference; object methods
		// receive an immutable object reference.
		_, record := types.GetUnderlyingType(argType).(*types.RecordType)
		return record && !a.inClassMethod
	case *ast.Identifier:
		sym, found := a.symbols.Resolve(expr.Value)
		return found && isWritableVarSymbol(sym)
	case *ast.IndexExpression:
		baseType := types.GetUnderlyingType(a.semanticInfo.GetResolvedType(expr.Left))
		if array, ok := baseType.(*types.ArrayType); ok && array.IsStatic() {
			return a.isWritableVarArgument(expr.Left, baseType)
		}
		return baseType != types.STRING
	case *ast.MemberAccessExpression:
		return a.isWritableVarMember(expr)
	default:
		// Calls and explicit routine references have no caller-owned slot.
		return false
	}
}

// isWritableVarSymbol reports whether a resolved variable binding provides
// writable storage; constants, read-only bindings and routines do not.
func isWritableVarSymbol(sym *Symbol) bool {
	if sym.ReadOnly || sym.IsConst {
		return false
	}
	_, routine := sym.Type.(*types.FunctionType)
	return !routine
}

func (a *Analyzer) isWritableVarMember(expr *ast.MemberAccessExpression) bool {
	// Unit-qualified members resolve from the unit's symbol table and carry no
	// receiver type, so classify the qualified symbol itself.
	if _, unit := a.unitReceiver(expr.Object); unit != nil {
		sym, found := unit.Resolve(expr.Member.Value)
		return found && isWritableUnitMember(sym)
	}
	// A parameterless function may supply a writable object reference.
	// Record fields still require storage for the receiver itself.
	objectType := a.implicitCallTypePreview(expr.Object, a.semanticInfo.GetResolvedType(expr.Object))
	baseType := types.GetUnderlyingType(objectType)
	if types.IsJSONVariant(baseType) {
		return true
	}
	if meta, ok := baseType.(*types.ClassOfType); ok {
		baseType = meta.ClassType
	}
	name := ident.Normalize(expr.Member.Value)
	if record, _ := recordReceiverType(baseType); record != nil {
		if writable, found := a.isWritableRecordVarMember(expr, record, name); found {
			return writable
		}
	}
	if class, ok := baseType.(*types.ClassType); ok {
		if writable, found := writableClassVarMember(class, name); found {
			return writable
		}
	}
	if _, classVar := a.hasHelperClassVar(objectType, name); classVar != nil {
		return true
	}
	if property := a.hasHelperProperty(objectType, name); property != nil {
		// Helper accessor metadata retains named readers as method-shaped.
		// A reader naming a helper class variable still provides storage.
		_, classVar := a.hasHelperClassVar(objectType, property.ReadSpec)
		return classVar != nil
	}
	return false
}

// isWritableRecordVarMember distinguishes record instance storage from static
// backing fields. Constants remain immutable through a field-backed property.
func (a *Analyzer) isWritableRecordVarMember(expr *ast.MemberAccessExpression, record *types.RecordType, name string) (bool, bool) {
	if _, constant := record.Constants[name]; constant {
		return false, true
	}
	if _, classVar := record.ClassVars[name]; classVar {
		return true, true
	}
	if property := record.GetProperty(name); property != nil {
		if property.ReadKind != types.PropAccessField {
			return false, true
		}
		backingName := ident.Normalize(property.ReadField)
		if _, constant := record.Constants[backingName]; constant {
			return false, true
		}
		if _, classVar := record.ClassVars[backingName]; classVar {
			return true, true
		}
		return a.isWritableVarArgument(expr.Object, record), true
	}
	if record.GetFieldType(name) != nil {
		return a.isWritableVarArgument(expr.Object, record), true
	}
	return false, false
}

func writableClassVarMember(class *types.ClassType, name string) (bool, bool) {
	if _, constant := class.GetConstant(name); constant {
		return false, true
	}
	if property, found := class.GetProperty(name); found {
		_, constant := class.GetConstant(ident.Normalize(property.ReadSpec))
		return property.ReadKind == types.PropAccessField && !constant, true
	}
	_, field := class.GetField(name)
	_, classVar := class.GetClassVar(name)
	return field || classVar, field || classVar
}

func functionParameterName(signature *types.FunctionType, index int) string {
	if index < len(signature.ParamNames) {
		return signature.ParamNames[index]
	}
	return ""
}
