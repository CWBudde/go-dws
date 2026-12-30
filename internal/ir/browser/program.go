// Package browser records bindings between verified SSA and a host page.
// The keys are IR identities. Equal source spellings in different classes
// or units cannot change each other's bindings.
package browser

import "github.com/cwbudde/go-dws/internal/ir"

// Program is owned by a single browser compilation. Standalone backends
// never receive the page bindings or the filter language extensions.
type Program struct {
	Module  *ir.Module
	Globals map[*ir.Global]string
	Imports map[*ir.Function]Import
	Classes map[ir.Type]*Class
	Inline  map[*ir.Function]*Block
	Async   map[*ir.Function]bool
	// Release also affects lowering, before the JavaScript transforms run.
	Release bool
}

// Block is an inline statement with a checked operand between each pair
// of fragments. A boxed operand is the cell of a var parameter itself.
type Block struct {
	Fragments []string
	Boxed     []bool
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
