package frontend

import (
	"testing"

	"github.com/cwbudde/go-dws/internal/semantic"
	"github.com/cwbudde/go-dws/pkg/ast"
)

func TestHelperReceiverMetadata(t *testing.T) {
	compiled := Compile(`type LabelText = String;
var n: LabelText;
var s := n.ToUpper;
var t := n.ToUpper();`, "", semantic.HintsLevelDisabled)
	if compiled.HasFatalDiagnostics() {
		t.Fatal(compiled.DiagnosticStrings())
	}
	bare := compiled.Program.Statements[2].(*ast.VarDeclStatement).Value.(*ast.MemberAccessExpression)
	call := compiled.Program.Statements[3].(*ast.VarDeclStatement).Value.(*ast.MethodCallExpression)
	for _, member := range []*ast.Identifier{bare.Member, call.Method} {
		receiver := compiled.SemanticInfo.HelperReceiver(member)
		if receiver == nil || receiver.String() != "LabelText" {
			t.Errorf("line %d: helper receiver = %v, want LabelText", member.Pos().Line, receiver)
		}
		if annotation := compiled.SemanticInfo.GetType(member); annotation != nil {
			t.Errorf("line %d: unexpected type annotation %q", member.Pos().Line, annotation.Name)
		}
	}
}

func TestMetaclassHelperRejectsInstanceMethod(t *testing.T) {
	assertDiagnostics(t, `type T = class end;
type M = class of T;
type H = helper for M
   function Echo(v: Integer): Integer; begin Result := v; end;
end;
type BaseHelper = helper for T
   class function Echo(v: Integer): Integer; begin Result := -v; end;
end;
var meta: M := T;
PrintLn(meta.Echo(2));`, "metaclass_helper.pas", []string{
		"Syntax Error: Class method or constructor expected [line: 10, column: 14]",
	})
}
