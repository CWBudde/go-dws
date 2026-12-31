package lower

import (
	"cmp"
	"slices"

	"github.com/cwbudde/go-dws/internal/ir"
	propmeta "github.com/cwbudde/go-dws/internal/property"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

func (b *body) accessorMethod(site ast.Expression, call *ast.PropertyMethodBinding) *method {
	owner, ok := b.classes[call.Owner]
	if !ok {
		b.unsupported(site, "property method owner")
		return nil
	}
	m := b.findMethod(site, owner, ident.Normalize(call.Name))
	if m == nil {
		b.unsupported(site, "property method")
	}
	return m
}

// A checked method call bypasses the synthetic wrapper. This preserves
// the selected method slot and any references or defaults on the writer.
func (b *body) propertyMethod(site ast.Expression, binding *ast.PropertyBinding) *ir.Value {
	call := binding.Method
	m := b.accessorMethod(site, call)
	if m == nil {
		return &ir.Value{}
	}
	receiver := b.expr(binding.Read.Object)
	at := propmeta.ReceiverSite(binding.Read)
	// A freed receiver must fail at the property name before any argument
	// side effects. Nil Self remains valid for nonvirtual instance methods.
	if len(call.Arguments) > 0 {
		b.checkReceiver(at, receiver, !m.virtual)
	}
	return b.methodCall(site, at, receiver, m, call.Arguments, true)
}

// A compound write evaluates the receiver and supplied indices just once.
// The getter's defaults are private to that call. The computed value goes
// immediately after the shared arguments, before any setter defaults.
func (b *body) compoundPropertyMethods(s *ast.AssignmentStatement, binding *ast.PropertyBinding, op ir.Op) {
	get, put := binding.Getter, binding.Method
	reader, writer := b.accessorMethod(s.Target, get), b.accessorMethod(s.Target, put)
	if reader == nil || writer == nil {
		return
	}
	n := get.Supplied
	if !validAccessorArguments(reader, get) || !validAccessorArguments(writer, put) || put.Supplied != n+1 {
		b.unsupported(s.Target, "property method arguments")
		return
	}
	at := propmeta.ReceiverSite(binding.Read)
	x := b.expr(binding.Read.Object)
	b.checkReceiver(at, x, !reader.virtual && !writer.virtual && !binding.Property.ClassReader && !binding.Property.ClassWriter)
	b.keepAlive(x)
	readSelf, writeSelf := b.methodReceiver(at, x, reader), b.methodReceiver(at, x, writer)
	args := b.arguments(s.Target, reader.decl, reader.fn.Params[1:], get.Arguments)
	if b.err != nil {
		return
	}
	if n > 0 && n == len(args) {
		args[n-1] = b.savedArgument(args[n-1])
	}
	old := b.dispatchMethod(at, reader, append([]*ir.Value{readSelf}, args...), true)
	value := b.operation(s, op, old, b.expr(s.Value))
	value = b.convert(s, value, b.valueType(s, binding.Property.Type))
	if b.definition(writer.fn.Params[n+1].Type).Kind == ir.AddressType {
		value = b.temporary(value)
	}
	actual := append([]*ir.Value{writeSelf}, args[:n]...)
	actual = append(actual, value)
	for i := n + 1; i < len(put.Arguments); i++ {
		actual = append(actual, b.assignedValue(put.Arguments[i], writer.fn.Params[i+1].Type))
	}
	b.dispatchMethod(at, writer, actual, true)
}

// A value wrapper would discard the address of a setter's var
// parameter. Use its selected method, even through forwarding.
func (b *body) directPropertySetter(s *ast.AssignmentStatement) bool {
	if binding := b.info.PropertyWrite(s.Target); binding != nil && binding.Method != nil {
		b.propertyMethod(s.Target, binding)
		return true
	}
	index, ok := s.Target.(*ast.IndexExpression)
	if !ok {
		return false
	}
	binding := b.info.RecordIndex(index)
	if binding == nil || !binding.WriterByRef {
		return false
	}
	owner := b.records[binding.Owner]
	m := b.findMethod(index, owner, ident.Normalize(binding.Writer.WriteField))
	if m == nil {
		b.unsupported(index, "record property setter")
		return true
	}
	x := b.receiverValue(binding.Receiver, owner)
	args := append(slices.Clone(binding.Indices), s.Value)
	b.methodCall(index, index, x, m, args, true)
	return true
}

func validAccessorArguments(m *method, call *ast.PropertyMethodBinding) bool {
	return m.decl != nil && call.Supplied >= 0 && call.Supplied <= len(call.Arguments) &&
		len(m.fn.Params) == len(call.Arguments)+1
}

// When one side is a field or expression the other method can still
// require virtual dispatch before evaluating the first index operand.
func (b *body) checkMixedAccessor(site ast.Expression, binding *ast.PropertyBinding, x *ir.Value) {
	call := cmp.Or(binding.Getter, binding.Method)
	if call == nil {
		return
	}
	if m := b.accessorMethod(site, call); m != nil {
		allowNil := !m.virtual && !binding.Property.ClassReader && !binding.Property.ClassWriter
		b.checkReceiver(propmeta.ReceiverSite(binding.Read), x, allowNil)
	}
}
