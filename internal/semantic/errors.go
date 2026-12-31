package semantic

import (
	"fmt"
	"strings"

	"github.com/cwbudde/go-dws/internal/errors"
	"github.com/cwbudde/go-dws/internal/genericname"
	"github.com/cwbudde/go-dws/internal/lexer"
	"github.com/cwbudde/go-dws/internal/types"
)

// ErrorSeverity represents the severity level of an error or warning.
// This is duplicated from pkg/dwscript to avoid import cycles.
type ErrorSeverity int

const (
	// SeverityError represents a critical error that prevents compilation or execution.
	SeverityError ErrorSeverity = iota
	// SeverityWarning represents a non-critical issue that should be addressed.
	SeverityWarning
	// SeverityInfo represents informational messages.
	SeverityInfo
	// SeverityHint represents subtle suggestions for code improvement.
	SeverityHint
)

// String returns the string representation of the severity level.
func (s ErrorSeverity) String() string {
	switch s {
	case SeverityError:
		return "error"
	case SeverityWarning:
		return "warning"
	case SeverityInfo:
		return "info"
	case SeverityHint:
		return "hint"
	default:
		return "unknown"
	}
}

// AnalysisError represents one or more semantic analysis errors
type AnalysisError struct {
	Errors []string
}

// Error returns a formatted error message containing all semantic errors
func (e *AnalysisError) Error() string {
	if len(e.Errors) == 0 {
		return "semantic analysis failed"
	}

	if len(e.Errors) == 1 {
		return fmt.Sprintf("semantic error: %s", e.Errors[0])
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, "semantic analysis failed with %d errors:\n", len(e.Errors))
	for i, err := range e.Errors {
		fmt.Fprintf(&sb, "  %d. %s\n", i+1, err)
	}

	return sb.String()
}

// SemanticErrorType classifies the type of semantic error
type SemanticErrorType string

const (
	// Errors (critical issues that prevent compilation)
	ErrorTypeMismatch      SemanticErrorType = "type_mismatch"
	ErrorUndefinedVariable SemanticErrorType = "undefined_variable"
	ErrorUndefinedFunction SemanticErrorType = "undefined_function"
	ErrorUndefinedType     SemanticErrorType = "undefined_type"
	ErrorRedeclaration     SemanticErrorType = "redeclaration"
	ErrorInvalidOperation  SemanticErrorType = "invalid_operation"
	ErrorVisibility        SemanticErrorType = "visibility"
	ErrorConstantModified  SemanticErrorType = "constant_modified"
	ErrorInvalidAssignment SemanticErrorType = "invalid_assignment"
	ErrorInvalidReturn     SemanticErrorType = "invalid_return"
	ErrorInvalidBreak      SemanticErrorType = "invalid_break"
	ErrorInvalidContinue   SemanticErrorType = "invalid_continue"
	ErrorMissingReturn     SemanticErrorType = "missing_return"
	ErrorArgumentCount     SemanticErrorType = "argument_count"
	ErrorVarArgument       SemanticErrorType = "var_argument"
	ErrorInheritance       SemanticErrorType = "inheritance"
	ErrorAbstractClass     SemanticErrorType = "abstract_class"
	ErrorInterface         SemanticErrorType = "interface"
	ErrorClassForward      SemanticErrorType = "class_forward"
	ErrorInterfaceForward  SemanticErrorType = "interface_forward"
	ErrorMethodForward     SemanticErrorType = "method_forward"
	ErrorRoutineForward    SemanticErrorType = "routine_forward"
	ErrorGeneric           SemanticErrorType = "generic"
	ErrorArrayBounds       SemanticErrorType = "array_bounds"
	ErrorArrayIndex        SemanticErrorType = "array_index"

	// ErrorGenericOperator refers to a specialization site outside its template.
	ErrorGenericOperator SemanticErrorType = "generic_operator"
	// ErrorMemberCollision permits completion checks on unrelated methods.
	ErrorMemberCollision SemanticErrorType = "member_collision"
	// ErrorOverloadDeclaration leaves the declaration set available for forward checks.
	ErrorOverloadDeclaration SemanticErrorType = "overload_declaration"

	// Warnings (non-critical issues that should be addressed)
	WarningUnusedVariable  SemanticErrorType = "unused_variable"
	WarningUnusedParameter SemanticErrorType = "unused_parameter"
	WarningUnusedFunction  SemanticErrorType = "unused_function"
	WarningDeprecated      SemanticErrorType = "deprecated"

	// HintUnusedPrivateMember is emitted at program completion. Its position
	// points back to the declaration, not the point at which it was reported.
	HintUnusedPrivateMember SemanticErrorType = "unused_private_member"
)

