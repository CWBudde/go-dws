package semantic

import (
	"fmt"
	"math"
	"strings"

	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	pkgident "github.com/cwbudde/go-dws/pkg/ident"
)

// ============================================================================
// Type Declaration Analysis
// ============================================================================

// Metadata for helpers and predefined symbols can carry
// native ordinals. Widen them on entry to the DWScript arithmetic domain.
func canonicalConstant(value any) any {
	if ordinal, ok := value.(int); ok {
		return int64(ordinal)
	}
	return value
}

// nativeOrdinal checks host-sized storage bounds and the declaration
// range of ordinary enums. Flag enum ordinals use the full DWScript Integer.
func nativeOrdinal(value int64) (int, bool) {
	return int(value), value >= math.MinInt && value <= math.MaxInt
}

// A member initializer can be constant without a supported fold. Keep the
// name in scope without letting it masquerade as nil or a zero field.
type unfoldedMemberConstant struct{}

func (a *Analyzer) memberConstantValue(expr ast.Expression) any {
	value, err := a.evaluateConstant(expr)
	if err != nil {
		return unfoldedMemberConstant{}
	}
	return value
}

// evaluateConstant evaluates a compile-time constant expression.
// Returns the constant value and an error if the expression is not a constant.
func (a *Analyzer) evaluateConstant(expr ast.Expression) (interface{}, error) {
	if _, debugBreak := expr.(*ast.DebugBreakExpression); debugBreak {
		// ReadTerm substitutes a null constant after reporting the valueless
		// intrinsic. Preserve that recovery without a second constant error.
		return nil, nil
	}
	if binding, ok := a.semanticInfo.EnumElementBinding(expr); ok {
		return binding.Ordinal, nil
	}
	if expr == nil {
		return nil, fmt.Errorf("nil expression")
	}

	switch e := expr.(type) {
	case *ast.MemberAccessExpression:
		if e.Member != nil && pkgident.Equal(e.Member.Value, "Value") {
			if _, enum := types.GetUnderlyingType(a.semanticInfo.GetResolvedType(e.Object)).(*types.EnumType); enum {
				return a.evaluateConstant(e.Object)
			}
		}
		if a.helperReceiverIsTypeReference(e.Object) {
			receiver := a.semanticInfo.GetResolvedType(e.Object)
			if helper, _ := a.hasHelperClassConst(receiver, e.Member.Value); helper != nil {
				if value, ok := helper.ClassConsts[pkgident.Normalize(e.Member.Value)]; ok {
					return canonicalConstant(value), nil
				}
			}
		}
		return nil, fmt.Errorf("member is not a compile-time constant")

	case *ast.GroupedExpression:
		// The parser keeps grouping around names, e.g. const B = (A);
		return a.evaluateConstant(e.Expression)

	case *ast.NilLiteral:
		return nil, nil

	case *ast.IntegerLiteral:
		return e.Value, nil

	case *ast.FloatLiteral:
		return e.Value, nil

	case *ast.StringLiteral:
		return e.Value, nil

	case *ast.BooleanLiteral:
		return e.Value, nil

	case *ast.CharLiteral:
		// Convert rune to string (single character)
		return string(e.Value), nil

	case *ast.Identifier:
		// Constant identifier reference
		sym, ok := a.symbols.Resolve(e.Value)
		if !ok {
			return nil, fmt.Errorf("undefined identifier '%s'", e.Value)
		}
		if !sym.IsConst {
			return nil, fmt.Errorf("identifier '%s' is not a constant", e.Value)
		}
		if _, unknown := sym.Value.(unfoldedMemberConstant); unknown {
			return nil, fmt.Errorf("constant '%s' has no folded value", e.Value)
		}
		if sym.EnumElement != nil {
			a.semanticInfo.SetEnumElementBinding(e, *sym.EnumElement)
		}
		return canonicalConstant(sym.Value), nil

	case *ast.UnaryExpression:
		if e.Operator == "-" || e.Operator == "+" {
			operand, err := a.evaluateConstant(e.Right)
			if err != nil {
				return nil, err
			}
			if operand == nil {
				// A bogus null constant remains constant under an operator.
				return nil, nil
			}
			switch v := operand.(type) {
			case int64:
				if e.Operator == "-" {
					return -v, nil
				}
				return v, nil
			case float64:
				if e.Operator == "-" {
					return -v, nil
				}
				return v, nil
			}
		}
		return nil, fmt.Errorf("non-constant unary expression")

	case *ast.BinaryExpression:
		// Handle binary expressions - need to check if operands are floats or ints
		leftVal, err := a.evaluateConstant(e.Left)
		if err != nil {
			return nil, err
		}
		rightVal, err := a.evaluateConstant(e.Right)
		if err != nil {
			return nil, err
		}
		if leftVal == nil || rightVal == nil {
			// Preserve the null constant substituted for a valueless term;
			// its expression error was already reported during analysis.
			return nil, nil
		}

		// Check if either operand is a string and operator is '+'
		leftStr, leftIsStr := leftVal.(string)
		rightStr, rightIsStr := rightVal.(string)
		if (leftIsStr || rightIsStr) && e.Operator == "+" {
			// String concatenation
			if !leftIsStr {
				return nil, fmt.Errorf("cannot concatenate non-string with string")
			}
			if !rightIsStr {
				return nil, fmt.Errorf("cannot concatenate string with non-string")
			}
			return leftStr + rightStr, nil
		}

		// Check if either operand is a float
		leftFloat, leftIsFloat := leftVal.(float64)
		rightFloat, rightIsFloat := rightVal.(float64)
		leftInt, leftIsInt := leftVal.(int64)
		rightInt, rightIsInt := rightVal.(int64)
		if leftIsInt && rightIsInt {
			// Preserve integer precision before the mixed numeric path converts
			// operands to float64. Use the already evaluated values so mixed
			// expressions producing integers retain their accepted operand domain.
			switch e.Operator {
			case "+", "-", "*", "div", "mod", "shl", "shr", "sar":
				return evaluateIntegerConstantBinary(e.Operator, leftInt, rightInt)
			}
		}

		// Convert to common type
		var left, right float64

		if leftIsFloat {
			left = leftFloat
		} else if leftIsInt {
			left = float64(leftInt)
		} else {
			return nil, fmt.Errorf("left operand is not numeric")
		}

		if rightIsFloat {
			right = rightFloat
		} else if rightIsInt {
			right = float64(rightInt)
		} else {
			return nil, fmt.Errorf("right operand is not numeric")
		}

		// Evaluate based on operator
		var result float64
		switch e.Operator {
		case "+":
			result = left + right
		case "-":
			result = left - right
		case "*":
			result = left * right
		case "/":
			if right == 0 {
				return nil, fmt.Errorf("division by zero")
			}
			result = left / right
		case "div":
			// Check the divisor after truncation as well, even during
			// diagnostic recovery for a non-integer operand.
			return evaluateIntegerConstantBinary(e.Operator, int64(left), int64(right))
		case "mod":
			if right == 0 {
				return nil, fmt.Errorf("modulo by zero")
			}
			// Integer operands were handled above. Float modulo retains Float
			// data and normalizes negative zero, matching runtime arithmetic.
			result = math.Mod(left, right)
			if result == 0 {
				result = 0
			}
		default:
			return nil, fmt.Errorf("non-constant binary operator '%s'", e.Operator)
		}

		return result, nil

	case *ast.CallExpression:
		return a.evaluateConstantFunction(e)
	case *ast.MethodCallExpression:
		return a.evaluateRecordConstructor(e.Method, e.Arguments)

	case *ast.RecordLiteralExpression:

		// Evaluate all field values recursively to ensure they're constants
		constFields := make(map[string]interface{})
		for _, field := range e.Fields {
			if field.Name == nil {
				return nil, fmt.Errorf("unnamed constant record field")
			}
			fieldVal, err := a.evaluateConstant(field.Value)
			if err != nil {
				return nil, fmt.Errorf("record field '%s' is not constant: %v", field.Name.Value, err)
			}
			constFields[field.Name.Value] = fieldVal
		}
		return constFields, nil

	case *ast.ArrayLiteralExpression:
		if _, set := types.GetUnderlyingType(a.semanticInfo.GetResolvedType(e)).(*types.SetType); set {
			return a.evaluateConstantSetElements(e.Elements)
		}
		// Support array literals in const declarations
		// Evaluate all elements recursively to ensure they're constants
		constElements := make([]interface{}, len(e.Elements))
		for i, elem := range e.Elements {
			elemVal, err := a.evaluateConstant(elem)
			if err != nil {
				return nil, fmt.Errorf("array element %d is not constant: %v", i, err)
			}
			constElements[i] = elemVal
		}
		return constElements, nil

	case *ast.SetLiteral:
		// Support set literals in const declarations (`const v : TSet = [A, C];`).
		// The evaluator re-evaluates the initializer at runtime, so the folded
		// value only has to prove that every element is a compile-time constant.
		return a.evaluateConstantSetElements(e.Elements)

	default:
		return nil, fmt.Errorf("expression is not a compile-time constant")
	}
}

