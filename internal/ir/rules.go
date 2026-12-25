package ir

import "fmt"

// checkInstr runs after declaration membership and SSA value types have been
// checked. A missing result is represented by Void only during this check.
func checkInstr(m *Module, in *Instr) error {
	if err := checkPayload(in); err != nil {
		return err
	}
	result := Void
	if in.Result != nil {
		result = in.Result.Type
	}
	switch in.Op {
	case OpClosure:
		return m.checkClosure(in, result)
	case OpInvoke:
		return m.checkInvoke(in, result)
	case OpCall, OpVirtualCall, OpInterfaceCall:
		return m.checkCall(in, result)
	}
	switch len(in.Args) {
	case 0:
		if m.nullary(in, result) {
			return nil
		}
	case 1:
		if m.unary(in, result, in.Args[0].Type) {
			return nil
		}
	case 2:
		if m.binary(in.Op, result, in.Args[0].Type, in.Args[1].Type) {
			return nil
		}
	}
	args := make([]Type, len(in.Args))
	for i, a := range in.Args {
		args[i] = a.Type
	}
	return fmt.Errorf("%s: invalid operands or result (types %v -> %d)", in.Op, args, result)
}

func checkPayload(in *Instr) error {
	dispatch := in.Op == OpVirtualCall || in.Op == OpInterfaceCall
	call := in.Op == OpCall || dispatch || in.Op == OpClosure
	switch {
	case (in.Callee != nil) != call:
		return fmt.Errorf("%s: missing or unexpected callee", in.Op)
	case (in.Global != nil) != (in.Op == OpGlobal):
		return fmt.Errorf("%s: missing or unexpected global", in.Op)
	case in.Op != OpConst && in.Literal != nil:
		return fmt.Errorf("%s: unexpected literal", in.Op)
	case in.Index < 0 || (in.Index != 0 && !dispatch && in.Op != OpField):
		return fmt.Errorf("%s: invalid index %d", in.Op, in.Index)
	}
	return nil
}

func (m *Module) checkCall(in *Instr, result Type) error {
	f := in.Callee
	if in.Op == OpCall && f.Abstract {
		return fmt.Errorf("direct call to abstract method %q", f.Name)
	}
	if f.Return != result || len(f.Params) != len(in.Args) {
		return fmt.Errorf("%s: wrong result or argument count for %q", in.Op, f.Name)
	}
	for i, arg := range in.Args {
		if arg.Type != f.Params[i].Type {
			return fmt.Errorf("%s: argument %d of %q has type %d, want %d", in.Op, i, f.Name, arg.Type, f.Params[i].Type)
		}
	}
	if in.Op != OpCall && !m.validReceiver(in) {
		return fmt.Errorf("%s: missing or invalid receiver", in.Op)
	}
	return nil
}

func (m *Module) validReceiver(in *Instr) bool {
	if len(in.Args) == 0 {
		return false
	}
	kind := m.typeDef(in.Args[0].Type).Kind
	if in.Op == OpInterfaceCall {
		return kind == InterfaceType
	}
	return kind == ClassType || kind == ClassRefType
}

// A closure fixes a prefix of a concrete target's parameters. Captures may
// outlive the creating call, so ephemeral addresses cannot be captured.
func (m *Module) checkClosure(in *Instr, result Type) error {
	fn := in.Callee
	if fn.Abstract || fn.Builtin {
		return fmt.Errorf("closure: expected a concrete function, got %q", fn.Name)
	}
	sig := m.typeDef(result)
	n := len(in.Args)
	if sig.Kind != FunctionType || sig.Return != fn.Return || len(fn.Params) != n+len(sig.Params) {
		return fmt.Errorf("closure: wrong signature or capture count for %q", fn.Name)
	}
	for i, arg := range in.Args {
		if !m.storable(arg.Type) || arg.Type != fn.Params[i].Type {
			return fmt.Errorf("closure: invalid capture %d of %q (type %d, expected storable type %d)", i, fn.Name, arg.Type, fn.Params[i].Type)
		}
	}
	for i, param := range sig.Params {
		if param != fn.Params[n+i].Type {
			return fmt.Errorf("closure: parameter %d of %q has type %d, want %d", n+i, fn.Name, fn.Params[n+i].Type, param)
		}
	}
	return nil
}