// SemanticError represents a structured semantic/compile-time error or warning
type SemanticError struct {
	Expected     types.Type
	Got          types.Type
	Context      map[string]interface{}
	Type         SemanticErrorType
	Message      string
	VariableName string
	FunctionName string
	TypeName     string
	ClassName    string
	Pos          lexer.Position
	Severity     ErrorSeverity
	// AfterChildren preserves emission order against errors in the expression
	// this diagnostic describes, even when its display position is earlier.
	AfterChildren bool
	// PreserveDuplicate marks a separate check that can legitimately emit
	// the same text and location as an earlier diagnostic.
	PreserveDuplicate bool
	// Stop marks a diagnostic that abandons compilation after its child errors.
	Stop bool
	// Cursor is the scanner position at emission when it differs from Pos.
	// The frontend uses it to order directives and locate stops. Zero means Pos.
	Cursor lexer.Position
}

// IsWarning returns true if this is a warning (non-critical issue)
func (e *SemanticError) IsWarning() bool {
	return e.Severity == SeverityWarning ||
		e.Type == WarningUnusedVariable ||
		e.Type == WarningUnusedParameter ||
		e.Type == WarningUnusedFunction ||
		e.Type == WarningDeprecated
}

// Error implements the error interface
func (e *SemanticError) Error() string {
	if e.Type == HintUnusedPrivateMember {
		return PrivateMemberHint{Pos: e.Pos, Message: e.Message}.String()
	}
	return fmt.Sprintf("%s at %s", e.Message, e.Pos.String())
}

// ToCompilerError converts a SemanticError to a CompilerError for display
func (e *SemanticError) ToCompilerError(source, filename string) *errors.CompilerError {
	message := e.Message

	// Add additional context based on error type
	switch e.Type {
	case ErrorTypeMismatch:
		if e.Expected != nil && e.Got != nil {
			message = fmt.Sprintf("%s\nExpected: %s\nGot: %s",
				e.Message, e.Expected.String(), e.Got.String())
		}
	case ErrorUndefinedVariable:
		if e.VariableName != "" {
			message = fmt.Sprintf("Undefined variable '%s'", e.VariableName)
		}
	case ErrorUndefinedFunction:
		if e.FunctionName != "" {
			message = fmt.Sprintf("Undefined function '%s'", e.FunctionName)
		}
	case ErrorUndefinedType:
		if e.TypeName != "" {
			message = fmt.Sprintf("Undefined type '%s'", e.TypeName)
		}
	}

	return errors.NewCompilerError(e.Pos, genericname.Display(message), source, filename)
}

// NewTypeMismatch creates a type mismatch error
func NewTypeMismatch(pos lexer.Position, varName string, expected, got types.Type) *SemanticError {
	message := fmt.Sprintf("Cannot assign %s to %s",
		semanticTypeNameForDiagnostic(got),
		semanticTypeNameForDiagnostic(expected),
	)
	if varName != "" {
		message = fmt.Sprintf("Cannot assign %s to %s variable '%s'",
			semanticTypeNameForDiagnostic(got),
			semanticTypeNameForDiagnostic(expected),
			varName,
		)
	}

	return &SemanticError{
		Type:         ErrorTypeMismatch,
		Message:      message,
		Pos:          pos,
		Severity:     SeverityError,
		Expected:     expected,
		Got:          got,
		VariableName: varName,
	}
}

