package dwscript

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
)

func TestEngine_MethodVarStorage(t *testing.T) {
	const methods = interfaceFixture + `
		type TOps = class
		  procedure Clear(var x: IInterface); begin x := nil end;
		  procedure Fill(var x: IInterface); begin x := Make() end;
		  procedure ForwardFill(var x: IInterface); begin Fill(x) end;
		  procedure Trade(var x, y: IInterface); begin Swap(x, y) end;
		end;
		var o := new TOps;
	`
	// Bare variables rely on the evaluator to transfer ownership. Live
	// aggregate setters already do that work, even under a method wrapper.
	for _, slot := range []struct{ name, setup, expr string }{
		{"variable", "var v: IInterface;", "v"},
		{"element", "var a: array of IInterface; a.SetLength(1);", "a[0]"},
		{"field", "type TH = class item: IInterface; end; var h := new TH;", "h.item"},
		{"record", "type TR = record item: IInterface; end; var r: TR;", "r.item"},
		{"class variable", "type TH = class class var item: IInterface; end;", "TH.item"},
		{"map", "var m: array[String] of IInterface;", "m['k']"},
	} {
		for _, action := range []struct{ name, body string }{
			{"clear", "var keep := Make(); %[1]s := keep; o.Clear(%[1]s); PrintLn('held'); keep := nil;"},
			{"fill", "o.Fill(%[1]s); PrintLn('held'); %[1]s := nil;"},
			{"forward", "o.ForwardFill(%[1]s); PrintLn('held'); %[1]s := nil;"},
			{"swap", "var keep := Make(); o.Trade(%[1]s, keep); PrintLn('held'); %[1]s := nil;"},
		} {
			t.Run(slot.name+"/"+action.name, func(t *testing.T) {
				body := fmt.Sprintf(action.body, slot.expr)
				source := methods + slot.setup + "\n" + body + " PrintLn('after');"
				checkBindingLifetime(t, source, "held\ndrop\nafter\n")
			})
		}
	}
}

func TestEngine_MethodVarInherited(t *testing.T) {
	const base = interfaceFixture + `
		type TBase = class
		  procedure Fill(var dest: IInterface); virtual;
		  begin dest := Make() end;
		end;
	`
	const run = `
		var o := new TChild;
		var a: array of IInterface;
		a.SetLength(1);
		o.Fill(a[0]);
		PrintLn('held');
		a[0] := nil;
		PrintLn('after');
	`
	const want = "held\ndrop\nafter\n"
	for _, tc := range []struct{ name, body string }{
		{"bare", "inherited"},
		{"explicit", "inherited Fill(slot)"},
		{"nested", "if True then begin var other: IInterface; other := slot; inherited end"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// The ancestor uses a different parameter name. Forward the
			// current invocation's slot even inside a nested block.
			source := base + `
				type TChild = class(TBase)
				  procedure Fill(var slot: IInterface); override;
				  begin ` + tc.body + ` end;
				end;
			` + run
			checkBindingLifetime(t, source, want)
		})
	}
	t.Run("overloads", func(t *testing.T) {
		checkBindingLifetime(t, interfaceFixture+`
			type TBase = class
			  procedure Fill; overload; virtual; begin PrintLn('wrong') end;
			  procedure Fill(var dest: IInterface); overload; virtual; begin dest := Make() end;
			end;
			type TChild = class(TBase)
			  procedure Fill(var slot: IInterface); override; begin inherited end;
			end;
		`+run, want)
	})
	t.Run("integer", func(t *testing.T) {
		checkBindingLifetime(t, `
			type TBase = class
			  procedure Update(var dest: Integer); virtual; begin dest += 1 end;
			end;
			type TMiddle = class(TBase)
			  procedure Update(var n: Integer); override; begin n *= 2; inherited end;
			end;
			type TChild = class(TMiddle)
			  procedure Update(var x: Integer); override; begin x += 2; inherited end;
			end;
			var o := new TChild;
			var n := 1;
			o.Update(n);
			PrintLn(n);
		`, "7\n")
	})
	t.Run("handler scope", func(t *testing.T) {
		checkBindingLifetime(t, base+`
			type TChild = class(TBase)
			  procedure Fill(var slot: IInterface); override;
			  begin
			    try raise Exception.Create('test')
			    except on slot: Exception do inherited end
			  end;
			end;
		`+run, want)
	})
	t.Run("class method", func(t *testing.T) {
		checkBindingLifetime(t, `
			type TBase = class
			  class procedure Update(var dest: Integer); virtual; begin dest := 2 end;
			end;
			type TChild = class(TBase)
			  class procedure Update(var n: Integer); override; begin inherited end;
			end;
			var n := 1;
			TChild.Update(n);
			PrintLn(n);
		`, "2\n")
	})
	t.Run("same arity", func(t *testing.T) {
		checkBindingLifetime(t, `
			type TBase = class
			  procedure Update(var n: Integer); overload; virtual; begin n := 2 end;
			  procedure Update(var s: String); overload; virtual; begin s := 'ok' end;
			end;
			type TChild = class(TBase)
			  procedure Update(var x: Integer); override; begin inherited end;
			  procedure Update(var x: String); override; begin inherited end;
			end;
			var n := 1; var s := 'start'; var o := new TChild;
			o.Update(n); o.Update(s); PrintLn(n); PrintLn(s);
		`, "2\nok\n")
	})
	t.Run("evaluate once", func(t *testing.T) {
		checkBindingLifetime(t, `
			type TBase = class
			  procedure Update(var n: Integer; value: Integer = 9); virtual; begin n := value end;
			end;
			type TChild = class(TBase)
			  procedure Update(var x: Integer; num: Integer = 5); override; begin num += 1; inherited end;
			end;
			var a := [0, 0]; var calls := 0;
			function Index: Integer; begin Inc(calls); Result := 1 end;
			var o := new TChild;
			o.Update(a[Index()]); PrintLn(calls); PrintLn(a[1]);
		`, "1\n6\n")
	})
}

