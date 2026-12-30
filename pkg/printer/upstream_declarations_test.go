package printer_test

import "testing"

func TestUpstreamDeclarations(t *testing.T) {
	checkUpstreamCases(t, []formatCase{
		{"UsesClause/one", "// hello\nuses FooBar;", "// hello\nuses FooBar;\n"},
		{"UsesClause/split", "// hello\n\nuses\nFooBar;", "// hello\n\nuses\n\tFooBar;\n"},
		{"SimpleClass", "type TMy=class end;type TMyClass=class of TMy;", "type\n\tTMy = class\n\tend;\n\ntype\n\tTMyClass = class of TMy;\n"},
		{"attribute", "type [Flag('X')] T=class(TObject)private x:Integer; public procedure Foo; virtual;property Value:Integer read x;end;",
			"type\n\t[Flag('X')]\n\tT = class (TObject)\n\t\tprivate\n\t\t\tx : Integer;\n\n\t\tpublic\n\t\t\tprocedure Foo; virtual;\n\n\t\t\tproperty Value : Integer read x;\n\tend;\n\n"},
		{"record", "type T=record A,B:Integer;private C:String;public function F:integer;end;",
			"type\n\tT = record\n\t\tA, B : Integer;\n\n\t\tprivate\n\t\t\tC : String;\n\n\t\tpublic\n\t\t\tfunction F : integer;\n\tend;\n\n"},
		{"interface", "type X=interface function F(a,b:Integer):String; end;",
			"type\n\tX = interface\n\t\tfunction F(a, b : Integer) : String;\n\tend;\n\n"},
		{"types", "type TInt=Integer;TArr=array of TInt; TPair=record A:TArr;end;var x:TPair;",
			"type\n\tTInt = Integer;\n\tTArr = array of TInt;\n\tTPair = record\n\t\tA : TArr;\n\tend;\n\nvar x : TPair;\n"},
		{"forward", "type TA=class; TB=class(TA) end;", "type\n\tTA = class;\n\tTB = class (TA)\n\tend;\n\n"},
		{"routine locals", "procedure Outer;var x: Integer;begin if a then x:=1 else x:=2; end;",
			"procedure Outer;\nvar x : Integer;\nbegin\n\tif a then\n\t\tx := 1\n\telse x := 2;\nend;\n\n"},
		// FuncCalls repeats the first SimpleFuncs input and expectation.
		{"SimpleFuncs/hello", "procedure Hello;begin i:=1 end;", "procedure Hello;\nbegin\n\ti := 1\nend;\n\n"},
		{"SimpleFuncs/boolean", "procedure PrintBool(v:Variant);begin PrintLn(if v then'True' else'False');end;",
			"procedure PrintBool(v : Variant);\nbegin\n\tPrintLn(if v then 'True' else 'False');\nend;\n\n"},
		{"default property", "type T=class F:Integer;property Data[i:Integer]:Integer read F;default;end;",
			"type\n\tT = class\n\t\tF : Integer;\n\n\t\tproperty Data[i : Integer] : Integer read F; default;\n\tend;\n\n"},
		{"shared type name", "type TFlags=set of (Foo,Bar); var f:TFlags;", "type\n\tTFlags = set of (Foo, Bar);\nvar f : TFlags;\n"},
		{"helper target", "type U = helper for array of Integer function F:Integer; end;",
			"type\n\tU = helper for array of Integer\n\t\tfunction F : Integer;\n\tend;\n\n"},
		{"nested type", "type T=class public type N=class x:Integer;end;function Bar:Integer;end;",
			"type\n\tT = class\n\t\tpublic\n\t\t\ttype\n\t\t\t\tN = class\n\t\t\t\t\tx : Integer;\n\t\t\t\tend;\n\n\t\t\tfunction Bar : Integer;\n\tend;\n\n"},
		{"unit sections", "unit A;interface uses X;procedure F;implementation procedure F;begin end;initialization F;finalization F;end.",
			"unit A;\n\ninterface\n\nuses X;\n\nprocedure F;\n\nimplementation\n\nprocedure F;\nbegin\nend;\n\ninitialization\n\tF;\n\nfinalization\n\tF;\nend.\n"},
	})
}

func TestUpstreamCallingConventions(t *testing.T) {
	checkUpstreamCases(t, []formatCase{
		{"method", "type T=class procedure P(x:Integer);stdcall;procedure Y(x:Integer);end;",
			"type\n\tT = class\n\t\tprocedure P(x : Integer); stdcall;\n\t\tprocedure Y(x : Integer);\n\tend;\n\n"},
		{"after modifier", "type T=class procedure P;virtual;StdCall;procedure Q;end;",
			"type\n\tT = class\n\t\tprocedure P; virtual; StdCall;\n\t\tprocedure Q;\n\tend;\n\n"},
		{"contextual name", "type T=class F:Integer;stdcall:Integer;procedure Q;end;",
			"type\n\tT = class\n\t\tF : Integer;\n\t\tstdcall : Integer;\n\n\t\tprocedure Q;\n\tend;\n\n"},
	})
	for _, name := range []string{"register", "pascal", "cdecl", "safecall", "stdcall", "fastcall", "reference"} {
		checkUpstreamCases(t, []formatCase{{name, "procedure P;" + name + ";begin end;",
			"procedure P; " + name + ";\nbegin\nend;\n\n"}})
	}
}
