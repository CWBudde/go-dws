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