func (m *Module) checkInvoke(in *Instr, result Type) error {
	if len(in.Args) == 0 {
		return fmt.Errorf("invoke: missing function value")
	}
	sig := m.typeDef(in.Args[0].Type)
	if sig.Kind != FunctionType {
		return fmt.Errorf("invoke: expected function value, got type %d", in.Args[0].Type)
	}
	args := in.Args[1:]
	if result != sig.Return || len(args) != len(sig.Params) {
		return fmt.Errorf("invoke: wrong result or argument count")
	}
	for i, arg := range args {
		if arg.Type != sig.Params[i] {
			return fmt.Errorf("invoke: argument %d has type %d, want %d", i, arg.Type, sig.Params[i])
		}
	}
	return nil
}

func (m *Module) nullary(in *Instr, result Type) bool {
	d := m.typeDef(result)
	switch in.Op {
	case OpConst:
		return m.validLiteral(result, in.Literal)
	case OpAlloc:
		return d.Kind == AddressType
	case OpGlobal:
		return d.Kind == AddressType && d.Elem == in.Global.Type
	case OpClassRef:
		return d.Kind == ClassRefType
	case OpNew:
		return d.Kind == ClassType || d.Kind == RecordType || d.Kind == MapType
	case OpArray:
		return d.Kind == ArrayType && d.Len >= 0
	case OpException:
		return result == Exception
	}
	return false
}

func (m *Module) validLiteral(result Type, literal any) bool {
	switch literal.(type) {
	case bool:
		return result == Bool
	case int64:
		return result == Int
	case float64:
		return result == Float
	case string:
		return result == String
	case nil:
		return m.nullable(result)
	}
	return false
}

// Only managed references and the two runtime boxes have a null literal.
// Storage addresses cannot be null constants.
func (m *Module) nullable(t Type) bool {
	d := m.typeDef(t)
	return t == Variant || t == Exception || d.Kind == ClassType || d.Kind == InterfaceType ||
		d.Kind == ClassRefType || d.Kind == FunctionType || d.Kind == MapType || (d.Kind == ArrayType && d.Len == -1)
}

func (m *Module) unary(in *Instr, result, arg Type) bool {
	switch in.Op {
	case OpNeg:
		return result == arg && (arg == Int || arg == Float)
	case OpNot:
		return result == arg && (arg == Bool || arg == Int)
	case OpClassRef:
		return m.classRefOf(result, arg)
	case OpNew:
		return m.classRefOf(arg, result)
	case OpConvert:
		return m.convertible(arg, result)
	case OpRetain, OpRelease:
		return result == Void && (arg == String || m.nullable(arg) || m.typeDef(arg).Kind == RecordType || m.typeDef(arg).Kind == ArrayType)
	default:
		return m.storageUnary(in, result, arg)
	}
}

// Both runtime class lookup and allocation use the exact static element
// type. A change of static class is a separate, checked conversion.
func (m *Module) classRefOf(ref, class Type) bool {
	d := m.typeDef(ref)
	return d.Kind == ClassRefType && d.Elem == class
}

// projectionBase preserves writes through an address of an inline aggregate.
// Class, map and dynamic array slots must first be loaded to get the reference.
func (m *Module) projectionBase(t Type) TypeDef {
	d := m.typeDef(t)
	if d.Kind != AddressType {
		return d
	}
	elem := m.typeDef(d.Elem)
	if elem.Kind == RecordType || (elem.Kind == ArrayType && elem.Len >= 0) {
		return elem
	}
	return TypeDef{}
}

