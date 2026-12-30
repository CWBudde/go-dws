// Package compiled translates verified SSA declarations to runtime tables
// shared by native code and the register VM. No source graph is kept at runtime.
package compiled

import (
	"embed"
	"fmt"
	"math"

	"github.com/cwbudde/go-dws/internal/backend"
	"github.com/cwbudde/go-dws/internal/backend/compiled/rt"
	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// RuntimeSources supplies the standalone Go runtime for native archives.
//
//go:embed rt/*.go
var RuntimeSources embed.FS

// Tables retains declaration identities only while emitting code.
type Tables struct {
	IDs      map[*ir.Function]rt.ID
	Indirect map[*ir.Function]bool
	Globals  map[*ir.Global]rt.ID
	Layout   rt.Layout
}

// Describe assigns stable indices to the declarations of a verified module.
// Types keep their SSA identifiers. Globals start at zero and routines at one.
func Describe(src *ir.Module) (*Tables, error) {
	e := &Tables{IDs: make(map[*ir.Function]rt.ID), Indirect: make(map[*ir.Function]bool), Globals: make(map[*ir.Global]rt.ID)}
	for i, f := range src.Functions {
		e.IDs[f] = rt.ID(i + 1)
	}
	l := &e.Layout
	l.Version = rt.Version
	for _, k := range []rt.Kind{rt.Invalid, rt.Void, rt.Boolean, rt.Integer, rt.Float, rt.String, rt.Variant, rt.ExceptionKind} {
		l.Types = append(l.Types, rt.Type{Kind: k})
	}
	for i := range src.Types {
		l.Types = append(l.Types, e.typeDef(&src.Types[i]))
	}
	for _, x := range src.Interfaces {
		d := &l.Types[x.Class]
		d.Interfaces = append(d.Interfaces, rt.Implementation{Type: rt.ID(x.Interface), Indirect: x.Indirect})
	}
	for _, x := range src.Dispatch {
		if uint64(x.Slot) > math.MaxUint32 {
			return nil, fmt.Errorf("%w: method slot %d", backend.ErrUnsupported, x.Slot)
		}
		d := &l.Types[x.Class]
		d.Methods = append(d.Methods, rt.Method{Signature: e.IDs[x.Signature], Slot: rt.ID(x.Slot), Target: e.IDs[x.Target]})
		e.Indirect[x.Target] = true
	}
	for i, g := range src.Globals {
		l.Globals = append(l.Globals, rt.ID(g.Type))
		e.Globals[g] = rt.ID(i)
	}
	l.Functions = append(l.Functions, rt.Function{})
	for _, fn := range src.Functions {
		f := rt.Function{Name: fn.Name, Return: rt.ID(fn.Return), Builtin: fn.Builtin, Abstract: fn.Abstract}
		if fn.Builtin {
			f.Name = ident.Normalize(f.Name)
		} else if fn == src.Functions[0] {
			// DWScript reports the top-level position without a routine name.
			f.Name = ""
		}
		for _, p := range fn.Params {
			f.Params = append(f.Params, rt.ID(p.Type))
		}
		l.Functions = append(l.Functions, f)
	}
	if err := l.Validate(); err != nil {
		return nil, fmt.Errorf("%w: runtime layout: %v", backend.ErrUnsupported, err)
	}
	return e, nil
}

var kinds = map[ir.TypeKind]rt.Kind{
	ir.AddressType: rt.Address, ir.ArrayType: rt.ArrayKind, ir.RecordType: rt.RecordKind, ir.ClassType: rt.Class,
	ir.InterfaceType: rt.Interface, ir.EnumType: rt.Enum, ir.SetType: rt.SetKind, ir.MapType: rt.MapKind,
	ir.FunctionType: rt.FunctionKind, ir.ClassRefType: rt.ClassRefKind,
}

func (e *Tables) typeDef(d *ir.TypeDef) rt.Type {
	t := rt.Type{Name: d.Name, Kind: kinds[d.Kind], Elem: rt.ID(d.Elem), Key: rt.ID(d.Key), Low: d.Low, Len: d.Len, Parent: rt.ID(d.Parent), Return: rt.ID(d.Return)}
	if d.Destructor != nil {
		t.Destructor = e.IDs[d.Destructor]
		e.Indirect[d.Destructor] = true
	}
	for _, p := range d.Params {
		t.Params = append(t.Params, rt.ID(p))
	}
	for _, f := range d.Fields {
		t.Fields = append(t.Fields, rt.Field{Name: f.Name, Type: rt.ID(f.Type)})
	}
	for _, m := range d.Members {
		t.Members = append(t.Members, rt.Member{Name: m.Name, Ordinal: m.Ordinal})
	}
	return t
}
