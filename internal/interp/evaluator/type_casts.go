package evaluator

import (
	"fmt"
	"math"
	"strings"

	"github.com/cwbudde/go-dws/internal/dwsfmt"
	"github.com/cwbudde/go-dws/internal/genericname"
	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	pkgident "github.com/cwbudde/go-dws/pkg/ident"
)

// evalTypeCast handles type cast expressions: TypeName(expression)
// Examples: Integer(3.14), String(42), Boolean(1), TMyClass(someObject)
// Supported types: Integer, Float, String, Boolean, Variant, Enum types, Class types
func (e *Evaluator) evalTypeCast(typeName string, argExpr ast.Expression, ctx *ExecutionContext) Value {
	// First check if this is actually a type cast before evaluating the argument
	// This prevents double evaluation when it's not a type cast
	isTypeCast := false
	classOfTarget := false
	var enumType *types.EnumType
	var setType *types.SetType
	lowerName := pkgident.Normalize(typeName)

	// Check if it's a built-in type
	switch lowerName {
	case "integer", "float", "string", "boolean", "variant":
		isTypeCast = true
	case "bytebuffer":
		// ByteBuffer(s) builds a buffer from a data string, unless a user type or
		// routine of the same name shadows the intrinsic.
		if e.typeSystem == nil || !e.typeSystem.HasClass(lowerName) {
			isTypeCast = true
		}
	default:
		// Check if it's a class/interface type
		if e.typeSystem != nil && e.typeSystem.HasClass(lowerName) {
			isTypeCast = true
		} else if e.typeSystem != nil {
			// Check if it's an enum type via TypeSystem
			if enumMetadata := e.typeSystem.LookupEnumMetadata(typeName); enumMetadata != nil {
				enumType = enumMetadata.GetEnumType()
				isTypeCast = true
			}
			// Check if it's a metaclass ('class of X') alias, e.g. TBaseClass(ClassType).
			if !isTypeCast {
				if resolved, err := e.resolveTypeName(typeName, ctx); err == nil && resolved != nil {
					if _, ok := types.GetUnderlyingType(resolved).(*types.ClassOfType); ok {
						isTypeCast = true
						classOfTarget = true
					}
				}
			}
		}

		// Check if it's a named set type (type TSet = set of TEnum;)
		if !isTypeCast {
			if setTypeVal, ok := ctx.Env().Get("__set_type_" + lowerName); ok {
				if stv, ok := setTypeVal.(interface{ GetSetType() *types.SetType }); ok {
					setType = stv.GetSetType()
					isTypeCast = true
				}
			}
		}

		// Check if it's a type alias to a primitive (e.g. type TMyInt = Integer),
		// so TMyInt(x) casts through the aliased base type.
		if !isTypeCast && e.typeSystem != nil {
			if resolved, err := e.resolveTypeName(typeName, ctx); err == nil && resolved != nil {
				switch types.GetUnderlyingType(resolved).TypeKind() {
				case "INTEGER":
					lowerName = "integer"
					isTypeCast = true
				case "FLOAT":
					lowerName = "float"
					isTypeCast = true
				case "STRING":
					lowerName = "string"
					isTypeCast = true
				case "BOOLEAN":
					lowerName = "boolean"
					isTypeCast = true
				}
			}
		}
	}

	// If it's not a type cast, return nil without evaluating
	if !isTypeCast {
		return nil
	}

	// Now evaluate the argument since we know it's a type cast
	val := e.Eval(argExpr, ctx)
	if isError(val) {
		return val
	}

	// A JSON container (or undefined node) has no scalar value: DWScript's
	// TdwsJSONValue raises "Not a value" rather than reporting a variant cast.
	switch lowerName {
	case "integer", "float":
		if isJSONBoxed(val) {
			if _, ok := jsonScalarFloat(jsonValueOf(val)); !ok {
				return e.jsonNotAValue(ctx)
			}
		}
	}

	// Perform the type cast
	switch lowerName {
	case "integer":
		return e.castToInteger(val)
	case "float":
		return e.castToFloat(val)
	case "string":
		return e.castToString(val)
	case "boolean":
		return e.castToBoolean(val)
	case "bytebuffer":
		return e.castToByteBuffer(val, argExpr)
	case "variant":
		// Sets stored in Variants use their integer bitmask representation
		// (DWScript: Variant(setA + setB) prints the combined bitmask).
		if setVal, ok := val.(*runtime.SetValue); ok {
			return runtime.BoxVariant(e.castToInteger(setVal))
		}
		// Variant can accept any value - wrap directly
		return runtime.BoxVariant(val)
	default:
		// Check if it's an enum type
		if enumType != nil {
			return e.castToEnum(val, enumType, typeName)
		}
		// Check if it's a named set type
		if setType != nil {
			return e.castToSet(val, setType, typeName)
		}
		// Metaclass ('class of X') cast: a forced reinterpretation of a class
		// reference, e.g. TBaseClass(ClassType). The runtime class is unchanged.
		if classOfTarget {
			if _, ok := val.(ClassMetaValue); ok {
				return val
			}
			return e.newError(argExpr, "cannot cast %s to metaclass '%s'", val.Type(), typeName)
		}
		// Must be a class type (we already checked above)
		return e.castToClassType(val, typeName, argExpr, ctx)
	}
}

