package js

import "github.com/cwbudde/go-dws/internal/ir"

func (e *emitter) keeps(f *ir.Function) bool {
	return e.live == nil || e.live[f]
}

// Link after verification and before generating adapters. A builtin referenced
// only by unreachable code need not have an implementation on this host.
// Retain the original declaration IDs for method-table keys.
func (e *emitter) link() {
	e.live = make(map[*ir.Function]bool)
	var pending []*ir.Function
	add := func(f *ir.Function) {
		if f != nil && !e.live[f] {
			e.live[f] = true
			pending = append(pending, f)
		}
	}
	add(e.module.Functions[0])
	for _, d := range e.module.Types {
		add(d.Destructor)
	}
	for _, binding := range e.module.Dispatch {
		add(binding.Signature)
		add(binding.Target)
	}
	if e.browser != nil {
		for _, class := range e.browser.Classes {
			for method := range class.Methods {
				add(method)
			}
		}
	}
	for len(pending) > 0 {
		f := pending[0]
		pending = pending[1:]
		for _, b := range f.Blocks {
			for _, in := range b.Instrs {
				add(in.Callee)
			}
		}
	}
}
