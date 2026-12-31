package semantic

import (
	"github.com/cwbudde/go-dws/internal/builtins"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// ============================================================================
// Expression Analysis
// ============================================================================

// isLValue checks if an expression is an lvalue (can be assigned to).
//
// An lvalue is:
//   - An identifier (variable)
//   - An index expression (array[i], string[i])
//   - A member access expression (record.field, object.field)
func (a *Analyzer) isLValue(expr ast.Expression) bool {
	switch expr.(type) {
	case *ast.Identifier:
		return true
	case *ast.IndexExpression:
		return true
	case *ast.MemberAccessExpression:
		return true
	default:
		return false
	}
}

// isBuiltinFunction checks if a name refers to a built-in function.
func (a *Analyzer) isBuiltinFunction(name string) bool {
	// Normalize to lowercase for case-insensitive matching
	lowerName := ident.Normalize(name)

	// List of all built-in functions that can be called without parentheses
	// This should match the list in the interpreter's isBuiltinFunction
	switch lowerName {
	case "println", "print", "ord", "integer", "length", "copy", "concat",
		"indexof", "contains", "reverse", "sort", "pos", "uppercase",
		"lowercase", "trim", "trimleft", "trimright", "stringreplace", "stringofchar",
		"substr", "substring", "leftstr", "rightstr", "midstr",
		"strbeginswith", "strendswith", "strcontains", "posex", "revpos", "strfind",
		"strsplit", "strjoin", "strarraypack",
		"strbefore", "strbeforelast", "strafter", "strafterlast", "strbetween",
		"isdelimiter", "lastdelimiter", "finddelimiter",
		"padleft", "padright", "strdeleteleft", "deleteleft", "strdeleteright", "deleteright",
		"reversestring", "quotedstr", "stringofstring", "dupestring",
		"normalizestring", "normalize", "stripaccents",
		"sametext", "comparetext", "comparestr", "ansicomparetext", "ansicomparestr",
		"comparelocalestr", "strmatches", "strisascii",
		"format", "abs", "min", "max", "sqr", "power", "sqrt", "sin",
		"cos", "tan", "random", "randomize", "randomint", "setrandseed", "randseed", "randg", "exp", "ln", "log2", "round",
		"trunc", "frac", "chr", "setlength", "high", "low", "assigned",
		"degtorad", "radtodeg", "arcsin", "arccos", "arctan", "arctan2",
		"cotan", "hypot", "sinh", "cosh", "tanh", "arcsinh", "arccosh", "arctanh",
		"typeof", "typeofclass", "sizeof", "typename", "delete", "strtoint", "strtofloat",
		"inttostr", "inttobin", "floattostr", "floattostrf", "booltostr", "strtobool",
		"vartostr", "varisnull", "varisempty", "varisclear", "varisarray", "varisstr", "varisnumeric", "vartype", "varclear",
		"include", "exclude", "divmod", "map", "filter", "reduce", "foreach",
		"maxint", "minint",
		"now", "date", "time", "utcdatetime", "encodedate", "encodetime",
		"encodedatetime", "yearof", "monthof", "dayof", "hourof", "minuteof",
		"secondof", "millisecondof", "dayofweek", "dayofyear", "weekofyear",
		"datetimetostr", "datetostr", "timetostr", "formatdatetime",
		"incyear", "incmonth", "incweek", "incday", "inchour", "incminute",
		"incsecond", "incmillisecond", "daysbetween", "hoursbetween",
		"minutesbetween", "secondsbetween", "millisecondsbetween",
		"isleapyear", "daysinmonth", "daysinyear", "startofday", "endofday",
		"startofmonth", "endofmonth", "startofyear", "endofyear", "istoday",
		"isyesterday", "istomorrow", "issameday", "comparedate", "comparetime",
		"comparedatetime", "parsejson", "tojson", "tojsonformatted",
		"jsonhasfield", "jsonkeys", "jsonvalues", "jsonlength",
		"getstacktrace", "getcallstack",
		"declared", "defined", "conditionaldefined":
		return true
	default:
		return false
	}
}

// builtinDeclarationName returns the canonical casing for a built-in function name.
// Used for pedantic hinting when the source uses a different case.
func (a *Analyzer) builtinDeclarationName(name string) string {
	if info, ok := a.builtinRegistry.Get(name); ok {
		return info.Name
	}
	// Var-parameter intrinsics have a separate implementation registry. Its
	// keys retain declaration spelling just like ordinary FunctionInfo.Name.
	for declared := range builtins.VarParamFunctions {
		if ident.Equal(name, declared) {
			return declared
		}
	}
	return ""
}

// deprecatedBuiltins lists the built-ins DWScript registers with
// iffDeprecated, keyed by normalized name and holding the declared spelling
// the warning quotes.
var deprecatedBuiltins = map[string]string{
	"charat":   "CharAt",
	"randseed": "RandSeed",
}

// warnDeprecatedBuiltinUsage emits the deprecation warning for a reference to
// a deprecated built-in, anchored at the name like any deprecated routine.
func (a *Analyzer) warnDeprecatedBuiltinUsage(identifier *ast.Identifier) {
	if declared, ok := deprecatedBuiltins[ident.Normalize(identifier.Value)]; ok {
		a.warnDeprecated(declared, "", identifier.Token.Pos)
	}
}

// getBuiltinFunctionPointerType returns the function pointer type for a built-in function
// when it's used as a function reference (not called). Returns nil if the builtin
// doesn't have a known function pointer type or shouldn't be used as a reference.
//
// This is needed for higher-order functions like Map, Filter, etc. that take
// function references as arguments.
func (a *Analyzer) getBuiltinFunctionPointerType(name string) *types.FunctionPointerType {
	pointer := a.builtinFunctionPointerSignature(name)
	if pointer != nil {
		pointer.Name = a.builtinDeclarationName(name)
	}
	return pointer
}

// A receiving signature can select one of the numeric overloads. Untyped
// bare reads retain the default floating-point signature.
func (a *Analyzer) builtinPointerForContext(name string, expected types.Type) *types.FunctionPointerType {
	if target, ok := types.GetUnderlyingType(expected).(*types.FunctionPointerType); ok {
		if len(target.Parameters) == 1 && (ident.Equal(name, "Abs") || ident.Equal(name, "Sqr")) {
			t := types.GetUnderlyingType(target.Parameters[0])
			if t == types.INTEGER || t == types.FLOAT || t == types.VARIANT && ident.Equal(name, "Abs") {
				pointer := types.NewFunctionPointerType([]types.Type{t}, t)
				pointer.Name = a.builtinDeclarationName(name)
				return pointer
			}
		}
		if len(target.Parameters) == 0 {
			if sig, ok := a.builtinRegistry.GetSignature(name); ok && sig.MaxArgs == 0 {
				pointer := types.NewFunctionPointerType(nil, sig.ReturnType)
				pointer.Name = a.builtinDeclarationName(name)
				return pointer
			}
		}
	}
	return a.getBuiltinFunctionPointerType(name)
}

// builtinFunctionPointerSignature returns the callable signature of a bare builtin reference.
func (a *Analyzer) builtinFunctionPointerSignature(name string) *types.FunctionPointerType {
	switch ident.Normalize(name) {
	case "print", "println":
		return types.NewProcedurePointerType([]types.Type{types.VARIANT})
	case "inttostr", "chr":
		return types.NewFunctionPointerType([]types.Type{types.INTEGER}, types.STRING)
	case "floattostr":
		return types.NewFunctionPointerType([]types.Type{types.FLOAT}, types.STRING)
	case "booltostr":
		return types.NewFunctionPointerType([]types.Type{types.BOOLEAN}, types.STRING)
	case "strtoint":
		return types.NewFunctionPointerType([]types.Type{types.STRING}, types.INTEGER)
	case "strtofloat":
		return types.NewFunctionPointerType([]types.Type{types.STRING}, types.FLOAT)
	case "uppercase", "lowercase", "trim", "trimleft", "trimright", "reversestring":
		return types.NewFunctionPointerType([]types.Type{types.STRING}, types.STRING)
	case "length", "ord":
		return types.NewFunctionPointerType([]types.Type{types.VARIANT}, types.INTEGER)
	case "abs", "sqr", "sqrt":
		return types.NewFunctionPointerType([]types.Type{types.FLOAT}, types.FLOAT)
	}

	// Fall back to the registered signature. Only fixed-arity functions with a
	// declared result qualify: optional or variadic parameters leave the
	// pointer's arity ambiguous, and a procedure's bare name is an implicit
	// call rather than a reference.
	return a.registrySignatureAsFunctionPointer(name)
}

// registrySignatureAsFunctionPointer derives a function pointer type from a
// builtin's registered signature, or nil when the signature cannot be expressed
// as one. It lets built-ins such as CompareText be passed to Sort or Map by
// bare name, the way DWScript accepts them.
func (a *Analyzer) registrySignatureAsFunctionPointer(name string) *types.FunctionPointerType {
	sig, ok := a.builtinRegistry.GetSignature(name)
	if !ok || sig.ReturnType == nil || sig.IsVariadic {
		return nil
	}
	// A by-reference parameter cannot be expressed by a function pointer type:
	// indirect invocation would hand the built-in an already-evaluated value.
	if sig.HasVarParams() {
		return nil
	}
	if len(sig.AllowedArgCounts) > 0 {
		return nil
	}
	if sig.MinArgs == 0 || sig.MinArgs != sig.MaxArgs || sig.MaxArgs != len(sig.ParamTypes) {
		return nil
	}
	for _, paramType := range sig.ParamTypes {
		if paramType == nil {
			return nil
		}
	}
	return types.NewFunctionPointerType(sig.ParamTypes, sig.ReturnType)
}
