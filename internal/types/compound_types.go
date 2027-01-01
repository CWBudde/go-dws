package types

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/cwbudde/go-dws/pkg/ident"
)

// ============================================================================
// ArrayType
// ============================================================================

// ArrayType represents an array type.
// DWScript supports both static arrays (with bounds) and dynamic arrays.
// Examples:
//   - array[1..10] of Integer (static, with bounds)
//   - array of String (dynamic, no bounds)
type ArrayType struct {
	ElementType Type // Type of elements in the array
	IndexType   Type // Declared ordinal index type for static ordinal-indexed arrays
	LowBound    *int // Lower bound (nil for dynamic arrays)
	HighBound   *int // Upper bound (nil for dynamic arrays)
}

// MaxImplicitEnumElements limits implicit expansion of sparse flag ordinals
// into dense storage. F0..F20 already spans 1,048,576 elements.
const MaxImplicitEnumElements = 1 << 20

// NativeOrdinalArrayBounds distinguishes an unbounded index type from one
// whose declared ordinal range cannot be represented by a static array.
func NativeOrdinalArrayBounds(indexType Type) (low, high int, bounded bool, err error) {
	first, last, bounded := OrdinalBounds(indexType)
	if !bounded {
		return 0, 0, false, nil
	}
	low, high, err = NativeArrayBounds(indexType, first, last)
	return low, high, true, err
}

// NativeArrayBounds checks that static array bounds fit the host and that
// the byte count for the dense slice of runtime values will not overflow.
func NativeArrayBounds(indexType Type, low, high int64) (int, int, error) {
	for _, bound := range []int64{low, high} {
		if bound < math.MinInt || bound > math.MaxInt {
			return 0, 0, fmt.Errorf("bound %d is out of native integer range", bound)
		}
	}
	// Compare the distance before adding one so the full signed span cannot wrap.
	distance := uint64(high) - uint64(low)
	if enum, ok := GetUnderlyingType(indexType).(*EnumType); ok && enum.Flags && distance >= MaxImplicitEnumElements {
		return 0, 0, fmt.Errorf("flag index range exceeds %d elements", MaxImplicitEnumElements)
	}
	// A runtime Value is an interface (two machine words).
	const valueBytes = 2 * (strconv.IntSize / 8)
	if distance >= math.MaxInt/valueBytes {
		return 0, 0, fmt.Errorf("size exceeds native integer range")
	}
	return int(low), int(high), nil
}

// ArrayRangeSize returns the number of elements in an inclusive array
// constructor range. DWScript's cMaxArrayItemRange limits the distance
// between endpoints. Unsigned subtraction also covers opposite signs.
func ArrayRangeSize(first, last int64) (int, bool) {
	if first > last {
		first, last = last, first
	}
	distance := uint64(last) - uint64(first)
	if distance > 1024 {
		return 0, false
	}
	return int(distance) + 1, true
}

// String returns a string representation of the array type
func (at *ArrayType) String() string {
	if at.LowBound != nil && at.HighBound != nil {
		return fmt.Sprintf("array[%d..%d] of %s", *at.LowBound, *at.HighBound, at.ElementType.String())
	}
	return fmt.Sprintf("array of %s", at.ElementType.String())
}

// TypeKind returns "ARRAY" for array types
func (at *ArrayType) TypeKind() string {
	return "ARRAY"
}

// Equals checks if two array types are equal.
// Two array types are equal if they have the same element type and bounds.
func (at *ArrayType) Equals(other Type) bool {
	otherArray, ok := other.(*ArrayType)
	if !ok {
		return false
	}

	// Element types must match
	if !at.ElementType.Equals(otherArray.ElementType) {
		return false
	}
	if (at.IndexType == nil) != (otherArray.IndexType == nil) {
		return false
	}
	if at.IndexType != nil && otherArray.IndexType != nil && !at.IndexType.Equals(otherArray.IndexType) {
		return false
	}

	// Check bounds
	// Both must be static or both must be dynamic
	if (at.LowBound == nil) != (otherArray.LowBound == nil) {
		return false
	}
	if (at.HighBound == nil) != (otherArray.HighBound == nil) {
		return false
	}

	// If both are static, bounds must match
	if at.LowBound != nil && otherArray.LowBound != nil {
		if *at.LowBound != *otherArray.LowBound {
			return false
		}
	}
	if at.HighBound != nil && otherArray.HighBound != nil {
		if *at.HighBound != *otherArray.HighBound {
			return false
		}
	}

	return true
}