// castToByteBuffer converts a value to a ByteBuffer.
//
// A String is read as a DWScript data string, i.e. one byte per UTF-16 code
// unit, keeping only its low byte. An existing ByteBuffer passes through
// unchanged, preserving reference identity.
func (e *Evaluator) castToByteBuffer(val Value, node ast.Node) Value {
	switch source := val.(type) {
	case *runtime.ByteBufferValue:
		return source
	case *runtime.StringValue:
		return runtime.NewByteBufferValueFromBytes(runtime.DataStringToBytes(source.Value))
	}
	if variant, ok := val.(*runtime.VariantValue); ok {
		return e.castToByteBuffer(variant.UnwrapVariant(), node)
	}
	return e.newError(node, "cannot cast %s to ByteBuffer", val.Type())
}

// castToInteger converts a value to Integer
func (e *Evaluator) castToInteger(val Value) Value {
	switch v := val.(type) {
	case *runtime.IntegerValue:
		return v
	case *runtime.FloatValue:
		// DWScript Integer() rounds like Round(): half-to-even (banker's rounding),
		// e.g. Integer(1.5) = 2 and Integer(2.5) = 2 (see fixture casts_base_types).
		return &runtime.IntegerValue{Value: int64(math.RoundToEven(v.Value))}
	case *runtime.BooleanValue:
		if v.Value {
			return &runtime.IntegerValue{Value: 1}
		}
		return &runtime.IntegerValue{Value: 0}
	case *runtime.StringValue:
		// Try to parse string as integer
		var result int64
		_, err := fmt.Sscanf(v.Value, "%d", &result)
		if err != nil {
			return &runtime.ErrorValue{Message: fmt.Sprintf("cannot convert string '%s' to Integer", v.Value)}
		}
		return &runtime.IntegerValue{Value: result}
	case *runtime.EnumValue:
		// Cast enum to its ordinal value
		return &runtime.IntegerValue{Value: int64(v.OrdinalValue)}
	case *runtime.SetValue:
		// Cast a set to its integer bitmask representation: bit N is set when
		// ordinal N is a member of the set.
		var bits int64
		for _, ord := range v.Ordinals() {
			if ord >= 0 && ord < 64 {
				bits |= 1 << uint(ord)
			}
		}
		return &runtime.IntegerValue{Value: bits}
	case *runtime.JSONValue:
		if i, ok := jsonScalarInteger(v.Value); ok {
			return &runtime.IntegerValue{Value: i}
		}
		return &runtime.ErrorValue{Message: "Not a value"}
	}

	// Handle Variant by unwrapping (VariantValue is in interp package, not runtime)
	if runtime.KindOf(val) == runtime.KindVariant {
		if varAccessor, ok := val.(VariantAccessor); ok {
			return e.castToInteger(varAccessor.GetVariantValue())
		}
	}

	return &runtime.ErrorValue{Message: fmt.Sprintf("cannot cast %s to Integer", val.Type())}
}

