// Package structure turns verified SSA into structured control flow for
// JavaScript and WebAssembly. Values denote function-local variables in
// this representation. Source declarations and instructions are borrowed
// from the read-only IR, which remains available to SSA consumers.
package structure

import "github.com/cwbudde/go-dws/internal/ir"

// Module keeps source declaration order, including builtin signatures.
type Module struct {
	Source    *ir.Module
	Functions []*Function
}

// Function uses Source for its signature. Locals contains every result
// variable, including phi destinations, catch variables and scratch space.
// Parameters are separate. A builtin has no body or locals.
type Function struct {
	Source *ir.Function
	Locals []*ir.Value
	Body   Seq
}

// Seq executes its statements in order until a control transfer.
type Seq []Stmt

// Stmt is one of the pointer types below.
type Stmt interface{ statement() }

// Exec executes a source instruction and assigns its result, if present.
// A handler's OpException is bound by Try instead.
type Exec struct{ Instr *ir.Instr }

// Copy reads Src and writes Dst immediately. Parallel copies along an
// incoming edge are already scheduled, including cycle-breaking temporaries.
type Copy struct{ Dst, Src *ir.Value }

// If executes exactly one arm according to the Boolean variable Cond.
type If struct {
	Cond       *ir.Value
	Then, Else Seq
}

// Label identifies a lexical transfer target within one function.
type Label int

// Scope is a labeled block. A break resumes after the block.
type Scope struct {
	Body  Seq
	Label Label
}

// Loop repeats Body until it exits by a control transfer.
type Loop struct {
	Body  Seq
	Label Label
}

// Break exits the enclosing Scope or Loop bearing Label.
type Break struct{ Label Label }

// Continue starts the next iteration of the enclosing Loop bearing Label.
type Continue struct{ Label Label }

// Return finishes the call. Value is nil for a procedure.
type Return struct{ Value *ir.Value }

// Throw propagates an exception to the nearest enclosing protected body.
type Throw struct{ Value *ir.Value }

// Try binds Exception and runs Handler outside Body's protection on unwind.
// Kind records the source region. For ir.Finally the handler contains
// exceptional cleanup and its own explicit rethrow or overriding transfer.
// Normal cleanup is already present in the surrounding statements.
type Try struct {
	Exception     *ir.Value
	Body, Handler Seq
	Kind          ir.RegionKind
}

// Dispatch is a function-wide fallback for irreducible graphs. Enter case
// zero and execute cases until a return or uncaught exception.
type Dispatch struct{ Cases []Seq }

// Next immediately selects another zero-based case of Dispatch.
type Next struct{ Case int }

func (*Exec) statement()     {}
func (*Copy) statement()     {}
func (*If) statement()       {}
func (*Scope) statement()    {}
func (*Loop) statement()     {}
func (*Break) statement()    {}
func (*Continue) statement() {}
func (*Return) statement()   {}
func (*Throw) statement()    {}
func (*Try) statement()      {}
func (*Dispatch) statement() {}
func (*Next) statement()     {}
