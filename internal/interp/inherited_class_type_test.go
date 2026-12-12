package interp

import "testing"

func TestInheritedClassType_DynamicReceiver(t *testing.T) {
	got := runQuickwinScript(t, `type TBase = class
   function GetType: TClass;
   begin Result := inherited ClassType; end;
   class function GetMeta: TClass;
   begin Result := inherited ClassType; end;
end;
type TChild = class(TBase) end;
var child := new TChild;
PrintLn(child.GetType.ClassName);
PrintLn(TChild.GetMeta.ClassName);`)
	assertOutput(t, got, "TChild\nTChild\n")
}

func TestInheritedClassMethod_LexicalParent(t *testing.T) {
	for _, call := range []string{"inherited", "inherited Run"} {
		t.Run(call, func(t *testing.T) {
			got := runQuickwinScript(t, `
var depth := 0;
type A = class
 class procedure Run; virtual;
 begin PrintLn('A on ' + Self.ClassName); end;
end;
type B = class(A)
 class procedure Run; override;
 begin
  Inc(depth);
  PrintLn('B on ' + Self.ClassName);
  if depth = 1 then `+call+`;
  Dec(depth);
 end;
end;
type C = class(B) end;
B.Run;
C.Run;`)
			assertOutput(t, got, "B on B\nA on B\nB on C\nA on C\n")
		})
	}
}
