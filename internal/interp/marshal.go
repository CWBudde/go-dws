package interp

import (
	"errors"
	"fmt"
	"reflect"

	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/internal/types"
)

// ErrIntegerOverflow identifies a script Integer outside the requested Go type's range.
var ErrIntegerOverflow = errors.New("integer out of range")

// MarshalToGo converts a DWScript Value to a Go value of the target type.
// This function handles the conversion from DWScript runtime values to Go native types
// for use in FFI (Foreign Function Interface) calls.
//
// Supported conversions:
//   - INTEGER → int64, int, int32, int16, int8
//   - FLOAT → float64, float32
//   - STRING → string
//   - BOOLEAN → bool
//   - ARRAY → []T (Go slices)
//   - RECORD → map[string]T (Go maps with string keys)
//   - FUNCTION POINTER → func(...)
//
// The interp parameter is optional and only required for function pointer marshaling.
// Pass nil if callbacks are not needed.
func MarshalToGo(dwsValue Value, targetType reflect.Type, interp *Interpreter) (any, error) {
	switch targetType.Kind() {
	case reflect.Struct:
		return interp.marshalObject(dwsValue, targetType)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		goVal, err := GoInt(dwsValue)
		if err != nil {
			return nil, fmt.Errorf("expected Integer, got %s", dwsValue.Type())
		}
		if targetType.OverflowInt(goVal) {
			return nil, fmt.Errorf("%w: %d does not fit %s", ErrIntegerOverflow, goVal, targetType)
		}
		return reflect.ValueOf(goVal).Convert(targetType).Interface(), nil

	case reflect.Float32, reflect.Float64:
		goVal, err := GoFloat(dwsValue)
		if err != nil {
			return nil, fmt.Errorf("expected Float, got %s", dwsValue.Type())
		}
		return reflect.ValueOf(goVal).Convert(targetType).Interface(), nil

	case reflect.String:
		goVal, err := GoString(dwsValue)
		if err != nil {
			return nil, fmt.Errorf("expected String, got %s", dwsValue.Type())
		}
		return reflect.ValueOf(goVal).Convert(targetType).Interface(), nil

	case reflect.Bool:
		goVal, err := GoBool(dwsValue)
		if err != nil {
			return nil, fmt.Errorf("expected Boolean, got %s", dwsValue.Type())
		}
		return reflect.ValueOf(goVal).Convert(targetType).Interface(), nil

	case reflect.Slice:
		// Convert DWScript array to Go slice
		if runtime.KindOf(dwsValue) != runtime.KindArray {
			return nil, fmt.Errorf("expected ARRAY, got %s", dwsValue.Type())
		}
		arrayVal, ok := dwsValue.(*ArrayValue)
		if !ok {
			return nil, fmt.Errorf("expected ArrayValue, got %T", dwsValue)
		}

		// Create a slice of the target element type
		elemType := targetType.Elem()
		goSlice := reflect.MakeSlice(targetType, len(arrayVal.Elements), len(arrayVal.Elements))

		// Convert each element
		for i, elem := range arrayVal.Elements {
			goElem, err := MarshalToGo(elem, elemType, interp)
			if err != nil {
				return nil, fmt.Errorf("array element %d: %w", i, err)
			}
			goSlice.Index(i).Set(reflect.ValueOf(goElem))
		}

		return goSlice.Interface(), nil

	case reflect.Map:
		return marshalRecordToGo(dwsValue, targetType, interp)

	case reflect.Pointer:
		// Handle pointer parameters (var parameters)
		// For pointer types, we need to:
		// 1. Get the underlying value from the DWScript variable
		// 2. Marshal it to the pointed-to type
		// 3. Create a Go pointer to that value
		// 4. The pointer will be passed to the Go function, which can modify it
		// 5. After the call, we'll unmarshal the modified value back (handled in Call())

		// Get the pointed-to type
		elemType := targetType.Elem()

		// Marshal the DWScript value to the pointed-to type
		elemValue, err := MarshalToGo(dwsValue, elemType, interp)
		if err != nil {
			return nil, fmt.Errorf("pointer element: %w", err)
		}

		// Create a pointer to the marshaled value
		ptrValue := reflect.New(elemType)
		ptrValue.Elem().Set(reflect.ValueOf(elemValue))

		return ptrValue.Convert(targetType).Interface(), nil

	case reflect.Func:
		// Marshal DWScript function pointers to Go callbacks
		// Check if DWScript value is a function pointer
		funcPtr, ok := dwsValue.(*FunctionPointerValue)
		if !ok {
			return nil, fmt.Errorf("expected function pointer, got %s", dwsValue.Type())
		}

		// Require interpreter for callbacks
		if interp == nil {
			return nil, fmt.Errorf("interpreter required for function pointer marshaling")
		}

		// The host can invoke the callback until it returns, even after a
		// script clears the variable or array element that supplied it.
		interp.ctx.HoldTemporary(funcPtr)

		// Create Go wrapper function using reflection
		// The wrapper will capture the interpreter context and call back into DWScript
		goWrapper := createGoFunctionWrapper(funcPtr, targetType, interp)
		return goWrapper, nil

	default:
		return nil, fmt.Errorf("unsupported target type: %s", targetType)
	}
}