// NewOperatorTypeMismatch creates an operator type mismatch error
func NewOperatorTypeMismatch(pos lexer.Position, operator string, left, right types.Type) *SemanticError {
	message := fmt.Sprintf("Invalid operation: %s %s %s",
		left.String(), operator, right.String())

	return &SemanticError{
		Type:     ErrorTypeMismatch,
		Message:  message,
		Pos:      pos,
		Severity: SeverityError,
		Expected: nil,
		Got:      nil,
	}
}

// NewTypeExpectedError creates the DWScript diagnostic for a value of the wrong
// type in a context that admits exactly one.
//
// Upstream names the type it wanted and nothing else — not the type it got, not
// the construct that wanted it. `Boolean expected` covers every condition in the
// language (`if`, `while`, `until`, the if-then-else expression, `require` and
// `ensure`); `String expected` covers the message half of a contract.
//
// Assert anchors each diagnostic at the argument that failed its check.
func NewTypeExpectedError(pos lexer.Position, typeName string) *SemanticError {
	return &SemanticError{
		Type:     ErrorTypeMismatch,
		Message:  fmt.Sprintf("Syntax Error: %s expected", typeName),
		Pos:      pos,
		Severity: SeverityError,
	}
}

// NewInvalidOperandsError creates the DWScript invalid-operands diagnostic.
func NewInvalidOperandsError(pos lexer.Position) *SemanticError {
	return &SemanticError{
		Type:     ErrorTypeMismatch,
		Message:  "Syntax Error: Invalid Operands",
		Pos:      pos,
		Severity: SeverityError,
	}
}

// NewIncompatibleOperandsError creates the DWScript incompatible-operands diagnostic.
func NewIncompatibleOperandsError(pos lexer.Position) *SemanticError {
	return &SemanticError{
		Type:     ErrorTypeMismatch,
		Message:  "Syntax Error: Incompatible operands",
		Pos:      pos,
		Severity: SeverityError,
	}
}

// NewUndefinedVariable creates an undefined variable error
func NewUndefinedVariable(pos lexer.Position, varName string) *SemanticError {
	return &SemanticError{
		Type:         ErrorUndefinedVariable,
		Message:      fmt.Sprintf("Undefined variable '%s'", varName),
		Pos:          pos,
		Severity:     SeverityError,
		VariableName: varName,
	}
}

// NewUndefinedFunction creates an undefined function error
func NewUndefinedFunction(pos lexer.Position, funcName string) *SemanticError {
	return &SemanticError{
		Type:         ErrorUndefinedFunction,
		Message:      fmt.Sprintf("Undefined function '%s'", funcName),
		Pos:          pos,
		Severity:     SeverityError,
		FunctionName: funcName,
	}
}

// NewUndefinedType creates an undefined type error
func NewUndefinedType(pos lexer.Position, typeName string) *SemanticError {
	return &SemanticError{
		Type:     ErrorUndefinedType,
		Message:  fmt.Sprintf("Undefined type '%s'", typeName),
		Pos:      pos,
		Severity: SeverityError,
		TypeName: typeName,
	}
}

// NewRedeclaration creates a redeclaration error
func NewRedeclaration(pos lexer.Position, name string) *SemanticError {
	return &SemanticError{
		Type:     ErrorRedeclaration,
		Message:  fmt.Sprintf("'%s' is already declared", name),
		Pos:      pos,
		Severity: SeverityError,
	}
}

// NewInvalidOperation creates an invalid operation error
func NewInvalidOperation(pos lexer.Position, message string) *SemanticError {
	return &SemanticError{
		Type:     ErrorInvalidOperation,
		Message:  message,
		Pos:      pos,
		Severity: SeverityError,
	}
}

// NewVisibilityError creates a visibility error
func NewVisibilityError(pos lexer.Position, member, className string) *SemanticError {
	return &SemanticError{
		Type:      ErrorVisibility,
		Message:   fmt.Sprintf("Cannot access private member '%s' of class '%s'", member, className),
		Pos:       pos,
		Severity:  SeverityError,
		ClassName: className,
	}
}

