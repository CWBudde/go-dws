package wasm

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	bin "github.com/cwbudde/go-dws/internal/backend/wasm/wasmbin"
	"github.com/cwbudde/go-dws/internal/ir"
)

func callback(i int) string { return "$fn" + strconv.Itoa(i) }

func quote(s string) string {
	data, _ := json.Marshal(s) //nolint:errcheck // Strings always encode to JSON.
	return string(data)
}

// Bind one adapter per distinct signature and expression. Only constants,
// type metadata and runtime operations are present here. Program flow,
// arithmetic and direct calls remain inside the binary.
type binding struct {
	expr      string
	signature uint32
}

func (b *body) hostCall(params []bin.Type, result bin.Type, expr string) {
	sig := b.binary.Signature(params, result)
	key := binding{expr: expr, signature: sig}
	id, ok := b.imports[key]
	if !ok {
		name := "h" + strconv.Itoa(len(b.imports))
		id = b.binary.Import(name, sig)
		b.imports[key] = id
		fmt.Fprintf(&b.adapters, "host.%s = $wrap((%s) => (%s));\n", name, strings.Join(parameters(len(params)), ", "), expr)
	}
	b.indexed(bin.Call, id)
}

func parameters(n int) []string {
	names := make([]string, n)
	for i := range names {
		names[i] = "v" + strconv.Itoa(i)
	}
	return names
}

func (b *body) intrinsic(in *ir.Instr) error {
	args := parameters(len(in.Args))
	for i, v := range in.Args {
		if v.Type == ir.Bool {
			args[i] = "(" + args[i] + " !== 0)"
		}
	}
	expr, err := b.host.Intrinsic(b.name, in, args)
	if err != nil || expr == "" {
		return err
	}
	var result bin.Type
	if in.Result != nil {
		result = b.typ(in.Result.Type)
	}
	b.args(in.Args)
	b.hostCall(b.types(in.Args), result, expr)
	return nil
}

// An indirect call re-enters a Wasm export. Preserve the JS Boolean
// representation on the host side of the i32 ABI, including in callbacks.
func (e *emitter) bindCallbacks(out *strings.Builder) {
	for i, f := range e.source.Functions {
		if f.Abstract || f.Builtin || !e.callbacks[f] {
			continue
		}
		params := strings.Join(parameters(len(f.Params)), ", ")
		name := callback(i)
		expr := "$exports." + name + "(" + params + ")"
		if f.Return == ir.Bool {
			expr = "(" + expr + " !== 0)"
		}
		fmt.Fprintf(out, "function %s(%s) { return %s; }\n", name, params, expr)
	}
}

func (e *emitter) shim() ([]byte, error) {
	runtime, err := e.host.Prelude()
	if err != nil {
		return nil, err
	}
	var out strings.Builder
	out.WriteString("function($module) {\n\"use strict\";\n")
	e.bindCallbacks(&out)
	out.WriteString(runtime)
	out.WriteString(`
const host = { failure: new WebAssembly.Tag({parameters: ["externref"]}) };
function $wrap(fn) {
  return (...args) => {
    try {
      return fn(...args);
    } catch (e) {
      if (!(e instanceof $ScriptError)) throw e;
      throw new WebAssembly.Exception(host.failure, [e]);
    }
  };
}
`)
	out.WriteString(e.adapters.String())
	out.WriteString(`
const $exports = new WebAssembly.Instance($module, {host}).exports;
const $native = new Map();
`)
	for i, f := range e.source.Functions {
		if e.callbacks[f] && !f.Builtin && !f.Abstract {
			name := callback(i)
			fmt.Fprintf(&out, "$native.set(%s, $exports.%s);\n", name, name)
		}
	}
	out.WriteString(`
try {
  $exports.run();
} catch (thrown) {
  if (!(thrown instanceof WebAssembly.Exception && thrown.is(host.failure))) throw thrown;
  const e = thrown.getArg(host.failure, 0);
`)
	out.WriteString(e.host.Failure())
	out.WriteString("}\n}")
	return []byte(out.String()), nil
}
