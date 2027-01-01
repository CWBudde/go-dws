package js

import (
	"github.com/evanw/esbuild/pkg/api"

	"github.com/cwbudde/go-dws/internal/ir"
)

// BrowserOptions controls independent transformations on a single page
// program. The zero value emits the ordinary, readable JavaScript.
type BrowserOptions struct {
	Optimize  bool
	SmartLink bool
	Obfuscate bool
}

type methodSlot struct {
	signature *ir.Function
	index     int
}

// Only bypass dispatch when every implementation of the slot is the
// declaration itself. Interface and overridden calls keep their tables.
func directMethods(m *ir.Module) map[methodSlot]bool {
	direct := make(map[methodSlot]bool)
	for _, binding := range m.Dispatch {
		key := methodSlot{binding.Signature, binding.Slot}
		if binding.Target != binding.Signature || binding.Target.Builtin {
			direct[key] = false
		} else if _, seen := direct[key]; !seen {
			direct[key] = true
		}
	}
	return direct
}

// Link the generated body before wrapping it. The final return keeps the
// entry routine live. Both page accessors and the generator's cross-tag
// binding stay outside this scope. All sections share one symbol graph,
// including callbacks bound by inline JavaScript and class dispatch tables.
// Rename only after wrapping. The outer accessor expressions are then
// free references to page variables, while the routines are private.
func (o BrowserOptions) transform(body string, rename bool) (string, error) {
	return Options{
		Optimize: o.Optimize && !rename, SmartLink: o.SmartLink && !rename,
		Obfuscate: rename, OptimizeForSize: o.Optimize,
	}.transform(body, api.PlatformBrowser)
}
