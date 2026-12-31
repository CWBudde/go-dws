// Package errors provides error formatting utilities for the DWScript compiler.
// It formats compiler errors with source context, line/column information,
// and visual indicators (carets) pointing to the error location.
package errors

import (
	"fmt"
	"strings"

	"github.com/cwbudde/go-dws/internal/genericname"
	"github.com/cwbudde/go-dws/internal/lexer"
)

// CompilerError represents a single compilation error with position and context.
type CompilerError struct {
	Message string
	Source  string
	File    string
	Pos     lexer.Position
}

// NewCompilerError creates a new compiler error.
func NewCompilerError(pos lexer.Position, message, source, file string) *CompilerError {
	return &CompilerError{
		Pos:     pos,
		Message: message,
		Source:  source,
		File:    file,
	}
}

// Error implements the error interface.
func (e *CompilerError) Error() string {
	return e.Format(false)
}

// Format formats the error message with source context.
// If color is true, ANSI color codes are used for terminal output.
func (e *CompilerError) Format(color bool) string {
	var sb strings.Builder

	// File and position header
	if e.File != "" {
		fmt.Fprintf(&sb, "Error in %s:%d:%d\n", e.File, e.Pos.Line, e.Pos.Column)
	} else {
		fmt.Fprintf(&sb, "Error at line %d:%d\n", e.Pos.Line, e.Pos.Column)
	}

	// Extract the relevant source line
	sourceLine := e.getSourceLine(e.Pos.Line)
	if sourceLine != "" {
		// Line number and source
		lineNumStr := fmt.Sprintf("%4d | ", e.Pos.Line)
		sb.WriteString(lineNumStr)
		sb.WriteString(sourceLine)
		sb.WriteString("\n")

		// Caret indicator
		sb.WriteString(strings.Repeat(" ", len(lineNumStr)+e.Pos.Column-1))
		if color {
			sb.WriteString("\033[1;31m") // Red bold
		}
		sb.WriteString("^")
		if color {
			sb.WriteString("\033[0m") // Reset
		}
		sb.WriteString("\n")
	}

	// Error message
	if color {
		sb.WriteString("\033[1m") // Bold
	}
	sb.WriteString(e.Message)
	if color {
		sb.WriteString("\033[0m") // Reset
	}

	return sb.String()
}

// getSourceLine extracts a specific line from the source code.
// Lines are 1-indexed.
func (e *CompilerError) getSourceLine(lineNum int) string {
	if e.Source == "" {
		return ""
	}

	lines := strings.Split(e.Source, "\n")
	if lineNum < 1 || lineNum > len(lines) {
		return ""
	}

	return lines[lineNum-1]
}

// getSourceContext extracts multiple lines around the error for context.
// Returns lines from (lineNum - contextBefore) to (lineNum + contextAfter).
func (e *CompilerError) getSourceContext(lineNum, contextBefore, contextAfter int) []string {
	if e.Source == "" {
		return nil
	}

	lines := strings.Split(e.Source, "\n")
	if lineNum < 1 || lineNum > len(lines) {
		return nil
	}

	start := lineNum - contextBefore
	if start < 1 {
		start = 1
	}

	end := lineNum + contextAfter
	if end > len(lines) {
		end = len(lines)
	}

	return lines[start-1 : end]
}