func marshalRecordToGo(dwsValue Value, targetType reflect.Type, interp *Interpreter) (any, error) {
	// Convert DWScript record to Go map[string]T
	if targetType.Key().Kind() != reflect.String {
		return nil, fmt.Errorf("only map[string]T is supported")
	}

	dwsValue = unwrapVariant(dwsValue)
	if runtime.KindOf(dwsValue) != runtime.KindRecord {
		return nil, fmt.Errorf("expected RECORD, got %s", dwsValue.Type())
	}
	recordVal, ok := dwsValue.(*RecordValue)
	if !ok {
		return nil, fmt.Errorf("expected RecordValue, got %T", dwsValue)
	}

	// Create a map of the target type
	elemType := targetType.Elem()
	goMap := reflect.MakeMapWithSize(targetType, len(recordVal.Fields))
	var path map[Value]bool
	if elemType.Kind() == reflect.Interface && elemType.NumMethod() == 0 {
		path = map[Value]bool{recordVal: true}
	}
	for key, fieldVal := range recordVal.Fields {
		var goElem any
		var err error
		if path != nil {
			goElem, err = marshalDynamicValue(fieldVal, path)
		} else {
			goElem, err = MarshalToGo(fieldVal, elemType, interp)
		}
		if err != nil {
			return nil, fmt.Errorf("record field %s: %w", key, err)
		}
		elem := reflect.ValueOf(goElem)
		if !elem.IsValid() {
			// A zero reflect.Value deletes a key. Preserve nil map entries.
			elem = reflect.Zero(elemType)
		}
		goMap.SetMapIndex(reflect.ValueOf(key).Convert(targetType.Key()), elem)
	}

	return goMap.Interface(), nil
}

// marshalDynamicValue converts a map[string]any field using the actual
// script value, recursively retaining mixed arrays and nested records.
func marshalDynamicValue(val Value, path map[Value]bool) (any, error) {
	val = unwrapVariant(val)
	switch val.(type) {
	case *ArrayValue, *RecordValue:
		if path[val] {
			return nil, fmt.Errorf("cycle in dynamic DWScript value")
		}
		path[val] = true
		defer delete(path, val)
	}
	switch v := val.(type) {
	case *IntegerValue:
		return v.Value, nil
	case *FloatValue:
		return v.Value, nil
	case *StringValue:
		return v.Value, nil
	case *BooleanValue:
		return v.Value, nil
	case nil, *NilValue, *NullValue, *UnassignedValue:
		return nil, nil
	case *ArrayValue:
		result := make([]any, len(v.Elements))
		for i, elem := range v.Elements {
			goElem, err := marshalDynamicValue(elem, path)
			if err != nil {
				return nil, fmt.Errorf("array element %d: %w", i, err)
			}
			result[i] = goElem
		}
		return result, nil
	case *RecordValue:
		result := make(map[string]any, len(v.Fields))
		for key, fieldVal := range v.Fields {
			goField, err := marshalDynamicValue(fieldVal, path)
			if err != nil {
				return nil, fmt.Errorf("record field %s: %w", key, err)
			}
			result[key] = goField
		}
		return result, nil
	default:
		return nil, fmt.Errorf("unsupported DWScript type for dynamic map: %s", val.Type())
	}
}

// GoScalarType maps a supported Go scalar kind to its script type.
// Registration and returned slices must agree even when a slice is empty.
func GoScalarType(kind reflect.Kind) types.Type {
	switch kind {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return types.INTEGER
	case reflect.Float32, reflect.Float64:
		return types.FLOAT
	case reflect.String:
		return types.STRING
	case reflect.Bool:
		return types.BOOLEAN
	default:
		return nil
	}
}

