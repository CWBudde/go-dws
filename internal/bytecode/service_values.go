package bytecode

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/cwbudde/go-dws/internal/backend/compiled/rt"
	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/internal/jsonvalue"
)

// The registry deals in runtime.Value. Compiled array projections, typed
// callbacks, enum operations and assertions are lowered separately.
func (s *services) SetArrayLength(v runtime.Value, n int) error {
	a, ok := v.(*runtime.ArrayValue)
	if !ok || a.ArrayType == nil || !a.ArrayType.IsDynamic() || n < 0 || int64(n) > rt.MaxElements {
		return errors.New("invalid dynamic array resize")
	}
	a.Resize(n, nil)
	return nil
}
func (s *services) ArrayCopy(v runtime.Value) runtime.Value {
	if a, ok := v.(*runtime.ArrayValue); ok {
		return runtime.ArrayHelperCopy(a)
	}
	return s.NewError("ArrayCopy() expects array")
}
func (s *services) ArrayReverse(v runtime.Value) runtime.Value {
	if a, ok := v.(*runtime.ArrayValue); ok {
		return runtime.ArrayHelperReverse(a)
	}
	return s.NewError("ArrayReverse() expects array")
}
func (s *services) ArraySort(v runtime.Value) runtime.Value {
	if a, ok := v.(*runtime.ArrayValue); ok {
		return runtime.ArrayHelperSort(a)
	}
	return s.NewError("ArraySort() expects array")
}
func (s *services) GetLowBound(v runtime.Value) (runtime.Value, error) {
	switch x := v.(type) {
	case *runtime.StringValue:
		return literal(int64(1)), nil
	case *runtime.ArrayValue:
		return literal(int64(x.LowBound())), nil
	}
	return nil, fmt.Errorf("no low bound for %T", v)
}
func (s *services) GetHighBound(v runtime.Value) (runtime.Value, error) {
	switch x := v.(type) {
	case *runtime.StringValue:
		return literal(int64(utf8.RuneCountInString(x.Value))), nil
	case *runtime.ArrayValue:
		return literal(int64(x.LowBound()) + int64(len(x.Elements)) - 1), nil
	}
	return nil, fmt.Errorf("no high bound for %T", v)
}
func (s *services) GetEnumOrdinal(v runtime.Value) (int64, bool) {
	e, ok := v.(*runtime.EnumValue)
	if !ok {
		return 0, false
	}
	return e.OrdinalValue, true
}
func (s *services) GetEnumMetadata(string) runtime.Value                      { return nil }
func (s *services) GetEnumSuccessor(v runtime.Value) (runtime.Value, error)   { return enumStep(v, 1) }
func (s *services) GetEnumPredecessor(v runtime.Value) (runtime.Value, error) { return enumStep(v, -1) }
func enumStep(v runtime.Value, step int) (runtime.Value, error) {
	e, ok := v.(*runtime.EnumValue)
	if !ok {
		return nil, fmt.Errorf("expected enum, got %T", v)
	}
	i, err := runtime.EnumValueIndex(e, e.EnumType)
	if err != nil {
		return nil, err
	}
	return runtime.EnumValueAtIndex(e.TypeName, e.EnumType, i+step)
}
func (s *services) EvalFunctionPointer(runtime.Value, []runtime.Value) runtime.Value {
	return s.NewError("function pointer calls require a compiled invocation")
}

func (s *services) GetCallStackString() string       { return "" }
func (s *services) GetCallStackArray() runtime.Value { return s.CreateStringArray(nil) }

func (s *services) ParseJSONString(text string) (runtime.Value, error) {
	v, err := jsonvalue.Parse(text)
	if err != nil {
		return nil, err
	}
	return runtime.BoxVariantWithJSON(v), nil
}
func (s *services) ValueToJSON(v runtime.Value, formatted bool) (string, error) {
	return s.ValueToJSONWithIndent(v, formatted, 2)
}
func (s *services) ValueToJSONWithIndent(v runtime.Value, formatted bool, indent int) (string, error) {
	j := runtime.ValueToJSONValue(v)
	if !formatted {
		data, err := json.Marshal(j)
		return string(data), err
	}
	if indent < 0 || indent > 1024 {
		return "", errors.New("invalid JSON indentation")
	}
	data, err := json.MarshalIndent(j, "", strings.Repeat(" ", indent))
	return string(data), err
}
func (s *services) JSONHasField(v runtime.Value, name string) bool {
	field := runtime.ValueToJSONValue(v).ObjectGet(name)
	return field != nil && field.Kind() != jsonvalue.KindUndefined
}
func (s *services) JSONGetKeys(v runtime.Value) []string {
	return runtime.ValueToJSONValue(v).ObjectKeys()
}
func (s *services) JSONGetValues(v runtime.Value) []runtime.Value {
	j := runtime.ValueToJSONValue(v)
	var values []runtime.Value
	for _, key := range j.ObjectKeys() {
		values = append(values, runtime.JSONValueToValue(j.ObjectGet(key)))
	}
	for _, child := range j.ArrayElements() {
		values = append(values, runtime.JSONValueToValue(child))
	}
	return values
}
func (s *services) JSONGetLength(v runtime.Value) int {
	j := runtime.ValueToJSONValue(v)
	if j.Kind() == jsonvalue.KindArray {
		return j.ArrayLen()
	}
	return len(j.ObjectKeys())
}
func (s *services) GetJSONVarType(v runtime.Value) (int64, bool) {
	j, ok := v.(*runtime.JSONValue)
	if !ok || j.Value == nil {
		return 0, false
	}
	return runtime.JSONKindToVarType(j.Value.Kind()), true
}
