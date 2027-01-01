package js

import (
	_ "embed"
	"fmt"
	"strings"

	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/pkg/ident"
	"github.com/cwbudde/go-dws/pkg/token"
)

//go:embed object.js
var objectJS string

func (e *emitter) objectType(t ir.Type) bool {
	k := e.definition(t).Kind
	return k == ir.ClassType || k == ir.InterfaceType
}

// Use declaration IDs rather than names. Slots are encoded as part of the
// string key so even values beyond JavaScript's safe integer range are exact.
func (e *emitter) methodKey(fn *ir.Function, slot int) string {
	return fmt.Sprintf("\"%d:%d\"", e.functionIDs[fn], slot)
}

func (e *emitter) classes() error {
	if e.options.Devirtualize || e.page() && e.browser.Release {
		e.direct = directMethods(e.module)
	}
	for i, d := range e.module.Types {
		t := ir.FirstUser + ir.Type(i)
		if d.Kind != ir.ClassType || !e.keepsType(t) {
			continue
		}
		fields := make([]string, len(d.Fields))
		for j, field := range d.Fields {
			fields[j] = e.cell(field.Type)
		}
		destroy, err := e.methodTarget(d.Destructor)
		if err != nil {
			return err
		}
		e.line(fmt.Sprintf("$classes.set(%d, {ref: new $ClassRef(%d), name: %s, parent: %d, fields: () => [%s], destroy: %s, interfaces: new Map(), methods: new Map()});",
			t, t, quoted(d.Name), d.Parent, strings.Join(fields, ", "), destroy))
		if e.browser != nil && e.browser.Classes[t] != nil {
			e.pageClass(t)
		}
	}
	return e.classBindings()
}

// Register methods only after every retained class has its own table.
func (e *emitter) classBindings() error {
	for _, impl := range e.module.Interfaces {
		if !e.keepsType(impl.Class) {
			continue
		}
		e.line(fmt.Sprintf("$classes.get(%d).interfaces.set(%d, %t);", impl.Class, impl.Interface, !impl.Indirect))
	}
	for _, m := range e.module.Dispatch {
		if !e.keepsType(m.Class) {
			continue
		}
		if e.direct[methodSlot{m.Signature, m.Slot}] {
			continue
		}
		target, err := e.methodTarget(m.Target)
		if err != nil {
			return err
		}
		e.line(fmt.Sprintf("$classes.get(%d).methods.set(%s, %s);", m.Class, e.methodKey(m.Signature, m.Slot), target))
	}
	return nil
}

func (e *emitter) methodTarget(f *ir.Function) (string, error) {
	if f == nil {
		return "null", nil
	}
	if !f.Builtin {
		return e.routines[f], nil
	}
	params := make([]string, len(f.Params))
	for i := range params {
		params[i] = fmt.Sprintf("$arg%d", i)
	}
	body, err := e.builtin(f, params, token.Position{})
	if err != nil {
		return "", err
	}
	return "(" + strings.Join(params, ", ") + ") => " + body, nil
}

type methodSlot struct {
	signature *ir.Function
	index     int
}

// The declared receiver itself must bind the slot. A mapping on a descendant
// alone leaves a call on the base unresolved. Require every override to agree,
// even if linking removed the overriding class. An interface or metaclass
// receiver cannot match the class ID of a binding.
func directMethods(m *ir.Module) map[methodSlot]bool {
	direct := make(map[methodSlot]bool)
	for _, binding := range m.Dispatch {
		key := methodSlot{binding.Signature, binding.Slot}
		if binding.Target != binding.Signature || binding.Target.Builtin {
			direct[key] = false
		} else if _, seen := direct[key]; !seen && binding.Class == binding.Signature.Params[0].Type {
			direct[key] = true
		}
	}
	return direct
}

func (e *emitter) methodCall(in *ir.Instr, args []string) string {
	actual := "(" + strings.Join(args, ", ") + ")"
	if !e.direct[methodSlot{in.Callee, in.Index}] {
		return e.resolveMethod(in, args[0]) + actual
	}
	call := e.routines[in.Callee] + actual
	if e.page() && e.browser.Release {
		return call
	}
	// The receiver and arguments are already materialized in SSA order.
	// Retain the same nil and destroyed-object checks as $method at this site.
	check := checked("$objectState", args[0]+", false, "+quoted(e.routine), in.Pos)
	return "(" + check + ", " + call + ")"
}

func (e *emitter) resolveMethod(in *ir.Instr, receiver string) string {
	key := e.methodKey(in.Callee, in.Index)
	classMethod := e.definition(in.Args[0].Type).Kind == ir.ClassRefType
	return checked("$method", fmt.Sprintf("%s, %s, %t, %t, %s", receiver, key, in.Op == ir.OpInterfaceCall, classMethod, quoted(e.routine)), in.Pos)
}

func (e *emitter) classField(in *ir.Instr, x string) string {
	if e.browser != nil && e.browser.Classes[in.Args[0].Type] != nil {
		return e.pageField(in, x)
	}
	// IR field indices are local to the static receiver's declaration.
	// Object storage starts with all fields inherited from its ancestors.
	offset := in.Index
	for parent := e.definition(in.Args[0].Type).Parent; parent != ir.Invalid; parent = e.definition(parent).Parent {
		offset += len(e.definition(parent).Fields)
	}
	return fmt.Sprintf("$slot(%s.fields, false, %d)", checked("$objectState", x+", false, "+quoted(e.routine), in.Pos), offset)
}

