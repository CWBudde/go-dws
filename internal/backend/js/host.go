package js

import (
	"fmt"
	"math"
	"strings"

	"github.com/cwbudde/go-dws/internal/backend"
	"github.com/cwbudde/go-dws/internal/backend/js/datelib"
	"github.com/cwbudde/go-dws/internal/backend/js/mathlib"
	"github.com/cwbudde/go-dws/internal/backend/js/stringlib"
	"github.com/cwbudde/go-dws/internal/backend/js/variantlib"
	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/internal/structure"
)

func (e *emitter) checkLayouts() error {
	for i, d := range e.module.Types {
		if !e.keepsType(ir.FirstUser + ir.Type(i)) {
			continue
		}
		// A static array must fit a JS Array even during global initialization.
		if d.Kind == ir.ArrayType && d.Len > math.MaxUint32 {
			return fmt.Errorf("%w: static array length %d", backend.ErrUnsupported, d.Len)
		}
		switch d.Kind {
		case ir.AddressType, ir.RecordType, ir.ArrayType, ir.MapType, ir.SetType, ir.EnumType, ir.ClassType, ir.InterfaceType, ir.FunctionType, ir.ClassRefType:
		default:
			return fmt.Errorf("%w: unsupported type %q", backend.ErrUnsupported, d.Name)
		}
	}

	return nil
}

func (e *emitter) prelude() {
	e.line(fmt.Sprintf("const $checked = %t;", e.browser == nil || !e.browser.Release))
	e.line("class $ScriptError extends Error {")
	e.line("  constructor(message, line = 0, column = 0, className) {")
	e.line("    super(message);")
	e.line("    this.line = line;")
	e.line("    this.column = column;")
	e.line("    this.className = className;")
	e.line("    this.trace = $trace(line, column);")
	e.line("  }")
	e.line("}")
	if !e.page() {
		e.line("function $write(s) { process.stdout.write(s); }")
	}
	if e.browser != nil {
		e.line(browserJS)
		if e.browser.Standalone {
			e.line(standaloneBindings)
		}
	}
	for _, source := range []string{runtimeJS, collectionsJS, objectJS, mathlib.Runtime(), stringlib.Runtime(), datelib.Runtime(), variantlib.Runtime(e.nativeVariants)} {
		for line := range strings.Lines(source) {
			e.line(strings.TrimSuffix(line, "\n"))
		}
	}
	e.layouts()
}

func (e *emitter) failure() {
	if e.browser != nil && e.browser.Standalone {
		e.line("  e = $hostException(e);")
	} else {
		e.line("  if (!(e instanceof $ScriptError)) throw e;")
	}
	e.line("  const error = { message: e.routine ? $message(e) : e.message, line: e.line, column: e.column };")
	e.line("  process.stderr.write(JSON.stringify(error) + \"\\n\");")
	e.line("  process.exitCode = 1;")
}

// Host exposes the Node runtime library and typed intrinsic adapters to
// WebAssembly. It does not emit globals, routine bodies or control flow.
type Host struct{ e emitter }

// NewHost validates the declarations in a structured program. callback
// supplies the name of the host binding for each compiled routine.
func NewHost(tree *structure.Module, callback func(int) string) (*Host, error) {
	h := &Host{}
	e := &h.e
	e.module = tree.Source
	if err := e.checkLayouts(); err != nil {
		return nil, err
	}
	e.nativeVariants = true
	e.routines = make(map[*ir.Function]string)
	if err := e.declare(tree, make(nameSet)); err != nil {
		return nil, err
	}
	for i, fn := range tree.Functions {
		if !fn.Source.Builtin && !fn.Source.Abstract {
			e.routines[fn.Source] = callback(i)
		}
	}
	return h, nil
}

// Prelude returns the runtime, value constructors and class tables. Callback
// names must be bound before class registration executes. Print spells floats
// like DWScript because WebAssembly output has no JavaScript expectations.
func (h *Host) Prelude() (string, error) {
	e := &h.e
	e.out.Reset()
	e.prelude()
	e.line("$printNumber = $text;")
	if err := e.classes(); err != nil {
		return "", err
	}
	return e.out.String(), nil
}

// Failure reports a script error named e using the Node runner protocol.
func (h *Host) Failure() string {
	h.e.out.Reset()
	h.e.failure()
	return h.e.out.String()
}

// Initial supplies the DWScript default for a value or a host-owned slot.
func (h *Host) Initial(t ir.Type, slot bool) string {
	if slot {
		return h.e.cell(t)
	}
	return h.e.initial(t)
}

// Inline reports whether a value has by-value aggregate semantics.
func (h *Host) Inline(t ir.Type) bool { return h.e.inline(t) }

// Intrinsic adapts one host operation to already evaluated arguments.
// An empty expression denotes a lifetime operation with no observable effect.
func (h *Host) Intrinsic(routine string, in *ir.Instr, args []string) (string, error) {
	e := &h.e
	e.routine = routine
	switch in.Op {
	case ir.OpConst:
		return literal(in), nil
	case ir.OpLoad:
		return args[0] + ".value", nil
	case ir.OpStore:
		if e.inline(in.Args[1].Type) {
			return "$assign($writable(" + args[0] + "), " + args[1] + ")", nil
		}
		return args[0] + ".value = " + args[1], nil
	case ir.OpRetain, ir.OpRelease:
		if !e.managed(in.Args[0].Type) {
			return "", nil
		}
		return "$" + in.Op.String() + "(" + args[0] + ")", nil
	case ir.OpCall, ir.OpVirtualCall, ir.OpInterfaceCall, ir.OpClosure, ir.OpInvoke:
		return e.hostCall(in, args)
	default:
		return e.expression(in, args)
	}
}

// ResolveMethod returns a host lookup without invoking its result. The
// WebAssembly caller can dispatch to a typed compiled function reference.
func (h *Host) ResolveMethod(routine string, in *ir.Instr, receiver string) string {
	h.e.routine = routine
	return h.e.resolveMethod(in, receiver)
}
