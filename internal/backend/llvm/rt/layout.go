package rt

import (
	"fmt"
	"math"
	"slices"
)

// Version identifies the native layout and calling convention.
const Version = 2

// ID is an index in a program table. Type and routine IDs reserve zero.
type ID = uint32

// Kind determines a type's layout and its representation at the native boundary.
type Kind uint8

// Only booleans, integers, floats and enums travel as unboxed bits.
const (
	Invalid Kind = iota
	Void
	Boolean
	Integer
	Float
	String
	Variant
	ExceptionKind
	Address
	ArrayKind
	RecordKind
	Class
	Interface
	Enum
	SetKind
	MapKind
	FunctionKind
	ClassRefKind
)

// Field describes one record or class field in declaration order.
type Field struct {
	Name string
	Type ID
}

// Member describes an enum constant.
type Member struct {
	Name    string
	Ordinal int64
}

// Implementation records an interface available on a class. A base
// interface inherited through another interface is indirect.
type Implementation struct {
	Type     ID
	Indirect bool
}

// Method connects a signature and slot to a concrete native function.
type Method struct{ Signature, Slot, Target ID }

// Type is the static information required to allocate storage and dispatch
// methods. Classes list only fields and overrides declared on that class.
type Type struct {
	Name                          string
	Fields                        []Field
	Members                       []Member
	Interfaces                    []Implementation
	Methods                       []Method
	Params                        []ID
	Low, Len                      int64
	Return                        ID
	Parent, Destructor, Elem, Key ID
	Kind                          Kind
}

// Function specifies how to pack arguments and unpack a native return value.
type Function struct {
	Name              string
	Params            []ID
	Return            ID
	Abstract, Builtin bool
}

// Layout contains the program's immutable declarations. It contains no
// executable instructions. Index zero of Types and Functions is unused.
type Layout struct {
	Types     []Type
	Functions []Function
	Globals   []ID
	Version   int
}

func (l *Layout) valid(t ID) bool {
	return t != 0 && uint64(t) < uint64(len(l.Types)) && l.Types[t].Kind != Void
}

func (l *Layout) kind(t ID, k Kind) bool { return l.valid(t) && l.Types[t].Kind == k }
func (l *Layout) routine(id ID) bool     { return id != 0 && uint64(id) < uint64(len(l.Functions)) }

// Validate checks linked declarations without constructing runtime values.
func (l *Layout) Validate() error { _, err := l.validate(); return err }

func (l *Layout) validate() ([]int64, error) {
	if l.Version != Version || len(l.Types) < 2 || l.Types[0].Kind != Invalid {
		return nil, fmt.Errorf("invalid native layout (ABI %d, want %d)", l.Version, Version)
	}
	for i := 1; i < len(l.Types); i++ {
		if err := l.checkType(&l.Types[i]); err != nil {
			return nil, fmt.Errorf("type %d: %w", i, err)
		}
	}
	if err := l.checkFunctions(); err != nil {
		return nil, err
	}
	widths, err := l.layoutWidths()
	if err != nil {
		return nil, err
	}
	var total int64
	for i, t := range l.Globals {
		if !l.valid(t) {
			return nil, fmt.Errorf("invalid type for global %d", i)
		}
		total += widths[t]
		if total > MaxElements {
			return nil, fmt.Errorf("global layout too large")
		}
	}
	return widths, nil
}

func (l *Layout) checkFunctions() error {
	for i := 1; i < len(l.Functions); i++ {
		f := &l.Functions[i]
		if f.Return == 0 || uint64(f.Return) >= uint64(len(l.Types)) {
			return fmt.Errorf("invalid return type for function %d", i)
		}
		for j, t := range f.Params {
			if !l.valid(t) {
				return fmt.Errorf("invalid type for parameter %d of function %d", j, i)
			}
		}
	}
	return nil
}

func (l *Layout) checkType(d *Type) error {
	switch d.Kind {
	case Class:
		return l.checkClass(d)
	case RecordKind:
		return l.checkFields(d)
	case FunctionKind:
		return l.checkCallable(d)
	case ClassRefKind:
		if !l.kind(d.Elem, Class) {
			return fmt.Errorf("invalid class reference")
		}
	case ArrayKind:
		if !l.valid(d.Elem) || !validArray(d) {
			return fmt.Errorf("invalid array layout")
		}
	case Address, SetKind, MapKind:
		if !l.valid(d.Elem) || d.Kind == MapKind && !l.valid(d.Key) {
			return fmt.Errorf("invalid element or key")
		}
	default:
		if d.Kind == Invalid || d.Kind > ClassRefKind {
			return fmt.Errorf("unknown kind %d", d.Kind)
		}
	}
	return nil
}

func (l *Layout) checkCallable(d *Type) error {
	if d.Return == 0 || uint64(d.Return) >= uint64(len(l.Types)) {
		return fmt.Errorf("invalid function result")
	}
	for _, p := range d.Params {
		if !l.valid(p) {
			return fmt.Errorf("invalid function argument")
		}
	}
	return nil
}

func validArray(d *Type) bool {
	switch d.Len {
	case -1:
		return d.Low == 0
	case 0:
		return d.Low != math.MinInt64
	default:
		return d.Len > 0 && d.Len <= MaxElements && d.Low <= math.MaxInt64-(d.Len-1)
	}
}