// IsDynamic returns true if this is a dynamic array (no bounds)
func (at *ArrayType) IsDynamic() bool {
	return at.LowBound == nil && at.HighBound == nil
}

// IsStatic returns true if this is a static array (with bounds)
func (at *ArrayType) IsStatic() bool {
	return !at.IsDynamic()
}

// Size returns the size of a static array, or -1 for dynamic arrays
func (at *ArrayType) Size() int {
	if at.IsDynamic() {
		return -1
	}
	return *at.HighBound - *at.LowBound + 1
}

// NewDynamicArrayType creates a new dynamic array type
func NewDynamicArrayType(elementType Type) *ArrayType {
	return &ArrayType{
		ElementType: elementType,
		IndexType:   nil,
		LowBound:    nil,
		HighBound:   nil,
	}
}

// NewStaticArrayType creates a new static array type with bounds
func NewStaticArrayType(elementType Type, lowBound, highBound int) *ArrayType {
	low := lowBound
	high := highBound
	return &ArrayType{
		ElementType: elementType,
		IndexType:   nil,
		LowBound:    &low,
		HighBound:   &high,
	}
}

// NewStaticArrayTypeWithIndexType creates a new static array type with bounds and preserved ordinal index type.
func NewStaticArrayTypeWithIndexType(elementType, indexType Type, lowBound, highBound int) *ArrayType {
	arrayType := NewStaticArrayType(elementType, lowBound, highBound)
	arrayType.IndexType = indexType
	return arrayType
}

// ============================================================================
// RecordType
// ============================================================================

// ConstantInfo represents a constant (regular or class) in a record or class type
type ConstantInfo struct {
	Type         Type
	Value        interface{}
	Name         string
	IsClassConst bool
}

// RecordPropertyInfo represents a property in a record type
// Properties provide controlled access to fields.
// Note: Renamed from PropertyInfo to avoid conflict with class PropertyInfo
type RecordPropertyInfo struct {
	Type       Type
	ReadExpr   any
	WriteExpr  any
	Visibility int // Declared ast.Visibility, independent of the reader.
	Name       string
	ReadField  string
	WriteField string
	ReadKind   PropAccessKind
	WriteKind  PropAccessKind
	// IndexParamTypes holds the resolved types of the declared index
	// parameters (`property P[i : Integer] : String`). It is empty for
	// non-indexed properties and for declarations whose index parameter types
	// could not be resolved.
	IndexParamTypes []Type
	// IndexParamNames and IndexParamModes preserve the immutable declaration signature.
	IndexParamNames []string
	IndexParamModes []PropertyIndexMode
	IsDefault       bool
	IsIndexed       bool
	// ExternalName, when set by an `external 'name'` clause, replaces the
	// declared name when the record is serialized.
	ExternalName string
	// DeprecatedMessage is the text of a `deprecated 'msg'` directive on the
	// declaration; a bare `deprecated;` leaves it empty and sets IsDeprecated.
	DeprecatedMessage string
	IsDeprecated      bool
	// IsClassProperty marks `class property` members, which are backed by the
	// record type's class vars rather than by a field on each record value.
	IsClassProperty bool
}

// RecordType represents a record (struct) type.
// Records are value types with named fields.
// Example:
//
//	type TPoint = record
//	  X: Integer;
//	  Y: Integer;
//	end;
type RecordType struct {
	// MapElement is the value type of a host map[string]T with runtime field names.
	MapElement           Type
	Fields               map[string]Type
	FieldNames           map[string]string        // Normalized field name -> original casing
	Methods              map[string]*FunctionType // Instance methods (primary signature)
	MethodOverloads      map[string][]*MethodInfo // Instance method overloads
	ClassMethods         map[string]*FunctionType // Static (class) methods (primary signature)
	ClassMethodOverloads map[string][]*MethodInfo // Static method overloads
	MethodNames          map[string]string        // Normalized method name -> original casing
	ClassMethodNames     map[string]string        // Normalized class method name -> original casing
	Properties           map[string]*RecordPropertyInfo
	Constants            map[string]*ConstantInfo // Record constants (regular and class)
	ClassVars            map[string]Type          // Class variables (shared across instances)
	ClassVarNames        map[string]string        // Normalized class var name -> original casing
	FieldsWithInit       map[string]bool          // Fields that have default initializers
	FieldVisibility      map[string]int           // Normalized field name -> ast.Visibility (absent = public)
	Name                 string
	// Equatable enables equality for intrinsic value records with a defined identity.
	Equatable bool
}