// NewConstantModified creates a constant modification error
func NewConstantModified(pos lexer.Position, constName string) *SemanticError {
	return &SemanticError{
		Type:         ErrorConstantModified,
		Message:      fmt.Sprintf("Cannot assign to constant '%s'", constName),
		Pos:          pos,
		Severity:     SeverityError,
		VariableName: constName,
	}
}

// NewInvalidAssignment creates an invalid assignment error
func NewInvalidAssignment(pos lexer.Position, message string) *SemanticError {
	return &SemanticError{
		Type:     ErrorInvalidAssignment,
		Message:  message,
		Pos:      pos,
		Severity: SeverityError,
	}
}

// NewInvalidReturn creates an invalid return statement error
func NewInvalidReturn(pos lexer.Position, expected, got types.Type) *SemanticError {
	message := "Return type mismatch"
	if expected != nil && got != nil {
		message = fmt.Sprintf("Cannot return %s from function returning %s",
			got.String(), expected.String())
	}

	return &SemanticError{
		Type:     ErrorInvalidReturn,
		Message:  message,
		Pos:      pos,
		Severity: SeverityError,
		Expected: expected,
		Got:      got,
	}
}

// NewInvalidBreak creates an invalid break statement error
func NewInvalidBreak(pos lexer.Position) *SemanticError {
	return &SemanticError{
		Type:     ErrorInvalidBreak,
		Message:  "Break statement outside of loop",
		Pos:      pos,
		Severity: SeverityError,
	}
}

// NewInvalidContinue creates an invalid continue statement error
func NewInvalidContinue(pos lexer.Position) *SemanticError {
	return &SemanticError{
		Type:     ErrorInvalidContinue,
		Message:  "Continue statement outside of loop",
		Pos:      pos,
		Severity: SeverityError,
	}
}

// NewMissingReturn creates a missing return statement error
func NewMissingReturn(pos lexer.Position, funcName string) *SemanticError {
	return &SemanticError{
		Type:         ErrorMissingReturn,
		Message:      fmt.Sprintf("Function '%s' must return a value", funcName),
		Pos:          pos,
		Severity:     SeverityError,
		FunctionName: funcName,
	}
}

// NewArgumentCountError creates an argument count mismatch error
func NewArgumentCountError(pos lexer.Position, funcName string, expected, got int) *SemanticError {
	return &SemanticError{
		Type:         ErrorArgumentCount,
		Message:      fmt.Sprintf("Function '%s' expects %d arguments, got %d", funcName, expected, got),
		Pos:          pos,
		Severity:     SeverityError,
		FunctionName: funcName,
		Context: map[string]interface{}{
			"expected": expected,
			"got":      got,
		},
	}
}

// NewInheritanceError creates an inheritance error
func NewInheritanceError(pos lexer.Position, message string) *SemanticError {
	return &SemanticError{
		Type:     ErrorInheritance,
		Message:  message,
		Pos:      pos,
		Severity: SeverityError,
	}
}

// NewAbstractClassError creates an abstract class instantiation error
func NewAbstractClassError(pos lexer.Position, className string) *SemanticError {
	return &SemanticError{
		Type:      ErrorAbstractClass,
		Message:   fmt.Sprintf("Cannot instantiate abstract class '%s'", className),
		Pos:       pos,
		Severity:  SeverityError,
		ClassName: className,
	}
}

// NewInterfaceError creates an interface error
func NewInterfaceError(pos lexer.Position, message string) *SemanticError {
	return &SemanticError{
		Type:     ErrorInterface,
		Message:  message,
		Pos:      pos,
		Severity: SeverityError,
	}
}

// NewGenericError creates a generic semantic error
func NewGenericError(pos lexer.Position, message string) *SemanticError {
	return &SemanticError{
		Type:     ErrorGeneric,
		Message:  message,
		Pos:      pos,
		Severity: SeverityError,
	}
}

// NewUnknownNameError creates a DWScript-style unknown name diagnostic.
func NewUnknownNameError(pos lexer.Position, name string) *SemanticError {
	return &SemanticError{
		Type:         ErrorGeneric,
		Message:      fmt.Sprintf(`Unknown name "%s"`, name),
		Pos:          pos,
		Severity:     SeverityError,
		VariableName: name,
	}
}

