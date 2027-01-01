// Package backend defines the boundary between verified SSA and target execution.
package backend

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/cwbudde/go-dws/internal/ir"
)

// Target compiles a verified module in a caller-owned temporary directory.
// The caller removes that directory after the last run. HostFiles reports
// whether a script can modify files in the working directory.
type Target struct {
	Compile func(context.Context, *ir.Module, string) (Program, error)
	// CheckRuntime, when set, validates the execution host even if all
	// drivers in a fixture suite are rejected before reaching compilation.
	CheckRuntime func(context.Context) error
	Name         string
	HostFiles    bool
}

// Program runs a compiled artifact in the specified working directory.
// Each run starts with fresh program state. Return an error for a tool,
// resource or infrastructure failure and Result.Failure for a script error.
type Program interface {
	Run(context.Context, string) (Result, error)
}

// Result preserves the exact output produced before termination.
type Result struct {
	Failure *Failure
	Output  string
}

// UnitPhase identifies a unit lifecycle boundary crossed by a failure.
// Zero means the fault escaped from ordinary program execution.
type UnitPhase uint8

// Each boundary has its own DWScript diagnostic.
const (
	UnitDeclaration UnitPhase = iota + 1
	UnitInitialization
	UnitFinalization
)

// Failure identifies an uncaught script error at its one-based source location.
type Failure struct {
	Message string
	// Callers contains the remaining DWScript trace lines, newest first.
	// The fault's own position is stored separately below.
	Callers      string
	Line, Column int
	UnitPhase    UnitPhase
}

// Diagnostic joins the fault and its call sites in DWScript wire format.
func (f Failure) Diagnostic() string {
	msg := f.Message
	if f.Line > 0 && !strings.Contains(msg, "[line:") {
		msg += fmt.Sprintf(" [line: %d, column: %d]", f.Line, f.Column)
	}
	if f.Callers != "" {
		msg += "\n" + f.Callers
	}
	return msg
}

// ErrUnsupported marks a target limitation. Wrap it with a specific reason.
var ErrUnsupported = errors.New("unsupported by backend")
