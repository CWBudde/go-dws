package builtins

import (
	"strings"

	"github.com/cwbudde/go-dws/internal/interp/runtime"
)

// ============================================================================
// I/O Built-in Functions
// ============================================================================
//
// This file contains I/O functions that have been migrated from internal/interp
// to use the Context interface pattern.
//
// Functions in this file:
//   - Print: Print arguments without newline
//   - PrintLn: Print arguments with newline
//
// These functions use Context helper methods (Write, WriteLine) to access
// the output writer without creating circular dependencies.

// Print prints all arguments without a newline.
// Print(...values)
//
// Arguments are converted to strings and concatenated directly.
// Nil arguments are rendered as "<nil>".
//
// This corresponds to DWScript's Write() function.
func Print(ctx Context, args []Value) Value {
	return PrintValues(ctx, args, false)
}

// PrintLn prints all arguments followed by a newline.
// PrintLn(...values)
//
// Arguments are converted to strings and concatenated directly.
// Nil arguments are rendered as "<nil>".
// A newline is appended after all arguments.
//
// This corresponds to DWScript's WriteLn() function.
func PrintLn(ctx Context, args []Value) Value {
	return PrintValues(ctx, args, true)
}

// Output is the portion of a builtin context used by Print and PrintLn.
type Output interface {
	Write(string) Value
	WriteLine(string) Value
}

// PrintValues preserves Print's per-argument writes and PrintLn's single write.
func PrintValues(ctx Output, args []Value, newline bool) Value {
	var line strings.Builder
	for _, arg := range args {
		text := "<nil>"
		if arg != nil {
			text = arg.String()
		}
		if newline {
			line.WriteString(text)
		} else if failure := ctx.Write(text); failure != nil {
			return failure
		}
	}
	if newline {
		if failure := ctx.WriteLine(line.String()); failure != nil {
			return failure
		}
	}
	return &runtime.NilValue{}
}
