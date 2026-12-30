package runtime

import (
	"fmt"

	"github.com/cwbudde/go-dws/internal/errors"
	"github.com/cwbudde/go-dws/internal/lexer"
	"github.com/cwbudde/go-dws/internal/types"
)

// CallStack manages the function call stack for execution tracking.
// It provides stack overflow detection and comprehensive stack trace support.
type CallStack struct {
	frames   errors.StackTrace
	units    []string
	maxDepth int
}

// NewCallStack creates a new call stack with the given maximum depth.
// If maxDepth is 0 or negative, a default of 1024 is used.
func NewCallStack(maxDepth int) *CallStack {
	if maxDepth <= 0 {
		maxDepth = 1024
	}
	return &CallStack{
		frames:   errors.NewStackTrace(),
		maxDepth: maxDepth,
	}
}

// Push adds a new frame to the call stack.
// Returns an error if the maximum depth is exceeded.
func (cs *CallStack) Push(functionName string, sourceFile string, pos *lexer.Position) error {
	return cs.PushWithUnit(functionName, sourceFile, pos, "")
}

// PushWithUnit adds a frame with its lexical declaring unit. An empty unit identifies the main module.
func (cs *CallStack) PushWithUnit(functionName string, sourceFile string, pos *lexer.Position, unitName string) error {
	if len(cs.frames) >= cs.maxDepth {
		return fmt.Errorf("stack overflow: maximum recursion depth (%d) exceeded in function '%s'", cs.maxDepth, functionName)
	}

	frame := errors.NewStackFrame(functionName, sourceFile, pos)
	cs.frames = append(cs.frames, frame)
	cs.units = append(cs.units, unitName)
	return nil
}

// Pop removes the most recent frame from the call stack.
// If the stack is empty, this is a no-op.
func (cs *CallStack) Pop() {
	if len(cs.frames) > 0 {
		cs.frames = cs.frames[:len(cs.frames)-1]
		cs.units = cs.units[:len(cs.units)-1]
	}
}

// CurrentUnit returns the unit of the innermost frame, including an explicit main-module frame.
func (cs *CallStack) CurrentUnit() string {
	if len(cs.units) == 0 {
		return ""
	}
	return cs.units[len(cs.units)-1]
}

// Current returns the current (most recent) stack frame, or nil if the stack is empty.
func (cs *CallStack) Current() *errors.StackFrame {
	if len(cs.frames) == 0 {
		return nil
	}
	return &cs.frames[len(cs.frames)-1]
}

// Depth returns the current depth of the call stack.
func (cs *CallStack) Depth() int {
	return len(cs.frames)
}

// Frames returns a copy of all stack frames (oldest to newest).
func (cs *CallStack) Frames() errors.StackTrace {
	frames := make(errors.StackTrace, len(cs.frames))
	copy(frames, cs.frames)
	return frames
}

// MaxDepth returns the maximum allowed depth of the call stack.
func (cs *CallStack) MaxDepth() int {
	return cs.maxDepth
}

// SetMaxDepth updates the maximum allowed depth (defaults to 1024 if invalid).
func (cs *CallStack) SetMaxDepth(maxDepth int) {
	if maxDepth <= 0 {
		maxDepth = 1024
	}
	cs.maxDepth = maxDepth
}

// IsEmpty returns true if the call stack has no frames.
func (cs *CallStack) IsEmpty() bool {
	return len(cs.frames) == 0
}

// WillOverflow returns true if pushing another frame would exceed maximum depth.
func (cs *CallStack) WillOverflow() bool {
	return len(cs.frames) >= cs.maxDepth
}

// Clear removes all frames from the call stack.
func (cs *CallStack) Clear() {
	cs.frames = errors.NewStackTrace()
	cs.units = nil
}

// String returns a string representation of the call stack.
func (cs *CallStack) String() string {
	return cs.frames.String()
}

// Clone creates a shallow copy of the call stack.
func (cs *CallStack) Clone() *CallStack {
	frames := make(errors.StackTrace, len(cs.frames))
	copy(frames, cs.frames)
	return &CallStack{
		frames:   frames,
		units:    append([]string(nil), cs.units...),
		maxDepth: cs.maxDepth,
	}
}

// FormatError formats an error message with the current call stack.
func (cs *CallStack) FormatError(message string) string {
	if len(cs.frames) == 0 {
		return message
	}
	return fmt.Sprintf("%s\n\nCall stack:\n%s", message, cs.String())
}

// GetFrameAt returns the frame at the given index, or nil if out of bounds.
func (cs *CallStack) GetFrameAt(index int) *errors.StackFrame {
	if index < 0 || index >= len(cs.frames) {
		return nil
	}
	return &cs.frames[index]
}

// FindFrame searches for the first frame with the given function name.
// Returns nil and -1 if not found.
func (cs *CallStack) FindFrame(functionName string) (*errors.StackFrame, int) {
	for i, frame := range cs.frames {
		if frame.FunctionName == functionName {
			return &frame, i
		}
	}
	return nil, -1
}

// ContainsFunction returns true if any frame in the stack has the given function name.
func (cs *CallStack) ContainsFunction(functionName string) bool {
	_, index := cs.FindFrame(functionName)
	return index != -1
}

// StackRecords builds the script-visible GetCallStack result, oldest first.
func StackRecords(frames errors.StackTrace) *ArrayValue {
	elements := make([]Value, len(frames))

	for idx, frame := range frames {
		fields := make(map[string]Value)
		fields["FunctionName"] = &StringValue{Value: frame.FunctionName}

		if frame.Position != nil {
			fields["Line"] = &IntegerValue{Value: int64(frame.Position.Line)}
			fields["Column"] = &IntegerValue{Value: int64(frame.Position.Column)}
		} else {
			fields["Line"] = &IntegerValue{Value: 0}
			fields["Column"] = &IntegerValue{Value: 0}
		}

		elements[idx] = &RecordValue{
			Fields:     fields,
			RecordType: nil,
		}
	}

	return &ArrayValue{
		Elements:  elements,
		ArrayType: types.NewDynamicArrayType(types.VARIANT),
	}
}
