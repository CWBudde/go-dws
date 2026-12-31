package semantic

import (
	"fmt"

	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// builtinNamespace resolves only a still-visible implicit unit. A source
// unit, parameter, local type or implicit Self member wins on its own merits.
// Probes must not emit hints or mark the receiver as used.
func (a *Analyzer) builtinNamespace(object ast.Expression) string {
	name, ok := object.(*ast.Identifier)
	if !ok || !IsImplicitUnit(name.Value) {
		return ""
	}
	if _, imported := a.importedUnitNamespace(name.Value); imported {
		return ""
	}
	selected, found := a.symbols.resolveIdentity(name.Value, true)
	if !found || !selected.isUnitName || a.specialFunctionHasShadow(name.Value) {
		return ""
	}
	if record := a.currentRecord; record != nil {
		key := ident.Normalize(name.Value)
		if record.Methods[key] != nil || record.ClassMethods[key] != nil {
			return ""
		}
	}
	return selected.Name
}

// ReadName checks declaration case on the qualifier, then looks up only
// the member in that unit's own table. Neither specials nor same-named
// routines from the caller's scope participate in that second lookup.
func (a *Analyzer) bindUnitBuiltin(unit string, object ast.Expression, member *ast.Identifier) {
	if qualifier, ok := object.(*ast.Identifier); ok {
		a.addIdentifierCaseHint(qualifier, unit)
	}
	if !a.builtinRegistry.ExportedBy(unit, member.Value) {
		a.addPunctuationStop(member.Pos(), fmt.Sprintf(`Unknown name "%s.%s"`, unit, member.Value))
	}
	a.semanticInfo.SetBuiltinNamespace(object, unit)
}

func (a *Analyzer) analyzeUnitBuiltinCall(unit string, object ast.Expression, member *ast.Identifier, call *ast.CallExpression) types.Type {
	a.bindUnitBuiltin(unit, object, member)
	return a.checkUnitBuiltinArguments(member, call)
}

// The compiler reads arguments before resolving an overload. In particular
// an unknown extra argument can stop that lookup entirely. A non-overloaded
// routine with missing parameters reports this at the name, even on a bare
// read. Retain the specialized intrinsic analyzers for legal argument counts.
func (a *Analyzer) checkUnitBuiltinArguments(member *ast.Identifier, call *ast.CallExpression) types.Type {
	name := member.Value
	if info, ok := a.builtinRegistry.Get(name); ok && info.Signature != nil && !info.Signature.AcceptsArgCount(len(call.Arguments)) {
		for _, arg := range call.Arguments {
			a.analyzeExpression(arg)
		}
		sig := info.Signature
		if sig.Overloaded || len(sig.AllowedArgCounts) > 0 || ident.Contains([]string{"Abs", "Min", "Max", "Sqr"}, name) {
			err := NewNoOverloadMatchError(member.Pos(), info.Name)
			err.AfterChildren = true
			a.addStructuredError(err)
		} else {
			a.addArgumentCountError(member.Pos(), len(call.Arguments), sig.MinArgs, sig.MaxArgs)
		}
		result, _ := a.getBuiltinReturnType(name)
		return result
	}
	qualified := *call
	qualified.Function = member
	qualified.Token = member.Token
	result, _ := a.analyzeBuiltinFunction(name, call.Arguments, &qualified)
	a.warnDeprecatedBuiltinUsage(member)
	return result
}

// An explicit address or compatible callback target captures the function.
// Otherwise ReadFunc checks the call with no arguments, including overloads.
func (a *Analyzer) analyzeUnitBuiltinMember(unit string, expr *ast.MemberAccessExpression, expected types.Type, address *ast.AddressOfExpression) types.Type {
	a.bindUnitBuiltin(unit, expr.Object, expr.Member)
	member := expr.Member
	name := member.Value
	if address != nil || types.IsPointerType(expected) {
		pointer := a.builtinPointerForContext(name, expected)
		if address != nil && (pointer == nil || !types.IsPointerType(expected)) && unit != "Default" {
			sig, found := a.builtinRegistry.GetSignature(name)
			if !found || sig.HasVarParams() || sig.IsVariadic {
				a.addUnexpectedAddressOf(address.Pos())
				return nil
			}
			pointer = a.buildFunctionPointerTypeFromBuiltin(name, sig, address)
		}
		if pointer != nil && (address != nil || a.canAssign(pointer, expected)) {
			a.warnDeprecatedBuiltinUsage(member)
			a.semanticInfo.SetResolvedType(member, pointer)
			return pointer
		}
	}
	a.semanticInfo.SetImplicitCall(expr)
	return a.checkUnitBuiltinArguments(member, &ast.CallExpression{BaseNode: member.BaseNode, Function: member})
}
