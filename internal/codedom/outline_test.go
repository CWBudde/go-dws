package codedom

import "testing"

func TestOutlineLayouts(t *testing.T) {
	const verbose = "Main\n   Call\n      Reference\n         Token name <<f>>\n      Parameters\n         Token (\n         Token Integer Literal <<1>>\n         Token )\n"
	const compact = "Main,1Call,2Reference,3Token name <<f>>,2Parameters,3Token (,3Token Integer Literal <<1>>,3Token )"
	tree := Parse("f(1)")
	for i := 0; i < 2; i++ {
		if got := tree.Verbose(); got != verbose {
			t.Errorf("verbose\n%s\nwant\n%s", got, verbose)
		}
		if got := tree.Compact(); got != compact {
			t.Errorf("compact %q, want %q", got, compact)
		}
	}
}

func TestOutlineStatements(t *testing.T) {
	for _, tc := range []struct{ name, code, want string }{
		{"empty", "", "Main"},
		{"multi line snippet", "/* a\r\n   b */", "Main,1Comment,2Token comment <</* a,1b */>> [LF]"},
		{"multiple units", "uses X.Y, Z;", "Main,1StatementList,2Uses,3Token uses,3Reference,4Token name <<X>>,4Token .,4Token name <<Y>>,3Token ,,3Reference,4Token name <<Z>>,2Token ;"},
		{"conditional value", "x := if ok then new T else nil", "Main,1Assignment,2Reference,3Token name <<x>>,2Token :=,2IfThenElseExpr,3Token if,3Reference,4Token name <<ok>>,3Token then,3New,4Token new,4Reference,5Token name <<T>>,3Token else,3Token nil"},
		{"dangling else", "if a then if b then c else d", "Main,1IfThenElseStmt,2Token if,2Reference,3Token name <<a>>,2Token then,2IfThenElseStmt,3Token if,3Reference,4Token name <<b>>,3Token then,3Reference,4Token name <<c>>,3Token else,3Reference,4Token name <<d>>"},
		{"loop step", "for var i := 3 downto 1 step 2 do f(i)", "Main,1ForLoop,2Token for,2Token var,2Token name <<i>>,2Token :=,2Token Integer Literal <<3>>,2Token downto,2Token Integer Literal <<1>>,2ForLoopStep,3Token name <<step>>,3Token Integer Literal <<2>>,2Token do,2Call,3Reference,4Token name <<f>>,3Parameters,4Token (,4Reference,5Token name <<i>>,4Token )"},
		{"nested calls", "a.b()(c)[2].d()", "Main,1Field,2Index,3Call,4Call,5Reference,6Token name <<a>>,6Token .,6Token name <<b>>,5Parameters,6Token (,6Token ),4Parameters,5Token (,5Reference,6Token name <<c>>,5Token ),3Indexes,4Token [,4Token Integer Literal <<2>>,4Token ],2Token .,2Call,3Reference,4Token name <<d>>,3Parameters,4Token (,4Token )"},
		{"word case", "IF TRUE THEN &begin()", "Main,1IfThenElseStmt,2Token if <<IF>>,2Token True <<TRUE>>,2Token then <<THEN>>,2Call,3Reference,4Token name <<&begin>>,3Parameters,4Token (,4Token )"},
		{"literal boundary", "f(#9'π'#10, 'a''b')", "Main,1Call,2Reference,3Token name <<f>>,2Parameters,3Token (,3LiteralStr,4Token UnicodeString Literal <<#9>>,4Token UnicodeString Literal <<'π'>>,4Token UnicodeString Literal <<#10>>,3Token ,,3Token UnicodeString Literal <<'a''b'>>,3Token )"},
		{"grouped", "(x + y) * z", "Main,1BinaryOperator,2Parenthesis,3Token (,3Tuple,4BinaryOperator,5Reference,6Token name <<x>>,5Token +,5Reference,6Token name <<y>>,3Token ),2Token *,2Reference,3Token name <<z>>"},
		{"comment", "// header\r\n\r\na; // after", "Main,1Comment,2Token comment <<// header>> [LF],1StatementList,2Reference,3Token name <<a>> [PL],2Token ;,3Comment,4Token comment <<// after>> [LF]"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tree := Parse(tc.code)
			if len(tree.messages) > 0 {
				t.Errorf("unexpected parser messages: %v", tree.messages)
			}
			if got := tree.Compact(); got != tc.want {
				t.Errorf("got %s\nwant %s", got, tc.want)
			}
		})
	}
}