// castToSet converts an integer bitmask to a set of the given type.
// Each set bit N adds ordinal N to the resulting set. An existing set of the
// same type is returned unchanged.
func (e *Evaluator) castToSet(val Value, setType *types.SetType, typeName string) Value {
	if sv, ok := val.(*runtime.SetValue); ok {
		return sv
	}

	intVal, ok := val.(*runtime.IntegerValue)
	if !ok {
		if runtime.KindOf(val) == runtime.KindVariant {
			if varAccessor, ok := val.(VariantAccessor); ok {
				return e.castToSet(varAccessor.GetVariantValue(), setType, typeName)
			}
		}
		return &runtime.ErrorValue{Message: fmt.Sprintf("cannot cast %s to set %s", val.Type(), typeName)}
	}

	result := runtime.NewSetValue(setType)
	bits := intVal.Value
	for ord := 0; ord < 64; ord++ {
		if bits&(1<<uint(ord)) != 0 {
			result.AddElement(ord)
		}
	}
	return result
}

// castToFloat converts a value to Float
func (e *Evaluator) castToFloat(val Value) Value {
	switch v := val.(type) {
	case *runtime.FloatValue:
		return v
	case *runtime.IntegerValue:
		return &runtime.FloatValue{Value: float64(v.Value)}
	case *runtime.BooleanValue:
		if v.Value {
			return &runtime.FloatValue{Value: 1.0}
		}
		return &runtime.FloatValue{Value: 0.0}
	case *runtime.StringValue:
		// Try to parse string as float
		var result float64
		_, err := fmt.Sscanf(v.Value, "%f", &result)
		if err != nil {
			return &runtime.ErrorValue{Message: fmt.Sprintf("cannot convert string '%s' to Float", v.Value)}
		}
		return &runtime.FloatValue{Value: result}
	case *runtime.EnumValue:
		// Cast enum to its ordinal value as float
		return &runtime.FloatValue{Value: float64(v.OrdinalValue)}
	case *runtime.JSONValue:
		if f, ok := jsonScalarFloat(v.Value); ok {
			return &runtime.FloatValue{Value: f}
		}
		return &runtime.ErrorValue{Message: "Not a value"}
	}

	// Handle Variant by unwrapping (VariantValue is in interp package, not runtime)
	if runtime.KindOf(val) == runtime.KindVariant {
		if varAccessor, ok := val.(VariantAccessor); ok {
			return e.castToFloat(varAccessor.GetVariantValue())
		}
	}

	return &runtime.ErrorValue{Message: fmt.Sprintf("cannot cast %s to Float", val.Type())}
}

// castToString converts a value to String
func (e *Evaluator) castToString(val Value) Value {
	switch v := val.(type) {
	case *runtime.StringValue:
		return v
	case *runtime.IntegerValue:
		return &runtime.StringValue{Value: fmt.Sprintf("%d", v.Value)}
	case *runtime.FloatValue:
		return &runtime.StringValue{Value: dwsfmt.FloatToStr(v.Value)}
	case *runtime.BooleanValue:
		if v.Value {
			return &runtime.StringValue{Value: "True"}
		}
		return &runtime.StringValue{Value: "False"}
	case *runtime.JSONValue:
		return &runtime.StringValue{Value: v.String()}
	}

	// Handle Variant by unwrapping (VariantValue is in interp package, not runtime)
	if runtime.KindOf(val) == runtime.KindVariant {
		if varAccessor, ok := val.(VariantAccessor); ok {
			return e.castToString(varAccessor.GetVariantValue())
		}
	}

	// For other types, use their String() representation
	return &runtime.StringValue{Value: val.String()}
}

