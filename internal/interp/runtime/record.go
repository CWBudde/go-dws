// Package runtime provides runtime value types for the DWScript interpreter.
// This file contains the RecordValue type for record instances.
package runtime

import (
	"sort"
	"strings"

	"github.com/cwbudde/go-dws/internal/genericname"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// Compile-time interface satisfaction check (will be added when evaluator imports this)
// This ensures RecordValue implements the RecordInstanceValue interface defined in evaluator package

// RecordValue represents a record value in DWScript.
// Records are value types with named fields and optional methods.
//
// Examples:
//
//	type TPoint = record
//	  X, Y: Integer;
//	end;
//
//	var p: TPoint;
//	p.X := 10;
//	p.Y := 20;
type RecordValue struct {
	owners     aggregateOwners
	RecordType *types.RecordType // The record type metadata
	Fields     map[string]Value  // Field name -> runtime value mapping
	Metadata   *RecordMetadata   // Runtime metadata (methods, constants, etc.)
}

// Compile-time interface satisfaction check.
var _ CopyableValue = (*RecordValue)(nil)

// Type returns the record type name (e.g., "TFoo") or "RECORD" if unnamed.
func (r *RecordValue) Type() string {
	if r.RecordType != nil && r.RecordType.Name != "" {
		return r.RecordType.Name
	}
	return "RECORD"
}

// String returns the string representation of the record.
// Format: TypeName(field1: value1, field2: value2) or record(...)
func (r *RecordValue) String() string {
	var sb strings.Builder

	// Show type name if available
	if r.RecordType != nil && r.RecordType.Name != "" {
		sb.WriteString(genericname.Display(r.RecordType.Name))
		sb.WriteString("(")
	} else {
		sb.WriteString("record(")
	}

	// Sort field names for consistent output
	fieldNames := make([]string, 0, len(r.Fields))
	for name := range r.Fields {
		fieldNames = append(fieldNames, name)
	}
	sort.Strings(fieldNames)

	// Add field values
	for i, name := range fieldNames {
		if i > 0 {
			sb.WriteString(", ")
		}
		sb.WriteString(name)
		sb.WriteString(": ")
		if val := r.Fields[name]; val != nil {
			sb.WriteString(val.String())
		} else {
			sb.WriteString("nil")
		}
	}

	sb.WriteString(")")
	return sb.String()
}

// Copy creates a deep copy of the record value.
// Records have value semantics in DWScript, so assignment should copy.
func (r *RecordValue) Copy() Value {
	copiedFields := make(map[string]Value, len(r.Fields))

	// Deep copy all fields
	for name, val := range r.Fields {
		copiedFields[name] = CopyValue(val)
	}

	return &RecordValue{
		RecordType: r.RecordType,
		Fields:     copiedFields,
		Metadata:   r.Metadata, // Metadata is shared (immutable)
	}
}

// FieldDisplayName returns the declared casing for a field key, falling back to
// the key itself when the record type carries no name mapping.
func (r *RecordValue) FieldDisplayName(fieldKey string) string {
	if r.RecordType != nil && r.RecordType.FieldNames != nil {
		if orig, ok := r.RecordType.FieldNames[ident.Normalize(fieldKey)]; ok {
			return orig
		}
	}
	return fieldKey
}

// OrderedFieldKeys returns the record's field keys sorted by their declared
// name. Fields are stored in a Go map, whose iteration order is randomized, so
// any serialization that walks them must go through this helper to stay
// deterministic.
func (r *RecordValue) OrderedFieldKeys() []string {
	if len(r.Fields) == 0 {
		return nil
	}
	keys := make([]string, 0, len(r.Fields))
	for key := range r.Fields {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		return r.FieldDisplayName(keys[i]) < r.FieldDisplayName(keys[j])
	})
	return keys
}

// GetRecordField retrieves a field value by name (case-insensitive lookup).
// Returns the field value and true if found, nil and false otherwise.
func (r *RecordValue) GetRecordField(name string) (Value, bool) {
	if r.Fields == nil {
		return nil, false
	}
	// Case-insensitive lookup
	for fieldName, value := range r.Fields {
		if ident.Equal(fieldName, name) {
			return value, true
		}
	}
	return nil, false
}