// evaluateConstantSetElements folds the elements of a bracket literal used as a
// set constant. Range elements (`[lo..hi]`) are kept as their constant bounds
// rather than expanded, so a wide range costs nothing at compile time.
func (a *Analyzer) evaluateConstantSetElements(elements []ast.Expression) (interface{}, error) {
	constElements := make([]interface{}, len(elements))
	for i, elem := range elements {
		if rangeExpr, isRange := elem.(*ast.RangeExpression); isRange {
			low, err := a.evaluateConstant(rangeExpr.Start)
			if err != nil {
				return nil, fmt.Errorf("set element %d is not constant: %v", i, err)
			}
			high, err := a.evaluateConstant(rangeExpr.RangeEnd)
			if err != nil {
				return nil, fmt.Errorf("set element %d is not constant: %v", i, err)
			}
			constElements[i] = [2]interface{}{low, high}
			continue
		}

		elemVal, err := a.evaluateConstant(elem)
		if err != nil {
			return nil, fmt.Errorf("set element %d is not constant: %v", i, err)
		}
		constElements[i] = elemVal
	}
	return constElements, nil
}

// evaluateConstantInt keeps the narrower syntax used by integer bounds.
// Only division and function results may be truncated from Float.
func (a *Analyzer) evaluateConstantInt(expr ast.Expression) (int64, error) {
	if expr == nil {
		return 0, fmt.Errorf("nil expression")
	}
	if binding, ok := a.semanticInfo.EnumElementBinding(expr); ok {
		return binding.Ordinal, nil
	}
	switch e := expr.(type) {
	case *ast.GroupedExpression:
		return a.evaluateConstantInt(e.Expression)
	case *ast.IntegerLiteral:
		return e.Value, nil
	case *ast.Identifier:
		return a.constantIntegerName(e)
	case *ast.UnaryExpression:
		if e.Operator != "-" && e.Operator != "+" {
			return 0, fmt.Errorf("non-constant unary expression with operator %s", e.Operator)
		}
		value, err := a.evaluateConstantInt(e.Right)
		if e.Operator == "-" {
			value = -value
		}
		return value, err
	case *ast.BinaryExpression:
		if e.Operator == "/" {
			return a.truncatedConstant(e, "division")
		}
		left, err := a.evaluateConstantInt(e.Left)
		if err != nil {
			return 0, err
		}
		right, err := a.evaluateConstantInt(e.Right)
		if err != nil {
			return 0, err
		}
		return evaluateIntegerConstantBinary(e.Operator, left, right)
	case *ast.CallExpression:
		return a.truncatedConstant(e, "function")
	default:
		return 0, fmt.Errorf("expression is not a compile-time constant integer")
	}
}