// String returns a string representation of the record type
func (rt *RecordType) String() string {
	if rt.MapElement != nil {
		return "record of " + rt.MapElement.String()
	}
	if rt.Name != "" {
		return rt.Name
	}

	// If no name, show fields
	var sb strings.Builder
	sb.WriteString("record { ")

	// Sort field names for consistent output
	fieldNames := make([]string, 0, len(rt.Fields))
	for name := range rt.Fields {
		fieldNames = append(fieldNames, ident.Normalize(name))
	}
	sort.Strings(fieldNames)

	for i, name := range fieldNames {
		if i > 0 {
			sb.WriteString(", ")
		}
		sb.WriteString(name)
		sb.WriteString(": ")
		sb.WriteString(rt.Fields[name].String())
	}
	sb.WriteString(" }")

	return sb.String()
}

// TypeKind returns "RECORD" for record types
func (rt *RecordType) TypeKind() string {
	return "RECORD"
}

// Equals checks if two record types are equal.
// Two record types are equal if they have the same fields with the same types.
// Named records are only equal if they have the same name.
func (rt *RecordType) Equals(other Type) bool {
	otherRecord, ok := other.(*RecordType)
	if !ok {
		return false
	}

	if rt.MapElement != nil || otherRecord.MapElement != nil {
		return rt.MapElement != nil && otherRecord.MapElement != nil && rt.MapElement.Equals(otherRecord.MapElement)
	}
	// If both have names, names must match (nominal typing)
	if rt.Name != "" && otherRecord.Name != "" {
		return rt.Name == otherRecord.Name
	}

	// Structural typing: check fields
	if len(rt.Fields) != len(otherRecord.Fields) {
		return false
	}

	for name, typ := range rt.Fields {
		otherType, exists := otherRecord.Fields[name]
		if !exists {
			return false
		}
		if !typ.Equals(otherType) {
			return false
		}
	}

	return true
}

// FitsMap reports whether all statically known values fit a host map's
// element type. Hosts accept arbitrary string keys, including nested records
// when the corresponding element conversion is available.
func (rt *RecordType) FitsMap(element Type, accepts func(from, to Type) bool) bool {
	if rt.MapElement != nil {
		return accepts(rt.MapElement, element)
	}
	for _, field := range rt.Fields {
		if !accepts(field, element) {
			return false
		}
	}
	return true
}

// HasField checks if the record has a field with the given name
func (rt *RecordType) HasField(name string) bool {
	if rt.MapElement != nil {
		return true
	}
	_, exists := rt.Fields[ident.Normalize(name)]
	return exists
}

// GetFieldType returns the type of a field, or nil if not found
func (rt *RecordType) GetFieldType(name string) Type {
	if rt.MapElement != nil {
		return rt.MapElement
	}
	return rt.Fields[ident.Normalize(name)]
}

// HasMethod checks if the record has a method with the given name
func (rt *RecordType) HasMethod(name string) bool {
	_, exists := rt.Methods[ident.Normalize(name)]
	return exists
}

// GetMethod returns the type of a method, or nil if not found
func (rt *RecordType) GetMethod(name string) *FunctionType {
	return rt.Methods[ident.Normalize(name)]
}

// HasClassMethod checks if the record has a class method with the given name
func (rt *RecordType) HasClassMethod(name string) bool {
	_, exists := rt.ClassMethods[ident.Normalize(name)]
	return exists
}

// GetClassMethod returns the type of a class method, or nil if not found
func (rt *RecordType) GetClassMethod(name string) *FunctionType {
	return rt.ClassMethods[ident.Normalize(name)]
}

// HasProperty checks if the record has a property with the given name
func (rt *RecordType) HasProperty(name string) bool {
	_, exists := rt.Properties[ident.Normalize(name)]
	return exists
}