// SetRecordField sets a field value by name (case-insensitive lookup).
// Returns true if the field was found and set, false otherwise.
func (r *RecordValue) SetRecordField(name string, value Value) bool {
	if r.Fields == nil {
		return false
	}
	// Case-insensitive lookup to find the canonical field name
	for fieldName := range r.Fields {
		if ident.Equal(fieldName, name) {
			old := r.Fields[fieldName]
			if iface, ok := old.(*InterfaceInstance); ok {
				if view, ok := InterfaceView(iface.Interface, value); ok {
					value = view
				}
			}
			r.owners.retainElement(value)
			r.Fields[fieldName] = value
			r.owners.releaseElement(old)
			return true
		}
	}
	return false
}

// GetRecordTypeName returns the record type name (e.g., "TPoint").
// Returns "RECORD" if the type name is not available.
func (r *RecordValue) GetRecordTypeName() string {
	return r.Type()
}

// HasRecordMethod checks if a method with the given name exists on this record type.
// The lookup is case-insensitive.
func (r *RecordValue) HasRecordMethod(name string) bool {
	if r.Metadata == nil {
		return false
	}
	normalizedName := ident.Normalize(name)
	_, ok := r.Metadata.Methods[normalizedName]
	return ok
}

// GetRecordMethod retrieves the AST method declaration for a record method.
func (r *RecordValue) GetRecordMethod(name string) (*ast.FunctionDecl, bool) {
	if r.Metadata == nil {
		return nil, false
	}

	// Case-insensitive method lookup
	normalizedName := ident.Normalize(name)
	methodMeta, ok := r.Metadata.Methods[normalizedName]
	if !ok {
		return nil, false
	}

	functionDecl := methodMeta.FunctionDecl()
	if functionDecl == nil {
		// Native functions may have nil Body - those are handled separately
		return nil, false
	}
	return functionDecl, true
}

// GetRecordMethodOverloads retrieves all overloads of a record instance method.
func (r *RecordValue) GetRecordMethodOverloads(name string) []*ast.FunctionDecl {
	if r.Metadata == nil {
		return nil
	}
	metas := r.Metadata.MethodOverloads[ident.Normalize(name)]
	decls := make([]*ast.FunctionDecl, 0, len(metas))
	for _, meta := range metas {
		if decl := meta.FunctionDecl(); decl != nil {
			decls = append(decls, decl)
		}
	}
	return decls
}

// FunctionDecl returns the original executable AST payload of this callable.
func (m *MethodMetadata) FunctionDecl() *ast.FunctionDecl { return MethodDeclaration(m) }

// HasRecordProperty checks if a property with the given name exists.
// Note: Records CAN have properties in DWScript (though less common than classes).
func (r *RecordValue) HasRecordProperty(name string) bool {
	if r.RecordType == nil || r.RecordType.Properties == nil {
		return false
	}
	normalizedName := ident.Normalize(name)
	_, exists := r.RecordType.Properties[normalizedName]
	return exists
}

// GetRecordType returns the record's type metadata.
func (r *RecordValue) GetRecordType() *types.RecordType {
	return r.RecordType
}

// GetMetadata returns the record's runtime metadata (methods, constants, etc.).
func (r *RecordValue) GetMetadata() *RecordMetadata {
	return r.Metadata
}

// LookupProperty searches for a property by name in the record type.
// Returns a PropertyDescriptor wrapping types.RecordPropertyInfo, or nil if not found.
func (r *RecordValue) LookupProperty(name string) *PropertyDescriptor {
	if r.RecordType == nil || r.RecordType.Properties == nil {
		return nil
	}

	normalizedName := ident.Normalize(name)
	propInfo, exists := r.RecordType.Properties[normalizedName]
	if !exists {
		return nil
	}

	return &PropertyDescriptor{
		Name:      propInfo.Name,
		ReadSpec:  propInfo.ReadField,
		WriteSpec: propInfo.WriteField,
		IsIndexed: propInfo.IsIndexed,
		IsDefault: propInfo.IsDefault,
		Impl:      propInfo, // Store the original RecordPropertyInfo for later use
	}
}

