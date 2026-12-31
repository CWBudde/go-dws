package lower_test

import (
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/ir"
)

func TestLower_SizeOf(t *testing.T) {
	const prefix = `function Operand: Integer; begin Print('called'); Result := 9 end;
`
	for _, tt := range []struct {
		name, source string
		wantCalls    int
	}{
		{"initializer", `const N = SizeOf(Operand()); Print(N);`, 0},
		{"expression", `Print(SizeOf(Operand()));`, 0},
		{"nested", `Print(SizeOf([Operand(), Operand()]));`, 0},
		{"control", `Print(Operand());`, 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m := verified(t, checked(t, prefix+tt.source))
			calls := 0
			for _, block := range m.Functions[0].Blocks {
				for _, in := range block.Instrs {
					if in.Op == ir.OpInvoke || (in.Op == ir.OpCall && !in.Callee.Builtin) {
						calls++
					}
				}
			}
			if calls != tt.wantCalls {
				t.Fatalf("got %d calls, want %d\n%s", calls, tt.wantCalls, ir.Dump(m))
			}
		})
	}
}

func TestLower_ScalarMembers(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		want      []string
	}{
		{"methods", "var i:=1; PrintLn(i.ToString); PrintLn(i.Compare(2)); PrintLn(i.PopCount); PrintLn(i.TestBit(1));", []string{"inttostr", "comparenum", "popcount", "testbit"}},
		{"math", "PrintLn(Haversine(0,0,45,0,1000).ToString(2)); PrintLn(MaxInt);", []string{"haversine", "floattostr", "maxint"}},
		{"random", "SetRandSeed(12); Randomize; PrintLn(RandomInt(23)); PrintLn(Random); PrintLn(RandSeed);", []string{"setrandseed", "randomize", "randomint", "randseed"}},
		{"integer", "var i:=1; var v:Variant:=2; Inc(i,v); PrintLn(Succ(i,v)); PrintLn(Pred(i,v));", []string{"add", "sub", "convert"}},
		{"divmod", "var q,r:Integer; DivMod(14,3,q,r); PrintLn(q,r);", []string{"intdiv", "mod", "store"}},
		{"text", "var s:='1'; PrintLn(s.ToInteger); PrintLn(s.IndexOf('0')); PrintLn(s.StartsWith('1')); PrintLn(s.Trim.Length);", []string{"strtoint", "strfind", "strbeginswith", "trim", "len"}},
		{"string writes", "var s:='abc'; Delete(s,2,1); Insert('xx',s,1); SetLength(s,2); s[1]:='Q'; PrintLn(s[2]);", []string{"string.delete", "string.insert", "string.setlength", "string.set", "string.index"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := verified(t, checked(t, tc.src))
			dump := ir.Dump(m)
			for _, part := range tc.want {
				if !strings.Contains(dump, part) {
					t.Errorf("missing %q in %s", part, dump)
				}
			}
		})
	}
}