// GetProperty returns the property info, or nil if not found
func (rt *RecordType) GetProperty(name string) *RecordPropertyInfo {
	return rt.Properties[ident.Normalize(name)]
}

// GetMethodOverloads returns all overload variants for a given method name
func (rt *RecordType) GetMethodOverloads(methodName string) []*MethodInfo {
	return rt.MethodOverloads[ident.Normalize(methodName)]
}

// GetClassMethodOverloads returns all overload variants for a given class method name
func (rt *RecordType) GetClassMethodOverloads(methodName string) []*MethodInfo {
	return rt.ClassMethodOverloads[ident.Normalize(methodName)]
}

// AddField registers a record field using the same case-insensitive key
// normalization as NewRecordType.
func (rt *RecordType) AddField(name string, fieldType Type, hasInitializer bool) {
	if rt.Fields == nil {
		rt.Fields = make(map[string]Type)
	}
	if rt.FieldNames == nil {
		rt.FieldNames = make(map[string]string)
	}
	if rt.FieldsWithInit == nil {
		rt.FieldsWithInit = make(map[string]bool)
	}

	fieldKey := ident.Normalize(name)
	rt.Fields[fieldKey] = fieldType
	if _, exists := rt.FieldNames[fieldKey]; !exists {
		rt.FieldNames[fieldKey] = name
	}
	if hasInitializer {
		rt.FieldsWithInit[fieldKey] = true
	}
}

// NewRecordType creates a new record type with the given name and fields
func NewRecordType(name string, fields map[string]Type) *RecordType {
	// Normalize field keys for case-insensitive lookup
	normalizedFields := make(map[string]Type, len(fields))
	fieldNames := make(map[string]string, len(fields))
	for k, v := range fields {
		norm := ident.Normalize(k)
		normalizedFields[norm] = v
		if _, exists := fieldNames[norm]; !exists {
			fieldNames[norm] = k
		}
	}
	return &RecordType{
		Name:                 name,
		Fields:               normalizedFields,
		FieldNames:           fieldNames,
		Methods:              make(map[string]*FunctionType),
		MethodOverloads:      make(map[string][]*MethodInfo),
		ClassMethods:         make(map[string]*FunctionType),
		ClassMethodOverloads: make(map[string][]*MethodInfo),
		MethodNames:          make(map[string]string),
		ClassMethodNames:     make(map[string]string),
		Properties:           make(map[string]*RecordPropertyInfo),
		Constants:            make(map[string]*ConstantInfo),
		ClassVars:            make(map[string]Type),
		ClassVarNames:        make(map[string]string),
		FieldsWithInit:       make(map[string]bool),
		FieldVisibility:      make(map[string]int),
	}
}

// SetFieldVisibility records the declared visibility (an ast.Visibility value)
// of a record field, keyed by the normalized field name. Used by JSON
// serialization to exclude private/protected fields.
func (rt *RecordType) SetFieldVisibility(name string, visibility int) {
	if rt.FieldVisibility == nil {
		rt.FieldVisibility = make(map[string]int)
	}
	rt.FieldVisibility[ident.Normalize(name)] = visibility
}

// ============================================================================
// SetType
// ============================================================================

// SetStorageKind determines the internal storage strategy for set values.
type SetStorageKind int

const (
	// SetStorageBitmask uses a uint64 bitset for small enums (≤64 values).
	// This is the default and most efficient storage for common cases.
	SetStorageBitmask SetStorageKind = iota

	// SetStorageMap uses map[int]bool for large enums (>64 values).
	// This allows unlimited set sizes with reasonable performance.
	SetStorageMap
)

// String returns a string representation of the storage kind
func (sk SetStorageKind) String() string {
	switch sk {
	case SetStorageBitmask:
		return "bitmask"
	case SetStorageMap:
		return "map"
	default:
		return "unknown"
	}
}

