package semantic

import (
	"fmt"
	"slices"

	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
	"github.com/cwbudde/go-dws/pkg/token"
)

// isJSONNamespace reports whether obj is the built-in `JSON` static class used as
// a namespace (JSON.Parse, JSON.Stringify, ...). It is treated as a namespace only
// when no user symbol named JSON shadows it.
func (a *Analyzer) isJSONNamespace(obj ast.Expression) bool {
	identExpr, ok := obj.(*ast.Identifier)
	if !ok || !ident.Equal(identExpr.Value, "JSON") {
		return false
	}
	// Implicit Self properties and parameterless methods can supply the
	// receiver even when there is no local symbol named JSON.
	return !a.specialFunctionHasShadow(identExpr.Value)
}

// isDefaultNamespace reports whether obj is the built-in `Default` namespace
// containing the standard result procedures, unless a user symbol shadows it.
func (a *Analyzer) isDefaultNamespace(obj ast.Expression) bool {
	identExpr, ok := obj.(*ast.Identifier)
	if !ok || !ident.Equal(identExpr.Value, "Default") {
		return false
	}
	if _, imported := a.importedUnitNamespace(identExpr.Value); imported {
		return false
	}
	selected, found := a.symbols.resolveIdentity(identExpr.Value, true)
	if !found || !selected.isUnitName || a.specialFunctionHasShadow(identExpr.Value) {
		return false
	}
	if record := a.currentRecord; record != nil {
		if record.Methods[ident.Normalize(identExpr.Value)] != nil || record.ClassMethods[ident.Normalize(identExpr.Value)] != nil {
			return false
		}
	}
	return true
}

// jsonNamespaceMemberType returns the result type of a JSON static method /
// factory (used for both bare access like JSON.NewArray and calls like
// JSON.Parse(s)).
func jsonNamespaceMemberType(methodName string) types.Type {
	switch ident.Normalize(methodName) {
	case "parse", "parseutf8", "serialize", "newobject", "newarray":
		return types.JSON_VARIANT
	case "stringify", "stringifyutf8", "prettystringify":
		return types.STRING
	case "parseintegerarray":
		return types.NewDynamicArrayType(types.INTEGER)
	case "parsefloatarray":
		return types.NewDynamicArrayType(types.FLOAT)
	case "parsestringarray":
		return types.NewDynamicArrayType(types.STRING)
	default:
		// Unknown JSON member: lenient for now (error-detection parity is a later
		// phase). Treat as a browsable JSON value.
		return types.JSON_VARIANT
	}
}

// analyzeJSONNamespaceResult analyzes the arguments of a JSON.<method>(args) call
// and returns the method's result type.
func (a *Analyzer) analyzeJSONNamespaceResult(object ast.Expression, methodName string, args []ast.Expression) types.Type {
	a.semanticInfo.SetJSONNamespace(object)
	for _, arg := range args {
		a.analyzeExpression(arg)
	}
	return jsonNamespaceMemberType(methodName)
}

// Connector calls are checked after reading the arguments, at the opening
// parenthesis. Bare members remain dynamic even when they share a method name.
func (a *Analyzer) analyzeJSONMethodResult(name string, args []ast.Expression, pos token.Position) types.Type {
	argTypes := make([]types.Type, len(args))
	for i, arg := range args {
		argTypes[i] = a.analyzeExpression(arg)
	}

	fail := func(message string) types.Type {
		err := NewGenericError(pos, message)
		err.AfterChildren = true
		a.addStructuredError(err)
		return types.VARIANT
	}
	badCount := func(want int) types.Type {
		return fail(fmt.Sprintf("Expected %d parameters (instead of %d)", want, len(args)))
	}
	badType := func(i int, want string) types.Type {
		return fail(fmt.Sprintf(`Parameter %d - Type "%s" expected (instead of "%s")`, i, want, semanticTypeNameForDiagnostic(argTypes[i])))
	}

	// Fixed signatures check only the first argument, even for Swap,
	// matching TdwsJSONConnectorType.HasMethod.
	fixed := func(count int, result types.Type, want string, kinds ...string) types.Type {
		if len(argTypes) != count {
			return badCount(count)
		}
		if first := argTypes[0]; first != nil && !slices.Contains(kinds, types.GetUnderlyingType(first).TypeKind()) {
			return badType(0, want)
		}
		return result
	}
	method := ident.Normalize(name)
	switch method {
	case "add", "push":
		if len(args) == 0 {
			return badCount(1)
		}
		if i := a.invalidJSONValueIndex(argTypes); i >= 0 {
			return badType(i, "JSONVariant")
		}
		return types.INTEGER
	case "extend", "addfrom":
		return fixed(1, types.VOID, "JSONVariant", "JSON_VARIANT")
	case "delete":
		return fixed(1, types.VOID, "String or Integer", "INTEGER", "STRING")
	case "elementname":
		return fixed(1, types.STRING, "Integer", "INTEGER")
	case "swap":
		return fixed(2, types.VOID, "Integer", "INTEGER")
	}

	if len(args) != 0 {
		return fail("No parameters expected")
	}
	if result := jsonNullaryMethodType(method); result != nil {
		return result
	}
	return fail(fmt.Sprintf(`Method "%s" not found in connector "JSON Connector 2.0"`, name))
}

// invalidJSONValueIndex reports the first argument Add or Push cannot store.
// Skip unresolved arguments because their expressions already have diagnostics.
func (a *Analyzer) invalidJSONValueIndex(args []types.Type) int {
	for i, typ := range args {
		if typ != nil && !a.canAssignJSONVariant(typ, types.JSON_VARIANT) {
			return i
		}
	}
	return -1
}

func jsonNullaryMethodType(method string) types.Type {
	switch method {
	case "typename", "tostring":
		return types.STRING
	case "defined":
		return types.BOOLEAN
	case "length", "low", "high":
		return types.INTEGER
	case "clone":
		return types.JSON_VARIANT
	default:
		return nil
	}
}
