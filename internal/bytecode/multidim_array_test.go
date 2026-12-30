package bytecode_test

import (
	"testing"

	"github.com/cwbudde/go-dws/internal/testutil/equivalence"
)

func TestMultiDimensionalArrayBytecode(t *testing.T) {
	checkVMParity(t, []equivalence.Case{
		{Name: "2D array - basic creation", Source: `var arr: array of array of Integer;
arr := new Integer[3, 4];
PrintLn(IntToStr(Length(arr)));`, Output: "3\n"},
		{Name: "2D array - inner length", Source: `var arr: array of array of Integer;
arr := new Integer[3, 4];
PrintLn(IntToStr(Length(arr[0])));`, Output: "4\n"},
		{Name: "2D array - set and get value", Source: `var arr: array of array of Integer;
arr := new Integer[3, 4];
arr[1][2] := 42;
PrintLn(IntToStr(arr[1][2]));`, Output: "42\n"},
		{Name: "2D array - with expressions", Source: `var M, N: Integer;
var arr: array of array of Integer;
M := 5;
N := 10;
arr := new Integer[M, N];
PrintLn(IntToStr(Length(arr) * Length(arr[0])));`, Output: "50\n"},
		{Name: "3D array - basic creation", Source: `var arr: array of array of array of Integer;
arr := new Integer[2, 3, 4];
PrintLn(IntToStr(Length(arr)));`, Output: "2\n"},
		{Name: "3D array - nested access", Source: `var arr: array of array of array of Integer;
arr := new Integer[2, 3, 4];
arr[1][2][3] := 99;
PrintLn(IntToStr(arr[1][2][3]));`, Output: "99\n"},
		{Name: "single dimension should still work", Source: `var arr: array of Integer;
arr := new Integer[10];
PrintLn(IntToStr(Length(arr)));`, Output: "10\n"},
		{Name: "2D array - Float type", Source: `var arr: array of array of Float;
arr := new Float[2, 3];
arr[0][1] := 3.14;
PrintLn(IntToStr(Integer(arr[0][1] * 100)));`, Output: "314\n"},
		{Name: "2D array - String type", Source: `var arr: array of array of String;
var s: String;
arr := new String[2, 3];
arr[0][0] := 'hello';
arr[1][2] := 'world';
s := arr[0][0] + ' ' + arr[1][2];
PrintLn(IntToStr(Length(s)));`, Output: "11\n"},
	})
}
