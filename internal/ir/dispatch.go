package ir

import "fmt"

// ResolveMethod returns the nearest binding for a signature and slot on a
// verified module. A missing binding returns nil. Function names play no role.
func (m *Module) ResolveMethod(class Type, signature *Function, slot int) *Function {
	for ; class != Invalid; class = m.typeDef(class).Parent {
		for _, d := range m.Dispatch {
			if d.Class == class && d.Signature == signature && d.Slot == slot {
				return d.Target
			}
		}
	}
	return nil
}

// Implements reports whether a class or an ancestor declares membership in
// iface on a verified module. Marker interfaces need no method bindings.
func (m *Module) Implements(class, iface Type) bool {
	for ; class != Invalid; class = m.typeDef(class).Parent {
		for _, d := range m.Interfaces {
			if d.Class == class && d.Interface == iface {
				return true
			}
		}
	}
	return false
}

// checkDispatch runs after type layouts, parameter types and function
// ownership have been checked, before visiting any instruction bodies.
func (v *verifier) checkDispatch() error {
	if err := v.checkDestructors(); err != nil {
		return err
	}
	if err := v.module.checkInterfaces(); err != nil {
		return err
	}

	type methodKey struct {
		signature *Function
		slot      int
		class     Type
	}
	seen := make(map[methodKey]bool, len(v.module.Dispatch))
	for i, d := range v.module.Dispatch {
		if err := v.checkMethod(d); err != nil {
			return fmt.Errorf("dispatch %d: %w", i, err)
		}
		key := methodKey{d.Signature, d.Slot, d.Class}
		if seen[key] {
			return fmt.Errorf("dispatch %d: duplicate class, signature and slot", i)
		}
		seen[key] = true
	}
	return nil
}

func (v *verifier) checkDestructors() error {
	for i, d := range v.module.Types {
		fn := d.Destructor
		if fn == nil {
			continue
		}
		class := FirstUser + Type(i)
		if d.Kind != ClassType || !v.seen[fn] || fn.Abstract || fn.Return != Void || len(fn.Params) != 1 || fn.Params[0].Type != class {
			return fmt.Errorf("type %d: invalid destructor", class)
		}
	}
	return nil
}

func (m *Module) checkInterfaces() error {
	seen := make(map[Implementation]bool, len(m.Interfaces))
	for i, d := range m.Interfaces {
		if m.typeDef(d.Class).Kind != ClassType || m.typeDef(d.Interface).Kind != InterfaceType {
			return fmt.Errorf("implementation %d: expected class and interface", i)
		}
		d.Indirect = false
		if seen[d] {
			return fmt.Errorf("implementation %d: duplicate class and interface", i)
		}
		seen[d] = true
	}
	return nil
}

func (v *verifier) checkMethod(d Method) error {
	m := v.module
	sig, target := d.Signature, d.Target
	if m.typeDef(d.Class).Kind != ClassType || d.Slot < 0 {
		return fmt.Errorf("invalid class or slot")
	}
	if !v.seen[sig] || !v.seen[target] {
		return fmt.Errorf("missing or foreign declaration")
	}
	if target.Abstract {
		return fmt.Errorf("abstract target")
	}
	return m.checkMethodSignature(d.Class, sig, target)
}

func (m *Module) checkMethodSignature(class Type, sig, target *Function) error {
	if len(sig.Params) == 0 || len(sig.Params) != len(target.Params) || sig.Return != target.Return {
		return fmt.Errorf("missing receiver or mismatched method signature")
	}
	if err := m.checkReceivers(class, sig.Params[0].Type, target.Params[0].Type); err != nil {
		return err
	}
	for i := 1; i < len(sig.Params); i++ {
		if sig.Params[i].Type != target.Params[i].Type {
			return fmt.Errorf("incompatible parameter %d", i)
		}
	}
	return nil
}

// Both kinds of method dispatch use the underlying class as a table key.
// An instance and a class reference cannot stand in for one another.
func (m *Module) checkReceivers(class, receiver, self Type) error {
	sig, target := m.typeDef(receiver), m.typeDef(self)
	if sig.Kind == ClassRefType || target.Kind == ClassRefType {
		if sig.Kind != target.Kind {
			return fmt.Errorf("mixed class and instance receivers")
		}
		receiver, self = sig.Elem, target.Elem
	}
	if sig.Kind != InterfaceType && receiver != class && !m.inherits(class, receiver) {
		return fmt.Errorf("incompatible signature receiver")
	}
	if self != class && !m.inherits(class, self) {
		return fmt.Errorf("incompatible target receiver")
	}
	return nil
}

func (m *Module) checkAbstract(f *Function) error {
	if f.Builtin || len(f.Blocks) != 0 || len(f.Regions) != 0 {
		return fmt.Errorf("abstract method cannot be a builtin or have a body")
	}
	if len(f.Params) > 0 {
		kind := m.typeDef(f.Params[0].Type).Kind
		if kind == ClassType || kind == ClassRefType || kind == InterfaceType {
			return nil
		}
	}
	return fmt.Errorf("abstract method requires a class or interface receiver")
}