// FormatWithContext formats the error with surrounding source context.
func (e *CompilerError) FormatWithContext(contextLines int, color bool) string {
	var sb strings.Builder

	// File and position header
	if e.File != "" {
		fmt.Fprintf(&sb, "Error in %s:%d:%d\n", e.File, e.Pos.Line, e.Pos.Column)
	} else {
		fmt.Fprintf(&sb, "Error at line %d:%d\n", e.Pos.Line, e.Pos.Column)
	}

	// Get context lines
	contextLinesList := e.getSourceContext(e.Pos.Line, contextLines, contextLines)
	if len(contextLinesList) == 0 {
		// Fallback to single line
		return e.Format(color)
	}

	// Calculate starting line number
	startLine := e.Pos.Line - contextLines
	if startLine < 1 {
		startLine = 1
	}

	// Display context
	for i, line := range contextLinesList {
		currentLine := startLine + i
		lineNumStr := fmt.Sprintf("%4d | ", currentLine)

		// Highlight the error line
		if currentLine == e.Pos.Line {
			if color {
				sb.WriteString("\033[1m") // Bold
			}
			sb.WriteString(lineNumStr)
			sb.WriteString(line)
			if color {
				sb.WriteString("\033[0m") // Reset
			}
			sb.WriteString("\n")

			// Caret indicator
			sb.WriteString(strings.Repeat(" ", len(lineNumStr)+e.Pos.Column-1))
			if color {
				sb.WriteString("\033[1;31m") // Red bold
			}
			sb.WriteString("^")
			if color {
				sb.WriteString("\033[0m") // Reset
			}
			sb.WriteString("\n")
		} else {
			// Context lines (dimmed if color enabled)
			if color {
				sb.WriteString("\033[2m") // Dim
			}
			sb.WriteString(lineNumStr)
			sb.WriteString(line)
			if color {
				sb.WriteString("\033[0m") // Reset
			}
			sb.WriteString("\n")
		}
	}

	// Error message
	sb.WriteString("\n")
	if color {
		sb.WriteString("\033[1m") // Bold
	}
	sb.WriteString(e.Message)
	if color {
		sb.WriteString("\033[0m") // Reset
	}

	return sb.String()
}

// FormatErrors formats multiple compiler errors.
// Each error is formatted individually with source context.
func FormatErrors(errors []*CompilerError, color bool) string {
	if len(errors) == 0 {
		return ""
	}

	if len(errors) == 1 {
		return errors[0].Format(color)
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, "Compilation failed with %d error(s):\n\n", len(errors))

	for i, err := range errors {
		fmt.Fprintf(&sb, "[Error %d of %d]\n", i+1, len(errors))
		sb.WriteString(err.Format(color))
		if i < len(errors)-1 {
			sb.WriteString("\n\n")
		}
	}

	return sb.String()
}

// FormatErrorsWithContext formats multiple compiler errors with source context.
func FormatErrorsWithContext(errors []*CompilerError, contextLines int, color bool) string {
	if len(errors) == 0 {
		return ""
	}

	if len(errors) == 1 {
		return errors[0].FormatWithContext(contextLines, color)
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, "Compilation failed with %d error(s):\n\n", len(errors))

	for i, err := range errors {
		fmt.Fprintf(&sb, "[Error %d of %d]\n", i+1, len(errors))
		sb.WriteString(err.FormatWithContext(contextLines, color))
		if i < len(errors)-1 {
			sb.WriteString("\n\n")
		}
	}

	return sb.String()
}

// FromStringErrors converts string error messages to CompilerErrors.
// This is a helper for backward compatibility with existing error reporting.
// Position information must be extracted from the error string (format: "message at line:column").
func FromStringErrors(stringErrors []string, source, file string) []*CompilerError {
	errors := make([]*CompilerError, 0, len(stringErrors))

	for _, errStr := range stringErrors {
		// Try to extract position from error string
		pos, message := parseErrorString(errStr)
		errors = append(errors, NewCompilerError(pos, message, source, file))
	}

	return errors
}

// parseErrorString attempts to extract position information from an error string.
// Expected format: "...at LINE:COLUMN" or "message"
func parseErrorString(errStr string) (lexer.Position, string) {
	// Look for " at LINE:COLUMN" pattern
	atIndex := strings.LastIndex(errStr, " at ")
	if atIndex == -1 {
		// No position information found
		return lexer.Position{Line: 0, Column: 0}, errStr
	}

	// Extract position part
	posStr := errStr[atIndex+4:] // Skip " at "
	message := strings.TrimSpace(errStr[:atIndex])

	// Parse LINE:COLUMN
	var line, column int
	_, err := fmt.Sscanf(posStr, "%d:%d", &line, &column)
	if err != nil {
		// Failed to parse, return as-is
		return lexer.Position{Line: 0, Column: 0}, errStr
	}

	return lexer.Position{Line: line, Column: column}, message
}