func (l *Layout) checkFields(d *Type) error {
	for i, f := range d.Fields {
		if !l.valid(f.Type) {
			return fmt.Errorf("invalid field %d", i)
		}
	}
	return nil
}

func (l *Layout) checkClass(d *Type) error {
	if d.Parent != 0 && !l.kind(d.Parent, Class) {
		return fmt.Errorf("invalid parent")
	}
	if d.Destructor != 0 && !l.routine(d.Destructor) {
		return fmt.Errorf("invalid destructor")
	}
	interfaces := make(map[ID]bool, len(d.Interfaces))
	for _, it := range d.Interfaces {
		if interfaces[it.Type] || !l.kind(it.Type, Interface) {
			return fmt.Errorf("invalid interface")
		}
		interfaces[it.Type] = true
	}
	methods := make(map[[2]ID]bool, len(d.Methods))
	for _, method := range d.Methods {
		key := [2]ID{method.Signature, method.Slot}
		if methods[key] || !l.routine(method.Signature) || !l.routine(method.Target) {
			return fmt.Errorf("invalid virtual method")
		}
		methods[key] = true
	}
	return l.checkFields(d)
}

// Compute inline widths once. Limit depth as well as total slots, since
// constructing one deeply nested value recursively consumes Go stack.
func (l *Layout) layoutWidths() ([]int64, error) {
	widths := make([]int64, len(l.Types))
	depths := make([]int, len(l.Types))
	for i := 1; i < len(l.Types); i++ {
		if err := l.measure(ID(i), widths, depths, 0); err != nil {
			return nil, err
		}
	}
	for i := 1; i < len(l.Types); i++ {
		if l.Types[i].Kind == Class {
			if err := l.checkInstance(ID(i), widths); err != nil {
				return nil, err
			}
			if err := l.checkBindings(ID(i)); err != nil {
				return nil, err
			}
		}
	}
	return widths, nil
}

func (l *Layout) measure(t ID, widths []int64, depths []int, depth int) error {
	const maxDepth = 1024
	if widths[t] < 0 || depth+depths[t] > maxDepth || depth >= maxDepth {
		return fmt.Errorf("cyclic or deeply nested layout at type %d", t)
	}
	if widths[t] > 0 {
		return nil
	}
	widths[t] = -1
	size := int64(1)
	d := &l.Types[t]
	child := func(id ID, n int64) error {
		if err := l.measure(id, widths, depths, depth+1); err != nil {
			return err
		}
		depths[t] = max(depths[t], depths[id])
		size += n * widths[id]
		if size > MaxElements {
			return fmt.Errorf("layout too large at type %d", t)
		}
		return nil
	}
	if d.Kind == RecordKind {
		for _, f := range d.Fields {
			if err := child(f.Type, 1); err != nil {
				return err
			}
		}
	}
	if d.Kind == ArrayKind && d.Len >= 0 {
		if err := child(d.Elem, d.Len); err != nil {
			return err
		}
	}
	widths[t] = size
	depths[t]++
	return nil
}

// Check signatures after all function types and the current inheritance
// chain have been validated. Generated callbacks depend on exact ABI types.
func (l *Layout) checkBindings(t ID) error {
	d := &l.Types[t]
	if d.Destructor != 0 {
		f := &l.Functions[d.Destructor]
		if f.Abstract || len(f.Params) != 1 || f.Params[0] != t || l.Types[f.Return].Kind != Void {
			return fmt.Errorf("invalid destructor for type %d", t)
		}
	}
	for _, m := range d.Methods {
		a, b := &l.Functions[m.Signature], &l.Functions[m.Target]
		if b.Abstract || len(a.Params) == 0 || len(a.Params) != len(b.Params) || a.Return != b.Return || !slices.Equal(a.Params[1:], b.Params[1:]) || !l.receivers(t, a.Params[0], b.Params[0]) {
			return fmt.Errorf("incompatible method signature at type %d slot %d", t, m.Slot)
		}
	}
	return nil
}

func (l *Layout) receivers(t, sig, target ID) bool {
	a, b := &l.Types[sig], &l.Types[target]
	if a.Kind == ClassRefKind || b.Kind == ClassRefKind {
		if a.Kind != b.Kind {
			return false
		}
		sig, target = a.Elem, b.Elem
	}
	var sigOK, targetOK bool
	for id := t; id != 0; id = l.Types[id].Parent {
		sigOK = sigOK || sig == id
		if a.Kind == Interface && !sigOK {
			for _, impl := range l.Types[id].Interfaces {
				if impl.Type == sig {
					sigOK = true
					break
				}
			}
		}
		targetOK = targetOK || target == id
	}
	return sigOK && targetOK
}

func (l *Layout) checkInstance(t ID, widths []int64) error {
	var size int64
	depth := 0
	for id := t; id != 0; id = l.Types[id].Parent {
		depth++
		if depth > len(l.Types) {
			return fmt.Errorf("cyclic class inheritance at type %d", t)
		}
		for _, f := range l.Types[id].Fields {
			size += widths[f.Type]
			if size > MaxElements {
				return fmt.Errorf("instance too large at type %d", t)
			}
		}
	}
	return nil
}