// SetType represents a set type.
// Sets are based on ordinal types (enum, integer, char/string, subrange) and support
// operations like Include, Exclude, union (+), difference (-), intersection (*), and
// membership tests (in).
// Examples:
//   - type TDays = set of TWeekday;  // enum-based set
//   - var flags: set of TOption;      // enum-based set
//   - var digits: set of [0..9];      // integer subrange set
//   - var letters: set of ['a'..'z']; // character range set
type SetType struct {
	ElementType Type           // Type of elements in the set (any ordinal type)
	StorageKind SetStorageKind // Storage strategy: bitmask (≤64 values) or map (>64 values)
}

// String returns a string representation of the set type
func (st *SetType) String() string {
	return fmt.Sprintf("set of %s", st.ElementType.String())
}

// TypeKind returns "SET" for set types
func (st *SetType) TypeKind() string {
	return "SET"
}

// Equals checks if two set types are equal.
// Two set types are equal if they have the same element type.
func (st *SetType) Equals(other Type) bool {
	otherSet, ok := other.(*SetType)
	if !ok {
		return false
	}

	// Element types must match
	return st.ElementType.Equals(otherSet.ElementType)
}

// NewSetType creates a new set type with the given element type.
//
// Storage selection:
//   - If element type has ≤64 possible values: uses bitmask (fast, memory-efficient)
//   - If element type has >64 possible values: uses map (unlimited size)
//   - If elementType is nil: defaults to bitmask (will be validated later)
//
// For different element types:
//   - EnumType: count of enum values
//   - SubrangeType: (HighBound - LowBound + 1)
//   - IntegerType: always uses map (unbounded)
//   - StringType: always uses map (unbounded, used for character sets)
func NewSetType(elementType Type) *SetType {
	// Determine storage strategy based on element type size
	storageKind := SetStorageBitmask

	if elementType != nil {
		switch et := GetUnderlyingType(elementType).(type) {
		case *EnumType:
			// Use map storage for enums whose ordinal span doesn't fit in a 64-bit mask
			minOrd := et.MinOrdinal()
			maxOrd := et.MaxOrdinal()
			span := maxOrd - minOrd + 1
			if minOrd < 0 || maxOrd >= 64 || span > 64 {
				storageKind = SetStorageMap
			}
		case *SubrangeType:
			// Use map storage for large subranges (>64 values)
			rangeSize := et.HighBound - et.LowBound + 1
			if et.LowBound < 0 || et.HighBound >= 64 || rangeSize > 64 {
				storageKind = SetStorageMap
			}
		case *IntegerType, *StringType:
			// Unbounded types always use map storage
			// (Integer sets and char/string sets can have arbitrary values)
			storageKind = SetStorageMap
		default:
			// For other types (shouldn't happen for valid ordinal types),
			// default to bitmask and let validation catch it later
			storageKind = SetStorageBitmask
		}
	}

	return &SetType{
		ElementType: elementType,
		StorageKind: storageKind,
	}
}

// ============================================================================
// EnumType
// ============================================================================

// EnumType represents an enumerated type.
// Enums are ordinal types with named constant values.
// Examples:
//
//	type TColor = (Red, Green, Blue);           // unscoped enum
//	type TEnum = (One = 1, Two = 5);            // unscoped enum with values
//	type TEnum = enum (One, Two);               // scoped enum
//	type TFlags = flags (a, b, c);              // flags enum (scoped, power-of-2 values)
type EnumType struct {
	Name         string           // Enum type name (e.g., "TColor")
	Values       map[string]int64 // Value name -> ordinal value mapping (forward lookup)
	OrderedNames []string         // Ordered list of value names for reverse lookup
	Scoped       bool             // True if declared with 'enum' or 'flags' keyword (requires qualified access)
	Flags        bool             // True if declared with 'flags' keyword (uses power-of-2 values)
}

// String returns a string representation of the enum type
func (et *EnumType) String() string {
	return et.Name
}

// TypeKind returns "ENUM" for enum types
func (et *EnumType) TypeKind() string {
	return "ENUM"
}

// Equals checks if two enum types are equal.
// Two enum types are equal if they have the same name (nominal typing).
func (et *EnumType) Equals(other Type) bool {
	otherEnum, ok := other.(*EnumType)
	if !ok {
		return false
	}
	return et.Name == otherEnum.Name
}

// GetEnumValue returns the ordinal value for a given enum value name.
// Returns -1 if the name is not found.
func (et *EnumType) GetEnumValue(name string) int64 {
	if val, ok := et.Values[name]; ok {
		return val
	}
	return -1
}

