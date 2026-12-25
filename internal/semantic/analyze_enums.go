package semantic

import (
	"fmt"

	"github.com/cwbudde/go-dws/internal/errors"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// ============================================================================
// Enum Analysis
// ============================================================================

// enumTypeReceiver identifies named enum types and their aliases without
// treating a variable or parameter of enum type as the type itself.
func (a *Analyzer) enumTypeReceiver(expr ast.Expression) *types.EnumType {
	name, ok := expr.(*ast.Identifier)
	if !ok {
		return nil
	}
	sym, found := a.symbols.resolveIdentity(name.Value, true)
	if !found || (!sym.IsEnumTypeName && !sym.lookupOnly) {
		return nil
	}
	enum, _ := types.GetUnderlyingType(sym.Type).(*types.EnumType)
	return enum
}

// analyzeEnumDecl analyzes an enum type declaration
func (a *Analyzer) analyzeEnumDecl(decl *ast.EnumDecl) {
	defer func() {
		if decl != nil && decl.Name != nil {
			a.recordDeclaredType(decl, decl.Name.Value)
		}
	}()

	if decl == nil {
		return
	}

	enumName := decl.Name.Value

	// Check if enum is already declared
	// Use lowercase for case-insensitive duplicate check
	if a.hasType(enumName) {
		a.addError("%s", errors.FormatNameAlreadyExists(enumName, decl.Token.Pos.Line, decl.Token.Pos.Column))
		return
	}

	// Create the enum type
	enumType := &types.EnumType{
		Name:         enumName,
		Values:       make(map[string]int64),
		OrderedNames: make([]string, 0, len(decl.Values)),
		Scoped:       decl.Scoped,
		Flags:        decl.Flags,
	}

	elements := make(map[string]*Symbol, len(decl.Values))
	a.enumElements[enumType] = elements
	if a.symbols.enumNamespaces == nil {
		a.symbols.enumNamespaces = make(map[*types.EnumType]map[string]*Symbol)
	}
	a.symbols.enumNamespaces[enumType] = elements
	// Register enum values and calculate ordinal values
	var currentOrdinal int64
	var nextFlag int64 = 1

	for _, enumValue := range decl.Values {
		valueName := enumValue.Name

		explicit := enumValue.ValueExpr != nil || enumValue.Value != nil
		if decl.Flags && explicit {
			a.addStructuredError(NewGenericError(enumValue.ValueSeparatorPos, "Flags enumerations cannot have user values"))
		}
		if explicit {
			if value, ok := a.enumOrdinalValue(enumValue); ok && !decl.Flags {
				currentOrdinal = value
			}
		}

		// ReadEnumeration checks the initializer before the name and still
		// advances the ordinal after a duplicate.
		key := ident.Normalize(valueName)
		_, duplicate := elements[key]
		if duplicate {
			err := NewGenericError(enumValue.NamePos, fmt.Sprintf(`Name "%s" already exists`, valueName))
			err.Type = ErrorRedeclaration
			err.AfterChildren = explicit
			a.addStructuredError(err)
		}

		var ordinalValue int64
		if decl.Flags {
			// DWScript doubles a signed Int64, even after an illegal explicit
			// value. Only the transition into the sign bit reports overflow.
			if nextFlag < 0 && !explicit {
				a.addStructuredError(NewGenericError(enumValue.NamePos, "Enumeration element overflow"))
			}
			ordinalValue = nextFlag
			nextFlag <<= 1
		} else {
			// Ordinary enumerations retain their native declaration range.
			ordinalValue = currentOrdinal
			currentOrdinal++
			if _, fits := nativeOrdinal(ordinalValue); !fits {
				a.addStructuredError(NewGenericError(enumValue.NamePos, "Enumeration element overflow"))
				continue
			}
		}

		if duplicate {
			continue
		}

		// Register the enum value
		enumType.Values[valueName] = ordinalValue
		enumType.OrderedNames = append(enumType.OrderedNames, valueName)
		// Elements precede their enclosing type and share one identity between
		// the enum namespace and (for classic enums) the source local table.
		binding := ast.EnumElementBinding{
			EnumType: enumType, Name: valueName, Ordinal: ordinalValue,
			IsDeprecated: enumValue.IsDeprecated, DeprecationMessage: enumValue.DeprecatedMessage,
		}
		sym := &Symbol{
			Name: valueName, Type: enumType, Value: ordinalValue, IsConst: true, ReadOnly: true,
			SuppressUnusedWarning: true, DeclPosition: decl.Token.Pos, EnumElement: &binding,
			IsDeprecated: binding.IsDeprecated, DeprecationMessage: binding.DeprecationMessage,
		}
		elements[key] = sym
		if !decl.Scoped {
			a.symbols.put(valueName, sym)
		}

	}

	a.registerTypeWithPos(enumName, enumType, decl.Token.Pos)

	// Register enum type name as an identifier
	// This allows the type name to be used as a runtime value in expressions
	// like High(TColor) or Low(TColor)
	a.symbols.DefineEnumTypeName(enumName, enumType, decl.Token.Pos)

	// Create implicit helper for scoped enum access (TColor.Red)
	// This enables accessing enum values via the type name while maintaining
	// backward compatibility with unscoped access (Red)
	a.createEnumScopedAccessHelper(enumName, enumType)
}

// enumOrdinalValue re-evaluates source expressions against semantic bindings;
// parser convenience ordinals cannot capture duplicate-preserving lookup.
func (a *Analyzer) enumOrdinalValue(value ast.EnumValue) (int64, bool) {
	if value.ValueExpr == nil {
		return int64(*value.Value), true
	}
	typ := a.analyzeExpression(value.ValueExpr)
	pos := value.AfterValuePos
	if !pos.IsValid() {
		pos = value.ValueExpr.End()
	}
	constant, err := a.evaluateConstant(value.ValueExpr)
	if err != nil {
		a.addStructuredError(NewGenericError(pos, "Constant expression expected"))
		return 0, false
	}
	switch v := constant.(type) {
	case int64:
		// A typed constant such as "const F: Float = 2" can retain an
		// integer payload. ReadEnumeration checks its declared type.
		if typ != nil && types.IsOrdinalType(typ) {
			return v, true
		}
	// go-dws also accepts Boolean and single-character ordinal constants.
	case bool:
		if v {
			return 1, true
		}
		return 0, true
	case string:
		runes := []rune(v)
		if len(runes) == 1 {
			return int64(runes[0]), true
		}
	}
	a.addStructuredError(NewGenericError(pos, "Integer expression expected"))
	return 0, false
}

// createEnumScopedAccessHelper creates an implicit helper for an enum type
// that allows scoped access to enum values (e.g., TColor.Red).
func (a *Analyzer) createEnumScopedAccessHelper(enumName string, enumType *types.EnumType) {
	// Create a helper type for this specific enum
	helperName := "__" + enumName + "_ScopedAccessHelper"
	helper := types.NewHelperType(helperName, enumType, false)

	// Add each enum value as a class constant on the helper
	// This allows TColor.Red to resolve to the Red constant
	for valueName, ordinalValue := range enumType.Values {
		// Store the ordinal value as the constant value
		helper.ClassConsts[ident.Normalize(valueName)] = ordinalValue
	}

	// Add Low and High as class constants
	// Low returns the minimum ordinal value
	// High returns the maximum ordinal value
	lowValue := enumType.Low()
	highValue := enumType.High()
	helper.ClassConsts["low"] = lowValue
	helper.ClassConsts["high"] = highValue

	// Also add Low and High as methods so they can be called with parentheses
	// e.g., MyEnum.Low() or MyEnum.High()
	lowMethod := &types.FunctionType{
		Parameters:    []types.Type{},
		ReturnType:    types.INTEGER,
		DefaultValues: nil,
	}
	highMethod := &types.FunctionType{
		Parameters:    []types.Type{},
		ReturnType:    types.INTEGER,
		DefaultValues: nil,
	}
	helper.Methods["low"] = lowMethod
	helper.Methods["high"] = highMethod

	// Add ByName method for string-to-enum conversion
	// e.g., MyEnum.ByName('a') returns the ordinal value of 'a'
	byNameMethod := &types.FunctionType{
		Parameters:    []types.Type{types.STRING},
		ReturnType:    types.INTEGER,
		DefaultValues: nil,
	}
	helper.Methods["byname"] = byNameMethod

	// Register the helper for this enum type
	a.registerHelper(ident.Normalize(enumType.String()), helper)
}
