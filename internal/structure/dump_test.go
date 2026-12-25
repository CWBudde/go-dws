package structure_test

import (
	"testing"

	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/internal/structure"
)

// The lowered corpus has neither exception regions nor irreducible loops yet.
func TestDump_DispatchAndUnwind(t *testing.T) {
	m := new(ir.Module)
	f := m.AddFunction("guard", ir.Void)
	arg := f.AddParam("ex", ir.Exception)
	saved := &ir.Value{Name: "ex", Type: ir.Exception}
	caught := &ir.Value{Name: "ex", Type: ir.Exception}
	cleanup := &structure.Try{
		Kind: ir.Finally, Exception: saved,
		Body:    structure.Seq{&structure.Throw{Value: arg}},
		Handler: structure.Seq{&structure.Throw{Value: saved}},
	}
	guard := &structure.Try{
		Kind: ir.Catch, Exception: caught,
		Body:    structure.Seq{cleanup},
		Handler: structure.Seq{&structure.Next{Case: 1}},
	}
	dispatch := &structure.Dispatch{Cases: []structure.Seq{
		{guard}, {&structure.Return{}},
	}}
	fn := &structure.Function{
		Source: f, Locals: []*ir.Value{saved, caught}, Body: structure.Seq{dispatch},
	}
	got := structure.Dump(&structure.Module{Source: m, Functions: []*structure.Function{fn}})
	const want = `func f0 "guard"(%0 "ex": exception) -> void {
  locals %1 "ex": exception, %2 "ex": exception
  dispatch {
    case 0:
      try {
        try {
          throw %0
        } unwind finally %1 {
          throw %1
        }
      } catch %2 {
        next 1
      }
    case 1:
      return
  }
}
`
	if got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}
