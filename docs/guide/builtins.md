# Built-in Functions Reference

Date and time built-ins have their own page: [`date-time.md`](date-time.md).

This document provides detailed documentation for built-in functions implemented in go-dws.

## Calling parameterless built-ins

A built-in that takes no arguments may be written without parentheses, and the bare name is an
implicit call carrying the function's result type — so it can be used anywhere an expression of
that type is expected:

```pascal
var x := Random * 0;          // Float
var t := Now;                 // Float (DateTime)
PrintLn((Random * 0).ToString);
if Now > 0 then PrintLn(Pi);
```

This applies to built-ins that take *no* parameters at all: `Pi`, `Infinity`, `NaN`, `Random`,
`RandSeed`, `Now`, `Date`, `Time`, `UTCDateTime`, `UnixTime`, `UnixTimeMSec`, `GetStackTrace`,
`GetCallStack`, `CurrentSourceCodeLocation`, `CallerSourceCodeLocation` and `CurrentStackTrace`.
Built-ins with optional parameters still need the call parentheses, and parameterless
*procedures* such as `Randomize` have no value to yield.

## SizeOf

`SizeOf(expression)` returns an Integer counting the Variant slots used by
the expression's static type. It measures script storage independently of Go
byte sizes. The compiler checks the operand but never executes it, even when
it contains a function call.

```pascal
Print(SizeOf(1));
Print(SizeOf("hello"));
var t : array [0..1] of Integer;
Print(SizeOf(t));                    // combined output is 112
```

Use the unqualified name with exactly one operand. Missing names and
procedures without a result are compile errors. With type checking disabled
the evaluator reports that the static type is required and leaves the operand
untouched.

| Operand | Slots |
| --- | --- |
| Scalar, string, Variant, object, interface, routine address or type reference | 1 |
| Dynamic or associative array | 1 regardless of length |
| Static array | Element count times the size of one element |
| Record value | Sum of all instance fields, including nested fields |
| Set over an enumeration | `1 + ((High(enum) + 1) div 64)` for nonnegative ordinals |

Use an instance to measure a record. The record name alone denotes a
one-slot type reference. A bare scalar type name starts a cast, so use
`SizeOf(0)` or `SizeOf(Default(Integer))` for an Integer. A bare
parameterless function gives the size of its result. `SizeOf(@F)` measures
its reference instead. An unbounded set has no fixed layout and a layout
exceeding the Integer range is rejected at compile time.

The result is a compile-time constant. For example, `const N = SizeOf(t);`
after the declaration above permits `array [1..N] of String`. The evaluator,
bytecode, JavaScript, WebAssembly and native LLVM targets use the same
constant, including in an ordinary expression.

## Debug introspection

Three built-ins read the call stack of the running script.

```pascal
type TSourceCodeLocation = record
   File : String;   // '*MainModule*' for the main script
   Line : Integer;
   Name : String;   // routine that owns the location; '' at program level
end;

function CurrentSourceCodeLocation : TSourceCodeLocation;
function CallerSourceCodeLocation : TSourceCodeLocation;
function CurrentStackTrace : String;
```

- `CurrentSourceCodeLocation` describes where the expression itself is written, named after the
  routine containing it.
- `CallerSourceCodeLocation` describes where the enclosing routine was called from, named after
  the routine that made the call. In the main program there is no caller, and every field is
  empty (`Line` is `0`).
- `CurrentStackTrace` renders the live stack the way an unhandled exception reports it: one line
  per call site, innermost first, each labeled with the routine containing that call site.

```pascal
procedure Test2;
begin
   PrintLn(CurrentStackTrace);
end;

procedure Test;
begin
   Test2;
end;

Test;
```

```plain
Test2 [line: 3, column: 12]
Test [line: 8, column: 4]
 [line: 11, column: 1]
```

## Numeric comparison and bits

`CompareNum(a, b)` returns −1 when `a < b`, 0 when `a = b`, and 1 otherwise.
Integer pairs compare exactly; Float and mixed pairs use floating-point comparison.
Any comparison involving NaN returns 1, including `CompareNum(NaN, NaN)`.
The helper form is `a.Compare(b)`.

`TestBit(value, index)` tests one of an Integer's 64 bits and returns False when
the index is outside 0–63. `PopCount(value)` counts set bits in the full 64-bit
representation; `PopCount(-1)` is 64. Their helper forms are `value.TestBit(index)`
and `value.PopCount`.

### Exponential results

`Exp(x)` returns a Float using Go's `math.Exp`. The last bit can depend
on the host. For example, on Linux 386 and amd64, `Exp(1.5)` produces
the two adjacent binary64 values that bracket the mathematical result.
For portable comparisons, allow for rounding in the calculation.

## String Functions

### Substring bounds

