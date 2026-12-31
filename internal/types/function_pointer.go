package types

import (
	"slices"
	"strings"
)

// FunctionPointerType represents a function or procedure pointer type in DWScript.
// Function pointers can be stored in variables, passed as parameters, and called indirectly.
//
// Examples:
//   - type TComparator = function(a, b: Integer): Integer;
//   - type TCallback = procedure(msg: String);
type FunctionPointerType struct {
	// Name and routine-kind flags retain declaration identity for diagnostics.
	// They do not affect structural signature compatibility.
	Name string
	// ReturnTypeName preserves the declared result name when the resolved type is specialized.
	ReturnTypeName string
	IsClassMethod  bool
	IsConstructor  bool
	IsDestructor   bool
	// ParamNames preserves the declared spelling for diagnostics only.
	ParamNames []string
	// Parameter modifiers are parallel to Parameters; omitted entries mean false.
	VarParams   []bool
	ConstParams []bool
	LazyParams  []bool
	ReturnType  Type
	Parameters  []Type
	// DefaultValues holds checked defaults in parameter order, like
	// FunctionType. A stored pointer's own declaration supplies omissions.
	DefaultValues []any

	// Overloaded marks an address whose signature still needs to be selected
	// by a typed delegate context. Each accepted arity denotes a distinct
	// prefix of Parameters.
	Overloaded bool

	// MinArgs overrides the required count computed from DefaultValues.
	// It is non-zero only for pointers to builtins that declare optional
	// parameters, such as @IntToHex, where both IntToHex(5) and
	// IntToHex(5, 1) are valid through the pointer.
	MinArgs int

	// AllowedArgCounts lists the only valid arities of a pointer to a builtin
	// with disjoint overload arities, such as @Trim (1 or 3) or @RandG (0 or
	// 2). When empty, every count from RequiredParamCount to the full
	// parameter list is valid.
	AllowedArgCounts []int
}

// NewFunctionPointerType creates a new function pointer type with the given parameters and return type.
func NewFunctionPointerType(params []Type, returnType Type) *FunctionPointerType {
	return &FunctionPointerType{
		Parameters: params,
		ReturnType: returnType,
	}
}

// FunctionPointerFromFunctionType preserves the declared routine signature when
// a function or method is used as a pointer. A VOID result denotes a procedure.
func FunctionPointerFromFunctionType(ft *FunctionType) *FunctionPointerType {
	if ft == nil {
		return nil
	}
	ret := ft.ReturnType
	if ret != nil && ret.TypeKind() == "VOID" {
		ret = nil
	}
	return &FunctionPointerType{
		Name: ft.Name, ReturnTypeName: ft.ReturnTypeName, IsClassMethod: ft.IsClassMethod,
		IsConstructor: ft.IsConstructor, IsDestructor: ft.IsDestructor,
		Parameters: ft.Parameters, ParamNames: slices.Clone(ft.ParamNames), ReturnType: ret,
		VarParams: slices.Clone(ft.VarParams), ConstParams: slices.Clone(ft.ConstParams),
		LazyParams: slices.Clone(ft.LazyParams), DefaultValues: slices.Clone(ft.DefaultValues),
	}
}

// NewProcedurePointerType creates a new procedure pointer type (no return value).
func NewProcedurePointerType(params []Type) *FunctionPointerType {
	return &FunctionPointerType{
		Parameters: params,
		ReturnType: nil,
	}
}

// RequiredParamCount returns how many arguments a call through this pointer
// must supply. Parameters beyond it are optional.
func (f *FunctionPointerType) RequiredParamCount() int {
	if len(f.AllowedArgCounts) > 0 {
		return slices.Min(f.AllowedArgCounts)
	}
	if f.MinArgs > 0 && f.MinArgs <= len(f.Parameters) {
		return f.MinArgs
	}
	n := len(f.Parameters)
	for n > 0 && n <= len(f.DefaultValues) && f.DefaultValues[n-1] != nil {
		n--
	}
	return n
}

// AcceptsArgCount reports whether a call through this pointer may supply n
// arguments.
func (f *FunctionPointerType) AcceptsArgCount(n int) bool {
	if len(f.AllowedArgCounts) > 0 {
		return slices.Contains(f.AllowedArgCounts, n)
	}
	return n >= f.RequiredParamCount() && n <= len(f.Parameters)
}

// TypeKind returns the type kind identifier for function pointers.
func (f *FunctionPointerType) TypeKind() string {
	return "FUNCTION_POINTER"
}

// String returns a string representation of the function pointer type.
// Examples:
//   - "function(Integer, String): Boolean"
//   - "procedure(Integer)"
//   - "function(): Integer"
//   - "procedure()"
func (f *FunctionPointerType) String() string {
	var sb strings.Builder

	// Write function or procedure keyword
	if f.IsProcedure() {
		sb.WriteString("procedure")
	} else {
		sb.WriteString("function")
	}

	// Write parameters
	sb.WriteRune('(')
	for i, param := range f.Parameters {
		if i > 0 {
			sb.WriteString(", ")
		}
		sb.WriteString(param.String())
	}
	sb.WriteRune(')')

	// Write return type for functions
	if f.IsFunction() {
		sb.WriteString(": ")
		sb.WriteString(f.ReturnType.String())
	}

	return sb.String()
}

