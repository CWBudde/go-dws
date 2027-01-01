package js

import (
	_ "embed"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/evanw/esbuild/pkg/api"

	"github.com/cwbudde/go-dws/internal/backend"
	"github.com/cwbudde/go-dws/internal/ir/browser"
	"github.com/cwbudde/go-dws/internal/structure"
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

//go:embed harness.js
var standaloneBindings string

// Parse a block on its own with module rules. This excludes transfers to
// generated loops and returns that would bypass checked cleanup, while
// allowing local functions and loops to use their own control flow.
func checkStandaloneBlock(block *browser.Block) error {
	if block == nil {
		return nil
	}
	parsed := parseBlock(block, "")
	if len(parsed.Errors) != 0 {
		return fmt.Errorf("%w: embedded JavaScript: %s", backend.ErrUnsupported, parsed.Errors[0].Text)
	}
	return nil
}

func parseBlock(block *browser.Block, suffix string) api.TransformResult {
	source := "export {};\n" + strings.Join(block.Fragments, "$bound") + "\n" + suffix
	return api.Transform(source, api.TransformOptions{Platform: api.PlatformNode, Target: api.ESNext})
}

// Only scan compiler-generated statements. Their strings are JSON literals,
// and property names following a dot cannot refer to a lexical binding.
// Never rewrite raw asm or the accessors that deliberately look up its names.
var expressionToken = regexp.MustCompile(`"(?:[^"\\]|\\.)*"|\.?[a-zA-Z_$][a-zA-Z_$0-9]*`)
var controlName = regexp.MustCompile(`^\$(?:error|pc|dispatch|L[0-9]+)$`)

func (h *browserHost) protectHelpers(expr string) string {
	if !h.Standalone || len(h.Inline) == 0 {
		return expr
	}
	return expressionToken.ReplaceAllStringFunc(expr, func(name string) string {
		// A bare $ in generated code is the end anchor in a regexp.
		if name == "$" || !h.reserved[name] {
			return name
		}
		// Catch variables, program counters and labels are local to the
		// routine. Give each a free spelling instead of capturing a helper.
		if controlName.MatchString(name) {
			for h.reserved[name] {
				name += "$"
			}
			return name
		}
		switch name {
		case "Array", "BigInt", "Boolean", "Date", "Error", "Infinity", "JSON", "Map",
			"Math", "NaN", "Number", "Object", "String", "parseInt", "undefined":
		default:
			if !strings.HasPrefix(name, "$") {
				return name
			}
		}
		if !slices.Contains(h.helpers, name) {
			h.helpers = append(h.helpers, name)
		}
		return h.host + "." + name
	})
}

// Capture the helpers the generated statements actually use before entering
// the scope of any asm declarations with the same names.
func (e *emitter) bindHost() {
	if h := e.browser; h != nil && h.Standalone && (len(h.accessors) != 0 || len(h.helpers) != 0) {
		e.line("const " + h.host + " = { " + strings.Join(append([]string{"imports: []"}, h.helpers...), ", ") + " };")
	}
}

// Accessors defer lookup until use. A global imported by a unit can be
// initialized before the first block of embedded JavaScript runs.
func (e *emitter) bindImports() {
	if e.browser != nil && e.browser.Standalone && len(e.browser.accessors) != 0 {
		e.rawLine(e.browser.host + ".imports = [" + strings.Join(e.browser.accessors, ", ") + "];")
	}
}

// A cleanup region can put consecutive top-level declarations into sibling
// try blocks. Keep these bindings available to other routines. A nested
// declaration affects only calls emitted in its lexical scope, never a
// routine defined outside that scope.
func (e *emitter) bindScopeImports(body structure.Seq) {
	h := e.browser
	var names nameSet
	for _, s := range body {
		op, ok := s.(*structure.Exec)
		if !ok {
			continue
		}
		block := h.Inline[op.Instr.Callee]
		if block == nil {
			continue
		}
		for _, i := range h.declaredImports(block) {
			if block.TopLevel {
				e.rawLine(fmt.Sprintf("%s.imports[%d] = %s;", h.host, i, h.accessors[i]))
				continue
			}
			if names == nil {
				h.links = maps.Clone(h.links)
				names = make(nameSet)
			}
			local := e.claim(names, "$import", strconv.Itoa(i))
			e.rawLine("const " + local + " = " + h.accessors[i] + ";")
			h.links[h.importNames[i]] = local
		}
	}
}

// The parser accepts an export only for a declaration in that scope, so a
// use, a string literal or a nested parameter cannot replace the binding.
// Probe once per candidate root, including for several dotted imports.
func (h *browserHost) declaredImports(block *browser.Block) []int {
	var indices []int
	declared := make(map[string]bool)
	source := strings.Join(block.Fragments, "$bound")
	for i, name := range h.importNames {
		root, _, _ := strings.Cut(name, ".")
		if !pageIdentifier.MatchString(root) || !strings.Contains(source, root) {
			continue
		}
		if _, ok := declared[root]; !ok {
			result := parseBlock(block, "export {"+root+"};")
			declared[root] = len(result.Errors) == 0
		}
		if declared[root] {
			indices = append(indices, i)
		}
	}
	return indices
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