func (a *Analyzer) constantIntegerName(id *ast.Identifier) (int64, error) {
	value, err := a.evaluateConstant(id)
	if err != nil {
		return 0, err
	}
	if value == nil {
		return 0, fmt.Errorf("constant '%s' has no value", id.Value)
	}
	n, ok := value.(int64)
	if !ok {
		return 0, fmt.Errorf("constant '%s' is not an integer", id.Value)
	}
	return n, nil
}

func (a *Analyzer) truncatedConstant(expr ast.Expression, kind string) (int64, error) {
	value, err := a.evaluateConstant(expr)
	if err != nil {
		return 0, err
	}
	switch n := value.(type) {
	case int64:
		return n, nil
	case float64:
		return int64(n), nil
	default:
		return 0, fmt.Errorf("%s result is not numeric", kind)
	}
}

// evaluateIntegerConstantBinary shares exact value arithmetic without narrowing
// either caller's accepted expression syntax or changing its operand evaluation.
func evaluateIntegerConstantBinary(operator string, left, right int64) (int64, error) {
	switch operator {
	case "+":
		return left + right, nil
	case "-":
		return left - right, nil
	case "*":
		return left * right, nil
	case "div":
		if right == 0 {
			return 0, fmt.Errorf("division by zero")
		}
		return left / right, nil
	case "shl", "shr", "sar":
		if right < 0 {
			return 0, fmt.Errorf("negative shift amount")
		}
		if operator == "shl" {
			return left << right, nil
		}
		return left >> right, nil
	case "mod":
		if right == 0 {
			return 0, fmt.Errorf("modulo by zero")
		}
		return left % right, nil
	default:
		return 0, fmt.Errorf("non-constant binary operator '%s'", operator)
	}
}

