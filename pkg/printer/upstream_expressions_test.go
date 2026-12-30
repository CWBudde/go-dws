package printer_test

import (
	"strings"
	"testing"
)

func TestUpstreamExpressions(t *testing.T) {
	checkUpstreamCases(t, []formatCase{
		{"SimpleNewLines/tabs", "\t\tvar\ti:=1;i:=i   +   1   ;    \n", "var i := 1;\ni := i + 1;\n"},
		{"SimpleNewLines/sum", "i\t := \t a+\t\tb\t  ;\t\t", "i := a + b;\n"},
		{"SimpleNewLines/sign", " abc:=+2;", "abc := +2;\n"},
		{"SimpleNewLines/exponents", " ab:=0.1e+10;cd:=-45e-1;\n", "ab := 0.1e+10;\ncd := -45e-1;\n"},
		{"SimpleStrings/quotes", "s:='';b:=\"Hello\";", "s := '';\nb := \"Hello\";\n"},
		{"SimpleStrings/character codes", "s:=#9\"abc\"#10", "s := #9\"abc\"#10\n"},
		{"ArrayAccess", "f () [1] . b [2] ()\n", "f()[1].b[2]()\n"},
		{"AssignNewLine/assignment", "a :=\n\tb;\n", "a :=\n\tb;\n"},
		{"AssignNewLine/declaration", "var a :=\n\tb;\n", "var a :=\n\tb;\n"},
		{"MultiLineBinaryOp/one", "a :=\nhello\nand world", "a :=\n\t    hello\n\tand world\n"},
		{"MultiLineBinaryOp/two", "a :=\nhello\nand again\nand world", "a :=\n\t    hello\n\tand again\n\tand world\n"},
		{"IfThenExpr/one", "aaaaaaaaaaaaaaaaaaaa := if bbbbbbbbbbbbbbbbbbbbb then ccccccccccccccccccc else ddddddddddddddddddddd",
			"aaaaaaaaaaaaaaaaaaaa := if bbbbbbbbbbbbbbbbbbbbb then\n\t\tccccccccccccccccccc\n\telse ddddddddddddddddddddd\n"},
		{"IfThenExpr/chain", "aaaaaaaaaaaaaaaaaaaa := if bbbbbbbbbbbbbbbbbbbbb then ccccccccccccccccccccccccccccc else if eeeeeeeeeeeeeeeeeeeee then fffffffffffffffffffffffff else ggggggggggggggggggggg",
			"aaaaaaaaaaaaaaaaaaaa := if bbbbbbbbbbbbbbbbbbbbb then\n\t\tccccccccccccccccccccccccccccc\n\telse if eeeeeeeeeeeeeeeeeeeee then\n\t\tfffffffffffffffffffffffff\n\telse ggggggggggggggggggggg\n"},
		{"SubParametersReflow", "MyFunc12345678901234567890123(longFunc12345678901234567890123456789(param12345678901234567890123456789012345678901234567890))",
			"MyFunc12345678901234567890123(\n\tlongFunc12345678901234567890123456789(\n\t\tparam12345678901234567890123456789012345678901234567890\n\t)\n)\n"},
		{"unary and binary", "a:=-1+ +2 - -3;b:=- -5;c:=-(a+b);d:=not (a=b);e:=@F;", "a := -1 + +2 - -3;\nb := - -5;\nc := -(a + b);\nd := not (a = b);\ne := @F;\n"},
		{"range", "if x in [-2..+4,7] then x:=x-1;", "if x in [-2..+4, 7] then\n\tx := x - 1;\n"},
		{"short condition", "PrintLn(if v then 'True' else 'False');", "PrintLn(if v then 'True' else 'False');\n"},
		{"nested assignment", "if x then a:=\nb\nand c else z();", "if x then\n\ta :=\n\t\t    b\n\t\tand c\nelse z();\n"},
		{"continued sum", "x:=1\n+2\n+3;", "x := 1\n\t+ 2\n\t+ 3;\n"},
		{"continued after comment", "x:=\n// explain\na\nand b;", "x :=\n\t// explain\n\t    a\n\tand b;\n"},
		{"multiline array", "var a:=[1, 2,\n3,4];", "var a := [\n\t1, 2,\n\t3, 4\n];\n"},
		{"comment between rows", "var a:=[1,2, // xyz\n3,4];", "var a := [\n\t1, 2, // xyz\n\t3, 4\n];\n"},
	})
}