func TestDeclarationBoundaries(t *testing.T) {
	for _, tc := range []struct{ name, code, want string }{
		{"local declarations",
			"procedure P; var x, y: Integer; begin end;",
			"Main,1StatementList,2FunctionImpl,3FunctionDecl,4Token procedure,4Reference,5Token name <<P>>,3Token ;,3VarSection,4Token var,4VarSection,5VarDeclaration,6NameList,7Token name <<x>>,7Token ,,7Token name <<y>>,6Token :,6Reference,7Token name <<Integer>>,5Token ;,3FunctionBlock,4Token begin,4Token end,2Token ;"},
		{"separate block",
			"procedure P; forward; begin end;",
			"Main,1StatementList,2FunctionDecl,3Token procedure,3Reference,4Token name <<P>>,3FunctionQualifier,4Token ;,4Token forward,2Token ;,2BeginEnd,3Token begin,3Token end,2Token ;"},
		{"visibility",
			"type T = class(P) private public X: Integer; end;",
			"Main,1StatementList,2TypeInline,3Token type,3TypeDecl,4Reference,5Token name <<T>>,4Token =,4ClassDecl,5ClassFwd,6Token class,5Node,6ClassInh,7Token (,7Reference,8Token name <<P>>,7Token ),6ClassBody,7TypeVisibilitySection,8Token private,7TypeVisibilitySection,8Token public,8TypeInnerDecl,9FieldDeclaration,10NameList,11Token name <<X>>,10Token :,10Reference,11Token name <<Integer>>,9Token ;,7Token end,2Token ;"},
		{"method first",
			"type T = class procedure P; end;",
			"Main,1StatementList,2TypeInline,3Token type,3TypeDecl,4Reference,5Token name <<T>>,4Token =,4ClassDecl,5ClassFwd,6Token class,5ClassBody,6TypeInnerDecl,7FunctionDecl,8Token procedure,8Reference,9Token name <<P>>,7Token ;,6Token end,2Token ;"},
		{"inferred field",
			"type T = class F := 1 end;",
			"Main,1StatementList,2TypeInline,3Token type,3TypeDecl,4Reference,5Token name <<T>>,4Token =,4ClassDecl,5ClassFwd,6Token class,5ClassBody,6TypeInnerDecl,7VarDeclaration,8Token name <<F>>,8Token :=,8Token Integer Literal <<1>>,6Token end,2Token ;"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tree := Parse(tc.code)
			if got := tree.Compact(); got != tc.want {
				t.Errorf("got %s\nwant %s", got, tc.want)
			}
		})
	}
}

func TestOutlineTokenOrder(t *testing.T) {
	for _, code := range []string{
		"a := x\n // item\n not in y",
		"f(1, g[2], a.b, 4..6);",
		"if a then b else begin f(); g() end",
		"try // head\n f(); except g(); else h(); finally Clean() end;",
		"for i in items do begin if a then break else continue end;",
		"case a of 1, 2: exit; else raise E; end",
		"{$IFNDEF X}\nX(1);\n{$ELSE}\nX(-1);\n{$ENDIF}",
		"unit X; interface type A=class; B=class; implementation // local\nvar C: Integer; end.",
		"type T = class (P, I) private F: Integer; readonly; public property X[Idx: Integer]: Integer read F; default; end;",
		"const T: record X,Y: Integer end = (X:1; Y:2);",
		"type T = record procedure P; begin end; end; procedure F(const x: Integer; var y: String); begin end;",
		"type T = class property X[i: ; end;",
	} {
		tree := Parse(code)
		want := parseSource(code).parts
		count := 0
		var check func(*node)
		check = func(n *node) {
			if p := n.token; p != nil {
				if count >= len(want) || *p != want[count] {
					t.Fatalf("%q: token %d out of order or missing, got %q\n%s", code, count, p.text, tree.Verbose())
				}
				count++
			}
			for _, child := range n.children {
				check(child)
			}
		}
		check(tree.root)
		if count != len(want) {
			t.Errorf("%q: %d tokens, want %d", code, count, len(want))
		}
	}
}

func TestOutlineAsm(t *testing.T) {
	const code = "{$ifdef JS_CODEGEN}\nasm f('end') { end }\nend;\n{$endif}\nAfterBlock()"
	const want = "Main,1Switch,2Token switch <<{$ifdef>>,2Token name <<JS_CODEGEN>>,2Token } [LF]," +
		"1StatementList,2AsmBlock,3Token asm,3Token name <<f>>,3Token (,3Token UnicodeString Literal <<'end'>>,3Token )," +
		"4Comment,5Token comment <<{ end }>> [LF],3Token end,2Token ; [LF]," +
		"2Switch,3Token switch <<{$endif>>,3Token } [LF],2Call,3Reference,4Token name <<AfterBlock>>,3Parameters,4Token (,4Token )"
	if got := Parse(code).Compact(); got != want {
		t.Errorf("got %s\nwant %s", got, want)
	}
	if got := Parse("asm // end").ErrorsOnly(); got == "" {
		t.Fatal("unterminated asm passed without a message")
	}
}