// evaluateConstantFunction evaluates a compile-time constant function call like High(), Log2(), or Floor().
// evaluateRecordConstructor checks every component without invoking a
// script or host binding. Only the exact registered declaration carries a
// field mapping, including when a qualified name selected the routine.
func (a *Analyzer) evaluateRecordConstructor(name *ast.Identifier, args []ast.Expression) (any, error) {
	body, _ := a.semanticInfo.UnitRoutine(name)
	if body == nil {
		return nil, fmt.Errorf("not a constant constructor")
	}
	fn, ok := a.semanticInfo.GetResolvedType(body.Name).(*types.FunctionType)
	if !ok || len(fn.ConstantFields) == 0 || len(args) > len(fn.ConstantFields) {
		return nil, fmt.Errorf("not a constant constructor")
	}
	fields := make(map[string]any, len(fn.ConstantFields))
	for i, name := range fn.ConstantFields {
		arg := body.Parameters[i].DefaultValue
		if i < len(args) {
			arg = args[i]
		}
		value, err := a.evaluateConstant(arg)
		if err != nil {
			return nil, err
		}
		fields[name] = value
	}
	return fields, nil
}

func (a *Analyzer) evaluateConstantFunction(call *ast.CallExpression) (interface{}, error) {
	if call == nil || call.Function == nil {
		return nil, fmt.Errorf("nil function call")
	}

	if member, ok := call.Function.(*ast.MemberAccessExpression); ok {
		return a.evaluateRecordConstructor(member.Member, call.Arguments)
	}
	callee, ok := call.Function.(*ast.Identifier)
	if !ok {
		return nil, fmt.Errorf("function call is not a compile-time constant")
	}
	if body, _ := a.semanticInfo.UnitRoutine(callee); body != nil {
		return a.evaluateRecordConstructor(callee, call.Arguments)
	}
	if value, folded := a.semanticInfo.FoldedInteger(callee); folded {
		return value, nil
	}

	funcName := callee.Value
	funcNameLower := pkgident.Normalize(funcName)

	// Only support compile-time evaluable built-in functions
	switch funcNameLower {
	case "high":
		return a.evaluateConstantHigh(call.Arguments)
	case "low":
		return a.evaluateConstantLow(call.Arguments)
	case "log2":
		return a.evaluateConstantLog2(call.Arguments)
	case "floor":
		return a.foldIntegerResult("Floor", call.Arguments, math.Floor)
	case "ceil":
		return a.foldIntegerResult("Ceil", call.Arguments, math.Ceil)
	case "round":
		return a.foldIntegerResult("Round", call.Arguments, math.RoundToEven)
	case "trunc":
		return a.foldIntegerResult("Trunc", call.Arguments, math.Trunc)
	case "ord":
		return a.evaluateConstantOrd(call.Arguments)
	case "chr":
		return a.evaluateConstantChr(call.Arguments)
	default:
		// Type casts with exactly one argument can be compile-time constants
		if len(call.Arguments) == 1 {
			if castValue := a.evaluateConstantTypeCast(funcName, call.Arguments[0]); castValue != nil {
				return castValue, nil
			}
		}
		return nil, fmt.Errorf("function '%s' is not a compile-time constant", funcName)
	}
}

