package dwscript

import (
	"fmt"
	"testing"
)

func TestClassVariableWrites(t *testing.T) {
	check := func(name, source, want string) {
		t.Run(name, func(t *testing.T) {
			engine, err := New()
			if err != nil {
				t.Fatal(err)
			}
			if got := runExceptionScript(t, engine, source); got != want {
				t.Errorf("output %q, want %q", got, want)
			}
		})
	}

	for _, method := range []struct{ kind, call, directive, routine string }{
		{"class", "T.Number", "", ""},
		{"class", "T.GetNumber()", " static;", " in T.GetNumber"},
		{"record", "T.Number", "", ""},
		{"record", "T.GetNumber()", " static;", ""},
	} {
		for _, tc := range []struct{ name, body, want string }{
			{"success", "Result := 7", "7:1"},
			{"raise", "raise original", "1:same stop:1"},
			{"division", "Result := 1 div zero", "1:Division by zero" + method.routine + " [line: 9, column: 20]:1"},
		} {
			source := fmt.Sprintf(`
					var zero := 0;
					var original := Exception.Create('stop');
					type T = %s
						class var Counter: Integer;
						class function GetNumber: Integer;%s
						begin
							counter := 1;
							%s;
						end;
						class property Number: Integer read GetNumber;
					end;
					try
						Print(%s);
					except
						on E: Exception do begin
							Print(T.Counter); Print(':');
							if E = original then Print('same ');
							Print(E.Message);
						end;
					end;
					Print(':'); Print(T.Counter);
				`, method.kind, method.directive, tc.body, method.call)
			check(method.kind+"/"+method.call+"/"+tc.name, source, tc.want)
		}
	}

	for _, kind := range []string{"class", "record"} {
		check(kind+"/dynamic array", `
			type T = `+kind+`
				class var A: array of Integer;
				class function Get: Integer;
				begin
					A := [1, 2];
					A := nil;
					A.Add(3);
					Result := A.Length;
				end;
				class property X: Integer read Get;
			end;
			Print(T.X); Print(T.A[0]);
		`, "13")

		check(kind+"/associative array", `
			type T = `+kind+`
				class var A: array[String] of Integer;
				class function Get: Integer;
				begin
					A['old'] := 1;
					A := nil;
					A['new'] := 3;
					Result := A.Length;
				end;
				class property X: Integer read Get;
			end;
			Print(T.X); Print(T.A['new']);
		`, "13")

		check(kind+"/object self assignment", `
			type TBox = class
				Value: Integer;
				destructor Destroy; override; begin Print('D'); end;
			end;
			type T = `+kind+`
				class var A: TBox;
				class function Get: Integer;
				begin
					A := TBox.Create;
					A.Value := 42;
					A := A;
					Print('A');
					Result := A.Value;
				end;
				class property X: Integer read Get;
			end;
			Print(T.X);
		`, "A42D") // Self-assignment keeps A alive until the static slot is released.

		check(kind+"/method pointer", `
			type Fn = function: Integer of object;
			type TBox = class
				function ReadValue: Integer; begin Result := 42; end;
				destructor Destroy; override; begin Print('D'); end;
			end;
			type T = `+kind+`
				class var A: Fn;
				class function Get: Integer;
				begin
					var box := TBox.Create;
					A := @box.ReadValue;
					box := nil;
					Result := A();
				end;
				class property X: Integer read Get;
			end;
			Print(T.X);
		`, "42D") // The static callback owns its receiver until teardown.

		check(kind+"/for in", `
			type T = `+kind+`
				class var A: Integer;
				class function Get: Integer;
				begin
					A := 1;
					for A in [2,3,4] do Print(A);
					Result := A;
				end;
				class property X: Integer read Get;
			end;
			Print(T.X); Print(T.A);
		`, "23444")

		check(kind+"/setter parameter", `
			type T = `+kind+`
				class var Counter: Integer;
				class procedure WriteNumber(Counter: Integer);
				begin
					T.Counter := Counter + 1;
				end;
				class property Number: Integer write WriteNumber;
			end;
			T.Number := 3;
			Print(T.Counter);
		`, "4")

		check(kind+"/expression setter", `
			type T = `+kind+`
				class var Counter: Integer;
				class property Number: Integer write (T.Counter := Value + 1);
			end;
			T.Number := 3;
			Print(T.Counter);
		`, "4")

		check(kind+"/nested", `
			type T = `+kind+`
				class var Counter: Integer;
				class function Inner: Integer;
				begin
					Counter := Counter + 1;
					Result := Counter;
				end;
				class function Outer: Integer;
				begin
					Counter := 1;
					Result := T.Inner();
					Print(Counter);
				end;
				class property Number: Integer read Outer;
			end;
			Print(T.Number); Print(T.Counter);
		`, "222")
	}

	check("record variable shadows type name", `
		type T = record
			class var T: Integer;
			class function Get: Integer;
			begin
				T := 4;
				Result := T;
			end;
			class property X: Integer read Get;
		end;
		Print(T.X); Print(T.T);
	`, "44")

	check("record instance", `
		type T = record
			class var Counter: Integer;
			Field: Integer;
			function GetNumber: Integer;
			begin
				Field := 7;
				Counter := 1;
				T.Counter := Counter + 1;
				var zero := 0;
				Result := 1 div zero;
			end;
			property Number: Integer read GetNumber;
		end;
		var r: T;
		try Print(r.Number);
		except on E: Exception do begin Print(r.Field); Print(T.Counter); end; end;
	`, "72")

	check("inherited expression", `
		type TBase = class
			class var Counter: Integer;
			class property Number: Integer read (Counter+1) write (Counter := Value);
			class property Receiver: String read (Self.ClassName);
		end;
		type TChild = class(TBase)
			class var Counter: Integer := 12;
		end;
		TChild.Number := 4;
		Print(TChild.Number); Print(TBase.Counter); Print(TChild.Counter); Print(TChild.Receiver);
	`, "5412TChild")

	check("inherited", `
		type TBase = class
			class var Counter: Integer;
			class function GetNumber: Integer;
			begin
				Counter := 4;
				Result := TBase.Counter;
			end;
			class property Number: Integer read GetNumber;
		end;
		type T = class(TBase)
			class var Counter: Integer := 9;
		end;
		Print(T.Number); Print(TBase.Counter); Print(T.Counter);
	`, "449")

	check("class accessor scope", `
		var Outside := 100;
		type TBase = class
			const K = 5;
			class var Counter: Integer;
			class function Next: Integer; begin Counter += 1; Result := Counter; end;
			class function GetNumber: Integer; virtual;
			begin
				Counter := Outside + K;
				Result := Next + Next();
			end;
			class function GetName: String; begin Result := Self.ClassName; end;
			class property Number: Integer read GetNumber;
			class property Name: String read GetName;
		end;
		type TChild = class(TBase)
			class var K: Integer := 7;
			class function GetNumber: Integer; override;
			begin
				Result := inherited GetNumber + K;
			end;
			class property ChildNumber: Integer read GetNumber;
		end;
		type TCaller = class
			class function Run: String;
			begin
				var Outside := 1;
				Result := TChild.Name + ':' + IntToStr(TBase.Number) + ':' + IntToStr(TChild.Number)
					+ ':' + IntToStr(TChild.ChildNumber) + ':' + IntToStr(Outside);
			end;
		end;
		Print(TCaller.Run); Print(':'); Print(TBase.Counter);
	`, "TChild:213:220:220:1:107")

	check("static class accessor receiver", `
		type TBase = class
			class var Counter: Integer;
			class function GetName: String; static; begin Counter += 1; Result := ClassName; end;
			class property Name: String read GetName;
		end;
		type TChild = class(TBase)
			class var Counter: Integer;
		end;
		Print(TChild.Name); Print(TBase.Counter); Print(TChild.Counter);
	`, "TBase10")

	check("record field shadowed by parameter and local", `
		type T = record
			A, B: Integer;
			procedure Write(A: Integer);
			begin
				Self.A := A * 2;
				Self.B := 1;
				var B := 9;
				A := B;
			end;
		end;
		var r: T;
		r.Write(4);
		Print(r.A); Print(r.B);
	`, "81")

	check("record field as for-in variable", `
		type T = record
			Field: Integer;
			procedure Walk;
			begin
				for Field in [2, 3] do begin Print(Self.Field); Self.Field := 7; Print(Field); end;
			end;
		end;
		var r: T;
		r.Walk;
		Print(r.Field);
	`, "27377")
}