// GetDefaultProperty returns the default property for this record type, if any.
// Returns a PropertyDescriptor wrapping types.RecordPropertyInfo, or nil if no default property exists.
func (r *RecordValue) GetDefaultProperty() *PropertyDescriptor {
	if r.RecordType == nil || r.RecordType.Properties == nil {
		return nil
	}

	// Search for the default property
	for _, propInfo := range r.RecordType.Properties {
		if propInfo.IsDefault {
			return &PropertyDescriptor{
				Name:      propInfo.Name,
				ReadSpec:  propInfo.ReadField,
				WriteSpec: propInfo.WriteField,
				IsIndexed: propInfo.IsIndexed,
				IsDefault: true,
				Impl:      propInfo, // Store the original RecordPropertyInfo for later use
			}
		}
	}

	return nil
}

// ReadIndexedProperty reads an indexed property value using the provided executor callback.
func (r *RecordValue) ReadIndexedProperty(propInfo any, indices []Value, propertyExecutor func(propInfo any, indices []Value) Value) Value {
	if r == nil || r.RecordType == nil {
		return &ErrorValue{Message: "record has no type information"}
	}
	// Delegate to executor - record validation is done, propInfo already resolved by caller
	return propertyExecutor(propInfo, indices)
}

// RecordFieldInitializer is a function type for initializing record fields.
// This allows the interp package to provide custom initialization logic
// for complex field types (nested records, arrays, etc.) without creating
// circular dependencies.
type RecordFieldInitializer func(fieldName string, fieldType types.Type) Value

// RecordMetadataLookup is a function type for looking up record metadata.
// This allows nested record creation to find metadata for embedded record types
// without circular dependencies on the interpreter.
type RecordMetadataLookup func(recordType *types.RecordType) *RecordMetadata

// NewRecordValue creates a new RecordValue with the given record type.
// Fields are initialized to nil - use NewRecordValueWithInitializer for
// proper zero-value initialization.
func NewRecordValue(recordType *types.RecordType, metadata *RecordMetadata) *RecordValue {
	fields := make(map[string]Value)

	// Initialize fields to nil (caller should set values)
	for fieldName := range recordType.Fields {
		fields[fieldName] = nil
	}

	return &RecordValue{
		RecordType: recordType,
		Fields:     fields,
		Metadata:   metadata,
	}
}

// NewRecordValueWithInitializer creates a new RecordValue with custom field initialization.
// The initializer function is called for each field to provide the initial value.
// This supports proper zero-value initialization for primitive and complex types.
func NewRecordValueWithInitializer(
	recordType *types.RecordType,
	metadata *RecordMetadata,
	initializer RecordFieldInitializer,
) *RecordValue {
	fields := make(map[string]Value)

	// Initialize all fields using the provided initializer
	for fieldName, fieldType := range recordType.Fields {
		if initializer != nil {
			fields[fieldName] = initializer(fieldName, fieldType)
		} else {
			fields[fieldName] = nil
		}
	}

	return &RecordValue{
		RecordType: recordType,
		Fields:     fields,
		Metadata:   metadata,
	}
}

// NewRecordValueWithMetadataLookup creates a new RecordValue that can recursively
// initialize nested record fields with proper metadata.
func NewRecordValueWithMetadataLookup(
	recordType *types.RecordType,
	metadata *RecordMetadata,
	metadataLookup RecordMetadataLookup,
	zeroValueProvider func(t types.Type) Value,
) *RecordValue {
	fields := make(map[string]Value)

	// Initialize all fields with zero values
	for fieldName, fieldType := range recordType.Fields {
		// Handle nested record types with metadata lookup
		if nestedRecordType, ok := fieldType.(*types.RecordType); ok && metadataLookup != nil {
			nestedMetadata := metadataLookup(nestedRecordType)
			fields[fieldName] = NewRecordValueWithMetadataLookup(
				nestedRecordType,
				nestedMetadata,
				metadataLookup,
				zeroValueProvider,
			)
		} else if zeroValueProvider != nil {
			fields[fieldName] = zeroValueProvider(fieldType)
		} else {
			fields[fieldName] = nil
		}
	}

	return &RecordValue{
		RecordType: recordType,
		Fields:     fields,
		Metadata:   metadata,
	}
}
