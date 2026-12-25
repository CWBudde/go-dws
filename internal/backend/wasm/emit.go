// Package wasm compiles verified DWScript SSA to WasmGC and a Node.js host.
package wasm

import (
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"github.com/cwbudde/go-dws/internal/backend"
	"github.com/cwbudde/go-dws/internal/backend/js"
	bin "github.com/cwbudde/go-dws/internal/backend/wasm/wasmbin"
	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/internal/structure"
)

// Artifact pairs the raw binary module with its JavaScript host function.
// The function accepts a WebAssembly.Module and runs a fresh instance.
type Artifact struct {
	Module []byte
	Host   []byte
}

// Emit packages the module and its matching host into one standalone Node.js
// script. There is no filesystem lookup for a second, possibly stale, file.
func Emit(m *ir.Module) ([]byte, error) {
	a, err := Compile(m)
	if err != nil {
		return nil, err
	}
	encoded := base64.StdEncoding.EncodeToString(a.Module)
	return []byte(fmt.Sprintf("(%s)(new WebAssembly.Module(Buffer.from(%q, \"base64\")));\n", a.Host, encoded)), nil
}

// Compile structures the verified graph, emits native functions and binds
// host imports. No partial module is returned on failure.
func Compile(m *ir.Module) (*Artifact, error) {
	tree, err := structure.Build(m)
	if err != nil {
		return nil, fmt.Errorf("invalid IR: %w", err)
	}
	if err := checkSignatures(m); err != nil {
		return nil, err
	}
	if len(m.Functions) == 0 || m.Functions[0].Builtin || m.Functions[0].Abstract || m.Functions[0].Return != ir.Void || len(m.Functions[0].Params) != 0 {
		return nil, errors.New("WebAssembly requires a parameterless procedure as entry")
	}
	host, err := js.NewHost(tree, callback)
	if err != nil {
		return nil, err
	}
	e := &emitter{source: m, host: host, imports: make(map[binding]uint32), globals: make(map[*ir.Global]uint32), cells: make(map[bin.Type]uint32)}
	e.binary.ImportTag("failure", e.binary.Signature([]bin.Type{bin.Extern}, ""))
	e.storage()
	bodies := []*body{e.start()}
	for i, f := range tree.Functions {
		if f.Source.Builtin || f.Source.Abstract {
			continue
		}
		b, err := e.function(f, i)
		if err != nil {
			return nil, fmt.Errorf("function %q: %w", f.Source.Name, err)
		}
		bodies = append(bodies, b)
	}
	e.link(bodies)
	module, err := e.binary.Bytes()
	if err != nil {
		return nil, err
	}
	shim, err := e.shim()
	if err != nil {
		return nil, err
	}
	return &Artifact{Module: module, Host: shim}, nil
}

// Reject unsupported signatures at compile time. V8 applies these limits
// to both declared functions and the typed imports for runtime intrinsics.
func checkSignatures(m *ir.Module) error {
	for _, fn := range m.Functions {
		if len(fn.Params) > 1000 {
			return fmt.Errorf("%w: %q exceeds the WebAssembly limit of 1000 parameters", backend.ErrUnsupported, fn.Name)
		}
		for _, block := range fn.Blocks {
			for _, in := range block.Instrs {
				if len(in.Args) > 1000 {
					return fmt.Errorf("%w: %s exceeds the WebAssembly limit of 1000 arguments", backend.ErrUnsupported, in.Op)
				}
			}
		}
	}
	return nil
}

type emitter struct {
	source    *ir.Module
	host      *js.Host
	imports   map[binding]uint32
	globals   map[*ir.Global]uint32
	cells     map[bin.Type]uint32
	shared    map[ir.Type]bool
	callbacks map[*ir.Function]bool
	adapters  strings.Builder
	binary    bin.Module
}

type body struct {
	*emitter
	fn        *ir.Function
	locals    map[*ir.Value]uint32
	name      string
	export    string
	variables []bin.Type
	code      bin.Code
	calls     []relocation
	labels    []target
	pc        uint32
}

type relocation struct {
	fn *ir.Function
	at int
}

// Imports precede definitions in the function index space. Once all bodies
// have requested their imports we can resolve direct (including recursive)
// calls without assuming the size of a LEB128 function index.
func (e *emitter) link(bodies []*body) {
	index := make(map[*ir.Function]uint32, len(bodies))
	for _, b := range bodies {
		sig := e.binary.Signature(e.types(b.fn.Params), e.typ(b.fn.Return))
		id := e.binary.Function(sig)
		index[b.fn] = id
		if b.export != "" {
			e.binary.Export(b.export, id)
		}
	}
	for _, b := range bodies {
		var code bin.Code
		last := 0
		for _, r := range b.calls {
			code.Op(b.code[last:r.at]...)
			code.U(index[r.fn])
			last = r.at
		}
		code.Op(b.code[last:]...)
		e.binary.Define(index[b.fn], b.variables, code)
	}
}

// The host calls this wrapper once per fresh instance. A direct or indirect
// call to the DWScript entry routine must not reset program storage.
func (e *emitter) start() *body {
	b := &body{emitter: e, fn: &ir.Function{Return: ir.Void}, export: "run"}
	for _, g := range e.source.Globals {
		b.alloc(g.Type)
		b.indexed(bin.GlobalSet, e.globals[g])
	}
	b.direct(e.source.Functions[0])
	return b
}

func (b *body) direct(fn *ir.Function) {
	b.code.Op(bin.Call)
	b.calls = append(b.calls, relocation{fn: fn, at: len(b.code)})
}

func (e *emitter) function(f *structure.Function, i int) (*body, error) {
	b := &body{emitter: e, fn: f.Source, locals: make(map[*ir.Value]uint32), variables: e.types(f.Locals)}
	for j, v := range f.Source.Params {
		b.locals[v] = uint32(j)
	}
	for j, v := range f.Locals {
		b.locals[v] = uint32(len(f.Source.Params) + j)
	}
	if e.callbacks[f.Source] {
		b.export = callback(i)
	}
	if i != 0 {
		b.name = f.Source.Name
		b.hostCall(nil, "", "$enter("+quote(b.name)+")")
		b.code.Op(bin.Try, bin.Empty)
	}
	if err := b.seq(f.Body); err != nil {
		return nil, err
	}
	if len(b.variables)+len(f.Source.Params) > 50000 {
		return nil, fmt.Errorf("%w: WebAssembly supports at most 50000 parameters and locals combined", backend.ErrUnsupported)
	}
	if i != 0 {
		b.code.Op(bin.Catch, 0)
		b.leave()
		b.code.Op(bin.Throw, 0, bin.End)
	}
	// Structure guarantees a transfer on every path. The validator cannot
	// infer that a void block containing only transfers never falls through.
	b.code.Op(bin.Unreachable)
	return b, nil
}

func (b *body) leave() {
	if b.fn != b.source.Functions[0] {
		b.hostCall(nil, "", "$callDepth--")
	}
}

func (b *body) indexed(op byte, n uint32) { b.code.Op(op); b.code.U(n) }
func (b *body) get(v *ir.Value)           { b.indexed(bin.LocalGet, b.locals[v]) }
func (b *body) set(v *ir.Value)           { b.indexed(bin.LocalSet, b.locals[v]) }
func (b *body) args(args []*ir.Value) {
	for _, v := range args {
		b.get(v)
	}
}
