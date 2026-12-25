package dwscript

import "testing"

func TestLanguageEquality(t *testing.T) {
	for _, tc := range []struct{ name, script, want string }{
		{"boxed objects", `
type TFoo = class end;
var a := TFoo.Create;
var b := TFoo.Create;
var x: Variant := a;
var y: Variant := b;
var alias: Variant := a;
PrintLn(x = y);
PrintLn(x <> y);
PrintLn(x = alias);
PrintLn(a = x);
var items: array of Variant := [x];
PrintLn(IndexOf(items, y));
PrintLn(items.Contains(y));
PrintLn(y in items);
PrintLn(IndexOf(items, alias));
PrintLn(items.IndexOf(a));
PrintLn(alias in items);
PrintLn(items.Remove(y));
PrintLn(items.Remove(alias));`, "False\nTrue\nTrue\nTrue\n-1\nFalse\nFalse\n0\n0\nTrue\n-1\n0\n"},
		{"boxed object and scalar", `
type TFoo = class end;
var a: Variant := TFoo.Create;
var s: Variant := 'TFoo instance';
var x: Variant := 42;
PrintLn(a = s);
PrintLn(s = a);
PrintLn(a <> x);
PrintLn(x <> a);`, "False\nFalse\nTrue\nTrue\n"},
		{"mixed array and object views", interfaceComparisonDeclarations + `
var obj: TObject := TBoth.Create;
var other := TBoth.Create;
var view: ILeft := obj as ILeft;
var x: Variant := view;
var y: Variant := TBoth(obj);
var items: array of Variant := [1.5, x];
PrintLn(x = y);
PrintLn(y = view);
PrintLn(x <> other);
PrintLn(IndexOf(items, y));
PrintLn(items.IndexOf(obj));
PrintLn(y in items);
PrintLn(other in items);`, "True\nTrue\nTrue\n1\n1\nTrue\nFalse\n"},
		{"numeric search after object", `
type TFoo = class end;
var x: Variant := TFoo.Create;
var items: array of Variant := [x, 1.5];
PrintLn(IndexOf(items, 1.5));
PrintLn(items.IndexOf(1.5));
PrintLn(1.5 in items);`, "1\n1\nTrue\n"},
		{"boxed arrays", `
type TFoo = class end;
var x: array of TFoo := [TFoo.Create];
var y: array of TFoo := [TFoo.Create];
var items: array of Variant := [x];
PrintLn(IndexOf(items, y));
PrintLn(items.IndexOf(y));
PrintLn(items.Remove(y));
PrintLn(items.IndexOf(x));`, "-1\n-1\n-1\n0\n"},
		{"static arrays", `
type TArr = array [0..1] of Integer;
var x: TArr := [1,2];
var items: array of TArr;
items.Add(x);
PrintLn(IndexOf(items, x));
PrintLn(items.IndexOf(x));
PrintLn(x in items);
PrintLn(items.Remove(x));`, "0\n0\nTrue\n0\n"},
		{"nil interface", `
type IFoo = interface end;
var i: IFoo;
var v: Variant := i;
var n: Variant := nil;
var empty: Variant;
PrintLn(i = nil);
PrintLn(v = n);
PrintLn(n = empty);
PrintLn(v = empty);
PrintLn(empty = i);`, "True\nTrue\nTrue\nTrue\nTrue\n"},
		{"nil", `
type TFoo = class end;
var a := TFoo.Create;
var x: Variant := nil;
var items: array of TFoo := [a, nil];
PrintLn(x = nil);
PrintLn(x <> a);
PrintLn(IndexOf(items, nil));
PrintLn(items.IndexOf(nil));
PrintLn(Contains(items, x));
PrintLn(x in items);`, "True\nTrue\n1\n1\nTrue\nTrue\n"},
		{"enum", `
type TColor = (Red, Blue);
var items: array of TColor := [Red, Blue];
PrintLn(IndexOf(items, Blue));
PrintLn(items.IndexOf(Blue));
PrintLn(Contains(items, Blue));
PrintLn(items.Contains(Blue));
PrintLn(Blue in items);
var v: Variant := Blue;
PrintLn(v = 1);
PrintLn(1 = v);`, "1\n1\nTrue\nTrue\nTrue\nTrue\nTrue\n"},
		{"distinct enum types", `
type TColor = (Red, Blue);
type TSize = (Small, Large);
var x: Variant := Blue;
var y: Variant := Large;
var items: array of Variant := [x];
PrintLn(x = y);
PrintLn(x <> y);
PrintLn(IndexOf(items, y));
PrintLn(items.IndexOf(y));
PrintLn(y in items);
PrintLn(items.Remove(y));
PrintLn(items.IndexOf(Blue));`, "False\nTrue\n-1\n-1\nFalse\n-1\n0\n"},
		{"mixed numbers", `
var items: array of Float := [1.5, 2.0];
PrintLn(IndexOf(items, 2));
PrintLn(items.IndexOf(2));
PrintLn(Contains(items, 1));
PrintLn(2 in items);`, "1\n1\nFalse\nTrue\n"},
		{"variant conversions", `
var v: Variant := 1;
var empty: Variant;
var explicitNull: Variant := Null;
PrintLn(v = '01');
PrintLn(v = 1.0);
var items: array of Variant := [v];
PrintLn(IndexOf(items, '01'));
PrintLn(items.IndexOf('01'));
PrintLn('01' in items);
PrintLn(items.Remove('01'));
PrintLn(empty = 0);
PrintLn(explicitNull = 0);`, "True\nTrue\n0\n0\nTrue\n0\nTrue\nFalse\n"},
		{"operator overload", `
function AlwaysEqual(a,b: Integer): Boolean;
begin Result := True end;
operator == (Integer, Integer): Boolean uses AlwaysEqual;
PrintLn(1 == 2);`, "True\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, err := New(WithOutput(nil))
			if err != nil {
				t.Fatal(err)
			}
			result, err := e.Eval(tc.script)
			if err != nil {
				t.Fatal(err)
			}
			if result.Output != tc.want {
				t.Fatalf("output = %q, want %q", result.Output, tc.want)
			}
		})
	}
}