// MarshalToDWS converts a Go value to a DWScript Value.
// This function handles the conversion from Go native types to DWScript runtime values
// for use in FFI (Foreign Function Interface) return values.
//
// Supported conversions:
//   - int64, int, int32, int16, int8 → INTEGER
//   - float64, float32 → FLOAT
//   - string → STRING
//   - bool → BOOLEAN
//   - []T → ARRAY
//   - map[string]T → RECORD
//   - nil → NIL
func MarshalToDWS(goValue any) (Value, error) {
	return marshalToDWS(goValue, make(map[goContainer]bool))
}

// Overlapping slices may start at the same address with different lengths.
type goContainer struct {
	typ     reflect.Type
	pointer uintptr
	length  int
}

func marshalToDWS(goValue any, path map[goContainer]bool) (Value, error) {
	// Handle nil
	if goValue == nil {
		return NewNilValue(), nil
	}

	// Use reflection to handle more complex types
	v := reflect.ValueOf(goValue)
	if v.Kind() == reflect.Map || v.Kind() == reflect.Slice {
		key := goContainer{v.Type(), v.Pointer(), v.Len()}
		if path[key] {
			return nil, fmt.Errorf("cycle in Go value of type %s", v.Type())
		}
		path[key] = true
		defer delete(path, key)
	}

	switch v.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return NewIntegerValue(v.Int()), nil

	case reflect.Float32, reflect.Float64:
		return NewFloatValue(v.Float()), nil

	case reflect.String:
		return NewStringValue(v.String()), nil

	case reflect.Bool:
		return NewBooleanValue(v.Bool()), nil

	case reflect.Slice:
		return marshalSliceToDWS(v, path)
	case reflect.Map:
		return marshalMapToDWS(v, path)
	default:
		return nil, fmt.Errorf("unsupported Go return type: %T", goValue)
	}
}

func marshalSliceToDWS(v reflect.Value, path map[goContainer]bool) (Value, error) {
	// Convert Go slice to DWScript array
	elements := make([]Value, v.Len())
	for i := 0; i < v.Len(); i++ {
		elem, err := marshalToDWS(v.Index(i).Interface(), path)
		if err != nil {
			return nil, fmt.Errorf("slice element %d: %w", i, err)
		}
		elements[i] = elem
	}

	elemType := goElementType(v.Type().Elem(), map[reflect.Type]bool{v.Type(): true})
	return &ArrayValue{ArrayType: types.NewDynamicArrayType(elemType), Elements: elements}, nil
}

// goElementType preserves the declared shape for SetLength, even when the
// returned slice is empty. A dynamic map can contain mixed or recursively
// declared slices, so stop at a Variant for unknown or repeated types.
func goElementType(t reflect.Type, path map[reflect.Type]bool) types.Type {
	if scalar := GoScalarType(t.Kind()); scalar != nil {
		return scalar
	}
	if path[t] {
		return types.VARIANT
	}
	path[t] = true
	defer delete(path, t)
	switch t.Kind() {
	case reflect.Slice:
		return types.NewDynamicArrayType(goElementType(t.Elem(), path))
	case reflect.Map:
		if t.Key().Kind() == reflect.String {
			return &types.RecordType{MapElement: goElementType(t.Elem(), path)}
		}
	}
	return types.VARIANT
}

func marshalMapToDWS(v reflect.Value, path map[goContainer]bool) (Value, error) {
	// Convert Go map[string]T to DWScript record
	if v.Type().Key().Kind() != reflect.String {
		return nil, fmt.Errorf("only map[string]T is supported for marshaling")
	}

	fields := make(map[string]Value)
	for _, key := range v.MapKeys() {
		keyStr := key.String()
		val, err := marshalToDWS(v.MapIndex(key).Interface(), path)
		if err != nil {
			return nil, fmt.Errorf("map field %s: %w", keyStr, err)
		}
		fields[keyStr] = val
	}

	return &RecordValue{
		RecordType: nil, // Anonymous record
		Fields:     fields,
	}, nil
}

// UnmarshalFromGoPtr reads a value from a Go pointer and converts it back to DWScript.
//
// This function takes a Go pointer (reflect.Value) that was passed to a Go function
// as a var parameter, reads the (potentially modified) value it points to, and converts
// it back to a DWScript Value.
//
// Example:
//
//	func Increment(x *int64) { *x++ }
//	// After calling Increment, we use UnmarshalFromGoPtr to get the modified value
func UnmarshalFromGoPtr(ptrValue reflect.Value) (Value, error) {
	if ptrValue.Kind() != reflect.Pointer {
		return nil, fmt.Errorf("expected pointer, got %s", ptrValue.Kind())
	}

	// Dereference the pointer to get the actual value
	elemValue := ptrValue.Elem()

	// Convert the dereferenced value to DWScript
	return MarshalToDWS(elemValue.Interface())
}