// NewNoOverloadMatchError creates a DWScript-style overload resolution diagnostic.
func NewNoOverloadMatchError(pos lexer.Position, functionName string) *SemanticError {
	return &SemanticError{
		Type:         ErrorArgumentCount,
		Message:      fmt.Sprintf(`There is no overloaded version of "%s" that can be called with these arguments`, functionName),
		Pos:          pos,
		Severity:     SeverityError,
		FunctionName: functionName,
	}
}

// NewAccessibleMemberError creates a DWScript-style inaccessible/missing member diagnostic.
func NewAccessibleMemberError(pos lexer.Position, memberName, typeName string) *SemanticError {
	typeName = errors.SimplifyTypeName(typeName)
	return &SemanticError{
		Type:         ErrorVisibility,
		Message:      fmt.Sprintf(`There is no accessible member with name "%s" for type %s`, memberName, typeName),
		Pos:          pos,
		Severity:     SeverityError,
		VariableName: memberName,
		TypeName:     typeName,
	}
}

// NewUnknownMethodForTypeError creates upstream's CPE_UnknownMethodForType
// diagnostic, raised for a call on an enumeration type name.
func NewUnknownMethodForTypeError(pos lexer.Position, methodName, typeName string) *SemanticError {
	return &SemanticError{
		Type:         ErrorVisibility,
		Message:      fmt.Sprintf(`There is no accessible method with name "%s" for type %s`, methodName, typeName),
		Pos:          pos,
		Severity:     SeverityError,
		VariableName: methodName,
		TypeName:     typeName,
	}
}

// NewAbstractInstantiationError creates the DWScript abstract-instantiation diagnostic.
func NewAbstractInstantiationError(pos lexer.Position) *SemanticError {
	return &SemanticError{
		Type:     ErrorAbstractClass,
		Message:  "Error: " + errors.AbstractClassMessage,
		Pos:      pos,
		Severity: SeverityError,
	}
}

func NewStaticClassInstantiationError(pos lexer.Position, className string) *SemanticError {
	return &SemanticError{
		Type:      ErrorInvalidOperation,
		Message:   fmt.Sprintf(`Syntax Error: Class "%s" is static, instantiation not allowed`, className),
		Pos:       pos,
		Severity:  SeverityError,
		ClassName: className,
	}
}

func NewStaticClassNoInstancesError(pos lexer.Position, className string) *SemanticError {
	return &SemanticError{
		Type:      ErrorInvalidOperation,
		Message:   fmt.Sprintf(`Syntax Error: Class "%s" is static, no instances allowed`, className),
		Pos:       pos,
		Severity:  SeverityError,
		ClassName: className,
	}
}

func NewStaticClassInheritanceError(pos lexer.Position, parentName string) *SemanticError {
	return &SemanticError{
		Type:      ErrorInheritance,
		Message:   fmt.Sprintf(`Syntax Error: Class "%s" is not static, cannot inherit as static`, parentName),
		Pos:       pos,
		Severity:  SeverityError,
		ClassName: parentName,
	}
}

// NewClassMethodOrConstructorExpectedError creates the DWScript metaclass-access diagnostic.
func NewClassMethodOrConstructorExpectedError(pos lexer.Position) *SemanticError {
	return &SemanticError{
		Type:     ErrorInvalidOperation,
		Message:  "Syntax Error: Class method or constructor expected",
		Pos:      pos,
		Severity: SeverityError,
	}
}

// NewClassMemberExpectedError creates the DWScript class-member diagnostic.
func NewClassMemberExpectedError(pos lexer.Position) *SemanticError {
	return &SemanticError{
		Type:     ErrorInvalidOperation,
		Message:  "Syntax Error: Class member expected",
		Pos:      pos,
		Severity: SeverityError,
	}
}

