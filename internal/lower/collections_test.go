package lower_test

import (
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/ir"
)

func TestLower_Collections(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		want      []string
	}{
		{"enum", `type Color=(red=1,Blue=12); var c:=red; c:=Blue; PrintLn(c.Name); PrintLn(Ord(c));`, []string{"enum.name", "convert"}},
		{"set", `type Color=(red=1,Blue=12); type TSet=set of Color; var s:TSet:=[red]; s.Include(Blue); Exclude(s,red); PrintLn(Blue in s); for var c in s do PrintLn(c.Name);`, []string{"set.include", "set.exclude", "set.contains", "set.items", "enum.name"}},
		{"ranges", `type TSet=set of (a,b,c); var s:TSet:=[a..b]; var t:TSet:=[c]; PrintLn(s<=t); PrintLn(Integer(s+t));`, []string{"set.range", "set.le", "set.toint", "set.add"}},
		{"map", `var a:array [String] of Integer; a['a']:=3; Inc(a['b']); PrintLn(a.Length); PrintLn('b' in a); PrintLn(a.Delete('a')); a.Clear; a:=nil;`, []string{"map.clear", "map.delete", "map.contains", "new", "index", "len"}},
		{"map keys", `var a:array [Integer] of String; a[1]:='one'; PrintLn(a.Keys.Map(IntToStr).Join(','));`, []string{"map.keys", "inttostr", "strjoin"}},
		{"empty default", `type TA = array of Integer; procedure P(a:TA=[]); begin PrintLn(a.Length); end; P;`, []string{"array", "len"}},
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
