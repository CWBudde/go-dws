package frontend

import "testing"

func TestStaticImplicitPropertyStop(t *testing.T) {
	const (
		write = "Syntax Error: Object reference needed to read/write an object field [line: 8, column: 2]"
		read  = "Syntax Error: Object reference needed to read/write an object field [line: 8, column: 10]"
		tail  = "Compile Error: tail [line: 10, column: 3]"
	)
	for _, tc := range []struct {
		name, directive, body string
		want                  []string
	}{
		{"static write", "static;", "Prop:=2;", []string{write}},
		{"static read", "static;", "PrintLn(Prop);", []string{read}},
		{"field write", "static;", "Field:=1;", []string{write, tail}},
		{"field read", "static;", "PrintLn(Field);", []string{read, tail}},
		{"class write", "", "Prop:=2;", []string{write, tail}},
		{"class read", "", "PrintLn(Prop);", []string{read, tail}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assertDiagnostics(t, `type T = class
 Field: Integer;
 property Prop: Integer read Field write Field;
 class procedure Test; `+tc.directive+`
end;
class procedure T.Test;
begin
 `+tc.body+`
end;
{$FATAL 'tail'}`, "", tc.want)
		})
	}
}
