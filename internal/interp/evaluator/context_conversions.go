package evaluator

// GetTypeOf returns the type name of a value.
// For objects, it returns the class name. For primitives, it returns the type name.
//
// This implements the builtins.Context interface method GetTypeOf().
func (e *Evaluator) GetTypeOf(value Value) string {
	if value == nil {
		return "Null"
	}

	// Check for ObjectValue interface (objects implement ClassName())
	if objVal, ok := value.(ObjectValue); ok {
		return objVal.ClassName()
	}

	// Check for ClassMetaValue interface (class references)
	if classVal, ok := value.(ClassMetaValue); ok {
		return classVal.GetClassName()
	}

	typeName := value.Type()

	// Convert internal type names to DWScript format
	switch typeName {
	case "INTEGER":
		return "Integer"
	case "FLOAT":
		return "Float"
	case "STRING":
		return "String"
	case "BOOLEAN":
		return "Boolean"
	case "NIL", "NULL":
		return "Null"
	case "ARRAY":
		return "Array"
	case "RECORD":
		return "Record"
	default:
		return typeName
	}
}

// GetClassOf returns the class name of an object value.
// Returns empty string if the value is not an object.
//
// This implements the builtins.Context interface method GetClassOf().
func (e *Evaluator) GetClassOf(value Value) string {
	// Check for ObjectValue interface (objects implement ClassName())
	if objVal, ok := value.(ObjectValue); ok {
		return objVal.ClassName()
	}

	// Check for ClassMetaValue interface (class references)
	if classVal, ok := value.(ClassMetaValue); ok {
		return classVal.GetClassName()
	}

	return ""
}