String positions count Unicode code points starting at one. `SubStr`,
`MidStr` and the string form of `Copy` take a start and an optional count.
An omitted count copies to the end. An invalid start or a nonpositive
count gives an empty string. `CharAt` selects one character.

`SubString` takes an exclusive end position. It raises a start below one
to one and returns an empty string if the end is at or before that start.
`LeftStr` and `RightStr` take a count from the corresponding edge.
`Trim(s, left, right)`, `TrimLeft(s, n)`, `TrimRight(s, n)`,
`StrDeleteLeft` and `StrDeleteRight` remove characters from the edges.
`Delete(s, index, count)` changes the string in place.
All these functions stop at the string boundary even for a count as
large as `High(Integer)`.

```pascal
var s := 'aé🌍z';
PrintLn(SubStr(s, 2, High(Integer)));  // é🌍z
PrintLn(SubString(s, 2, 4));           // é🌍
PrintLn(RightStr(s, 2));               // 🌍z
```

### StrArrayPack

`StrArrayPack(values)` removes empty strings from a dynamic String array in place
and returns that same array. It preserves order and whitespace-only strings.
Other references to the array observe the mutation. `values.Pack` is the helper form.

### Format

Formats a string using format specifiers similar to C's `printf` or Go's `fmt.Sprintf`.

**Syntax:**
```pascal
function Format(fmt: String; args: array of Variant): String;
```

**Parameters:**
- `fmt`: Format string containing text and format specifiers
- `args`: Array of values to be formatted and inserted into the format string

**Format Specifiers:**

| Specifier | Type | Description | Example |
|-----------|------|-------------|---------|
| `%s` | String | String value | `Format('Hello %s', ['World'])` → `'Hello World'` |
| `%d` | Integer | Decimal integer | `Format('Value: %d', [42])` → `'Value: 42'` |
| `%f` | Float | Floating-point number | `Format('Pi: %f', [3.14159])` → `'Pi: 3.141590'` |
| `%%` | - | Literal percent sign | `Format('100%%', [])` → `'100%'` |

**Width and Precision:**

You can specify width and precision for format specifiers:

- **Width**: Minimum number of characters to output
  - `%5d` - Right-aligned integer with minimum width 5
  - Example: `Format('%5d', [42])` → `'   42'`

- **Precision for floats**: Number of decimal places
  - `%.2f` - Float with 2 decimal places
  - Example: `Format('%.2f', [3.14159])` → `'3.14'`

- **Combined**: Width and precision
  - `%8.2f` - Float with width 8 and 2 decimal places
  - Example: `Format('%8.2f', [3.14])` → `'    3.14'`

**Examples:**

```pascal
// Simple string formatting
var arr: array of String;
SetLength(arr, 1);
arr[0] := 'World';
PrintLn(Format('Hello %s', arr));  // Output: Hello World

// Integer formatting
var nums: array of Integer;
SetLength(nums, 1);
nums[0] := 42;
PrintLn(Format('The answer is %d', nums));  // Output: The answer is 42

// Float with precision
var floats: array of Float;
SetLength(floats, 1);
floats[0] := 3.14159;
PrintLn(Format('Pi: %.2f', floats));  // Output: Pi: 3.14

// Multiple arguments
var mixed: array of String;
SetLength(mixed, 2);
mixed[0] := 'John';
mixed[1] := '30';
PrintLn(Format('%s is %s years old', mixed));  // Output: John is 30 years old

// Width formatting
var ints: array of Integer;
SetLength(ints, 1);
ints[0] := 42;
PrintLn(Format('Value: %5d', ints));  // Output: Value:    42

// Literal percent sign
var pct: array of Integer;
SetLength(pct, 1);
pct[0] := 100;
PrintLn(Format('%d%% complete', pct));  // Output: 100% complete
```

**Type Validation:**

The Format function validates that the types of the arguments match the format specifiers:

- `%d` requires Integer values
- `%f` requires Float values
- `%s` accepts String values (and can convert Integer/Float to strings)

If there's a type mismatch, a runtime error will be raised:

```pascal
var arr: array of String;
SetLength(arr, 1);
arr[0] := 'not a number';
Format('Value: %d', arr);  // ERROR: Cannot use %d with String value
```

**Argument Count Validation:**

The number of format specifiers in the format string must match the number of elements in the args array:

```pascal
var arr: array of String;
SetLength(arr, 1);
arr[0] := 'World';

Format('Hello %s %s', arr);  // ERROR: expects 2 arguments, got 1
Format('Hello', arr);        // ERROR: expects 0 arguments, got 1
```

**Implementation Notes:**

- Uses Go's `fmt.Sprintf()` internally for robust formatting
- Supports all standard Go format verbs: `%s`, `%d`, `%f`, `%v`, `%x`, `%X`, `%o`
- Width and precision modifiers work as in Go's format strings
- Format specifiers are parsed and validated before formatting
- Type checking ensures format specifiers match argument types