func (m *Module) storageUnary(in *Instr, result, arg Type) bool {
	src, dst := m.typeDef(arg), m.typeDef(result)
	switch in.Op {
	case OpLoad:
		return src.Kind == AddressType && result == src.Elem
	case OpArray:
		return dst.Kind == ArrayType && dst.Len == -1 && arg == Int
	case OpLen:
		return result == Int && (arg == String || src.Kind == ArrayType || src.Kind == MapType)
	case OpField:
		// Only records and classes have fields. The receiver's own layout
		// is used even if a parent has a field with the same index.
		fields := m.projectionBase(arg).Fields
		return in.Index < len(fields) && dst.Kind == AddressType && dst.Elem == fields[in.Index].Type
	}
	return false
}

func (m *Module) binary(op Op, result, a, b Type) bool {
	switch op {
	case OpStore:
		src := m.typeDef(a)
		return result == Void && src.Kind == AddressType && src.Elem == b
	case OpIndex:
		src, dst := m.projectionBase(a), m.typeDef(result)
		if dst.Kind != AddressType || dst.Elem != src.Elem {
			return false
		}
		return (src.Kind == ArrayType && b == Int) || (src.Kind == MapType && b == src.Key)
	}
	if a != b {
		return false
	}
	want := m.BinaryResult(op, a)
	return want != Invalid && result == want
}

// BinaryResult returns the type of a comparison or arithmetic operation
// after both operands have been converted to t, or Invalid if unsupported.
func (m *Module) BinaryResult(op Op, t Type) Type {
	switch op {
	case OpEq, OpNe, OpLt, OpLe, OpGt, OpGe:
		if m.comparable(op, t) {
			return Bool
		}
	default:
		if arithmetic(op, t) {
			return t
		}
	}
	return Invalid
}

func arithmetic(op Op, t Type) bool {
	switch op {
	case OpAdd:
		return t == Int || t == Float || t == String
	case OpSub, OpMul:
		return t == Int || t == Float
	case OpDiv, OpCheckedDiv:
		return t == Float
	case OpIntDiv, OpMod, OpShl, OpShr:
		return t == Int
	case OpAnd, OpOr, OpXor:
		return t == Int || t == Bool
	}
	return false
}

func (m *Module) comparable(op Op, t Type) bool {
	k := m.typeDef(t).Kind
	if t == Int || t == Float || t == String || k == EnumType {
		return true
	}
	return (op == OpEq || op == OpNe) && (t == Bool || k == SetType || m.nullable(t))
}

// OpConvert performs a value conversion or checked cast. Storage addresses
// cannot escape by boxing or be fabricated by unboxing. Declaration checks
// already exclude addresses nested inside aggregates.
func (m *Module) convertible(from, to Type) bool {
	if from == to || to == Void {
		return false
	}
	src, dst := m.typeDef(from).Kind, m.typeDef(to).Kind
	switch {
	case from == Variant || to == Variant:
		return boxable(src) && boxable(dst)
	case from == Int:
		return to == Float || to == Bool || dst == EnumType
	case to == Int:
		return from == Float || from == Bool || src == EnumType
	default:
		return m.objectCast(from, to)
	}
}

// A variant has no checked signature with which to validate an invocation.
func boxable(kind TypeKind) bool {
	return kind != AddressType && kind != FunctionType
}

func (m *Module) objectCast(from, to Type) bool {
	src, dst := m.typeDef(from).Kind, m.typeDef(to).Kind
	if src == ClassRefType && dst == ClassRefType {
		from, to = m.typeDef(from).Elem, m.typeDef(to).Elem
		src, dst = ClassType, ClassType
	}
	if src == ClassType && dst == ClassType {
		return from == to || m.inherits(from, to) || m.inherits(to, from)
	}
	// The dynamic interface and exception checks belong to the runtime.
	return (src == ClassType || src == InterfaceType || from == Exception) &&
		(dst == ClassType || dst == InterfaceType || to == Exception)
}

func (m *Module) inherits(child, ancestor Type) bool {
	for child != Invalid {
		child = m.typeDef(child).Parent
		if child == ancestor {
			return true
		}
	}
	return false
}
