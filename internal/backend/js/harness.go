package js

import (
	"errors"
	"strings"

	"github.com/cwbudde/go-dws/internal/ir/browser"
)

// EmitHarness emits a checked Node.js program for the trusted upstream
// JavaScript harness, including its typed external and inline bindings.
func EmitHarness(m *browser.Program, opts Options) ([]byte, error) {
	if m == nil || !m.Standalone || m.Release {
		return nil, errors.New("expected checked standalone JavaScript bindings")
	}
	h := &browserHost{Program: m, links: make(map[string]string)}
	h.reserveInlineNames()
	return emit(m.Module, false, h, opts)
}

func (e *emitter) page() bool {
	return e.browser != nil && !e.browser.Standalone
}

// UJSCodeGenTests.Execution exposes these two functions to raw asm. Typed
// DWScript Print calls continue through their regular builtin adapters.
const standaloneBindings = `let $page;
function Print(s) {
  if (s === true) $write("True");
  else if (s === false) $write("False");
  else if (Array.isArray(s)) $write(JSON.stringify(s));
  else if (s === null) $write("Null");
  else if (s !== undefined) $write(String(s));
}
function PrintLn(s) { Print(s); $write("\n"); }`

// Accessors defer lookup until use. A global imported by a unit can be
// initialized before the first block of embedded JavaScript runs.
func (e *emitter) bindImports() {
	if e.browser != nil && e.browser.Standalone && len(e.browser.accessors) != 0 {
		e.line("$page = [" + strings.Join(e.browser.accessors, ", ") + "];")
	}
}

func (h *browserHost) externalVariable(name string) string {
	if !h.Standalone {
		return h.link(name) + ".value"
	}
	// The standalone host has no enclosing page declarations. An initialized
	// external must be writable even if the global does not yet exist.
	ref := "globalThis"
	for _, part := range strings.Split(name, ".") {
		ref += "[" + quoted(part) + "]"
	}
	return ref
}