// Equals checks if two function pointer types are identical.
// Two function pointer types are equal if parameter types, passing modifiers, and return types match.
func (f *FunctionPointerType) Equals(other Type) bool {
	// Resolve type aliases
	other = GetUnderlyingType(other)

	// Check if the other type is a function pointer
	otherFunc, ok := other.(*FunctionPointerType)
	if !ok {
		return false
	}

	// Check parameter count (nil and empty slice are equivalent)
	if len(f.Parameters) != len(otherFunc.Parameters) {
		return false
	}

	// Check each parameter type
	for i := range f.Parameters {
		if !f.Parameters[i].Equals(otherFunc.Parameters[i]) ||
			parameterModifier(f.VarParams, i) != parameterModifier(otherFunc.VarParams, i) ||
			parameterModifier(f.ConstParams, i) != parameterModifier(otherFunc.ConstParams, i) ||
			parameterModifier(f.LazyParams, i) != parameterModifier(otherFunc.LazyParams, i) {
			return false
		}
	}

	// Check return type (nil-safe comparison)
	if f.ReturnType == nil && otherFunc.ReturnType == nil {
		return true
	}
	if f.ReturnType == nil || otherFunc.ReturnType == nil {
		return false
	}
	return f.ReturnType.Equals(otherFunc.ReturnType)
}

func parameterModifier(modifiers []bool, index int) bool {
	return index < len(modifiers) && modifiers[index]
}

// IsProcedure returns true if this is a procedure pointer (no return type).
func (f *FunctionPointerType) IsProcedure() bool {
	return f.ReturnType == nil
}

// IsFunction returns true if this is a function pointer (has a return type).
func (f *FunctionPointerType) IsFunction() bool {
	return f.ReturnType != nil
}

// IsCompatibleWith checks if this function pointer type is compatible with another type.
// Function pointers are compatible if their signatures match exactly.
// Function pointers CANNOT be assigned to method pointers (methods need object context).
func (f *FunctionPointerType) IsCompatibleWith(other Type) bool {
	// Resolve type aliases
	other = GetUnderlyingType(other)

	// Check if the other type is a function pointer
	if otherFunc, ok := other.(*FunctionPointerType); ok {
		return f.Equals(otherFunc)
	}

	// Function pointers cannot be assigned to method pointers
	// (method pointers need an object instance, regular functions don't have one)
	return false
}

// IsPointerType reports whether t (after alias resolution) is a function or
// method pointer type.
func IsPointerType(t Type) bool {
	switch GetUnderlyingType(t).(type) {
	case *FunctionPointerType, *MethodPointerType:
		return true
	default:
		return false
	}
}

// PointerCompatible reports whether a value of function/method pointer type
// `from` may be used where pointer type `to` is expected.
//
// bothPointers is false when either operand is not a pointer type, letting
// callers fall through to their remaining rules instead of treating the pair as
// an incompatible pointer match. When both are pointers the decision is
// delegated to the pointer types' own IsCompatibleWith, which encodes the
// asymmetry: a method pointer satisfies a plain function-pointer slot, but a
// plain function pointer never satisfies a method-pointer slot (a method needs
// an object context).
func PointerCompatible(from, to Type) (compatible, bothPointers bool) {
	from = GetUnderlyingType(from)
	to = GetUnderlyingType(to)

	if !IsPointerType(from) || !IsPointerType(to) {
		return false, false
	}

	switch fromPtr := from.(type) {
	case *MethodPointerType:
		return fromPtr.IsCompatibleWith(to), true
	case *FunctionPointerType:
		return fromPtr.IsCompatibleWith(to), true
	}
	return false, false
}

// MethodPointerType represents a method pointer type (procedure/function of object).
// Method pointers bind both a method and an object instance.
//
// Examples:
//   - type TNotifyEvent = procedure(Sender: TObject) of object;
//   - type TCompareFunc = function(a, b: Integer): Integer of object;
type MethodPointerType struct {
	FunctionPointerType      // Embedded function pointer type
	OfObject            bool // Always true for method pointers
}

// NewMethodPointerType creates a new method pointer type with the given parameters and return type.
func NewMethodPointerType(params []Type, returnType Type) *MethodPointerType {
	return &MethodPointerType{
		FunctionPointerType: FunctionPointerType{
			Parameters: params,
			ReturnType: returnType,
		},
		OfObject: true,
	}
}

// TypeKind returns the type kind identifier for method pointers.
func (m *MethodPointerType) TypeKind() string {
	return "METHOD_POINTER"
}

// String returns a string representation of the method pointer type.
// Examples:
//   - "function(Integer, String): Boolean of object"
//   - "procedure(Integer) of object"
func (m *MethodPointerType) String() string {
	return m.FunctionPointerType.String() + " of object"
}

// Equals checks if two method pointer types are identical.
// Two method pointer types are equal if they have the same parameter types and return type.
// Method pointers are NOT equal to function pointers, even if their signatures match.
func (m *MethodPointerType) Equals(other Type) bool {
	// Resolve type aliases
	other = GetUnderlyingType(other)

	// Check if the other type is a method pointer
	otherMethod, ok := other.(*MethodPointerType)
	if !ok {
		return false
	}

	// Compare the underlying function signatures
	return m.FunctionPointerType.Equals(&otherMethod.FunctionPointerType)
}

// IsCompatibleWith checks if this method pointer type is compatible with another type.
// Method pointers are compatible with:
//   - Other method pointers with matching signatures
//   - Function pointers with matching signatures (method can be used as function)
func (m *MethodPointerType) IsCompatibleWith(other Type) bool {
	// Resolve type aliases
	other = GetUnderlyingType(other)

	// Check if the other type is a method pointer
	if otherMethod, ok := other.(*MethodPointerType); ok {
		return m.Equals(otherMethod)
	}

	// Check if the other type is a function pointer
	// Method pointers can be assigned to function pointers if signatures match
	if otherFunc, ok := other.(*FunctionPointerType); ok {
		return m.FunctionPointerType.Equals(otherFunc)
	}

	return false
}