// castToBoolean converts a value to Boolean
func (e *Evaluator) castToBoolean(val Value) Value {
	switch v := val.(type) {
	case *runtime.BooleanValue:
		return v
	case *runtime.JSONValue:
		return &runtime.BooleanValue{Value: !v.Value.IsFalsey()}
	case *runtime.IntegerValue:
		return &runtime.BooleanValue{Value: v.Value != 0}
	case *runtime.FloatValue:
		return &runtime.BooleanValue{Value: v.Value != 0.0}
	case *runtime.StringValue:
		// Parse string to boolean (DWScript semantics)
		// Recognized as true: "1", "T", "t", "Y", "y", "yes", "true" (case-insensitive)
		// Everything else is false
		s := strings.TrimSpace(v.Value)
		if s == "" {
			return &runtime.BooleanValue{Value: false}
		}
		// Check single character shortcuts
		if len(s) == 1 {
			switch s[0] {
			case '1', 'T', 't', 'Y', 'y':
				return &runtime.BooleanValue{Value: true}
			}
			return &runtime.BooleanValue{Value: false}
		}
		// Check multi-character strings (case-insensitive)
		if pkgident.Equal(s, "yes") || pkgident.Equal(s, "true") {
			return &runtime.BooleanValue{Value: true}
		}
		return &runtime.BooleanValue{Value: false}
	}

	// Handle Variant by unwrapping (VariantValue is in interp package, not runtime)
	if runtime.KindOf(val) == runtime.KindVariant {
		if varAccessor, ok := val.(VariantAccessor); ok {
			return e.castToBoolean(varAccessor.GetVariantValue())
		}
	}

	return &runtime.ErrorValue{Message: fmt.Sprintf("cannot cast %s to Boolean", val.Type())}
}

// castToEnum casts a value to an enum type.
// Supports Integer → Enum and Enum → Enum (same type) casting.
func (e *Evaluator) castToEnum(val Value, targetEnum *types.EnumType, typeName string) Value {
	switch v := val.(type) {
	case *runtime.IntegerValue:
		ordinal := int(v.Value)
		return runtime.NewEnumValue(typeName, targetEnum, ordinal)

	case *runtime.FloatValue:
		// A Float source is truncated to its ordinal. The result is deliberately
		// not bounds-checked: DWScript lets an out-of-range ordinal exist and
		// simply reports False for any set membership test on it.
		return runtime.NewEnumValue(typeName, targetEnum, int(v.Value))

	case *runtime.EnumValue:
		// Enum → Enum: Only allow identity cast (same type)
		if pkgident.Equal(v.TypeName, typeName) {
			return v
		}
		return &runtime.ErrorValue{Message: fmt.Sprintf("cannot cast enum %s to %s: incompatible enum types", v.TypeName, typeName)}
	}

	// Handle Variant by unwrapping (VariantValue is in interp package, not runtime)
	if runtime.KindOf(val) == runtime.KindVariant {
		if varAccessor, ok := val.(VariantAccessor); ok {
			return e.castToEnum(varAccessor.GetVariantValue(), targetEnum, typeName)
		}
	}

	return &runtime.ErrorValue{Message: fmt.Sprintf("cannot cast %s to enum %s", val.Type(), typeName)}
}

// builtinDefault handles the Default() built-in function which expects an unevaluated type identifier.
// Default(Integer) should pass "Integer" as a string, not evaluate it as a variable.
// Returns the default/zero value for the specified type, or nil if not a valid type.
func (e *Evaluator) builtinDefault(args []ast.Expression) Value {
	// Check argument count
	if len(args) != 1 {
		return &runtime.ErrorValue{Message: "Default() expects exactly one argument"}
	}

	// The argument should be a type identifier (not evaluated)
	ident, ok := args[0].(*ast.Identifier)
	if !ok {
		return &runtime.ErrorValue{Message: "Default() expects a type name as argument"}
	}

	typeName := ident.Value
	lowerName := pkgident.Normalize(typeName)

	// Return default values based on type name
	switch lowerName {
	case "integer", "int64", "byte", "word", "cardinal", "smallint", "shortint", "longword":
		return &runtime.IntegerValue{Value: 0}
	case "float", "double", "single", "extended", "currency":
		return &runtime.FloatValue{Value: 0.0}
	case "string", "unicodestring", "ansistring":
		return &runtime.StringValue{Value: ""}
	case "boolean":
		return &runtime.BooleanValue{Value: false}
	case "variant":
		return &runtime.NilValue{}
	default:
		// For class types, records, enums, and other reference/complex types, return nil
		// Check if it's a valid type by looking it up
		// For now, return nil (which represents the default value for reference types)
		return &runtime.NilValue{}
	}
}

// VariantAccessor provides access to variant values
type VariantAccessor interface {
	GetVariantValue() Value
}

