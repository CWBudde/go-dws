package llvm

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"

	"github.com/cwbudde/go-dws/internal/backend"
	"github.com/cwbudde/go-dws/internal/backend/llvm/rt"
	"github.com/cwbudde/go-dws/internal/backend/llvm/toolchain"
	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/pkg/ident"
	ll "github.com/llir/llvm/ir"
	"github.com/llir/llvm/ir/constant"
	"github.com/llir/llvm/ir/enum"
	"github.com/llir/llvm/ir/types"
	"github.com/llir/llvm/ir/value"
)

// Compile converts a verified SSA graph directly to an LLVM module. Its
// entry point and callback table are ready to link with BuildRuntime.
func Compile(src *ir.Module) (*ll.Module, error) {
	if err := ir.Verify(src); err != nil {
		return nil, fmt.Errorf("invalid IR: %w", err)
	}
	if len(src.Functions) == 0 {
		return nil, errors.New("LLVM requires an entry procedure")
	}
	main := src.Functions[0]
	if main.Builtin || main.Abstract || main.Return != ir.Void || len(main.Params) > 0 {
		return nil, errors.New("LLVM requires a parameterless procedure as entry")
	}
	m := ll.NewModule()
	m.TargetTriple = "x86_64-unknown-linux-gnu"
	e := emitter{
		src: src, m: m, api: declareRuntime(m), funcs: make(map[*ir.Function]*ll.Func), ids: make(map[*ir.Function]rt.ID),
		indirect: make(map[*ir.Function]bool), globals: make(map[*ir.Global]rt.ID), text: make(map[string]constant.Constant),
	}
	if err := e.metadata(); err != nil {
		return nil, err
	}
	if err := e.declare(); err != nil {
		return nil, err
	}
	for _, f := range src.Functions {
		if f.Builtin || f.Abstract {
			continue
		}
		if err := e.function(f); err != nil {
			return nil, fmt.Errorf("LLVM function %q: %w", f.Name, err)
		}
	}
	e.dispatcher()
	if err := e.start(main); err != nil {
		return nil, err
	}
	return m, nil
}

type emitter struct {
	m        *ll.Module
	src      *ir.Module
	api      map[string]*ll.Func
	funcs    map[*ir.Function]*ll.Func
	ids      map[*ir.Function]rt.ID
	indirect map[*ir.Function]bool
	globals  map[*ir.Global]rt.ID
	text     map[string]constant.Constant
	dispatch *ll.Func
	layout   rt.Layout
}

func (e *emitter) metadata() error {
	for i, f := range e.src.Functions {
		e.ids[f] = rt.ID(i + 1)
	}
	l := &e.layout
	l.Version = rt.Version
	for _, k := range []rt.Kind{rt.Invalid, rt.Void, rt.Boolean, rt.Integer, rt.Float, rt.String, rt.Variant, rt.ExceptionKind} {
		l.Types = append(l.Types, rt.Type{Kind: k})
	}
	for i := range e.src.Types {
		l.Types = append(l.Types, e.typeDef(&e.src.Types[i]))
	}
	for _, x := range e.src.Interfaces {
		d := &l.Types[x.Class]
		d.Interfaces = append(d.Interfaces, rt.Implementation{Type: rt.ID(x.Interface), Indirect: x.Indirect})
	}
	for _, x := range e.src.Dispatch {
		if uint64(x.Slot) > math.MaxUint32 {
			return fmt.Errorf("%w: method slot %d", backend.ErrUnsupported, x.Slot)
		}
		d := &l.Types[x.Class]
		d.Methods = append(d.Methods, rt.Method{Signature: e.ids[x.Signature], Slot: rt.ID(x.Slot), Target: e.ids[x.Target]})
		e.indirect[x.Target] = true
	}
	for i, g := range e.src.Globals {
		l.Globals = append(l.Globals, rt.ID(g.Type))
		e.globals[g] = rt.ID(i)
	}
	l.Functions = append(l.Functions, rt.Function{})
	for _, fn := range e.src.Functions {
		f := rt.Function{Name: fn.Name, Return: rt.ID(fn.Return), Builtin: fn.Builtin, Abstract: fn.Abstract}
		if fn.Builtin {
			f.Name = ident.Normalize(f.Name)
		} else if fn == e.src.Functions[0] {
			// DWScript reports the top-level position without a routine name.
			f.Name = ""
		}
		for _, p := range fn.Params {
			f.Params = append(f.Params, rt.ID(p.Type))
		}
		l.Functions = append(l.Functions, f)
	}
	if err := l.Validate(); err != nil {
		return fmt.Errorf("%w: LLVM runtime layout: %v", backend.ErrUnsupported, err)
	}
	return nil
}

var kinds = map[ir.TypeKind]rt.Kind{
	ir.AddressType: rt.Address, ir.ArrayType: rt.ArrayKind, ir.RecordType: rt.RecordKind, ir.ClassType: rt.Class,
	ir.InterfaceType: rt.Interface, ir.EnumType: rt.Enum, ir.SetType: rt.SetKind, ir.MapType: rt.MapKind,
	ir.FunctionType: rt.FunctionKind, ir.ClassRefType: rt.ClassRefKind,
}

