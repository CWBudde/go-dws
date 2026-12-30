package bytecode

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/cwbudde/go-dws/internal/backend"
	"github.com/cwbudde/go-dws/internal/ir"
)

func TestRegisterScalars(t *testing.T) {
	for _, tc := range []struct{ name, source, want string }{
		{"limits", `var a:=High(Integer); PrintLn(a+1);
 var n:=Low(Integer); PrintLn(n div -1); PrintLn(n mod -1);
 PrintLn(n shr 64); PrintLn(1 shl 64); PrintLn(not 1);
 PrintLn(-3 mod 2); PrintLn(7 xor 3);`, "-9223372036854775808\n-9223372036854775808\n0\n-1\n0\n-2\n-1\n4\n"},
		{"float", `PrintLn(3.0/2.0); PrintLn(0.0/0.0); PrintLn(1.0/0.0);
 PrintLn(Integer(2.5)); PrintLn(Boolean(42)); PrintLn(True xor False);
 var n:=0.0/0.0; PrintLn(n=n); PrintLn(n<>n); PrintLn(n<1); PrintLn(n>=n);`,
			"1.5\nNAN\nINF\n2\nTrue\nTrue\nFalse\nTrue\nFalse\nFalse\n"},
		{"logic", `var zero:=0; PrintLn(False and (1 div zero > 0));
 PrintLn(True or (1 div zero > 0)); PrintLn(False or (not False)); PrintLn(True and (2>3));`, "False\nTrue\nTrue\nFalse\n"},
		{"loops", `var n:=0;
 for var i:=1 to 5 do begin
  if i=2 then continue;
  for var j:=1 to 4 do begin
   if j=3 then break;
   n+=i*j;
  end;
 end;
 case n of 39: PrintLn(n); else PrintLn('wrong'); end;
 for var k:=1 downto 2 do PrintLn('wrong');
 while n<42 do Inc(n);
 repeat Dec(n) until n=41; PrintLn(n);`, "39\n41\n"},
		{"mutate", `var s:='é😌abc'; s[2]:='à'; Insert('ä',s,3); Delete(s,4,1); SetLength(s,3); PrintLn(s);
 SetLength(s,5); PrintLn(s+'x'); SetLength(s,-1); PrintLn(Length(s));`, "éàä\néàä  x\n0\n"},
		{"characters", `var s := 'é😌abc'; PrintLn(s[2]); PrintLn(Length(s)); PrintLn(s+'!');`, "😌\n5\né😌abc!\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := compileSource(t, tc.source)
			for range 2 {
				checkOutput(t, p, tc.want)
			}
		})
	}
}

func TestRegisterFaults(t *testing.T) {
	for _, tc := range []struct {
		source, output, message string
		column                  int
	}{
		{"var s:='abc'; PrintLn(s[0]);", "", "Lower bound exceeded! Index 0", 24},
		{"var s:='abc';s[4]:='x';", "", "Upper bound exceeded! Index 4", 15},
		{"var x:=3.0; x/=0; PrintLn(x);", "", "Division by zero", 14},
		{"Print(3);Print(2 shl -1);", "3", "negative shift amount", 18},
		{"Print(4); Print(5 mod 0);", "4", "Division by zero", 19},
		{"PrintLn('before'); PrintLn(5 div 0);", "before\n", "Division by zero", 30},
	} {
		p := compileSource(t, tc.source)
		got, err := p.Run(t.Context(), t.TempDir())
		want := backend.Failure{Message: tc.message, Line: 1, Column: tc.column}
		if err != nil || got.Output != tc.output || got.Failure == nil || *got.Failure != want {
			t.Errorf("%s: got %q, %+v, %v, want %+v", tc.source, got.Output, got.Failure, err, want)
		}
	}
}

// The back edge swaps live registers. Sequential phi copies would printer yy.
func TestRegisterParallelPhi(t *testing.T) {
	m := &ir.Module{}
	main := m.AddFunction("$program", ir.Void)
	printer := m.AddFunction("println", ir.Void)
	printer.Builtin = true
	printer.AddParam("", ir.String)
	printer.AddParam("", ir.String)
	entry, loop, exit := main.AddBlock("init"), main.AddBlock("loop"), main.AddBlock("done")
	b := ir.NewBuilder(entry)
	x, y, yes, no := b.Const(ir.String, "x"), b.Const(ir.String, "y"), b.Const(ir.Bool, true), b.Const(ir.Bool, false)
	b.Jump(loop)
	b = ir.NewBuilder(loop)
	a := b.Phi(ir.String, ir.Input{From: entry, Value: x})
	z := b.Phi(ir.String, ir.Input{From: entry, Value: y})
	a.AddInput(loop, z.Result)
	z.AddInput(loop, a.Result)
	again := b.Phi(ir.Bool, ir.Input{From: entry, Value: yes}, ir.Input{From: loop, Value: no})
	b.Branch(again.Result, loop, exit)
	b = ir.NewBuilder(exit)
	b.Call(printer, a.Result, z.Result)
	b.Return(nil)
	p, err := Compile(m)
	if err != nil {
		t.Fatal(err)
	}
	checkOutput(t, p, "yx\n")
}

func TestRegisterDeadline(t *testing.T) {
	p := compileSource(t, "while True do begin end;")
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Millisecond)
	defer cancel()
	got, err := p.Run(ctx, "")
	if !errors.Is(err, context.DeadlineExceeded) || got.Failure != nil {
		t.Fatalf("got %+v, %v", got, err)
	}
}