// evaluateConstantHigh evaluates High() at compile time.
func (a *Analyzer) evaluateConstantHigh(args []ast.Expression) (interface{}, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("High() expects exactly 1 argument")
	}

	// Check if it's a type identifier (e.g., High(Integer))
	if ident, ok := args[0].(*ast.Identifier); ok {
		typeName := pkgident.Normalize(ident.Value)
		switch typeName {
		case "integer":
			return int64(math.MaxInt64), nil
		case "boolean":
			return true, nil
		default:
			// Check if it's a user-defined type
			sym, ok := a.symbols.Resolve(ident.Value)
			if !ok {
				return nil, fmt.Errorf("undefined type '%s'", ident.Value)
			}
			// Handle enum types
			if sym.Type != nil {
				if enumType, ok := sym.Type.(*types.EnumType); ok {
					if len(enumType.OrderedNames) == 0 {
						return nil, fmt.Errorf("enum type '%s' has no values", ident.Value)
					}
					lastValueName := enumType.OrderedNames[len(enumType.OrderedNames)-1]
					return enumType.Values[lastValueName], nil
				}
			}
			return nil, fmt.Errorf("High() not supported for type %s", ident.Value)
		}
	}

	return nil, fmt.Errorf("High() argument must be a type name")
}

// evaluateConstantLow evaluates Low() at compile time.
func (a *Analyzer) evaluateConstantLow(args []ast.Expression) (interface{}, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("Low() expects exactly 1 argument")
	}

	// Check if it's a type identifier (e.g., Low(Integer))
	if ident, ok := args[0].(*ast.Identifier); ok {
		typeName := pkgident.Normalize(ident.Value)
		switch typeName {
		case "integer":
			return int64(math.MinInt64), nil
		case "boolean":
			return false, nil
		default:
			// Check if it's a user-defined type
			sym, ok := a.symbols.Resolve(ident.Value)
			if !ok {
				return nil, fmt.Errorf("undefined type '%s'", ident.Value)
			}
			// Handle enum types
			if sym.Type != nil {
				if enumType, ok := sym.Type.(*types.EnumType); ok {
					if len(enumType.OrderedNames) == 0 {
						return nil, fmt.Errorf("enum type '%s' has no values", ident.Value)
					}
					firstValueName := enumType.OrderedNames[0]
					return enumType.Values[firstValueName], nil
				}
			}
			return nil, fmt.Errorf("Low() not supported for type %s", ident.Value)
		}
	}

	return nil, fmt.Errorf("Low() argument must be a type name")
}

// evaluateConstantLog2 evaluates Log2() at compile time.
func (a *Analyzer) evaluateConstantLog2(args []ast.Expression) (interface{}, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("Log2() expects exactly 1 argument")
	}

	// Evaluate argument
	val, err := a.evaluateConstant(args[0])
	if err != nil {
		return nil, err
	}

	// Convert to float64
	var floatVal float64
	switch v := val.(type) {
	case int64:
		floatVal = float64(v)
	case float64:
		floatVal = v
	default:
		return nil, fmt.Errorf("Log2() expects numeric argument")
	}

	if floatVal <= 0 {
		return nil, fmt.Errorf("Log2() of non-positive number")
	}

	return math.Log2(floatVal), nil
}

