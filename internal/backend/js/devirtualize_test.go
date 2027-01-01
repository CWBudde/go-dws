package js_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/backend/js"
	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/pkg/token"
)

const uniqueSlot = `type TBase=class
  procedure Speak; virtual; begin Print('B'); end;
end;
var o:=new TBase; o.Speak;`

func TestDevirtualize_Slots(t *testing.T) {
	for _, tc := range []struct {
		name, source, want string
		direct             bool
	}{
		{"unique", uniqueSlot, "B", true},
		{"base override", `type TBase = class
 procedure Speak; virtual; begin Print('B'); end;
end;
type TChild = class(TBase)
 procedure Speak; override; begin Print('C'); end;
end;
var o:TBase:=new TChild; o.Speak;`, "C", false},
		{"interface", `type IVoice = interface procedure Speak; end;
type TBase=class(TObject, IVoice)
 procedure Speak; virtual; begin Print('B'); end;
end;
type TChild=class(TBase)
 procedure Speak; override; begin Print('C'); end;
end;
var i:IVoice:=new TChild; i.Speak;`, "C", false},
		{"metaclass", `type TBase=class
 class procedure Speak; virtual; begin Print('B'); end;
end;
type TChild=class(TBase)
 class procedure Speak; override; begin Print('C'); end;
end;
var c: class of TBase:=TChild; c.Speak;`, "C", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := checked(t, tc.source, "")
			for _, opts := range []js.Options{{}, {SmartLink: true}, {Devirtualize: true}, {SmartLink: true, Devirtualize: true}} {
				src := emitWith(t, m, opts)
				_, body, ok := strings.Cut(src, "function $program(")
				direct := tc.direct && opts.Devirtualize
				want := 1 // Declaration only.
				if direct {
					want++
				}
				if !ok || strings.Contains(body, "$method(") == direct ||
					strings.Count(body, "fn_TBase$u2e_Speak(") != want {
					t.Errorf("options %+v: want direct=%t, entry %.290s", opts, direct, body)
				}
				execute(t, src, ".js", tc.want, "")
			}
		})
	}
}

func TestDevirtualize_ReceiverLifetime(t *testing.T) {
	m := checked(t, `type TBase=class
 procedure Speak(x:Integer); virtual; begin Print(x); end;
 destructor Destroy; override; begin Print(' drop'); end;
end;
var o:=new TBase;
function Receiver:TBase; begin Print('receiver '); Result:=o; end;
function Arg:Integer; begin Print('arg '); o:=nil; Result:=42; end;
Receiver().Speak(Arg());
Print(' end');`, "")
	for _, o := range []js.Options{{}, {Devirtualize: true}, {Optimize: true, Devirtualize: true, SmartLink: true, Obfuscate: true}} {
		execute(t, emitWith(t, m, o), ".mjs", "receiver arg 42 drop end", "")
	}
}

func TestDevirtualize_Checks(t *testing.T) {
	for _, failure := range []string{"Object not instantiated", "Object already destroyed", "Trying to call an abstract method"} {
		t.Run(failure, func(t *testing.T) {
			m := new(ir.Module)
			b := ir.NewBuilder(m.AddFunction("entry", ir.Void).AddBlock("start"))
			base := m.AddType(ir.TypeDef{Kind: ir.ClassType, Name: "TBase"})
			sub := m.AddType(ir.TypeDef{Kind: ir.ClassType, Name: "TSub", Parent: base})
			sig := m.AddFunction("Speak", ir.Void)
			sig.AddParam("Self", base)
			body := ir.NewBuilder(sig.AddBlock("body"))
			out := printer(m, ir.String)
			body.Call(out, body.Const(ir.String, "invalid call"))
			body.Return(nil)
			binding := ir.Method{Class: base, Slot: 3, Signature: sig, Target: sig}
			x := b.Const(base, nil)
			if failure != "Object not instantiated" {
				x = b.Emit(ir.OpNew, base)
				if failure == "Object already destroyed" {
					b.Call(intrinsic(m, "object.free", ir.Void, base), x)
				} else {
					// A lone mapping on a descendant does not prove that the
					// base itself has an implementation.
					binding.Class = sub
				}
			}
			m.Dispatch = []ir.Method{binding}
			b.Call(out, b.Const(ir.String, "before"))
			b.DispatchAt(token.Position{Line: 11, Column: 7}, ir.OpVirtualCall, sig, 3, x)
			b.Return(nil)
			fault := fmt.Sprintf("{\"message\":%q,\"line\":11,\"column\":7}\n", failure)
			for _, o := range []js.Options{{}, {Devirtualize: true}, {Devirtualize: true, SmartLink: true, Optimize: true}} {
				execute(t, emitWith(t, m, o), ".js", "before", fault)
			}
		})
	}
}

func TestDevirtualize_CapturedReceiver(t *testing.T) {
	m := checked(t, `type TBase=class
  procedure Speak; virtual; begin Print('called '); end;
  destructor Destroy; override; begin Print('drop'); end;
end;
var o:=new TBase;
var cb:procedure := @o.Speak;
o:=nil;
cb();
cb:=nil;`, "")
	for _, opts := range []js.Options{{}, {Devirtualize: true}, {Devirtualize: true, SmartLink: true, Optimize: true}} {
		execute(t, emitWith(t, m, opts), ".mjs", "called drop", "")
	}
}

func TestDevirtualize_BindingOrder(t *testing.T) {
	// Two slots of the same declaration must not share a proof. A binding
	// on the leaf can appear before or after the one on the base.
	m := new(ir.Module)
	b := ir.NewBuilder(m.AddFunction("start", ir.Void).AddBlock("entry"))
	base := m.AddType(ir.TypeDef{Kind: ir.ClassType})
	sub := m.AddType(ir.TypeDef{Kind: ir.ClassType, Parent: base})
	makeMethod := func(recv ir.Type, text string) *ir.Function {
		fn := m.AddFunction("Speak", ir.String)
		fn.AddParam("Self", recv)
		body := ir.NewBuilder(fn.AddBlock("body"))
		body.Return(body.Const(ir.String, text))
		return fn
	}
	sig, child := makeMethod(base, "B"), makeMethod(sub, "C")
	m.Dispatch = []ir.Method{
		{Signature: sig, Class: base, Target: sig, Slot: 0},
		{Signature: sig, Class: base, Target: sig, Slot: 1},
		{Signature: sig, Class: sub, Target: child, Slot: 1},
	}
	x := b.Emit(ir.OpConvert, base, b.Emit(ir.OpNew, sub))
	out := printer(m, ir.String)
	b.Call(out, b.Dispatch(ir.OpVirtualCall, sig, 0, x))
	b.Call(out, b.Dispatch(ir.OpVirtualCall, sig, 1, x))
	b.Return(nil)
	for range 2 {
		code := emitWith(t, m, js.Options{Devirtualize: true})
		_, body, _ := strings.Cut(code, "function $program(")
		if strings.Count(body, "$method(") != 1 || strings.Count(body, "fn_Speak(") != 2 {
			t.Fatal("expected a direct call and an independent dynamic slot")
		}
		execute(t, code, ".js", "BC", "")
		slices.Reverse(m.Dispatch)
	}
}
