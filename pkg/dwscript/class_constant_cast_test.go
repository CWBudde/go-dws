package dwscript

import "testing"

func TestClassConstantThroughCast(t *testing.T) {
	const source = `type TBase=class const Flag=1; end;
type TDerived=class(TBase) const Flag=2;end;
var x:=new TDerived;
var obj:TObject:=x;
Print(TBase.Flag); Print(x.Flag);`
	t.Run("ordinary", func(t *testing.T) { checkBothModesOutput(t, source, "12") })
	t.Run("cast", func(t *testing.T) {
		checkBothModesOutput(t, source+`
var typed:=TBase(obj);
Print(typed.fLAg); Print(TDerived(obj).Flag);`, "1212")
	})
}