// NewObjectReferenceNeededError creates the DWScript object-reference-needed diagnostic.
func NewObjectReferenceNeededError(pos lexer.Position) *SemanticError {
	return &SemanticError{
		Type:     ErrorInvalidOperation,
		Message:  "Syntax Error: Object reference needed to read/write an object field",
		Pos:      pos,
		Severity: SeverityError,
	}
}

// NewPropertyReadShouldBeStaticMethodError creates the DWScript static-read diagnostic.
func NewPropertyReadShouldBeStaticMethodError(pos lexer.Position) *SemanticError {
	return &SemanticError{
		Type:     ErrorInvalidOperation,
		Message:  "Syntax Error: Read access of property should be a static method",
		Pos:      pos,
		Severity: SeverityError,
	}
}

// NewPropertyWriteShouldBeStaticMethodError creates the DWScript static-write diagnostic.
func NewPropertyWriteShouldBeStaticMethodError(pos lexer.Position) *SemanticError {
	return &SemanticError{
		Type:     ErrorInvalidOperation,
		Message:  "Syntax Error: Write access of property should be a static method",
		Pos:      pos,
		Severity: SeverityError,
	}
}

// NewReadOnlyPropertyError creates a structured read-only-property diagnostic.
func NewReadOnlyPropertyError(pos lexer.Position, propertyName string) *SemanticError {
	return &SemanticError{
		Type:         ErrorInvalidAssignment,
		Message:      "Syntax Error: Cannot set a value for a read-only property",
		Pos:          pos,
		Severity:     SeverityError,
		VariableName: propertyName,
	}
}

// NewWriteOnlyPropertyError creates a structured write-only-property diagnostic.
func NewWriteOnlyPropertyError(pos lexer.Position, propertyName string) *SemanticError {
	return &SemanticError{
		Type:         ErrorInvalidOperation,
		Message:      "Syntax Error: Cannot read a write only property",
		Pos:          pos,
		Severity:     SeverityError,
		VariableName: propertyName,
	}
}

func NewNoDefaultPropertyError(pos lexer.Position, className string) *SemanticError {
	return &SemanticError{
		Type:      ErrorInvalidOperation,
		Message:   fmt.Sprintf(`Syntax Error: Class "%s" has no default property`, className),
		Pos:       pos,
		Severity:  SeverityError,
		ClassName: className,
	}
}

// NewPropertyValueTypeMismatchError creates a structured property value type diagnostic.
func NewPropertyValueTypeMismatchError(pos lexer.Position, expectedType, gotType string) *SemanticError {
	return &SemanticError{
		Type:     ErrorTypeMismatch,
		Message:  fmt.Sprintf(`Argument 0 expects type "%s" instead of "%s"`, errors.SimplifyTypeName(expectedType), errors.SimplifyTypeName(gotType)),
		Pos:      pos,
		Severity: SeverityError,
		TypeName: errors.SimplifyTypeName(expectedType),
		Context: map[string]interface{}{
			"expected": errors.SimplifyTypeName(expectedType),
			"got":      errors.SimplifyTypeName(gotType),
		},
	}
}

// NewPropertyDeclarationError creates a structured property-declaration diagnostic.
func NewPropertyDeclarationError(pos lexer.Position, message string) *SemanticError {
	return &SemanticError{
		Type:     ErrorInvalidOperation,
		Message:  message,
		Pos:      pos,
		Severity: SeverityError,
	}
}

// NewPropertyDeclarationArgumentCountError creates a structured property accessor arity diagnostic.
func NewPropertyDeclarationArgumentCountError(pos lexer.Position, message string) *SemanticError {
	return &SemanticError{
		Type:     ErrorArgumentCount,
		Message:  message,
		Pos:      pos,
		Severity: SeverityError,
	}
}

// NewPropertyDeclarationTypeMismatchError creates a structured property accessor type/signature diagnostic.
func NewPropertyDeclarationTypeMismatchError(pos lexer.Position, message string) *SemanticError {
	return &SemanticError{
		Type:     ErrorTypeMismatch,
		Message:  message,
		Pos:      pos,
		Severity: SeverityError,
	}
}