// DWScript-compatible error formatting functions
// These produce error messages in the format expected by the original DWScript compiler

// FormatDWScriptError formats an error message in DWScript format:
// "Syntax Error: <message> [line: X, column: Y]"
func FormatDWScriptError(message string, line, column int) string {
	return fmt.Sprintf("Syntax Error: %s [line: %d, column: %d]", message, line, column)
}

// FormatUnknownName formats an "Unknown name" error in DWScript format
func FormatUnknownName(name string, line, column int) string {
	return FormatDWScriptError(fmt.Sprintf("Unknown name \"%s\"", name), line, column)
}

// FormatIncompatibleTypes formats a type incompatibility error in DWScript format
func FormatIncompatibleTypes(message string, line, column int) string {
	return FormatDWScriptError(fmt.Sprintf("Incompatible types: %s", message), line, column)
}

// FormatCannotAssign formats a "Cannot assign" error in DWScript format
func FormatCannotAssign(fromType, toType string, line, column int) string {
	message := fmt.Sprintf("Cannot assign \"%s\" to \"%s\"",
		SimplifyTypeName(fromType),
		SimplifyTypeName(toType),
	)
	return FormatIncompatibleTypes(message, line, column)
}

// FormatArrayIndexError formats an array index type error in DWScript format
func FormatArrayIndexError(expectedType, gotType string, line, column int) string {
	message := fmt.Sprintf("Array index expected \"%s\" but got \"%s\"", expectedType, gotType)
	return FormatDWScriptError(message, line, column)
}

// FormatArgumentError formats a function argument type error in DWScript format
// Note: DWScript uses 0-based argument indexing in error messages
func FormatArgumentError(argIndex int, expectedType, gotType string, line, column int) string {
	message := fmt.Sprintf("Argument %d expects type \"%s\" instead of \"%s\"",
		argIndex, SimplifyTypeName(expectedType), SimplifyTypeName(gotType))
	return FormatDWScriptError(message, line, column)
}

// FormatValuelessArgumentError formats DWScript's short argument type error,
// reported when the argument has no type at all (a procedure call): there is
// no "instead of" clause because there is nothing to name.
func FormatValuelessArgumentError(argIndex int, expectedType string, line, column int) string {
	message := fmt.Sprintf("Argument %d expects type \"%s\"", argIndex, SimplifyTypeName(expectedType))
	return FormatDWScriptError(message, line, column)
}

// FormatParameterError formats a parameter type error in DWScript format
func FormatParameterError(expectedType, gotType string, line, column int) string {
	message := fmt.Sprintf("Incompatible parameter types - \"%s\" expected (instead of \"%s\")", expectedType, gotType)
	return FormatDWScriptError(message, line, column)
}

// FormatMemberAccessError formats a member access error in DWScript format
func FormatMemberAccessError(memberName, typeName string, line, column int) string {
	message := fmt.Sprintf("There is no accessible member with name \"%s\" for type %s", memberName, typeName)
	return FormatDWScriptError(message, line, column)
}

// FormatDuplicateDeclarationError formats a duplicate declaration error in DWScript format
func FormatDuplicateDeclarationError(kind, name string, line, column int) string {
	message := fmt.Sprintf("There is already a %s with name \"%s\"", kind, name)
	return FormatDWScriptError(message, line, column)
}

// FormatNameAlreadyExists formats a "Name already exists" error in DWScript format
func FormatNameAlreadyExists(name string, line, column int) string {
	message := fmt.Sprintf("Name \"%s\" already exists", name)
	return FormatDWScriptError(message, line, column)
}

// FormatTypeAlreadyDefined formats a type already defined error in DWScript format
func FormatTypeAlreadyDefined(typeName, kind string, line, column int) string {
	message := fmt.Sprintf("%s \"%s\" already defined", kind, typeName)
	return FormatDWScriptError(message, line, column)
}

