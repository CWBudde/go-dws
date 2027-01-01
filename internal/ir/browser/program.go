// Package browser records bindings between verified SSA and a JavaScript host.
// The keys are IR identities. Equal source spellings in different classes
// or units cannot change each other's bindings.
package browser

import "github.com/cwbudde/go-dws/internal/ir"

// Program is owned by one template or UJSCodeGenTests compilation.
// Ordinary standalone targets receive a plain ir.Module instead.
type Program struct {
	Module  *ir.Module
	Globals map[*ir.Global]string
	Imports map[*ir.Function]Import
	Classes map[ir.Type]*Class
	Inline  map[*ir.Function]*Block
	Async   map[*ir.Function]bool
	// Standalone binds the trusted JS harness without page sections. Its
	// globals still have deterministic cleanup on both exit paths.
	Standalone bool
	// Release also affects lowering, before the JavaScript transforms run.
	Release bool
}

// Block is an inline statement with a checked operand between each pair
// of fragments. A boxed operand is the cell of a var parameter itself.
type Block struct {
	Fragments []string
	Boxed     []bool
	// TopLevel declarations survive synthetic blocks for managed cleanup.
	TopLevel bool
}

// Import describes a page function, method or indexed property.
type Import struct {
	Name             string
	Owner            ir.Type
	Static, Property bool
}

// Class describes a JavaScript class or a DWScript subclass with native
// storage. Only the root declaration needs a constructor from the page.
type Class struct {
	Fields    map[string]string
	Methods   map[*ir.Function]string
	External  string
	Anonymous bool
}

// NewProgram creates empty binding tables before lowering a module.
func NewProgram() *Program {
	return &Program{
		Globals: make(map[*ir.Global]string),
		Imports: make(map[*ir.Function]Import),
		Classes: make(map[ir.Type]*Class),
		Inline:  make(map[*ir.Function]*Block),
		Async:   make(map[*ir.Function]bool),
	}
}