// foldIntegerResult applies a rounding builtin to a numeric constant.
// Keep integers exact even when their magnitude exceeds float64 precision.
func (a *Analyzer) foldIntegerResult(name string, args []ast.Expression, round func(float64) float64) (int64, error) {
	if len(args) != 1 {
		return 0, fmt.Errorf("%s() expects exactly 1 argument", name)
	}
	val, err := a.evaluateConstant(args[0])
	if err != nil {
		return 0, err
	}
	switch v := val.(type) {
	case int64:
		return v, nil
	case float64:
		return int64(round(v)), nil
	default:
		return 0, fmt.Errorf("%s() expects numeric argument", name)
	}
}

// evaluateConstantOrd evaluates Ord() at compile time.
// Ord() returns the ordinal value (Unicode code point) of a character.
func (a *Analyzer) evaluateConstantOrd(args []ast.Expression) (interface{}, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("Ord() expects exactly 1 argument")
	}

	// Evaluate argument
	val, err := a.evaluateConstant(args[0])
	if err != nil {
		return nil, err
	}

	switch v := val.(type) {
	case int64:
		return v, nil
	case bool:
		if v {
			return int64(1), nil
		}
		return int64(0), nil
	}
	// Must be a string (character)
	strVal, ok := val.(string)
	if !ok {
		return nil, fmt.Errorf("Ord() expects a character argument, got %T", val)
	}

	// Must be exactly one Unicode code point (rune)
	runes := []rune(strVal)
	if len(runes) != 1 {
		return nil, fmt.Errorf("Ord() expects a single character, got string with %d runes", len(runes))
	}

	// Return the Unicode code point
	return int64(runes[0]), nil
}

// evaluateConstantChr evaluates Chr() at compile time.
// Chr() returns the character with the given ordinal value (Unicode code point).
func (a *Analyzer) evaluateConstantChr(args []ast.Expression) (interface{}, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("Chr() expects exactly 1 argument")
	}

	// Evaluate argument
	val, err := a.evaluateConstant(args[0])
	if err != nil {
		return nil, err
	}

	// Convert to integer
	var intVal int64
	switch v := val.(type) {
	case int64:
		intVal = v
	case float64:
		intVal = int64(v)
	default:
		return nil, fmt.Errorf("Chr() expects numeric argument, got %T", val)
	}

	// Validate code point range: full Unicode range
	if intVal < 0 || intVal > 0x10FFFF {
		return nil, fmt.Errorf("Chr() code point %d out of range (0-0x10FFFF)", intVal)
	}

	// Return single-character string
	return string(rune(intVal)), nil
}

// evaluateConstantTypeCast evaluates a type cast expression at compile time.
// Returns nil if the type cast cannot be evaluated at compile time.
func (a *Analyzer) evaluateConstantTypeCast(typeName string, arg ast.Expression) interface{} {
	// Try to resolve the type
	targetType, err := a.resolveType(typeName)
	if err != nil {
		return nil // Not a type name
	}

	// Unwrap TypeAlias to get the actual type
	if typeAlias, ok := targetType.(*types.TypeAlias); ok {
		targetType = typeAlias.AliasedType
	}

	// Evaluate the argument
	argVal, err := a.evaluateConstant(arg)
	if err != nil {
		return nil // Argument is not a compile-time constant
	}

	// Handle different type casts
	switch targetType.(type) {
	case *types.EnumType:
		// Cast to enum type
		switch v := argVal.(type) {
		case int64:
			// Integer → Enum: Return the integer ordinal
			// The const will store the ordinal value, which will be converted to EnumValue at runtime
			return v
		case float64:
			// Float → Enum truncates to the ordinal, the same way castToEnum does
			// at run time. Folding it here keeps the compile-time set-bounds check
			// consistent between `[TEnum(3)]` and `[TEnum(3.5)]`.
			return int64(v)
		default:
			return nil // Can't cast this type to enum at compile time
		}

	default:
		// For other types (Integer, Float, String), just return the value
		// The runtime will handle the actual casting
		typeLower := pkgident.Normalize(typeName)
		switch typeLower {
		case "integer":
			// Cast to Integer
			switch v := argVal.(type) {
			case int64:
				return v
			case float64:
				return int64(v)
			default:
				return nil
			}
		case "float":
			// Cast to Float
			switch v := argVal.(type) {
			case int64:
				return float64(v)
			case float64:
				return v
			default:
				return nil
			}
		case "string":
			// Cast to String
			switch v := argVal.(type) {
			case int64:
				return fmt.Sprintf("%d", v)
			case float64:
				return fmt.Sprintf("%g", v)
			case string:
				return v
			default:
				return nil
			}
		}
	}

	return nil // Type cast not supported at compile time
}

