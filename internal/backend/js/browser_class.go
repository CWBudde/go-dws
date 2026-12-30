package js

import (
	_ "embed"
	"fmt"
	"strings"

	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/pkg/ident"
)

//go:embed browser.js
var browserJS string

func pageClass(t ir.Type) string { return fmt.Sprintf("$classes.get(%d).native()", t) }

// Resolve external constructors lazily. Merely declaring a page API must
// not read an absent global. Native subclasses use the real JS prototype
// chain so even page code calling this.method() dispatches to DWScript.
func (e *emitter) pageClass(t ir.Type) {
	c := e.browser.Classes[t]
	target := fmt.Sprintf("$classes.get(%d).native = () => ", t)
	if c.External != "" {
		e.line(target + e.browser.link(c.External) + ".value;")
		return
	}
	name := fmt.Sprintf("$class%d", t)
	e.line("let " + name + ";")
	e.line(target + name + " ??= class extends (" + pageClass(e.definition(t).Parent) + ") {")
	e.depth++
	if c.Anonymous {
		// The JS filter installs own slots in reverse member-table order.
		// Assignments still evaluate in source order in the constructor.
		fields := e.definition(t).Fields
		for i := len(fields) - 1; i >= 0; i-- {
			f := fields[i]
			e.line("[" + quoted(c.Fields[ident.Normalize(f.Name)]) + "] = " + e.toPage(f.Type, e.initial(f.Type)) + ";")
		}
	}
	for _, fn := range e.module.Functions {
		key, ok := c.Methods[fn]
		if !ok {
			continue
		}
		args := []string{"this"}
		for i, p := range fn.Params[1:] {
			args = append(args, e.fromPage(p.Type, fmt.Sprintf("a[%d]", i)))
		}
		call := e.routines[fn] + "(" + strings.Join(args, ", ") + ")"
		e.line("[" + quoted(key) + "](...a) { return " + e.toPage(fn.Return, call) + "; }")
	}
	e.depth--
	e.line("};")
}

// A field reference projects an ordinary JS property as an SSA cell. Do
// not enumerate unassigned scalar fields just to supply their default.
func (e *emitter) pageField(in *ir.Instr, x string) string {
	t := in.Args[0].Type
	field := e.definition(t).Fields[in.Index]
	name := e.browser.Classes[t].Fields[ident.Normalize(field.Name)]
	if name == "" {
		name = field.Name
	}
	slot := x + "[" + quoted(name) + "]"
	read := slot
	switch {
	case e.definition(field.Type).Kind == ir.ArrayType:
		read = "(" + slot + " ??= " + e.toPage(field.Type, e.initial(field.Type)) + ")"
	case field.Type != ir.Variant:
		read = "(" + slot + " ?? " + e.initial(field.Type) + ")"
	}
	return "{get value(){return " + e.fromPage(field.Type, read) + ";}, set value(v){" + slot + " = " + e.toPage(field.Type, "v") + ";}}"
}