func TestEngine_MethodVarInheritedDefaults(t *testing.T) {
	const source = `
		type TBase = class
		  procedure SetValue(var n: Integer; value: Integer = 4); virtual;
		  begin n := value end;
		end;
		type TChild = class(TBase)
		  procedure SetValue(var x: Integer; num: Integer%s); override;
		  begin PrintLn('child'); inherited end;
		end;
		var i := 1; var o: %s := new TChild;
		o.SetValue(i); PrintLn(i);
	`
	t.Run("omitted", func(t *testing.T) {
		checkBindingLifetime(t, fmt.Sprintf(source, "", "TBase"), "child\n4\n")
	})
	t.Run("derived", func(t *testing.T) {
		checkBindingLifetime(t, fmt.Sprintf(source, " = 9", "TChild"), "child\n9\n")
	})
	t.Run("static default", func(t *testing.T) {
		// The declared receiver chooses the default, even on an
		// explicitly typed variable assigned after declaration.
		viaBase := fmt.Sprintf(source, " = 9", "TBase")
		checkBindingLifetime(t, viaBase, "child\n4\n")
		checkBindingLifetime(t, strings.Replace(viaBase, "TBase := new", "TBase; o := new", 1), "child\n4\n")
		checkBindingLifetime(t, strings.Replace(viaBase, "o.SetValue", "(o).SetValue", 1), "child\n4\n")
	})
	t.Run("base parameter", func(t *testing.T) {
		viaChild := fmt.Sprintf(source, " = 9", "TChild")
		viaParam := strings.Replace(viaChild, "o.SetValue(i);", `
			procedure Invoke(o: TBase); begin o.SetValue(i) end; Invoke(o);`, 1)
		checkBindingLifetime(t, viaParam, "child\n4\n")
	})
	t.Run("result", func(t *testing.T) {
		viaChild := fmt.Sprintf(source, " = 9", "TChild")
		viaResult := strings.Replace(viaChild, "o.SetValue(i);", `
			function Make: TBase; begin Result := o; Result.SetValue(i) end; Make();`, 1)
		checkBindingLifetime(t, viaResult, "child\n4\n")
	})
	t.Run("hidden default", func(t *testing.T) {
		checkBindingLifetime(t, `
			type TBase = class
			  procedure Assign(var n: Integer; value: Integer = 4); virtual; begin n := value end;
			end;
			type TMiddle = class(TBase)
			  procedure Assign(var m: Integer; value: Integer); reintroduce; virtual; begin m := 100 + value end;
			end;
			type TChild = class(TMiddle)
			  procedure Assign(var x: Integer; num: Integer); override;
			  begin PrintLn('unexpected'); inherited end;
			end;
			var i := 1; var o: TBase := new TChild;
			o.Assign(i); PrintLn(i);
		`, "4\n")
	})
	t.Run("nearest override", func(t *testing.T) {
		checkBindingLifetime(t, `
			type TBase = class
			  procedure Assign(var n: Integer; value: Integer = 4); virtual; begin n := value end;
			end;
			type TMiddle = class(TBase)
			  procedure Assign(var m: Integer; value: Integer = 6); override; begin m := value end;
			end;
			type TChild = class(TMiddle)
			  procedure Assign(var x: Integer; num: Integer); override;
			  begin PrintLn('child'); inherited end;
			end;
			var i := 1; var o: TMiddle := new TChild;
			o.Assign(i); PrintLn(i);
		`, "child\n6\n")
	})
}