// NewMethodNotImplementedError creates the DWScript missing-method-implementation diagnostic.
func NewMethodNotImplementedError(pos lexer.Position, methodName, className string) *SemanticError {
	return &SemanticError{
		Type:         ErrorMethodForward,
		Message:      fmt.Sprintf(`Method "%s" of class "%s" not implemented`, methodName, className),
		Pos:          pos,
		Severity:     SeverityError,
		FunctionName: methodName,
		ClassName:    className,
	}
}

// NewForwardNotImplementedError creates DWScript's diagnostic for a routine
// declared `forward` (or in a unit interface) that is never implemented. DWScript
// says "function" for procedures too.
func NewForwardNotImplementedError(pos lexer.Position, name string) *SemanticError {
	return &SemanticError{
		Type:         ErrorRoutineForward,
		Message:      fmt.Sprintf(`The function "%s" was forward declared but not implemented`, name),
		Pos:          pos,
		Severity:     SeverityError,
		FunctionName: name,
	}
}

// NewArrayBoundsError creates a DWScript-style array bound diagnostic.
func NewArrayBoundsError(pos lexer.Position, message string) *SemanticError {
	return &SemanticError{
		AfterChildren: true,
		Type:          ErrorArrayBounds,
		Message:       "Syntax Error: " + message,
		Pos:           pos,
		Severity:      SeverityError,
	}
}

// NewRangeTypeMismatchError reports incompatible range endpoints.
func NewRangeTypeMismatchError(pos lexer.Position, startType, endType string) *SemanticError {
	return &SemanticError{
		AfterChildren: true,
		Type:          ErrorTypeMismatch,
		Message: fmt.Sprintf(`Range start and range stop are of incompatible types: "%s" and "%s"`,
			semanticDiagnosticTypeName(startType), semanticDiagnosticTypeName(endType)),
		Pos:      pos,
		Severity: SeverityError,
	}
}

// NewArrayIndexError creates a DWScript-style array index diagnostic.
func NewArrayIndexError(pos lexer.Position, expected, got string) *SemanticError {
	return &SemanticError{
		Type:     ErrorArrayIndex,
		Message:  fmt.Sprintf("Syntax Error: Array index expected \"%s\" but got \"%s\"", expected, got),
		Pos:      pos,
		Severity: SeverityError,
	}
}

// NewIncompatibleTypesPairError creates a DWScript-style incompatible-types diagnostic.
func NewIncompatibleTypesPairError(pos lexer.Position, left, right string) *SemanticError {
	left = semanticDiagnosticTypeName(errors.SimplifyTypeName(left))
	right = semanticDiagnosticTypeName(errors.SimplifyTypeName(right))
	return &SemanticError{
		Type:     ErrorTypeMismatch,
		Message:  fmt.Sprintf("Syntax Error: Incompatible types: \"%s\" and \"%s\"", left, right),
		Pos:      pos,
		Severity: SeverityError,
	}
}

// NewCannotAssignTypesError creates DWScript's directional incompatible-types
// diagnostic, naming the source type first and the target type second.
func NewCannotAssignTypesError(pos lexer.Position, from, to string) *SemanticError {
	from = semanticDiagnosticTypeName(errors.SimplifyTypeName(from))
	to = semanticDiagnosticTypeName(errors.SimplifyTypeName(to))
	return &SemanticError{
		Type:     ErrorTypeMismatch,
		Message:  fmt.Sprintf("Syntax Error: Incompatible types: Cannot assign \"%s\" to \"%s\"", from, to),
		Pos:      pos,
		Severity: SeverityError,
	}
}

// NewClassDoesNotImplementInterfaceError reports an invalid class-to-interface conversion.
func NewClassDoesNotImplementInterfaceError(pos lexer.Position, className, interfaceName string) *SemanticError {
	return &SemanticError{
		Type:     ErrorTypeMismatch,
		Message:  fmt.Sprintf(`Class "%s" does not implement interface "%s"`, className, interfaceName),
		Pos:      pos,
		Severity: SeverityError,
	}
}

