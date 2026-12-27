// Package runtime provides runtime value types for the DWScript interpreter.
// This file contains ExceptionValue, the runtime representation of exceptions.
package runtime

import (
	"fmt"
	"strings"

	"github.com/cwbudde/go-dws/internal/errors"
	"github.com/cwbudde/go-dws/internal/lexer"
)

// ExceptionValue represents an exception object at runtime.
// It holds the exception class type, the message, position, and the call stack at the point of raise.
type ExceptionValue struct {
	ClassInfo any             // Deprecated: Use Metadata instead.
	Metadata  *ClassMetadata  // AST-free class metadata
	Instance  *ObjectInstance // Exception object instance
	Position  *lexer.Position // Position where the exception was raised (for error reporting)
	// OriginPos overrides the position of the innermost stack-trace frame: the site
	// where the exception object was constructed (`EFoo.Create(...)`), reported
	// at the constructor's *name* token. DWScript captures the call stack when
	// an exception is built, so this frame is the constructor call, not the
	// `raise` statement — which is why it differs from Position, the position
	// DWScript reports in an unhandled-exception message (just past the raised
	// expression). Nil means no extra innermost frame is contributed.
	OriginPos *lexer.Position
	// ReRaisePos is the position of a `raise E` that re-raised an exception object
	// already in flight (typically `raise ExceptObject`). DWScript keeps the
	// original message and position and appends this one, so the unhandled report
	// reads "<message> [original] [re-raise]" — see SimpleScripts/re_raise. Nil for
	// an exception that was raised only once.
	ReRaisePos *lexer.Position
	Message    string // Exception message

	CallStack errors.StackTrace // Stack trace at the point the exception was raised

	// UserRaised marks exceptions raised by an explicit `raise` statement in
	// script code. DWScript reports these unhandled as
	// "User defined exception: <message>"; runtime errors keep their message.
	UserRaised bool
}

// UnhandledMessage renders the script diagnostic after the last cleanup
// action. The original object may have already run its destructor.
func (exc *ExceptionValue) UnhandledMessage() string {
	message := exc.Message
	if message == "" {
		message = exc.Inspect()
	}
	// Match DWScript's unhandled-exception report: explicit raises are
	// prefixed "User defined exception:", the raise position is
	// appended, and each call site is listed labeled by its containing
	// routine (see StackTrace.DWScriptString).
	if exc.UserRaised {
		message = "User defined exception: " + message
	}
	if exc.Position != nil && exc.Position.IsValid() && !strings.Contains(message, "[line:") {
		message = fmt.Sprintf("%s [line: %d, column: %d]", message, exc.Position.Line, exc.Position.Column)
	}
	if exc.ReRaisePos != nil && exc.ReRaisePos.IsValid() {
		message = fmt.Sprintf("%s [line: %d, column: %d]", message, exc.ReRaisePos.Line, exc.ReRaisePos.Column)
	}
	if trace := exc.CallStack.DWScriptString(); trace != "" {
		message += "\n" + trace
	}
	return FormatDWScriptExceptionMessage(message)
}

// FormatDWScriptExceptionMessage normalizes the casing of cast errors.
func FormatDWScriptExceptionMessage(message string) string {
	message = strings.TrimSpace(message)
	switch {
	case strings.HasPrefix(message, "cannot cast interface of "):
		return "Cannot cast interface of " + strings.TrimPrefix(message, "cannot cast interface of ")
	case strings.HasPrefix(message, "class \"") && strings.Contains(message, "\" does not implement interface "):
		return "Class " + strings.TrimPrefix(message, "class ")
	default:
		return message
	}
}

// Type returns the type of this exception value.
func (e *ExceptionValue) Type() string {
	// Prefer metadata if available
	if e.Metadata != nil {
		return e.Metadata.Name
	}
	// Fallback to ClassInfo for backward compatibility
	if e.ClassInfo != nil {
		return "EXCEPTION"
	}
	return "EXCEPTION"
}

// StackTraceString renders the call stack for DWScript's Exception.StackTrace
// property: one line per active routine (innermost first), each labeled with the
// routine that made the call and positioned at that call site. The exception's
// construction site (OriginPos) is the innermost frame, labeled by the routine
// that constructed it. The outermost frame is the main program, whose label is
// empty.
func (e *ExceptionValue) StackTraceString() string {
	if e == nil {
		return ""
	}
	frames := make(errors.StackTrace, len(e.CallStack), len(e.CallStack)+1)
	copy(frames, e.CallStack)
	if origin := e.originFramePos(); origin != nil {
		// Append the construction site as the innermost frame. Its label is
		// supplied by the preceding (raising) frame in DWScriptString, so the
		// name is unused.
		frames = append(frames, errors.NewStackFrame("", "", origin))
	}
	return frames.DWScriptString()
}

// originFramePos resolves the innermost stack-trace frame position: OriginPos
// when set, otherwise the reported raise position. A runtime error (division by
// zero, nil dereference, ...) has no separate construction site, so the two
// coincide.
func (e *ExceptionValue) originFramePos() *lexer.Position {
	if e.OriginPos != nil {
		return e.OriginPos
	}
	return e.Position
}

// GetInstance returns the ObjectInstance from this exception.
// Returns interface{} to avoid circular import issues with evaluator package.
func (e *ExceptionValue) GetInstance() interface{} {
	if e == nil {
		return nil
	}
	return e.Instance
}

// Inspect returns a string representation of the exception.
func (e *ExceptionValue) Inspect() string {
	if e == nil {
		return "EXCEPTION: <nil>"
	}
	// Prefer metadata if available
	if e.Metadata != nil {
		return fmt.Sprintf("%s: %s", e.Metadata.Name, e.Message)
	}
	// Fallback for backward compatibility
	return fmt.Sprintf("EXCEPTION: %s", e.Message)
}

// NewException creates a new exception with class metadata and message.
// This is the primary constructor for exceptions in the runtime.
func NewException(metadata *ClassMetadata, instance *ObjectInstance, message string, pos *lexer.Position, callStack errors.StackTrace) *ExceptionValue {
	return &ExceptionValue{
		Metadata:  metadata,
		Instance:  instance,
		Message:   message,
		Position:  pos,
		CallStack: callStack,
	}
}

// NewExceptionFromObject wraps an existing ObjectInstance as an exception.
// Used for raise statements with object instances.
func NewExceptionFromObject(instance *ObjectInstance, message string, pos *lexer.Position, callStack errors.StackTrace) *ExceptionValue {
	// Extract metadata from instance
	var metadata *ClassMetadata
	if instance != nil && instance.Class != nil {
		metadata = instance.Class.GetMetadata()
	}

	return &ExceptionValue{
		Metadata:  metadata,
		Instance:  instance,
		Message:   message,
		Position:  pos,
		CallStack: callStack,
	}
}