// FormatDuplicateFieldError formats a duplicate field/member error in DWScript format
func FormatDuplicateFieldError(fieldName, containerKind, containerName string, line, column int) string {
	message := fmt.Sprintf("There is already a %s with name \"%s\" in %s \"%s\"", "field", fieldName, containerKind, containerName)
	return FormatDWScriptError(message, line, column)
}

// FormatNoOverloadError formats an overload resolution error in DWScript format
func FormatNoOverloadError(functionName string, line, column int) string {
	message := fmt.Sprintf("There is no overloaded version of \"%s\" that can be called with these arguments", functionName)
	return FormatDWScriptError(message, line, column)
}

// AbstractClassMessage identifies the same failure at compile time and
// when a class reference selects an abstract target at runtime.
const AbstractClassMessage = "Trying to create an instance of an abstract class"

// FormatAbstractClassError formats an abstract class instantiation error in DWScript format.
func FormatAbstractClassError(line, column int) string {
	return fmt.Sprintf("Error: %s [line: %d, column: %d]", AbstractClassMessage, line, column)
}

// FormatVisibilityError formats a visibility/accessibility error in DWScript format
func FormatVisibilityError(visibility, kind, memberName, className string, line, column int) string {
	message := fmt.Sprintf("Cannot access %s %s \"%s\" of class \"%s\"", visibility, kind, memberName, className)
	return FormatDWScriptError(message, line, column)
}

// FormatIncompatibleTypesError formats a general type incompatibility error in DWScript format
func FormatIncompatibleTypesError(fromType, toType string, line, column int) string {
	message := fmt.Sprintf("Incompatible types: Cannot assign \"%s\" to \"%s\"", fromType, toType)
	return FormatDWScriptError(message, line, column)
}

// FormatExpectedArgumentCountError formats a function argument count error in DWScript format
func FormatExpectedArgumentCountError(functionName string, expectedCount, gotCount int, line, column int) string {
	var message string
	if expectedCount == 1 {
		message = fmt.Sprintf("function '%s' expects 1 argument, got %d", functionName, gotCount)
	} else {
		message = fmt.Sprintf("function '%s' expects %d arguments, got %d", functionName, expectedCount, gotCount)
	}
	return FormatDWScriptError(message, line, column)
}

// SimplifyTypeName removes parent class information from type names for error messages
// Converts "ClassName(ParentClass)" to "ClassName" and "array of ClassName(Parent)" to "array of ClassName"
func SimplifyTypeName(typeName string) string {
	typeName = genericname.Display(typeName)
	if typeName == "Void" {
		return "void"
	}
	// Handle array types: "array of ClassName(Parent)" -> "array of ClassName"
	if strings.HasPrefix(typeName, "array of ") {
		elementType := typeName[9:] // Skip "array of "
		return "array of " + SimplifyTypeName(elementType)
	}

	// Handle array with bounds: "array[X..Y] of ClassName(Parent)" -> "array[X..Y] of ClassName"
	if strings.HasPrefix(typeName, "array[") {
		closeBracket := strings.Index(typeName, "] of ")
		if closeBracket > 0 {
			prefix := "array " + typeName[len("array"):closeBracket+5] // Include "] of "
			elementType := typeName[closeBracket+5:]
			return prefix + SimplifyTypeName(elementType)
		}
		return "array " + typeName[len("array"):]
	}

	// Parentheses on routine types delimit parameters, not a parent class.
	// Accept both the diagnostic spelling ("procedure Test(...)") and the
	// internal unnamed spelling ("procedure(...)").
	kind := strings.TrimPrefix(typeName, "class ")
	if end := strings.IndexAny(kind, " ("); end >= 0 {
		kind = kind[:end]
	}
	switch kind {
	case "function", "procedure", "constructor", "destructor":
		return typeName
	}

	// Remove parent class info: "ClassName(ParentClass)" -> "ClassName"
	if parenIdx := strings.Index(typeName, "("); parenIdx > 0 {
		return typeName[:parenIdx]
	}

	return typeName
}
