package bytecode_test

import (
	"testing"

	"github.com/cwbudde/go-dws/internal/testutil/equivalence"
)

func TestVMParity_StringHelpers(t *testing.T) {
	checkVMParity(t, []equivalence.Case{
		{Name: "ToUpper basic", Source: `var s := 'hello';
PrintLn(s.ToUpper);`, Output: "HELLO\n"},
		{Name: "ToLower basic", Source: `var s := 'WORLD';
PrintLn(s.ToLower);`, Output: "world\n"},
		{Name: "ToInteger basic", Source: `var s := '123';
PrintLn(IntToStr(s.ToInteger));`, Output: "123\n"},
		{Name: "ToFloat basic", Source: `var s := '3.14';
PrintLn(FloatToStr(s.ToFloat));`, Output: "3.14\n"},
		{Name: "ToString identity", Source: `var s := 'test';
PrintLn(s.ToString);`, Output: "test\n"},
		{Name: "StartsWith true", Source: `var s := 'hello';
if s.StartsWith('he') then
	PrintLn('yes')
else
	PrintLn('no');`, Output: "yes\n"},
		{Name: "StartsWith false", Source: `var s := 'hello';
if s.StartsWith('wo') then
	PrintLn('yes')
else
	PrintLn('no');`, Output: "no\n"},
		{Name: "EndsWith true", Source: `var s := 'hello';
if s.EndsWith('lo') then
	PrintLn('yes')
else
	PrintLn('no');`, Output: "yes\n"},
		{Name: "Contains true", Source: `var s := 'hello world';
if s.Contains('lo wo') then
	PrintLn('found')
else
	PrintLn('not found');`, Output: "found\n"},
		{Name: "IndexOf found", Source: `var s := 'hello';
PrintLn(IntToStr(s.IndexOf('ll')));`, Output: "3\n"},
		{Name: "IndexOf not found", Source: `var s := 'hello';
PrintLn(IntToStr(s.IndexOf('xyz')));`, Output: "0\n"},
		{Name: "Copy with 2 params", Source: `var s := 'hello';
PrintLn(s.Copy(2, 3));`, Output: "ell\n"},
		{Name: "Copy with 1 param", Source: `var s := 'hello';
PrintLn(s.Copy(3));`, Output: "llo\n"},
		{Name: "Before found", Source: `var s := 'hello world';
PrintLn(s.Before(' '));`, Output: "hello\n"},
		{Name: "After found", Source: `var s := 'hello world';
PrintLn(s.After(' '));`, Output: "world\n"},
		{Name: "Split basic", Source: `var s := 'a,b,c';
var parts := s.Split(',');
PrintLn(parts[0]);
PrintLn(parts[1]);
PrintLn(parts[2]);`, Output: "a\nb\nc\n"},
		{Name: "ToLower then Copy via variable", Source: `var s := 'HELLO';
var lower := s.ToLower;
PrintLn(lower.Copy(2, 3));`, Output: "ell\n"},
		{Name: "Literal ToUpper", Source: `PrintLn('hello'.ToUpper);`, Output: "HELLO\n"},
		{Name: "Literal Copy", Source: `PrintLn('hello'.Copy(2, 3));`, Output: "ell\n"},
		{Name: "Literal StartsWith", Source: `if 'test'.StartsWith('te') then
	PrintLn('yes')
else
	PrintLn('no');`, Output: "yes\n"},
		{Name: "Helper in concatenation", Source: `PrintLn('hello'.ToUpper + ' ' + 'world'.ToLower);`, Output: "HELLO world\n"},
		{Name: "Helper in arithmetic", Source: `var result := '10'.ToInteger + '20'.ToInteger;
PrintLn(IntToStr(result));`, Output: "30\n"},
		{Name: "Empty string ToUpper", Source: `var s := '';
PrintLn(s.ToUpper);`, Output: "\n"},
		{Name: "ToUpper with parens", Source: `var s := 'test';
PrintLn(s.ToUpper());`, Output: "TEST\n"},
		{Name: "StartsWith empty", Source: `if 'test'.StartsWith('') then
	PrintLn('yes')
else
	PrintLn('no');`, Output: "no\n"},
		{Name: "Multiple helpers", Source: `var s := 'hello world';
PrintLn(s.ToUpper);
PrintLn(s.Copy(1, 5));
if s.StartsWith('hello') then PrintLn('starts');
if s.EndsWith('world') then PrintLn('ends');
if s.Contains('lo wo') then PrintLn('contains');`, Output: "HELLO WORLD\nhello\nstarts\nends\ncontains\n"},
	})
}