func (e *emitter) typeDef(d *ir.TypeDef) rt.Type {
	t := rt.Type{Name: d.Name, Kind: kinds[d.Kind], Elem: rt.ID(d.Elem), Key: rt.ID(d.Key), Low: d.Low, Len: d.Len, Parent: rt.ID(d.Parent), Return: rt.ID(d.Return)}
	if d.Destructor != nil {
		t.Destructor = e.ids[d.Destructor]
		e.indirect[d.Destructor] = true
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

func (e *emitter) declare() error {
	e.dispatch = e.m.NewFunc("dws.dispatch", types.I64, ll.NewParam("id", types.I32), ll.NewParam("args", types.I64Ptr), ll.NewParam("dst", types.I32))
	for _, fn := range e.src.Functions {
		if fn.Abstract {
			continue
		}
		id := e.ids[fn]
		if fn.Builtin {
			if e.layout.Bind(&e.layout.Functions[id]) == nil {
				return fmt.Errorf("%w: builtin %q with this signature", backend.ErrUnsupported, fn.Name)
			}
			continue
		}
		if len(fn.Params) > maxArguments {
			return fmt.Errorf("%w: %q exceeds the native limit of %d parameters", backend.ErrUnsupported, fn.Name, maxArguments)
		}
		params := []*ll.Param{ll.NewParam("dst", types.I32)}
		for i, p := range fn.Params {
			params = append(params, ll.NewParam("p"+strconv.Itoa(i), nativeType(p.Type)))
		}
		e.funcs[fn] = e.m.NewFunc("dws.fn."+strconv.FormatUint(uint64(id), 10), nativeType(fn.Return), params...)
	}
	return nil
}

func nativeType(t ir.Type) types.Type {
	switch t {
	case ir.Void:
		return types.Void
	case ir.Bool:
		return types.I1
	case ir.Float:
		return types.Double
	default:
		return types.I64
	}
}

func index(n int) *constant.Int      { return constant.NewInt(types.I32, int64(n)) }
func id(n rt.ID) *constant.Int       { return constant.NewInt(types.I32, int64(n)) }
func typeID(t ir.Type) *constant.Int { return id(rt.ID(t)) }
func word(n int64) *constant.Int     { return constant.NewInt(types.I64, n) }

func (e *emitter) blob(s string) constant.Constant {
	if c := e.text[s]; c != nil {
		return c
	}
	data := e.m.NewGlobalDef("data."+strconv.Itoa(len(e.text)), constant.NewCharArrayFromString(s))
	data.Immutable = true
	data.Linkage = enum.LinkagePrivate
	p := constant.NewBitCast(data, types.I8Ptr)
	e.text[s] = p
	return p
}

func (e *emitter) start(main *ir.Function) error {
	data, err := json.Marshal(e.layout)
	if err != nil {
		return err
	}
	cb := e.m.NewFunc("dws.callback", types.I64, ll.NewParam("id", types.I32), ll.NewParam("args", types.I64Ptr))
	entry := cb.NewBlock("entry")
	entry.NewRet(entry.NewCall(e.dispatch, cb.Params[0], cb.Params[1], index(0)))

	start := e.m.NewFunc("main", types.I32)
	entry = start.NewBlock("entry")
	run, fail := start.NewBlock("run"), start.NewBlock("invalid")
	status := entry.NewCall(e.api["DWSInit"], e.blob(string(data)), word(int64(len(data))), constant.NewBitCast(cb, types.I8Ptr), word(toolchain.StackReserve))
	entry.NewCondBr(entry.NewICmp(enum.IPredEQ, status, index(0)), run, fail)
	fail.NewRet(index(2))
	run.NewCall(e.funcs[main], index(0))
	run.NewRet(run.NewCall(e.api["DWSFinish"]))
	return nil
}

// The dispatch table contains only closure targets, destructors and method
// implementations. Direct script calls always use the declared LLVM type.
func (e *emitter) dispatcher() {
	fn := e.dispatch
	entry, bad := fn.NewBlock("entry"), fn.NewBlock("invalid")
	bad.NewCall(e.api["DWSFault"], index(3))
	bad.NewRet(word(0))
	var cases []*ll.Case
	for _, f := range e.src.Functions {
		if !e.indirect[f] {
			continue
		}
		label := id(e.ids[f])
		b := fn.NewBlock("target." + label.Ident())
		cases = append(cases, ll.NewCase(label, b))
		if f.Builtin {
			b.NewRet(b.NewCall(e.api["DWSBuiltin"], fn.Params[2], label, fn.Params[1], index(len(f.Params))))
			continue
		}
		args := []value.Value{fn.Params[2]}
		for i, p := range f.Params {
			slot := b.NewGetElementPtr(types.I64, fn.Params[1], word(int64(i)))
			args = append(args, unpack(b, b.NewLoad(types.I64, slot), p.Type))
		}
		call := b.NewCall(e.funcs[f], args...)
		b.NewRet(pack(b, call))
	}
	entry.NewSwitch(fn.Params[0], bad, cases...)
}

func pack(b *ll.Block, v value.Value) value.Value {
	if v == nil {
		return word(0)
	}
	switch v.Type() {
	case types.Void:
		return word(0)
	case types.I1:
		return b.NewZExt(v, types.I64)
	case types.Double:
		return b.NewBitCast(v, types.I64)
	default:
		return v
	}
}

func unpack(b *ll.Block, v value.Value, t ir.Type) value.Value {
	switch t {
	case ir.Void:
		return nil
	case ir.Bool:
		return b.NewTrunc(v, types.I1)
	case ir.Float:
		return b.NewBitCast(v, types.Double)
	default:
		return v
	}
}
