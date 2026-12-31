package semantic

import (
	"fmt"

	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
	"github.com/cwbudde/go-dws/pkg/token"
)

func (a *Analyzer) addOverloadDeclarationError(pos token.Position, message string) {
	a.addStructuredError(&SemanticError{Type: ErrorOverloadDeclaration, Pos: pos, Message: message, Severity: SeverityError})
}

func isOverloadedMethodSet(methods []*types.MethodInfo) bool {
	return len(methods) != 0 && methods[len(methods)-1].HasOverloadDirective
}

// Records and helpers share the checked header shape for out-of-line bodies.
func (a *Analyzer) memberImplementationSignature(decl *ast.FunctionDecl, owner types.Type) *types.FunctionType {
	params := make([]types.Type, len(decl.Parameters))
	for i, param := range decl.Parameters {
		typ, err := a.resolveTypeExpression(param.Type)
		if err != nil || typ == nil {
			return nil
		}
		params[i] = typ
	}
	var result types.Type = types.VOID
	if decl.ReturnType != nil {
		typ, err := a.resolveTypeExpression(decl.ReturnType)
		if err != nil || typ == nil {
			return nil
		}
		result = typ
	}
	sig := types.NewFunctionType(params, result)
	sig.Name, sig.IsClassMethod = decl.Name.Value, decl.IsClassMethod
	sig.IsConstructor, sig.IsDestructor = decl.IsConstructor, decl.IsDestructor
	a.setMemberParameterMetadata(sig, decl.Parameters, owner)
	return sig
}

func (a *Analyzer) bindRecordOverload(decl *ast.FunctionDecl, owner *types.RecordType, sig *types.FunctionType, overloads []*types.MethodInfo) {
	for _, candidate := range overloads {
		if !sameOverloadDeclaration(candidate.Signature, sig, a.defaultConstants) {
			continue
		}
		if candidate.IsForwarded {
			candidate.IsForwarded = false
			a.semanticInfo.SetOverloadDeclaration(candidate.Signature, owner, decl)
		} else {
			a.addOverloadDeclarationError(decl.HeaderEndPos, errMethodAlreadyExists(decl.Name.Value).Error())
		}
		a.checkRoutineSemicolon(decl, true)
		return
	}
	a.noMatchingImplementation(decl)
}

func (a *Analyzer) noMatchingImplementation(decl *ast.FunctionDecl) {
	a.addOverloadDeclarationError(decl.Name.Pos(), fmt.Sprintf(`There is no overloaded version of "%s" declared with these arguments`, decl.Name.Value))
}

// selectMethodImplementation keeps a mismatched overload pending. For a
// completely unrelated argument list, ReadMethodImpl recovers against the
// last local class method (OverloadsFail/overload_missing).
func (a *Analyzer) selectMethodImplementation(decl *ast.FunctionDecl, signature *types.FunctionType, methods []*types.MethodInfo) (*types.MethodInfo, bool) {
	sameParams := false
	for _, candidate := range methods {
		if sameOverloadDeclaration(candidate.Signature, signature, a.defaultConstants) {
			return candidate, true
		}
		if candidate.IsClassMethod == decl.IsClassMethod && a.parametersMatch(candidate.Signature, signature) {
			sameParams = true
		}
	}
	a.noMatchingImplementation(decl)
	if sameParams {
		return nil, false
	}
	pos := decl.Name.Pos()
	target := methods[len(methods)-1]
	if target.IsClassMethod && !decl.IsClassMethod {
		a.addOverloadDeclarationError(pos, `Declaration should start with "class"`)
	} else if !target.IsClassMethod && decl.IsClassMethod {
		a.addOverloadDeclarationError(pos, `Declaration shouldn't start with "class"`)
	}
	if !target.IsForwarded {
		a.addOverloadDeclarationError(decl.HeaderEndPos, errMethodAlreadyExists(decl.Name.Value).Error())
	}
	target.IsForwarded = false
	return target, false
}

// checkMethodHeader follows ReadMethodImpl for a single local prototype.
// Find it by name before choosing the constructor or ordinary method table.
// An invalid implementation is checked in the declared member's scope.
func (a *Analyzer) checkMethodHeader(decl *ast.FunctionDecl, owner *types.ClassType) *ast.FunctionDecl {
	methods := owner.GetMethodOverloads(decl.Name.Value)
	if len(methods) == 0 {
		methods = owner.GetConstructorOverloads(decl.Name.Value)
	}
	if len(methods) != 1 || !methods[0].IsForwarded || methods[0].HasOverloadDirective {
		return decl
	}
	target := methods[0]
	a.checkMissingMethodResult(decl, target)
	if target.IsClassMethod != decl.IsClassMethod {
		message := `Declaration shouldn't start with "class"`
		if target.IsClassMethod {
			message = `Declaration should start with "class"`
		}
		a.addStructuredError(NewGenericError(decl.Name.Pos(), message))
	}
	if target.DeclarationKind != token.ILLEGAL && target.DeclarationKind != decl.Token.Type {
		a.addStructuredError(NewGenericError(decl.HeaderEndPos,
			fmt.Sprintf(`Declaration should be "%s"`, ident.Normalize(target.DeclarationKind.String()))))
	}
	if target.IsConstructor == decl.IsConstructor && target.IsClassMethod == decl.IsClassMethod && target.Signature.IsDestructor == decl.IsDestructor {
		return decl
	}
	recovered := *decl
	recovered.IsClassMethod = target.IsClassMethod
	recovered.IsConstructor = target.IsConstructor
	recovered.IsDestructor = target.Signature.IsDestructor
	return &recovered
}

// ReadFuncResultType recovers a missing type as Variant before checking it
// against the prototype. A header with no parameter list can omit the result.
func (a *Analyzer) checkMissingMethodResult(decl *ast.FunctionDecl, target *types.MethodInfo) {
	if decl.Token.Type != token.FUNCTION || decl.Parameters == nil || decl.ReturnType != nil {
		return
	}
	a.addStructuredError(NewGenericError(decl.HeaderEndPos, "Function type expected"))
	result := target.Signature.ReturnType
	if result != nil && !result.Equals(types.VOID) && !result.Equals(types.VARIANT) && !target.IsConstructor {
		a.addStructuredError(NewGenericError(decl.HeaderEndPos,
			fmt.Sprintf(`Result type should be "%s"`, semanticTypeNameForDiagnostic(result))))
	}
}

// bindAbbreviatedMethod implements ReadMethodImpl's bare semicolon form.
// The declaration already resolved the parameter types and defaults in its
// own scope. Reuse them without changing either source header.
func (a *Analyzer) bindAbbreviatedMethod(decl *ast.FunctionDecl, owner *types.ClassType) bool {
	if decl.Parameters != nil || decl.ReturnType != nil {
		return false
	}
	methods := owner.GetMethodOverloads(decl.Name.Value)
	if decl.IsConstructor {
		methods = owner.GetConstructorOverloads(decl.Name.Value)
	}
	if len(methods) != 1 || !methods[0].IsForwarded || methods[0].HasOverloadDirective || len(methods[0].Signature.Parameters) == 0 {
		return false
	}
	target := methods[0]
	for _, pending := range a.forwardMethodOrder {
		if pending.info == target && pending.class == owner {
			implementation := *decl
			implementation.Parameters = pending.prototype.Parameters
			target.IsForwarded = false
			a.queueClassMethodBody(&implementation, owner, target, decl.IsConstructor)
			return true
		}
	}
	return false
}
