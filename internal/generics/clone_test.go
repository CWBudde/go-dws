package generics

import (
	"reflect"
	"testing"

	"github.com/cwbudde/go-dws/pkg/ast"
)

func TestMonomorphize_BoundTypeParameters(t *testing.T) {
	const source = `
		type TBox<T> = class
			Value: T;
			function Pick(x: t): T;
		end;
		function TBox<T>.Pick(x: t): T;
		begin
			begin
				var t := x;
				PrintLn(T);
			end;
			Result := Default(t);
		end;
		var i := new TBox<Integer>;
		var s := new TBox<String>;`
	prog := parseProgram(t, source)
	template := findClass(prog, "TBox")
	body := findMethodImpls(prog, "TBox")[0]
	monomorphize(t, prog)
	for _, arg := range []string{"Integer", "String"} {
		name := "TBox<" + arg + ">"
		class := findClass(prog, name)
		methods := findMethodImpls(prog, name)
		if class == nil || len(methods) != 1 {
			t.Fatalf("missing specialization or method for %s", name)
		}
		fn := methods[0]
		if class.Fields[0].Type.String() != arg || fn.Parameters[0].Type.String() != arg || fn.ReturnType.String() != arg {
			t.Errorf("%s: wrong field or method type: %s, %s", name, class, fn)
		}
		stmts := fn.Body.Statements
		block := stmts[0].(*ast.BlockStatement)
		local := block.Statements[0].(*ast.VarDeclStatement)
		call := block.Statements[1].(*ast.ExpressionStatement).Expression.(*ast.CallExpression)
		if local.Names[0].Value != "t" || call.Arguments[0].String() != "T" {
			t.Errorf("%s: renamed local or reference in %s", name, block)
		}
		value := stmts[1].(*ast.AssignmentStatement).Value
		if got := value.String(); got != "Default("+arg+")" {
			t.Errorf("%s: type parameter after nested scope = %s", name, got)
		}
	}
	original := parseProgram(t, source)
	if !reflect.DeepEqual(template, findClass(original, "TBox")) || !reflect.DeepEqual(body, findMethodImpls(original, "TBox")[0]) {
		t.Error("specialization changed the original template or method body")
	}
}
