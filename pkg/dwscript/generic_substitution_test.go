package dwscript

import "testing"

func TestGenericSubstitution(t *testing.T) {
	const fields = `
		type TData = class
			T: Integer;
			Integer: Integer;
		end;
		var data := new TData;
		data.T := 7;
		data.Integer := 12;
	`
	for _, tc := range []struct{ name, script, want string }{
		{"qualified field", fields + `
			type TBox<T> = class
				function Get(o: TData): T;
				begin Result := o.T; end;
			end;
			var box := new TBox<Integer>;
			PrintLn(box.Get(data));`, "7\n"},
		{"out of line and case insensitive", fields + `
			type TBox<T> = class function Get(o: TData): t; end;
			function TBox<T>.Get(o: TData): t;
			begin Result := o.t; end;
			var box := new TBox<Integer>;
			PrintLn(box.Get(data));`, "7\n"},
		{"method and field", `
			type TBox<T,U> = class
				T: U;
				function U: T;
			end;
			function TBox<T,U>.U: T;
			begin Result := t; end;
			var box := new TBox<Integer,Integer>;
			box.T := 7;
			PrintLn(box.u());`, "7\n"},
		{"routine result and parameter", `
			type TBox<Result,T> = class
				function Pick(t: Result): T;
				begin Result := T; end;
			end;
			var box := new TBox<Integer,Integer>;
			PrintLn(box.Pick(7));`, "7\n"},
		{"loop initializer uses outer type", `
			type TBox<T> = class
				procedure Show;
				begin
					for var t := Default(T) to 1 do PrintLn(T);
					for var t in [Default(T), 2] do PrintLn(T);
				end;
			end;
			var box := new TBox<Integer>;
			box.Show;`, "0\n1\n0\n2\n"},
		{"nested local and type references", `
			type TBox<T> = class
				procedure Show;
				begin
					begin
						var t := 7;
						PrintLn(T);
					end;
					PrintLn(Default(t));
					PrintLn(T(42));
				end;
			end;
			var box := new TBox<Integer>;
			box.Show;`, "7\n0\n42\n"},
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