// GetEnumName returns the enum value name for a given ordinal value.
// Returns empty string if the value is not found.
func (et *EnumType) GetEnumName(value int64) string {
	// Use OrderedNames for reverse lookup
	for _, name := range et.OrderedNames {
		if et.Values[name] == value {
			return name
		}
	}
	return ""
}

// DefaultOrdinal returns the first declared element's ordinal, as used
// when initializing enum storage. It need not be zero or the minimum.
func (et *EnumType) DefaultOrdinal() int64 {
	if len(et.OrderedNames) == 0 {
		return 0
	}
	return et.Values[et.OrderedNames[0]]
}

// MinOrdinal returns the minimum ordinal value in the enum.
// For example, for type TDay = (Mon=1, Tue, Wed), returns 1.
// Returns 0 if the enum has no values.
func (et *EnumType) MinOrdinal() int64 {
	if len(et.Values) == 0 {
		return 0
	}

	minVal := int64(math.MaxInt64)
	for _, ordinal := range et.Values {
		if ordinal < minVal {
			minVal = ordinal
		}
	}
	return minVal
}

// MaxOrdinal returns the maximum ordinal value in the enum.
// For example, for type TDay = (Mon=1, Tue, Wed), returns 3.
// Returns 0 if the enum has no values.
func (et *EnumType) MaxOrdinal() int64 {
	if len(et.Values) == 0 {
		return 0
	}

	maxVal := int64(math.MinInt64)
	for _, ordinal := range et.Values {
		if ordinal > maxVal {
			maxVal = ordinal
		}
	}
	return maxVal
}

// Low returns the minimum ordinal value in the enum.
// Alias for MinOrdinal().
func (et *EnumType) Low() int64 {
	return et.MinOrdinal()
}

// High returns the maximum ordinal value in the enum.
// Alias for MaxOrdinal().
func (et *EnumType) High() int64 {
	return et.MaxOrdinal()
}

// NewEnumType creates a new enum type with the given name and values.
// Values should be a map of value names to their ordinal values.
// OrderedNames should list the value names in declaration order.
func NewEnumType(name string, values map[string]int64, orderedNames []string) *EnumType {
	return &EnumType{
		Name:         name,
		Values:       values,
		OrderedNames: orderedNames,
		Scoped:       false,
		Flags:        false,
	}
}

// NewScopedEnumType creates a new scoped enum type.
// Scoped enums require qualified access (TypeName.Value).
func NewScopedEnumType(name string, values map[string]int64, orderedNames []string, flags bool) *EnumType {
	return &EnumType{
		Name:         name,
		Values:       values,
		OrderedNames: orderedNames,
		Scoped:       true,
		Flags:        flags,
	}
}

// ============================================================================
// HelperType
// ============================================================================

// HelperType represents a helper type that extends an existing type with
// additional methods, properties, and class members.
// Helpers cannot modify the original type; they only add new functionality.
//
// DWScript syntax:
//
//	type TStringHelper = helper for String
//	  function ToUpper: String;
//	end;
//
//	type TPointHelper = record helper for TPoint
//	  function Distance: Float;
//	end;
//
// Helpers can also inherit from other helpers:
//
//	type TParentHelper = helper for String
//	  function ToUpper: String;
//	end;
//
//	type TChildHelper = helper(TParentHelper) for String
//	  function ToLower: String;
//	end;
type HelperType struct {
	// StaticMethods retains the absence of Self for each selected overload.
	StaticMethods map[*FunctionType]bool

	// ClassMethodOverloads retains receiver ownership for each overload.
	ClassMethodOverloads map[string][]*FunctionType
	TargetType           Type
	Decl                 any
	ParentHelper         *HelperType
	Methods              map[string]*FunctionType
	MethodOverloads      map[string][]*FunctionType
	MethodDeclNames      map[string]string // Original source spelling, keyed by normalized name.
	Properties           map[string]*PropertyInfo
	ClassVars            map[string]Type
	ClassConsts          map[string]any
	ClassConstTypes      map[string]Type
	BuiltinMethods       map[string]string
	// ClassMethods marks, by normalized name, the methods declared with the
	// `class` prefix. Only those are reachable through a type name or a class
	// reference.
	ClassMethods   map[string]bool
	Name           string
	IsRecordHelper bool
	IsClassHelper  bool
	IsStrict       bool
}

