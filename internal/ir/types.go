package ir

import (
	"fmt"
	"math"
)

// validValueType excludes Void, which is reserved for procedure signatures.
func validValueType(m *Module, t Type) bool {
	return t >= Bool && (t < FirstUser || uint64(t-FirstUser) < uint64(len(m.Types)))
}

// storable excludes ephemeral addresses from storage and return types.
// An address may be passed by reference or flow through local SSA values
// (including phis), but may never be embedded in a value that can escape.
func (m *Module) storable(t Type) bool {
	return validValueType(m, t) && m.typeDef(t).Kind != AddressType
}

// typeDef returns the zero definition for a primitive or unknown ID. Its Kind
// cannot match any valid user type.
func (m *Module) typeDef(t Type) TypeDef {
	if t < FirstUser || !validValueType(m, t) {
		return TypeDef{}
	}
	return m.Types[t-FirstUser]
}

func checkModuleTypes(m *Module) error {
	if m == nil {
		return fmt.Errorf("nil module")
	}
	if uint64(len(m.Types)) > math.MaxUint32-uint64(FirstUser)+1 {
		return fmt.Errorf("too many type declarations")
	}
	for i, d := range m.Types {
		if err := m.checkTypeDef(d); err != nil {
			return fmt.Errorf("type %d %q: %w", Type(i)+FirstUser, d.Name, err)
		}
	}
	if err := m.checkLayouts(); err != nil {
		return err
	}
	return m.checkSignatures()
}

func (m *Module) checkSignatures() error {
	for i, g := range m.Globals {
		if g == nil || !m.storable(g.Type) {
			return fmt.Errorf("global %d: missing declaration or invalid type", i)
		}
	}
	for i, f := range m.Functions {
		if f == nil || (f.Return != Void && !m.storable(f.Return)) {
			return fmt.Errorf("function %d: missing declaration or invalid return type", i)
		}
		for j, p := range f.Params {
			if p == nil || !validValueType(m, p.Type) {
				return fmt.Errorf("function %d parameter %d: missing or invalid type", i, j)
			}
		}
	}
	return nil
}

func (m *Module) checkTypeDef(d TypeDef) error {
	if d.Kind != ArrayType && (d.Low != 0 || d.Len != 0) {
		return fmt.Errorf("unexpected array bounds")
	}
	if d.Kind != ClassType && d.Parent != Invalid {
		return fmt.Errorf("unexpected parent")
	}
	if d.Kind != RecordType && d.Kind != ClassType && len(d.Fields) != 0 {
		return fmt.Errorf("unexpected fields")
	}
	switch d.Kind {
	case AddressType, ArrayType, SetType:
		return m.checkElement(d)
	case RecordType, ClassType, EnumType, InterfaceType:
		if d.Elem != Invalid {
			return fmt.Errorf("unexpected element type")
		}
	default:
		return fmt.Errorf("unknown kind %d", d.Kind)
	}
	return m.checkMembers(d)
}

func (m *Module) checkMembers(d TypeDef) error {
	if d.Parent != Invalid && m.typeDef(d.Parent).Kind != ClassType {
		return fmt.Errorf("parent %d is not a class", d.Parent)
	}
	for i, f := range d.Fields {
		if !m.storable(f.Type) {
			return fmt.Errorf("field %d: invalid type %d", i, f.Type)
		}
	}
	return nil
}

func (m *Module) checkElement(d TypeDef) error {
	if !m.storable(d.Elem) {
		return fmt.Errorf("invalid element type %d", d.Elem)
	}
	switch d.Kind {
	case SetType:
		if d.Elem != Int && d.Elem != Bool && m.typeDef(d.Elem).Kind != EnumType {
			return fmt.Errorf("set element must be ordinal")
		}
	case ArrayType:
		if d.Len < -1 || (d.Len == -1 && d.Low != 0) {
			return fmt.Errorf("invalid array bounds low=%d len=%d", d.Low, d.Len)
		}
		// Even an empty static array has a high bound of Low - 1.
		if d.Len == 0 && d.Low == math.MinInt64 {
			return fmt.Errorf("array high bound underflows")
		}
		if d.Len > 0 && d.Low > math.MaxInt64-(d.Len-1) {
			return fmt.Errorf("array high bound overflows")
		}
	}
	return nil
}

// layoutDeps visits only dependencies on another type's layout. References,
// including class fields of class type and dynamic arrays, can be recursive.
func (d TypeDef) layoutDeps(visit func(Type)) {
	switch d.Kind {
	case ClassType:
		visit(d.Parent)
	case RecordType:
		for _, f := range d.Fields {
			visit(f.Type)
		}
	case ArrayType:
		if d.Len >= 0 {
			visit(d.Elem)
		}
	}
}

// checkLayouts uses a topological traversal so deeply nested declarations
// cannot exhaust the verifier's stack. All referenced IDs were checked above.
func (m *Module) checkLayouts() error {
	incoming := make([]int, len(m.Types))
	for _, d := range m.Types {
		d.layoutDeps(func(t Type) {
			if t >= FirstUser {
				incoming[t-FirstUser]++
			}
		})
	}
	ready := make([]int, 0, len(m.Types))
	for i, n := range incoming {
		if n == 0 {
			ready = append(ready, i)
		}
	}
	for i := 0; i < len(ready); i++ {
		m.Types[ready[i]].layoutDeps(func(t Type) {
			if t >= FirstUser {
				idx := t - FirstUser
				incoming[idx]--
				if incoming[idx] == 0 {
					ready = append(ready, int(idx))
				}
			}
		})
	}
	if len(ready) != len(m.Types) {
		return fmt.Errorf("cycle in class inheritance or by-value layout")
	}
	return nil
}