// castToClassType performs class type casting for TypeName(expr) expressions.
//
// Handles:
// 1. Variant unwrapping
// 2. TypeCastValue unwrapping (successive casts)
// 3. nil → wrap in TypeCastValue with static type
// 4. Object validation via hierarchy check
// 5. ALWAYS creates TypeCastValue wrapper for successful casts
//
// Raises exceptions (not errors) for invalid casts.
func (e *Evaluator) castToClassType(val Value, className string, node ast.Node, ctx *ExecutionContext) Value {
	// Unwrap variant if needed
	if variantVal, ok := val.(VariantAccessor); ok {
		val = variantVal.GetVariantValue()
	}

	// Unwrap TypeCastValue if needed (for successive casts like TBase(obj1) then TObject(obj2))
	// This preserves support for successive type casts: obj := TObject(child); TBase(obj)
	if typeCast, ok := val.(TypeCastAccessor); ok {
		val = typeCast.GetWrappedValue()
	}

	// Handle nil - wrap it with the static type for proper class variable access
	if _, isNil := val.(*runtime.NilValue); isNil {
		// Wrap nil in TypeCastValue to preserve static type information
		// This allows TBase(nilChild).ClassVar to access TBase's class variable
		wrapper := e.createTypeCastValue(className, val)
		if wrapper == nil {
			return e.newError(node, "class '%s' not found", className)
		}
		return wrapper
	}

	// Check if value is an object - inline type assertion (was e.adapter.GetObjectInstanceFromValue)
	if _, ok := val.(ObjectValue); !ok {
		return e.newError(node, "cannot cast %s to %s: not an object", val.Type(), className)
	}

	// Get the object's class metadata
	objClassMeta := e.getClassMetadataFromValue(val)
	if objClassMeta == nil {
		return e.newError(node, "cannot extract class metadata from object")
	}

	// Get the target class info from TypeSystem
	targetClassInfo := e.typeSystem.LookupClass(className)
	if targetClassInfo == nil {
		return e.newError(node, "class '%s' not found", className)
	}

	targetClassMeta := targetClassInfo.GetMetadata()
	if targetClassMeta == nil {
		return e.newError(node, "could not extract class metadata for '%s'", className)
	}

	// Check if the object's class is compatible with the target class
	// The object must be an instance of the target class or a derived class
	if !e.isClassHierarchyCompatible(objClassMeta, targetClassMeta) {
		// Cast failed - raise exception
		message := fmt.Sprintf("Cannot cast instance of type \"%s\" to class \"%s\"",
			objClassMeta.Name, className)
		e.raiseTypeCastException(message, node, ctx)
		return nil
	}

	// Cast is valid - return a TypeCastValue that preserves the static type
	// This is crucial for class variable access: TBase(child).ClassVar should access TBase's class variable
	// We already have targetClassInfo from the lookup above; use it directly.
	classInfoIface, ok := targetClassInfo.(runtime.IClassInfo)
	if !ok {
		return e.newError(node, "class '%s' has invalid type for type cast", className)
	}
	return &interp_TypeCastValue{Object: val, StaticType: classInfoIface}
}

// raiseTypeCastException raises an exception for invalid type casts.
// Self-contained: no longer delegates to ExceptionManager.
func (e *Evaluator) raiseTypeCastException(message string, node ast.Node, ctx *ExecutionContext) {
	if ctx == nil {
		return // No context available, cannot raise exception
	}

	// Get position from node
	pos := node.Pos()
	if asExpr, ok := node.(*ast.AsExpression); ok {
		pos = asExpr.Token.Pos
	}
	fullMessage := fmt.Sprintf("%s [line: %d, column: %d]", genericname.Display(runtime.FormatDWScriptExceptionMessage(message)), pos.Line, pos.Column)

	// Look up Exception class
	excClass := e.typeSystem.LookupClass("Exception")

	// Get metadata and create instance
	var metadata *runtime.ClassMetadata
	var instance *runtime.ObjectInstance
	if excClass != nil {
		if classInfo, ok := excClass.(runtime.IClassInfo); ok {
			metadata = classInfo.GetMetadata()
			instance = runtime.NewObjectInstance(classInfo)
			instance.SetField("Message", &runtime.StringValue{Value: fullMessage})
		}
	}

	// Create and set exception
	exc := runtime.NewException(metadata, instance, fullMessage, &pos, ctx.CallStack())
	ctx.SetException(exc)
}