// String returns the string representation of the helper type
func (ht *HelperType) String() string {
	if ht.IsRecordHelper {
		return fmt.Sprintf("record helper for %s", ht.TargetType.String())
	}
	return fmt.Sprintf("helper for %s", ht.TargetType.String())
}

// TypeKind returns "HELPER" for helper types
func (ht *HelperType) TypeKind() string {
	return "HELPER"
}

// Equals checks if two helper types are equal.
// Two helpers are equal if they have the same name and target type.
func (ht *HelperType) Equals(other Type) bool {
	otherHelper, ok := other.(*HelperType)
	if !ok {
		return false
	}

	// Names must match
	if ht.Name != otherHelper.Name {
		return false
	}

	// Target types must match
	if !ht.TargetType.Equals(otherHelper.TargetType) {
		return false
	}

	return true
}

// GetMethod looks up a method by name in this helper.
// If not found in this helper, searches in parent helper (if any).
// Returns the method type, the helper that owns it, and true if found.
func (ht *HelperType) GetMethod(name string) (*FunctionType, *HelperType, bool) {
	// Case-insensitive method lookup
	normalizedName := ident.Normalize(name)
	method, ok := ht.Methods[normalizedName]
	if ok {
		return method, ht, true
	}

	// If not found and we have a parent, look there
	if ht.ParentHelper != nil {
		return ht.ParentHelper.GetMethod(name)
	}

	return nil, nil, false
}

// GetProperty looks up a property by name in this helper.
// If not found in this helper, searches in parent helper (if any).
// Returns the property info, the helper that owns it, and true if found.
func (ht *HelperType) GetProperty(name string) (*PropertyInfo, *HelperType, bool) {
	// Case-insensitive property lookup
	normalizedName := ident.Normalize(name)
	prop, ok := ht.Properties[normalizedName]
	if ok {
		return prop, ht, true
	}

	// If not found and we have a parent, look there
	if ht.ParentHelper != nil {
		return ht.ParentHelper.GetProperty(name)
	}

	return nil, nil, false
}

// GetClassVar looks up a class variable by name in this helper.
// If not found in this helper, searches in parent helper (if any).
// Returns the variable type and true if found, nil and false otherwise.
func (ht *HelperType) GetClassVar(name string) (Type, bool) {
	// Case-insensitive class variable lookup
	normalizedName := ident.Normalize(name)
	varType, ok := ht.ClassVars[normalizedName]
	if ok {
		return varType, true
	}

	// If not found and we have a parent, look there
	if ht.ParentHelper != nil {
		return ht.ParentHelper.GetClassVar(name)
	}

	return nil, false
}

// GetClassConst looks up a class constant by name in this helper.
// If not found in this helper, searches in parent helper (if any).
// Returns the constant value and true if found, nil and false otherwise.
func (ht *HelperType) GetClassConst(name string) (interface{}, bool) {
	// Case-insensitive class constant lookup
	normalizedName := ident.Normalize(name)
	constVal, ok := ht.ClassConsts[normalizedName]
	if ok {
		return constVal, true
	}

	// If not found and we have a parent, look there
	if ht.ParentHelper != nil {
		return ht.ParentHelper.GetClassConst(name)
	}

	return nil, false
}

// NewHelperType creates a new helper type.
func NewHelperType(name string, targetType Type, isRecordHelper bool) *HelperType {
	return &HelperType{
		Name:                 name,
		TargetType:           targetType,
		Methods:              make(map[string]*FunctionType),
		MethodOverloads:      make(map[string][]*FunctionType),
		ClassMethodOverloads: make(map[string][]*FunctionType),
		StaticMethods:        make(map[*FunctionType]bool),
		MethodDeclNames:      make(map[string]string),
		Properties:           make(map[string]*PropertyInfo),
		ClassVars:            make(map[string]Type),
		ClassConsts:          make(map[string]interface{}),
		ClassConstTypes:      make(map[string]Type),
		BuiltinMethods:       make(map[string]string),
		ClassMethods:         make(map[string]bool),
		IsRecordHelper:       isRecordHelper,
	}
}