// NewTooManyIndicesError reports an index beyond an array's dimensions.
func NewTooManyIndicesError(pos lexer.Position) *SemanticError {
	return &SemanticError{Type: ErrorArrayIndex, Message: "Too many indices", Pos: pos, Severity: SeverityError}
}

// NewInvalidInstructionError reports an expression that cannot stand alone.
func NewInvalidInstructionError(pos lexer.Position) *SemanticError {
	return &SemanticError{Type: ErrorInvalidOperation, Message: "Invalid Instruction - function or assignment expected", Pos: pos, Severity: SeverityError, AfterChildren: true}
}

// NewCannotIndexTypeError creates a structured non-indexable-type diagnostic.
func NewCannotIndexTypeError(pos lexer.Position, typeName string) *SemanticError {
	return &SemanticError{
		Type:     ErrorArrayIndex,
		Message:  "Array expected",
		Pos:      pos,
		Severity: SeverityError,
		TypeName: errors.SimplifyTypeName(typeName),
	}
}

// NewEnumerationExpectedError creates DWScript's diagnostic for a for-in loop
// over a type that is not an enumeration (`for i in Integer do`).
func NewEnumerationExpectedError(pos lexer.Position) *SemanticError {
	return &SemanticError{
		Type:     ErrorTypeMismatch,
		Message:  "Enumeration expected",
		Pos:      pos,
		Severity: SeverityError,
	}
}

// NewArrayDimensionTypeError creates a structured array dimension type diagnostic.
func NewArrayDimensionTypeError(pos lexer.Position, dimension int, got string) *SemanticError {
	got = errors.SimplifyTypeName(got)
	return &SemanticError{
		Type:     ErrorArrayIndex,
		Message:  "Integer expression expected",
		Pos:      pos,
		Severity: SeverityError,
		TypeName: got,
		Context: map[string]interface{}{
			"dimension": dimension,
		},
	}
}

// NewVisibilityScopeError creates a DWScript-style visibility diagnostic.
func NewVisibilityScopeError(pos lexer.Position, member string) *SemanticError {
	return &SemanticError{
		Type:         ErrorVisibility,
		Message:      fmt.Sprintf(`Member symbol "%s" is not visible from this scope`, member),
		Pos:          pos,
		Severity:     SeverityError,
		VariableName: member,
	}
}

// NewUnusedVariable creates an unused variable warning
func NewUnusedVariable(pos lexer.Position, varName string) *SemanticError {
	return &SemanticError{
		Type:         WarningUnusedVariable,
		Message:      fmt.Sprintf("Variable '%s' is declared but never used", varName),
		Pos:          pos,
		Severity:     SeverityWarning,
		VariableName: varName,
	}
}

// NewUnusedParameter creates an unused parameter warning
func NewUnusedParameter(pos lexer.Position, paramName string, funcName string) *SemanticError {
	return &SemanticError{
		Type:         WarningUnusedParameter,
		Message:      fmt.Sprintf("Parameter '%s' in function '%s' is never used", paramName, funcName),
		Pos:          pos,
		Severity:     SeverityWarning,
		VariableName: paramName,
		FunctionName: funcName,
	}
}

// NewUnusedFunction creates an unused function warning
func NewUnusedFunction(pos lexer.Position, funcName string) *SemanticError {
	return &SemanticError{
		Type:         WarningUnusedFunction,
		Message:      fmt.Sprintf("Function '%s' is declared but never used", funcName),
		Pos:          pos,
		Severity:     SeverityWarning,
		FunctionName: funcName,
	}
}

// NewDeprecatedWarning creates a deprecated feature warning
func NewDeprecatedWarning(pos lexer.Position, feature string, alternative string) *SemanticError {
	message := fmt.Sprintf("'%s' is deprecated", feature)
	if alternative != "" {
		message += fmt.Sprintf(", use '%s' instead", alternative)
	}

	return &SemanticError{
		Type:     WarningDeprecated,
		Message:  message,
		Pos:      pos,
		Severity: SeverityWarning,
		Context: map[string]interface{}{
			"feature":     feature,
			"alternative": alternative,
		},
	}
}