func TestEngine_MethodVarSelfDefaults(t *testing.T) {
	for _, style := range []struct{ kind, receiver, modifier string }{
		{"instance", "o", ""},
		{"class", "TChild", "class "},
	} {
		for _, qualifier := range []string{"", "Self.", "(Self)."} {
			t.Run(style.kind+"/call="+qualifier+"Assign", func(t *testing.T) {
				checkBindingLifetime(t, fmt.Sprintf(`
					type TBase = class
					  %[1]sprocedure Assign(var n: Integer; value: Integer = 4); virtual; begin n := value end;
					  %[1]sprocedure Invoke(var k: Integer); begin %[2]sAssign(k) end;
					end;
					type TChild = class(TBase)
					  %[1]sprocedure Assign(var x: Integer; num: Integer = 9); override;
					  begin PrintLn('child'); inherited end;
					end;
					var i := 1; var o := new TChild;
					%[3]s.Invoke(i); PrintLn(i);
				`, style.modifier, qualifier, style.receiver), "child\n4\n")
			})
		}
	}
}

func TestEngine_MethodVarVirtualSlot(t *testing.T) {
	t.Run("same arity", func(t *testing.T) {
		// The string overload occupies the same name/arity key in the
		// virtual table. It must not hide an unrelated integer override.
		checkBindingLifetime(t, `
			type TBase = class
			  procedure Assign(var n: Integer; value: Integer = 4); overload; virtual; begin n := value end;
			end;
			type TChild = class(TBase)
			  procedure Assign(var x: Integer; num: Integer); override;
			  begin PrintLn('child'); inherited end;
			  procedure Assign(var s: String; num: Integer); overload; virtual; begin s := 'string' end;
			end;
			var i := 1; var o: TBase := new TChild;
			o.Assign(i); PrintLn(i);
			o.Assign(i, 3); PrintLn(i);
		`, "child\n4\nchild\n3\n")
	})
	t.Run("reintroduced class method", func(t *testing.T) {
		checkBindingLifetime(t, `
			type TBase = class
			  class procedure Assign(var n: Integer; value: Integer = 4); virtual; begin n := value end;
			  class procedure Invoke(var k: Integer); begin Assign(k) end;
			end;
			type TMiddle = class(TBase)
			  class procedure Assign(var m: Integer; value: Integer); reintroduce; virtual; begin m := 100 + value end;
			end;
			type TChild = class(TMiddle)
			  class procedure Assign(var x: Integer; num: Integer); override;
			  begin PrintLn('unexpected'); inherited end;
			end;
			var i := 1; TChild.Invoke(i); PrintLn(i);
		`, "4\n")
	})
}

func TestEngine_MethodVarNonvirtual(t *testing.T) {
	// With type checking disabled the runtime must still reject an attempt
	// to override a nonvirtual routine before invoking the parent.
	checkInvalidMethodOverride(t, `
		type TBase = class
		  procedure Update(var n: Integer); begin PrintLn('unexpected'); n := 2 end;
		end;
		type TChild = class(TBase)
		  procedure Update(var x: Integer); override; begin inherited end;
		end;
		var i := 1; var o := new TChild; o.Update(i);
	`)
}

func TestEngine_MethodVarReintroducedDefaults(t *testing.T) {
	// A reintroduction starts a new slot. The older declaration must
	// never supply omitted arguments to an override of the new slot.
	for _, tc := range []struct{ directive, receiver string }{
		{"reintroduce;", "TChild"},
		{"reintroduce; virtual;", "TChild"},
		{"reintroduce; virtual;", "TMiddle"},
	} {
		t.Run(tc.directive+"/"+tc.receiver, func(t *testing.T) {
			checkInvalidMethodOverride(t, `
				type TBase = class
				  procedure Update(var n: Integer; value: Integer = 4); virtual; begin n := value end;
				end;
				type TMiddle = class(TBase)
				  procedure Update(var n: Integer; value: Integer); `+tc.directive+` begin n := value end;
				end;
				type TChild = class(TMiddle)
				  procedure Update(var x: Integer; num: Integer); override;
				  begin PrintLn('unexpected'); inherited end;
				end;
				var i := 1; var o: `+tc.receiver+` := new TChild; o.Update(i);
			`)
		})
	}
}

func checkInvalidMethodOverride(t *testing.T, source string) {
	t.Helper()
	var output bytes.Buffer
	engine, err := New(WithOutput(&output), WithTypeCheck(false))
	if err != nil {
		t.Fatal(err)
	}
	program, err := engine.Compile(source)
	if err != nil {
		t.Fatal(err)
	}
	_, err = engine.Run(program)
	if err == nil || (!strings.Contains(err.Error(), "Update") && !strings.Contains(err.Error(), "wrong number of arguments")) || output.Len() != 0 {
		t.Fatalf("got error %v and output %q", err, output.String())
	}
}
