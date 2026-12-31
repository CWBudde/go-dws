package semantic

import (
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// A dotted field or property is read before ReadSymbol processes the
// following parentheses. Bind the read at the original call (or @) so
// evaluation can capture it once, before any argument changes its value.
func (a *Analyzer) bindStoredMember(site ast.Expression, member *ast.Identifier, pointer types.Type) {
	a.semanticInfo.SetStoredMember(site)
	a.semanticInfo.SetResolvedType(member, pointer)
	a.semanticInfo.SetType(member, &ast.TypeAnnotation{Token: member.Token, Name: types.GetUnderlyingType(pointer).String()})
}

func (a *Analyzer) storedMemberCall(site ast.Expression, member *ast.Identifier, args []ast.Expression, pointer types.Type) types.Type {
	if pointer == nil {
		return nil
	}
	a.bindStoredMember(site, member, pointer)
	return a.analyzeFunctionPointerCallArgs(site, args, pointer)
}

// ReadInstr and ReadArguments call a stored function in statement or
// non-delegate argument position. Preserve addresses, routine results and
// typed references. Parentheses move the call site beyond the entire group.
func (a *Analyzer) readBareStoredCallback(site ast.Expression, actual types.Type) types.Type {
	if !types.IsPointerType(actual) || a.parseHadErrors || a.semanticInfo.IsImplicitCall(site) {
		return actual
	}
	operand := ungroupOperand(site)
	if a.semanticInfo.IsImplicitCall(operand) {
		return actual
	}
	switch ref := operand.(type) {
	case *ast.Identifier:
		if !a.semanticInfo.IsStoredMember(ref) {
			sym, found := a.symbols.Resolve(ref.Value)
			if !found || !types.IsPointerType(sym.Type) {
				return actual
			}
		}
	case *ast.MemberAccessExpression, *ast.MethodCallExpression, *ast.CallExpression, *ast.InheritedExpression, *ast.IndexExpression:
		if !a.isAssignmentCallableReference(ref) {
			return actual
		}
	default:
		return actual
	}
	result := a.analyzeFunctionPointerCallArgs(site, nil, actual)
	a.semanticInfo.SetImplicitCall(site)
	a.semanticInfo.SetResolvedType(site, result)
	return result
}

// A method's synthesized symbols take precedence over outer globals. Its
// parameters and local variables can still shadow the implicit receiver.
func (a *Analyzer) implicitStoredMember(member *ast.Identifier, sym *Symbol) (types.Type, bool) {
	if a.currentClass != nil && a.implicitPropertyMethodScope(member.Value) != nil {
		return a.storedClassMemberType(a.currentClass, member, a.inClassMethod)
	}
	if a.currentRecord != nil && sym != nil && sym.methodScopeMember && types.IsPointerType(sym.Type) {
		return a.storedRecordMemberType(a.currentRecord, member, a.inClassMethod)
	}
	return nil, false
}

// A bare parameterless routine or pointer before the dot supplies the
// receiver. Retain the expression so evaluation invokes it only once.
func (a *Analyzer) implicitStructuredReceiver(object ast.Expression, typ types.Type) types.Type {
	result := implicitValueContextType(typ)
	switch types.GetUnderlyingType(result).(type) {
	case *types.RecordType, *types.ClassType, *types.ClassOfType, *types.InterfaceType:
		a.semanticInfo.SetImplicitCall(object)
		a.semanticInfo.SetResolvedType(object, result)
		return result
	}
	return typ
}

// Resolve fields, class variables and non-indexed properties against the
// receiver's static type. An inaccessible member still owns the diagnostic.
func (a *Analyzer) storedMemberType(receiver types.Type, member *ast.Identifier) (types.Type, bool) {
	receiver = types.GetUnderlyingType(receiver)
	switch owner := receiver.(type) {
	case *types.InterfaceType:
		if prop := owner.GetProperty(member.Value); prop != nil && !prop.IsIndexed && types.IsPointerType(prop.Type) {
			a.addIdentifierCaseHint(member, prop.Name)
			a.checkInterfacePropertyAccess(prop, member, false, false)
			return prop.Type, true
		}
	case *types.ClassType:
		return a.storedClassMemberType(owner, member, false)
	case *types.ClassOfType:
		return a.storedClassMemberType(owner.ClassType, member, true)
	}
	if record, meta := recordReceiverType(receiver); record != nil {
		return a.storedRecordMemberType(record, member, meta)
	}
	return nil, false
}

func (a *Analyzer) storedClassMemberType(class *types.ClassType, member *ast.Identifier, meta bool) (types.Type, bool) {
	name := member.Value
	if prop := visibleClassProperty(class, name); prop != nil && !prop.IsIndexed && types.IsPointerType(prop.Type) {
		if !a.classCallbackPropertyVisible(class, prop, member) {
			return nil, true
		}
		a.addIdentifierCaseHint(member, prop.Name)
		a.warnDeprecatedPropertyUsage(prop, member.Pos())
		if meta && !prop.IsClassProperty {
			a.addStructuredError(NewClassMethodOrConstructorExpectedError(member.Pos()))
			return nil, true
		}
		if prop.ReadKind == types.PropAccessNone {
			a.addStructuredError(NewWriteOnlyPropertyError(member.Pos(), prop.Name))
		}
		return prop.Type, true
	}
	pointer, field := class.GetField(name)
	if !field {
		pointer, _ = class.GetClassVar(name)
	}
	if !types.IsPointerType(pointer) {
		return nil, false
	}
	a.addIdentifierCaseHint(member, a.declaredClassMemberName(class, name))
	if field && meta {
		a.addStructuredError(NewClassMethodOrConstructorExpectedError(member.Pos()))
		return nil, true
	}
	if !a.classCallableMemberVisible(class, name, member) {
		return nil, true
	}
	if field {
		if owner := a.getFieldOwner(class, name); owner != nil {
			a.recordClassFieldUsage(owner, name)
		}
	}
	return pointer, true
}

func (a *Analyzer) storedRecordMemberType(record *types.RecordType, member *ast.Identifier, meta bool) (types.Type, bool) {
	key := ident.Normalize(member.Value)
	if typ := record.GetFieldType(key); !meta && types.IsPointerType(typ) {
		a.addIdentifierCaseHint(member, record.FieldNames[key])
		if !a.checkRecordMemberVisibility(record, key, member.Value, member.Pos()) {
			return nil, true
		}
		return typ, true
	}
	if typ := record.ClassVars[key]; types.IsPointerType(typ) {
		a.addIdentifierCaseHint(member, record.ClassVarNames[key])
		return typ, true
	}
	if prop := record.GetProperty(key); prop != nil && !prop.IsIndexed && types.IsPointerType(prop.Type) &&
		(!meta || recordPropertyIsStatic(record, prop)) {
		if !a.recordCallbackPropertyVisible(record, prop, member) {
			return nil, true
		}
		a.addIdentifierCaseHint(member, prop.Name)
		a.warnDeprecatedRecordPropertyUsage(prop, member.Pos())
		if prop.ReadKind == types.PropAccessNone {
			a.addStructuredError(NewWriteOnlyPropertyError(member.Pos(), prop.Name))
		}
		return prop.Type, true
	}
	return nil, false
}

// FindStructMember checks the property before reading the callback.
// The getter may have a different visibility or belong to an ancestor.
func (a *Analyzer) classCallbackPropertyVisible(class *types.ClassType, prop *types.PropertyInfo, member *ast.Identifier) bool {
	if !prop.IsIndexed && types.IsPointerType(prop.Type) {
		owner := classPropertyOwner(class, prop)
		if owner != nil && !a.checkVisibility(owner, prop.Visibility, prop.Name, "property") {
			a.addStructuredError(NewVisibilityScopeError(member.Pos(), member.Value))
			return false
		}
	}
	return true
}

func (a *Analyzer) recordCallbackPropertyVisible(record *types.RecordType, prop *types.RecordPropertyInfo, member *ast.Identifier) bool {
	if !prop.IsIndexed && types.IsPointerType(prop.Type) && !a.isRecordMemberVisible(record, prop.Visibility) {
		a.addStructuredError(NewVisibilityScopeError(member.Pos(), member.Value))
		return false
	}
	return true
}