func TestUpstreamGenerics(t *testing.T) {
	checkUpstreamCases(t, []formatCase{
		{"declaration and use", "type TBox<T> = class end;var x:TBox<Integer>;", "type\n\tTBox<T> = class\n\tend;\n\nvar x : TBox<Integer>;\n"},
		{"constructor", "var x:=new TBox<Integer>();", "var x := new TBox<Integer>();\n"},
		{"selector", "TMap <Integer,String>.Create;", "TMap<Integer, String>.Create;\n"},
		{"nested shift token", "var p:TBox<TBox<Integer>>;", "var p : TBox<TBox<Integer>>;\n"},
		{"separate closers", "var p:TBox<TBox<Integer> >;", "var p : TBox<TBox<Integer> >;\n"},
		{"comparisons and shift", "a:=x<y and b>z;w:=x>>3;", "a := x < y and b > z;\nw := x >> 3;\n"},
		{"wrapped call", "F(\nTMap<Integer,String>.Name,42);", "F(\n\tTMap<Integer, String>.Name,\n\t42\n);\n"},
		{"nested arguments", "var p:TMap<Integer,TMap<Integer,String>>;", "var p : TMap<Integer, TMap<Integer, String>>;\n"},
	})
}

func TestUpstreamUnbreakable(t *testing.T) {
	arg := "'" + strings.Repeat("a", 100) + "'"
	checkUpstreamCases(t, []formatCase{
		{"literal", "s:=" + arg + ";", "s := " + arg + ";\n"},
		{"argument", "Log(" + arg + ");", "Log(\n\t" + arg + "\n);\n"},
		{"array", "x:=[" + arg + ",1,2];", "x := [\n\t" + arg + ",\n\t1, 2\n];\n"},
	})
}

// BreakupArrayConst packs a flat literal but respects intentional row breaks.
func TestUpstreamBreakupArrayConst(t *testing.T) {
	rows := []string{
		"0x63, 0x7c, 0x77, 0x7b, 0xf2, 0x6b, 0x6f, 0xc5, 0x30, 0x01, 0x67, 0x2b, 0xfe, 0xd7, 0xab, 0x76,",
		"0xca, 0x82, 0xc9, 0x7d, 0xfa, 0x59, 0x47, 0xf0, 0xad, 0xd4, 0xa2, 0xaf, 0x9c, 0xa4, 0x72, 0xc0,",
		"0xb7, 0xfd, 0x93, 0x26, 0x36, 0x3f, 0xf7, 0xcc, 0x34, 0xa5, 0xe5, 0xf1, 0x71, 0xd8, 0x31, 0x15",
	}
	checkUpstreamCases(t, []formatCase{
		{"flat", "const S = [" + strings.Join(rows, "") + "];", "const S = [\n" +
			"\t0x63, 0x7c, 0x77, 0x7b, 0xf2, 0x6b, 0x6f, 0xc5, 0x30, 0x01, 0x67, 0x2b,\n" +
			"\t0xfe, 0xd7, 0xab, 0x76, 0xca, 0x82, 0xc9, 0x7d, 0xfa, 0x59, 0x47, 0xf0,\n" +
			"\t0xad, 0xd4, 0xa2, 0xaf, 0x9c, 0xa4, 0x72, 0xc0, 0xb7, 0xfd, 0x93, 0x26,\n" +
			"\t0x36, 0x3f, 0xf7, 0xcc, 0x34, 0xa5, 0xe5, 0xf1, 0x71, 0xd8, 0x31, 0x15\n];\n"},
		{"rows", "const S = [" + strings.Join(rows, "\n") + "];", "const S = [\n\t" + strings.Join(rows, "\n\t") + "\n];\n"},
	})
}