// analyzeTypeDeclaration analyzes a type declaration statement
// Handles type aliases: type TUserID = Integer;
// Handles subrange types: type TDigit = 0..9;
func (a *Analyzer) analyzeTypeDeclaration(decl *ast.TypeDeclaration) {
	defer func() {
		if decl != nil && decl.Name != nil {
			a.recordDeclaredType(decl, decl.Name.Value)
		}
	}()

	if decl == nil || isRefusedTypeExpression(decl.AliasedType) {
		return
	}

	// Check if type name already exists
	if _, err := a.resolveType(decl.Name.Value); err == nil {
		a.addError("type '%s' already declared at %s", decl.Name.Value, decl.Token.Pos.String())
		return
	}

	// Handle function pointer types
	if decl.FunctionPointerType != nil {
		a.analyzeFunctionPointerTypeDeclaration(decl)
		return
	}

	// Handle subrange types
	if decl.IsSubrange {
		// Evaluate low bound (must be compile-time constant)
		lowBound, err := a.evaluateConstantInt(decl.LowBound)
		if err != nil {
			a.addError("subrange low bound must be a compile-time constant integer at %s: %v",
				decl.Token.Pos.String(), err)
			return
		}

		// Evaluate high bound (must be compile-time constant)
		highBound, err := a.evaluateConstantInt(decl.HighBound)
		if err != nil {
			a.addError("subrange high bound must be a compile-time constant integer at %s: %v",
				decl.Token.Pos.String(), err)
			return
		}

		if lowBound > highBound {
			a.addError("subrange low bound (%d) cannot be greater than high bound (%d) at %s",
				lowBound, highBound, decl.Token.Pos.String())
			return
		}

		low, lowOK := nativeOrdinal(lowBound)
		high, highOK := nativeOrdinal(highBound)
		if !lowOK || !highOK {
			a.addError("subrange bounds %d..%d exceed native integer range at %s",
				lowBound, highBound, decl.Token.Pos.String())
			return
		}
		subrangeType := &types.SubrangeType{
			BaseType:  types.INTEGER, // Subranges are currently based on Integer
			Name:      decl.Name.Value,
			LowBound:  low,
			HighBound: high,
		}

		// Use lowercase key for case-insensitive lookup
		a.subranges[pkgident.Normalize(decl.Name.Value)] = subrangeType
		return
	}

	// Handle type aliases
	if decl.IsAlias {
		aliasedType, err := a.resolveTypeExpression(decl.AliasedType)
		if meta, ok := decl.AliasedType.(*ast.ClassOfTypeNode); ok && err != nil {
			target := a.declaredClass(getTypeExpressionName(meta.ClassType), meta.ClassType.Pos())
			aliasedType = &types.ClassOfType{ClassType: target}
			a.semanticInfo.SetResolvedType(meta, aliasedType)
		} else if err != nil {
			typeName := getTypeExpressionName(decl.AliasedType)
			if strings.Contains(typeName, ".") {
				pos := decl.AliasedType.Pos()
				lastDot := strings.LastIndex(typeName, ".")
				if lastDot >= 0 {
					pos.Column += lastDot + 1
					pos.Offset += lastDot + 1
				}
				a.addStructuredError(NewUnknownNameError(pos, typeName))
			} else {
				a.addError("unknown type '%s' in type alias at %s", typeName, decl.AliasedType.Pos().String())
			}
			return
		}

		// Create TypeAlias and register it
		typeAlias := &types.TypeAlias{
			Name:        decl.Name.Value,
			AliasedType: aliasedType,
		}

		// Use lowercase key for case-insensitive lookup
		a.registerTypeWithPos(decl.Name.Value, typeAlias, decl.Token.Pos)
	}
}