func (e *emitter) objectCast(in *ir.Instr, x string) string {
	from, to := in.Args[0].Type, in.Result.Type
	if e.browser != nil && (e.browser.Classes[to] != nil || e.browser.Classes[from] != nil && e.definition(to).Kind == ir.ClassType) {
		return x
	}
	if e.objectType(from) && to == ir.Variant {
		if e.definition(from).Kind == ir.InterfaceType {
			if e.nativeVariants {
				return "$boxNativeInterface(" + x + ")"
			}
			return "$boxInterface(" + x + ")"
		}
		return x
	}
	if !e.objectType(to) || from == ir.Exception {
		return ""
	}
	d := e.definition(to)
	args := fmt.Sprintf("%s, %d, %s, %t, %t", x, to, quoted(d.Name), e.definition(from).Kind == ir.InterfaceType, d.Kind == ir.InterfaceType)
	return checked("$objectCast", args, in.Pos)
}

func (e *emitter) objectCall(fn *ir.Function, args []string, pos token.Position) string {
	if len(args) == 0 {
		return ""
	}
	t := fn.Params[0].Type
	name := ident.Normalize(fn.Name)
	if e.definition(t).Kind == ir.ClassRefType {
		return e.classCall(fn, name, args, pos)
	}
	if !e.objectType(t) {
		return ""
	}
	switch name {
	case "object.check":
		if e.definition(t).Kind == ir.ClassType && signature(fn, ir.Void, t, ir.Bool) {
			return checked("$checkReceiver", args[0]+", "+args[1]+", "+quoted(e.routine), pos)
		}
	case "object.classname":
		if signature(fn, ir.String, t) {
			return checked("$objectClassName", fmt.Sprintf("%s, %t, %s", args[0], e.definition(t).Kind == ir.InterfaceType, quoted(e.routine)), pos)
		}
	case "object.is", "object.implements":
		return e.typeTest(fn, name, args)
	case "object.equal":
		if len(args) == 2 && fn.Return == ir.Bool && e.objectType(fn.Params[1].Type) {
			return args[0] + " === " + args[1]
		}
	case "object.free":
		if signature(fn, ir.Void, t) {
			return checked("$objectFree", args[0], pos)
		}
	}
	return ""
}

func (e *emitter) managed(t ir.Type) bool {
	d := e.definition(t)
	return e.inline(t) || t == ir.Variant || e.objectType(t) || d.Kind == ir.FunctionType || d.Kind == ir.MapType || (d.Kind == ir.ArrayType && d.Len < 0)
}

// A var argument may point at either ordinary storage or a projected slot.
// Only the latter already performs ownership changes in its setter.
func (e *emitter) managedAssignment(fn *ir.Function, args []string) string {
	if len(args) != 2 || !ident.Equal(fn.Name, "object.assign") {
		return ""
	}
	t := fn.Params[0].Type
	d := e.definition(t)
	if d.Kind != ir.AddressType || !e.managed(d.Elem) || !signature(fn, ir.Void, t, d.Elem) {
		return ""
	}
	return "$storeRef(" + strings.Join(args, ", ") + ")"
}

func typedExceptionCall(fn *ir.Function, name string, args []string, pos token.Position) string {
	t := fn.Params[0].Type
	switch name {
	case "exception.create":
		if signature(fn, ir.Exception, t, ir.String) {
			return checked("$newException", strings.Join(args, ", "), pos)
		}
	case "exception.is":
		if signature(fn, ir.Bool, t, ir.Exception) {
			return "$objectIs(" + args[1] + "?.exceptionClass, " + args[0] + "?.[$classRef])"
		}
	}
	return ""
}

func (e *emitter) classCall(fn *ir.Function, name string, args []string, pos token.Position) string {
	t := fn.Params[0].Type
	switch name {
	case "exception.create", "exception.is":
		return typedExceptionCall(fn, name, args, pos)
	case "object.classname":
		if signature(fn, ir.String, t) {
			return checked("$objectClassName", args[0]+", false, "+quoted(e.routine), pos)
		}
	case "object.classparent":
		if len(args) == 1 && e.definition(fn.Return).Kind == ir.ClassRefType {
			return checked("$classParent", args[0], pos)
		}
	case "object.equal":
		if len(args) == 2 && fn.Return == ir.Bool && e.definition(fn.Params[1].Type).Kind == ir.ClassRefType {
			return args[0] + " === " + args[1]
		}
	case "object.is", "object.implements", "object.inheritsfrom":
		return e.typeTest(fn, name, args)
	}
	return ""
}

func (e *emitter) typeTest(fn *ir.Function, name string, args []string) string {
	if len(args) != 2 || fn.Return != ir.Bool {
		return ""
	}
	t := fn.Params[1].Type
	var target string
	switch {
	case e.definition(t).Kind == ir.ClassRefType:
		target = args[1] + "?.[$classRef]"
	case t == ir.Int && name != "object.inheritsfrom":
		target = "Number(" + args[1] + ")"
	default:
		return ""
	}
	return fmt.Sprintf("$objectIs(%s, %s, %t)", args[0], target, name == "object.implements")
}