**See Also:**
- `IntToStr()` - Convert integer to string
- `FloatToStr()` - Convert float to string
- `Concat()` - Concatenate strings

---

### StringReplace

Replaces occurrences of a substring within a string.

**Syntax:**
```pascal
function StringReplace(s: String; old: String; new: String): String;
function StringReplace(s: String; old: String; new: String; count: Integer): String;
```

**Parameters:**
- `s`: The string to search in
- `old`: The substring to find
- `new`: The replacement substring
- `count` (optional): Number of replacements (-1 or omitted = replace all)

**Examples:**

```pascal
// Replace all occurrences
PrintLn(StringReplace('hello world', 'l', 'L'));  // Output: heLLo worLd

// Replace first occurrence only
PrintLn(StringReplace('foo bar foo', 'foo', 'baz', 1));  // Output: baz bar foo

// Replace first two occurrences
PrintLn(StringReplace('a a a a', 'a', 'b', 2));  // Output: b b a a
```

---

### Insert

Inserts a string into another string at a specified position (modifies the target string in-place).

**Syntax:**
```pascal
procedure Insert(source: String; var target: String; pos: Integer);
```

**Parameters:**
- `source`: The string to insert
- `target`: The string to insert into (modified in-place)
- `pos`: 1-based position where to insert

**Examples:**

```pascal
var s: String := 'Helo';
Insert('l', s, 3);  // s becomes 'Hello'

var s2: String := 'Hello';
Insert(' World', s2, 6);  // s2 becomes 'Hello World'
```

---

### Delete

Deletes characters from a string (modifies the string in-place).

**Syntax:**
```pascal
procedure Delete(var s: String; pos: Integer; count: Integer);
```

**Parameters:**
- `s`: The string to delete from (modified in-place)
- `pos`: 1-based starting position
- `count`: Number of characters to delete

**Examples:**

```pascal
var s: String := 'Hello';
Delete(s, 3, 2);  // s becomes 'Heo'

var s2: String := 'HelloXXXWorld';
Delete(s2, 6, 3);  // s2 becomes 'HelloWorld'
```

---

### Trim, TrimLeft, TrimRight

Remove whitespace from strings.

**Syntax:**
```pascal
function Trim(s: String): String;
function TrimLeft(s: String): String;
function TrimRight(s: String): String;
```

**Parameters:**
- `s`: The string to trim

**Examples:**

```pascal
PrintLn(Trim('  hello  '));       // Output: hello
PrintLn(TrimLeft('  hello  '));   // Output: hello
PrintLn(TrimRight('  hello  '));  // Output:   hello
```

**Whitespace Characters:**
- Space (' ')
- Tab ('\t')
- Newline ('\n')
- Carriage return ('\r')

---

## File Functions

These two built-ins use the [running engine's platform](../../README.md#filesystem-access).
Native builds use the OS filesystem by default. With an [explicit host
policy](host-capabilities.md#files-during-execution), grant `ReadFiles` for
loading or `WriteFiles` for saving. Denial raises a script error before
opening the file. To limit paths, supply a filesystem that enforces those
limits through `dwscript.WithPlatform`. Compiler source roots have no effect
on these built-ins.

On WASM the default filesystem belongs to the engine. A script can save
a file in one run and load it in another run on the same engine. A Go
host can also write the file through `engine.FS()` before running the
script. Each new engine starts with an independent, empty store unless
the host supplies a platform.

### LoadTextFromFile

```pascal
function LoadTextFromFile(path: String): String;
```

Returns the whole contents of `path` as a string. A missing or unreadable file
raises a runtime error rather than returning an empty string, so a mistyped path
is not mistaken for an empty file.

```pascal
PrintLn(LoadTextFromFile('config.ini'));
```

### SaveTextToFile

```pascal
procedure SaveTextToFile(path: String; text: String);
```

Writes `text` to `path`, creating the file if it does not exist and replacing
its contents if it does.

```pascal
SaveTextToFile('out.txt', 'hello');
```

Both take the path as a `String`; a non-string argument is a type error rather
than being coerced, since a silent conversion would turn a mistake in the script
into a confusing file error.

---

## Implementation Status

✅ **Fully Implemented:**
- Format - String formatting with format specifiers
- StringReplace - Substring replacement
- Insert - Insert string at position
- Delete - Delete substring
- Trim, TrimLeft, TrimRight - Whitespace removal
- Copy - Substring extraction
- Concat - String concatenation
- Pos - Find substring position
- UpperCase, LowerCase - Case conversion
- Length - String length
- IntToStr, StrToInt - Integer conversion
- FloatToStr, StrToFloat - Float conversion

⏸️ **Planned:**
- Chr, Ord - Character/ASCII conversion
- StringOfChar - Repeat character
- ReverseString - Reverse string
- CompareStr, CompareText - String comparison
- AnsiUpperCase, AnsiLowerCase - Locale-aware case conversion
