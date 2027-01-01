package js

import (
	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// Keep the original module indices for class references, layouts and method
// keys. The live sets only filter declarations during emission.
type liveSet struct {
	functions map[*ir.Function]bool
	globals   map[*ir.Global]bool
	types     map[ir.Type]bool
}

func (e *emitter) keeps(f *ir.Function) bool {
	return e.live == nil || e.live.functions[f]
}

func (e *emitter) keepsType(t ir.Type) bool {
	return e.live == nil || e.live.types[t]
}

type linker struct {
	*emitter
	methods          map[ir.Type][]*ir.Function
	interfaces       map[ir.Type][]ir.Type
	pendingFunctions []*ir.Function
	pendingTypes     []ir.Type
}

// Link after verification and before generating adapters. Entry includes
// unit initialization and both normal and exceptional cleanup. Alternate
// between functions and types because callbacks and method tables can refer
// back to the types containing them.
func (e *emitter) link() {
	e.live = &liveSet{
		functions: make(map[*ir.Function]bool),
		globals:   make(map[*ir.Global]bool),
		types:     make(map[ir.Type]bool),
	}
	l := linker{emitter: e, methods: make(map[ir.Type][]*ir.Function), interfaces: make(map[ir.Type][]ir.Type)}
	for _, d := range e.module.Dispatch {
		l.methods[d.Class] = append(l.methods[d.Class], d.Signature, d.Target)
	}
	for _, impl := range e.module.Interfaces {
		l.interfaces[impl.Class] = append(l.interfaces[impl.Class], impl.Interface)
	}
	l.useFunction(e.module.Functions[0])
	for len(l.pendingFunctions) != 0 || len(l.pendingTypes) != 0 {
		for len(l.pendingFunctions) != 0 {
			f := l.pendingFunctions[0]
			l.pendingFunctions = l.pendingFunctions[1:]
			l.scanFunction(f)
		}
		for len(l.pendingTypes) != 0 {
			t := l.pendingTypes[0]
			l.pendingTypes = l.pendingTypes[1:]
			l.scanLayout(t)
		}
	}
}

func (l *linker) useFunction(f *ir.Function) {
	if f != nil && !l.live.functions[f] {
		l.live.functions[f] = true
		l.pendingFunctions = append(l.pendingFunctions, f)
	}
}

func (l *linker) useType(t ir.Type) {
	if t >= ir.FirstUser && !l.live.types[t] {
		l.live.types[t] = true
		l.pendingTypes = append(l.pendingTypes, t)
	}
}

func (l *linker) scanLayout(t ir.Type) {
	d := l.definition(t)
	l.useType(d.Parent)
	l.useType(d.Key)
	l.useType(d.Elem)
	l.useType(d.Return)
	for _, p := range d.Params {
		l.useType(p)
	}
	for _, f := range d.Fields {
		l.useType(f.Type)
	}
	l.useFunction(d.Destructor)
	for _, method := range l.methods[t] {
		l.useFunction(method)
	}
	for _, iface := range l.interfaces[t] {
		l.useType(iface)
	}
	if l.browser != nil && l.browser.Classes[t] != nil {
		for method := range l.browser.Classes[t].Methods {
			l.useFunction(method)
		}
	}
}

func (l *linker) scanFunction(f *ir.Function) {
	l.useType(f.Return)
	for _, p := range f.Params {
		l.useType(p.Type)
	}
	if l.browser != nil {
		l.useType(l.browser.Imports[f].Owner)
	}
	var targets map[*ir.Value]bool
	for _, b := range f.Blocks {
		for _, phi := range b.Phis {
			l.useType(phi.Result.Type)
		}
		for _, in := range b.Instrs {
			if in.Result != nil {
				l.useType(in.Result.Type)
			}
			if in.Global != nil {
				l.live.globals[in.Global] = true
				l.useType(in.Global.Type)
			}
			// Includes closures created for embedded JavaScript references.
			l.useFunction(in.Callee)
			if l.nativeTest(in) {
				if targets == nil {
					targets = make(map[*ir.Value]bool)
				}
				targets[in.Args[1]] = true
			}
		}
	}
	if len(targets) != 0 {
		l.nativeTypeTests(f, targets)
	}
}

func (l *linker) nativeTest(in *ir.Instr) bool {
	return l.browser != nil && len(l.browser.Classes) != 0 && in.Op == ir.OpCall && in.Callee.Builtin &&
		ident.Equal(in.Callee.Name, "object.is") && len(in.Args) == 2 && in.Args[1].Type == ir.Int
}

// Native instanceof needs the constructor even when its only use is the
// integer type ID in an "is" test. Scan definitions in a separate pass so
// a block can precede its dominator in the module's block order.
func (l *linker) nativeTypeTests(f *ir.Function, targets map[*ir.Value]bool) {
	for _, block := range f.Blocks {
		for _, in := range block.Instrs {
			if in.Op != ir.OpConst || !targets[in.Result] {
				continue
			}
			delete(targets, in.Result)
			id, ok := in.Literal.(int64)
			if ok && id >= int64(ir.FirstUser) && id-int64(ir.FirstUser) < int64(len(l.module.Types)) {
				l.useType(ir.Type(id))
			}
		}
	}
	// For a dynamic IR operand conservatively retain all external constructors.
	if len(targets) != 0 {
		for t := range l.browser.Classes {
			l.useType(t)
		}
	}
}
