# Complete DWScript Feature List

**Document Version**: 1.0
**Last Updated**: 2025-10-26
**Source**: DWScript reference implementation test suite + DelphiTools documentation
**go-dws parity status**: not tracked here — see the generated `testdata/fixtures/TEST_STATUS.md` and `just fixture-report`.

This document catalogs ALL features found in the original DWScript implementation based on analysis of the test suite in `reference/dwscript-original/Test/`.

---

## Table of Contents

1. [Core Language Features](#core-language-features)
2. [Type System](#type-system)
3. [Object-Oriented Programming](#object-oriented-programming)
4. [Advanced Language Features](#advanced-language-features)
5. [Built-in Libraries](#built-in-libraries)
6. [Platform Integration](#platform-integration)

---

## Core Language Features

### Variable Declarations

**Test Evidence**: `SimpleScripts/`, `FunctionsGlobalVars/`

#### Implemented in DWScript

- `var` declarations with explicit type: `var x: Integer;`
- `var` with initialization: `var x := 42;`
- Type inference from initializer. Give variables and fields an explicit reference
  type when initializing them with `nil`, as in `var obj: TObject := nil;`.
- `const` declarations: `const PI = 3.14159;`
- Multiple variables in one declaration: `var x, y, z: Integer;`
- Inline variable declarations (in for loops): `for var i := 1 to 10 do`
- Global variables
- Unit-level variables

#### Integer constants

The compiler evaluates Integer constants with signed 64-bit arithmetic on
both 32-bit and 64-bit hosts. For example, `const Wide = 9007199254740993;`
preserves the final digit, and `Wide mod 2` is 1. Mixing an Integer with
a Float can still lose precision. Integer division uses `div`, while
`/` produces a Float.

Static array bounds, subrange bounds and ordinary enum declarations must
fit the host's signed integer range. The compiler checks the final value
after evaluating the full expression. A wide intermediate is valid if the
final bound fits. [Flag enumerations](enums.md#flag-enumerations) use
all 63 positive powers of two on both 32-bit and 64-bit hosts.

#### Scope in go-dws

A variable declared in a nested `begin … end` block can hide an outer
variable or constant. The compiler hints at the ambiguity. When the block
ends, the outer name becomes visible again. An assignment without a new
declaration still updates the enclosing variable.

In executable code, `var x: Integer; x := 7;` declares one variable and
then assigns it. Line breaks after `var` do not change this. In a named
program's declaration section, `var x: Integer; y := 7;` declares both
variables and infers the type of `y`.

A routine starts a new scope. Redeclaring a parameter as a local in that
routine reports a duplicate name, including inside nested blocks. Unit-level
variables can also be private to the implementation section.

---

### Default values and routine arguments

`Default(T)` returns the default value of type `T`. In checked scripts, `Default(expr)`
uses the static type of the expression and leaves its side effects untouched.
For example, `Default(Next())` yields zero for a function returning Integer without
calling `Next`. An empty argument list is invalid.

When all constructor arguments have defaults, you can omit the parentheses
before reading a field or calling a method. For example, `TBox.Make.Value`
calls `Make` once with its defaults and reads the new object's `Value`.
A built-in such as `StrToInt` can also take a parameterless function's
result by name. Use `@` to pass an explicit function reference.

A typed `var` parameter shares the caller's writable storage. In checked scripts,
a variable declared as `Integer` can supply a `Float` value argument, but passing
it to `procedure P(var v: Float)` fails at compile time. Use a `Float` variable
or a type alias for `Float` to receive the updated value. The same rule applies
to array elements and calls through a method or a procedure pointer.

An `array of const` parameter exposes its elements as Variants. Reading
an element this way leaves the caller's typed array unchanged.

The CLI option `run --dwscript-compatibility` and the Go option
`dwscript.WithDWScriptCompatibility(true)` apply to the script and imported
units. They enable [DWScript lambda rules](lambdas.md), reject lazy routine
pointers and reject compound assignments such as `obj.Prop += 1` on scalar
and indexed properties. Leave type checking enabled for semantic checks.
These options are off by default. String iteration still uses UTF-8.

By default, a lazy callback parameter accepts a matching procedure name, its address,
a callback variable or a factory that returns the callback. With
`procedure Take(lazy action: TProc)`, each `action()` reads the argument
again before invoking it. For a parameterless procedure, `action;` also
invokes it. A factory runs once per read, even when the argument passes
through another lazy parameter. Upstream DWScript rejects lazy routine
pointers, so avoid this form in scripts that must run on both engines.

### Procedure declarations

A `procedure` has no result type. Use `function` for a routine that returns
a value. This applies to standalone declarations, interface methods and
routine pointer types. The compiler reports a result type on a procedure
at the colon and continues parsing the declaration.

Routines resolve names in their declaration scope. If a global procedure
assigns to a global variable, a caller's local variable with the same name
stays unchanged. A nested routine captures the enclosing call that declared
it, including when passed to another routine as a callback.

### Routine export directives

Standalone procedures and functions accept `export;` or `export 'Name';` after
their headers. They keep their normal script bodies and are called by their
script names:

```pascal
function Answer: Integer; export 'PublicAnswer';
begin
  Result := 42;
end;
PrintLn(Answer());
```

The export name is declaration metadata. Empty, escaped and multiline names
survive AST and source-printer round trips, including helper aliases and routine
directive flags. Exported unit-interface routines retain implicit forwarding to
their implementations; implementations do not repeat `export`. Combined linkage
prints in `external; forward; export` order. Member declarations keep their existing directive rules.

Ordinary body-required routines read calling qualifiers before `inline` and
`deprecated`; a late/repeated clause stops at the required-body boundary. Reached
local/contract prefixes and hints survive recovery, and completed prefixes at EOF
still require a body. Interface method headers reject ordinary routine directives
with an enclosing `END expected` stop; member, forward, external and unit-interface
bodyless declarations retain their own contexts.

A callable type can use `reference to procedure` or `function: Integer of object`.
Pedantic diagnostics report both modifiers as legacy. Assigning a compatible
parameterless instance method to a callback property binds its receiver for
later invocation. A factory that returns the callback runs at assignment time.

Inside a class or record function, `ReadIt := 1` assigns the result and
`ReadIt(v-1)` calls the method recursively. A local variable hides a method
of the same name.

In a value expression, `obj.ReadIt` calls a record or interface method with
no arguments. Defaults apply. Use `obj.ReadIt(2)` to pass an argument.
Writing `(obj.ReadIt)(2)` attempts to call the result of the first call.

For a variable of type `class of T`, a helper declared for that reference
type gets the first chance to supply a class method. Lookup falls back to
`T` when the helper has no method of that name.

A parameter default must be a constant assignable to the declared type.
This check applies to routine and method pointers, anonymous routines,
constructors, methods and unit signatures. For example,
`type P = procedure(a: Float = Random);` fails at the closing parenthesis.
Use `a: Float = 2` for a constant default. A group such as `a,b: Float = 2`
gives each parameter the same default. Once a named group has a default,
every later typed group needs one. For example, `procedure P(a: Integer = 1; b: String);`
reports `Default value required` at the closing parenthesis.

Parameters marked `lazy`, `var` or `const` cannot have defaults. An open
`array of const` parameter must itself have the `const` modifier. An
operator declaration lists operand types only. Put parameter names and
defaults on the function named after `uses`.

To use a trailing parameter’s default, omit the argument and its comma. For
example, if the second parameter has a default, `Test(1)` uses it. Writing
`Test(1, )` stops compilation with `Expression expected` at the closing parenthesis.
The same rule applies to builtins such as `Inc` and to overloaded routines.

Default arguments use constants visible where the signature was declared.
If a method declares `x: Integer = N` and inherits `N = 7`, a subclass
declaring `N = 5` still gets 7 from that method. Saving the method as
`var cb := @item.ReadIt` keeps its default. Likewise, a call through an
interface uses the interface's default even when the implementing class
declares a different one. Explicit arguments use the caller's scope.

Each call gets fresh storage for a record default. In a field of type
`array[0..1] of Integer`, `[]` initializes both elements to zero.
An omitted enumeration field starts at its first declared member, even
when that member has a nonzero ordinal.

A `var` parameter needs writable storage. Passing a constant or a read-only
parameter to a method, constructor, helper or procedure pointer is an error.
An inherited method can update the caller's variable through `inherited Take(n)`.
For a compatible routine parameter, `Change(@Get)` supplies a temporary
reference. Reassigning it affects only that argument. Use `Change(callback)`
to replace the callback stored in the caller's variable.

Use `procedure Take(x: type Float)` to require an exact type match.
`Take(1.0)` succeeds and `Take(1)` reports an Integer argument. An ordinary
`x: Float` parameter accepts both calls. Likewise, `x: type Variant` accepts
a Variant variable and rejects a plain Integer literal.

A numeric Variant passed to a String value or `const` parameter converts
to text for the call. For a Variant containing 2, `s + s` inside the routine
produces `'22'`. The caller's Variant still adds numerically.

A Variant supplying a Float argument accepts decimal text with a point or
comma. For example, `FloatToStr(v)` prints `12.35` when `v` contains
`'12,35'`. Mixed separators raise a conversion error. A Null Variant
converts to zero for Integer and Float arguments and tests as False.
Adding a string to a Variant containing a Float concatenates their text.

Overloads must differ in their parameters. Changing only the return type
makes a declaration ambiguous. Neither a procedure call without a result nor
a procedure address matches a Variant overload. Use a typed procedure
parameter to accept a callback.

With type checking enabled, the declared type of each argument determines
the overload. The following program prints `base` and then `derived`.

```pascal
type TBase = class end;
type TDerived = class(TBase) end;
procedure Pick(x: TBase); overload; begin PrintLn('base') end;
procedure Pick(x: TDerived); overload; begin PrintLn('derived') end;
var x: TBase := TDerived.Create;
Pick(x);
Pick(TDerived.Create);
```

For a virtual method, the receiver's actual class chooses the implementation
of the selected signature. A `lazy` argument is evaluated only if the
selected routine reads it. A `var` argument retains its writable storage.
Disabling type checking with `WithTypeCheck(false)` or `--type-check=false`
allows the evaluator to select from runtime values instead. The example
then prints `derived` twice.

An ordinary routine implementation must match its forward declaration.
Parameter names are case-insensitive and unique across the full list.
An implementation may omit a declared default. Ordinary forwards, unit
interfaces and methods also accept a repeated default with the same folded
value. Adding or changing the default is an error. If the compiler cannot
fold an expression for comparison, leave the default on the declaration.

Fixed arrays compare in order. An empty `[]` default initializes every
slot to zero. A dynamic-array parameter can repeat a different array
initializer in the implementation. Calls still use the one in the
declaration. Sets compare by membership, so `[A..C]` and
`[C,B,A]` agree for `type E = (A,B,C)`. Records compare by field name
regardless of order or casing, including nested fields and zero-initialized
omissions. In this example the first call uses the original 7. The second
uses the local 99.

```pascal
type Pair = array[0..1] of Integer;
const D = 7;
procedure Pick(x: Pair = [1,D]); forward;
procedure Pick(x: Pair = [1,3+4]); begin PrintLn(x[1]); end;
procedure Call;
  const D = 99;
begin
  Pick();
  Pick([1,D]);
end;
Call;
```

A lone explicitly overloaded forward can coexist with a new overload whose
parameter types differ. The new overload can use `export`. A body for the
original signature needs no repeated `overload`. It must match the declaring
scope, routine kind, parameter names (case-insensitive), passing modes,
strictness, types and result. The same default rules apply. A rejected
rename leaves the original forward pending. You can still supply the right
body for that signature or any sibling. Printing the source preserves an
omitted default.

An ordinary call selects an overload from its arguments. To capture a
specific overload, provide a typed callback variable or parameter.
The callback's own parameter names may differ. This example prints `f6`.
Both `@Pick` and `Pick` capture the Float overload in the assignment.

```pascal
type F = function(n: Float): String;
function Pick(x: Integer): Integer; overload; forward;
function Pick(x: Float): String; overload; begin Result := 'f'; end;
function Pick(x: Integer): Integer; begin Result := 2*x; end;
var p: F := @Pick;
Print(p(3));
Print(Pick(3));
```

---

### Control Flow

In a routine, use a local counter or declare one inline with `for var i := 1 to 10 do`.
Using a global counter inside a routine, a string counter or a type name stops
compilation at `:=`. A non-integer step such as `step 2.5` reports `Integer expected`
at the step expression and allows later diagnostics.

An inline loop variable can hide a global inside a routine. Reusing a name
in the same scope or a parameter name reports a duplicate. A nested block
can produce an ambiguity hint for an outer local. For an Integer expression,
`Low` and `High` return the signed 64-bit bounds without evaluating the expression.

`Break` and `Continue` require an enclosing loop within the current routine.
They can target a loop inside a `finally` block but cannot jump out of that block.
A procedure may use a bare `Exit`. Only a routine returning a value accepts a result
expression. Numeric `case` labels can mix integers and floats.

An indexed string assignment replaces one UTF-16 code unit. The compiler rejects
an empty constant or a character that needs a surrogate pair at that position.

**Test Evidence**: `SimpleScripts/`, Core test files

#### Implemented in DWScript
- `if..then..else` statements
- `case..of..end` statements with:
  - Integer case values
  - String case values
  - Enum case values
  - Range matching: `1..10:`
  - Multiple values per branch: `1, 3, 5:`
  - `else` clause
- `for..to..do` loops
- `for..downto..do` loops
- `while..do` loops
- `repeat..until` loops
- `break` statement
- `continue` statement
- `exit` statement
- `exit(value)` statement (early return with value)
- `with..do` statement (with object context)
- `goto` and labels (discouraged but supported)

#### NOT in go-dws
- ⏸️ `with` statement
- ⏸️ `goto` and labels

#### Case labels and membership lists

A `case` branch can list several values and ranges, including strings.
Both `case` and `in` compare each entry with the selector. Integer and
Float values can mix, so `3 in [2.5..3.5, 5]` is true. Evaluation stops
on the first match. Incompatible ranges produce one error per range.

---

### Expressions

String indexing is one-based. An index can be an Integer or a Variant
that converts to an integer at runtime. A character assignment such as
`r.Name[1] := 'A'` requires writable storage. A function returning an
object can supply a writable field. A function returning a record supplies
a temporary copy, so changing one of its string characters is invalid.

In an `if … then … else` expression, either branch may be `nil` when the
other branch accepts it, including object and class references. Pairing
`nil` with an Integer or String produces `Invalid argument combination`.

Adjacent signs `++` and `--` produce an ambiguity warning. Both act as
unary plus before an operand or as addition between operands. They leave
the operands unchanged. Write `a + +b` or `a - -b` for separate signs.

For two Variants, `=` and `==` compare values with conversions. Strict
equality (`===`) checks the stored types too. A Variant holding Integer 1
compares equal to one holding Float 1.0, but strict equality returns False.
Two ordinary operands of different numeric types are invalid with `===`.

#### Operators
- Arithmetic: `+`, `-`, `*`, `/`, `div`, `mod`, `**` (power)
- Comparison: `=`, `==`, `===`, `<>`, `<`, `<=`, `>`, `>=`
- Logical: `and`, `or`, `xor`, `not`, `implies`
- Bitwise: `shl`, `shr`, `and`, `or`, `xor`
- String: `+` (concatenation)
- Assignment: `:=`, `+=`, `-=`, `*=`, `/=`, `||=` (append string)
- Member access: `.`, `^` (pointer dereference)
- Range: `..` (in sets, arrays, case statements)
- Type operators: `is`, `as`, `typeof`, `classof`
- Set operators: `in`, `+`, `-`, `*`

#### NOT in go-dws
- ⏸️ `**` (power operator)
- ⏸️ `implies` (logical implication)
- ⏸️ `||=` (append assign for strings)
- ⏸️ `typeof` operator
- ⏸️ `classof` operator

---

## Type System

Checked programs retain resolved type information through execution, including array
bounds, enum indices, function-pointer signatures and class ancestry. The embedding
option `WithTypeCheck(false)` skips semantic checking and resolves structured declarations
at runtime. Reusing a compiled program creates fresh runtime state while retaining its
compiled type information.

### Primitive Types

**Test Evidence**: All test directories

#### DWScript Types
- `Integer` (32-bit signed)
- `Int64` (64-bit signed)
- `Float` (double precision floating point)
- `Boolean` (true/false)
- `String` (Unicode string, UTF-16 in Delphi, UnicodeString)
- `Char` (single character)
- `Byte` (8-bit unsigned)
- `Variant` (dynamic type)
- `Currency` (fixed-point decimal for money)
- Pointer types: `Pointer`, `^Type`

#### NOT in go-dws
- ⏸️ `Int64` (only Integer/32-bit)
- ⏸️ `Char` (use single-char String)
- ⏸️ `Byte` (could map to uint8)
- ⏸️ `Currency` type
- ⏸️ Pointer types

---

### Composite Types

#### Arrays

**Test Evidence**: `ArrayPass/`, Core tests

#### DWScript Array Features
- Static arrays: `array[0..9] of Integer`
- Dynamic arrays: `array of String`
- Multi-dimensional arrays: `array[1..10, 1..10] of Integer`
- Open array parameters: `procedure Foo(arr: array of Integer)`
- Array constants: `[1, 2, 3]`
- Array of const (variadic): `procedure Log(const args: array of const)`
- Associative arrays (maps): `array[String] of Integer`

#### go-dws Status
- Static array ranges require constant bounds of the same ordinal type.
  Integer, Boolean and enumeration values work. A one-character string
  is invalid as a bound.
- ✅ Dynamic arrays
- For a nonempty constant, use `const Items = [1, 2]` or a fixed size such
  as `const Items: array[0..1] of Integer = [1, 2]`. A nonempty literal
  needs a runtime conversion to become a dynamic array. Use a variable
  for that conversion. An empty literal works with a dynamic array constant.
- Multidimensional arrays can combine ranges and bounded ordinal types.
  For example, `type Grid = array[TAxis, Boolean] of Integer;` accepts an
  enumeration `TAxis`. Index a value with `G[X, True]`. An unbounded key
  such as `String` must occupy its own bracket pair.
- An `array of const` parameter accepts a bracket literal such as
  `[1, 'two']`. Use `const items: array of Variant` to accept a dynamic Variant
  array. An open array type cannot serve as a variable or function result type.
- A dynamic array of subclasses can be passed to a value parameter expecting
  a dynamic array of the base class. The reverse direction is invalid.
- Assigning `[1, 3]` to a dynamic enum array stores those ordinals as enum
  values. Assigning a bracket literal of enum values to a dynamic Integer
  array stores their ordinals. The conversion applies to array constructors.
- For an Integer array `a`, `a.Map(Sqr)` produces an Integer array. The Float
  overload is selected for Float elements.
- ✅ Associative arrays (see [Associative Arrays / Dictionaries](#associative-arrays--dictionaries))

Dynamic arrays accept a single element or a compatible sequence with
`+=`, `Add` and `Push`. For example, `a += 1` followed by `a.Add([2, 3])`
appends three integers. Use `Add` and `Push` as statements. Neither produces
a value for an assignment.

`IndexOf` uses declared indices for both its starting position and its result.
For `array [3..5] of Integer`, the first element is at index 3. A start below
3 searches from 3. A miss returns -1. For arrays of objects, the methods
`IndexOf`, `Contains` and `Remove` compare instance identity. Removing a
different instance of the same class returns -1 and leaves the array intact.
An alias of a stored object matches that object.

For a valid start, string and dynamic array `Copy` and dynamic array
`Delete` limit an oversized count to the remaining characters or elements.
For example, `'abcd'.Copy(2, High(Integer))` returns `'bcd'`.

Membership checks on procedural arrays distinguish a nil reference from a routine.
If a Variant cannot convert to Float, `Insert` fails before shifting any elements.

Array elements passed to `var` parameters retain live storage. The array receiver
and index are evaluated once, in argument order, including member-based indices
such as `a[a.High]`. An exception or invalid index stops argument preparation
before the routine runs. Resizing the array can invalidate an existing element
reference; subsequent reads and writes check its current bounds.

---

#### Records

**Test Evidence**: Core tests, class tests

In a record constant such as `const P: TPoint = (X: 2; Y: 3);`, each
field can be supplied once. Values must be constant and compatible with the
field type. Omitted fields keep their defaults.

DWScript checks record size at `end`. As an extension, go-dws accepts
records with only valid methods, properties or static members. A named
zero-argument getter must return a type compatible with its property.
A fieldless record with an incompatible getter or ambiguous methods also
reports `Record has no field members` after the declaration errors.

Supply a body for each record method overload. Out-of-line implementations
can appear in any order. Match the parameter types and repeat the `class`
modifier for static methods. Missing implementations are reported in
declaration order. DWScript uses the word `class` even for a record in
these diagnostics.

#### DWScript Record Features
- Record type declarations
- Record fields
- Record methods
- Record properties
- Record constructors
- Record operators (operator overloading)
- Nested records
- Anonymous record types
- Record helpers (extend existing records)
- Value semantics (copy on assignment)
- `with` statement with records

#### go-dws Status
- ✅ Record declarations
- ✅ Record fields
- ✅ Nested records
- ✅ Anonymous records (both forms, see below)
- ✅ Value semantics — every assignment stores an independent copy, whether the destination is a
  variable, a record or object field, a record property, or an array element
- ⏸️ Record methods (partial support)
- ✅ Record properties, including auto-properties, expression-based accessors, and
  `class property` backed by a `class var`
- ⏸️ Record constructors
- ⏸️ Record operators
- Record helpers can extend records and primitive types.

#### Anonymous records: two forms

DWScript has two unrelated anonymous record syntaxes, and go-dws supports both.

A **record literal** uses parentheses and takes its type from context, so it needs a type
annotation or a typed literal:

```pascal
type TPoint = record x, y : Integer; end;

const origin : TPoint = (x: 0; y: 0);   // type from the annotation
var p : TPoint := (x: 10; y: 20);
var q := TPoint(x: 1; y: 2);            // typed literal
```

A **record constructor expression** uses `record`/`end` with `:=` and is *structurally* typed:
the field names and the types of their values fully describe it, so it stands alone as an
expression and needs no annotation.

```pascal
var r := record a := 1; b := 'x'; end;
PrintLn(r.a);

// Field names may be string literals, which lets them be things that are not
// valid identifiers. The name is preserved verbatim.
PrintLn(JSON.Stringify(record "i*i" := 9; "2i" := 6; end));  // {"2i":6,"i*i":9}

// The trailing ';' before 'end' is optional.
PrintLn(JSON.Stringify(record Field := 123 end));            // {"Field":123}

// Constructor expressions can also declare record properties and inline methods.
var counter := record
  Value := 3;
  property Current: Integer read Value;
  function Double: Integer;
  begin
    Result := Current * 2;
  end;
end;
PrintLn(counter.Double);  // 6
```

Properties without accessors create a typed backing field. Copies keep independent fields and
the same property and method declarations.
`JSON.Stringify` emits record members in sorted key order, matching DWScript.

---

#### Sets

**Test Evidence**: `SetOfPass/`, `SetOfFail/`

#### DWScript Set Features
- Set types: `set of TEnum`
- Set literals: `[value1, value2]`
- Set range literals: `[1..10]`
- Set operations: `+`, `-`, `*`, `><` (symmetric difference)
- Membership test: `in`
- Set comparisons: `=`, `<>`, `<=`, `>=`
- Include/Exclude
- Empty set
- Set of integers (small ranges)
- Set of enums
- Set of chars

#### go-dws Status
- ✅ Set types (enum-based)
- ✅ Set literals
- ✅ Set ranges
- ✅ Operations: `+`, `-`, `*`, `in`
- ✅ Comparisons
- ✅ Include/Exclude
- ⏸️ Symmetric difference `><`
- ⏸️ Set of integers (ranges)
- ⏸️ Set of chars

---

#### Enumerations

**Test Evidence**: Core tests, SetOf tests

#### DWScript Enum Features
- Simple enums: `type TColor = (Red, Green, Blue);`
- Explicit values: `type TStatus = (Ok = 0, Error = 1);`
- Mixed assignment
- Scoped access: `TColor.Red`
- Unscoped access: `Red`
- Enum methods via helpers
- Flags (bit flags): `type TFlags = flags (Flag1, Flag2, Flag3);`
- Enum utilities: `Ord()`, `Low()`, `High()`, `Succ()`, `Pred()`, `Inc()`, `Dec()`

#### go-dws Status
- ✅ Basic enums
- ✅ Explicit values
- ✅ Mixed assignment
- ✅ Scoped/unscoped access
- ✅ Ord()
- ⏸️ Enum helpers
- Within an enumeration, each repeated name is an error at that element,
  including names that differ only in case. Separate enumerations can
  declare the same element name.
- Flag declarations reject explicit values and report overflow at the offending element.
- ⏸️ Low/High/Succ/Pred/Inc/Dec for enums

---

### Type Aliases and Subranges

An alias such as `type TFileName = String;` names an existing type.
An Integer subrange such as `type TDigit = 0..9;` adds inclusive limits.
Subranges are a go-dws AST interpreter extension in both language modes.
The [pinned compiler](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsCompiler.pas#L10894-L10905)
does not recognize a numeric range as a type declaration. Compiled go-dws
targets also reject these declarations during lowering.

```pascal
type T = 1..10;
var x: T := 5;
try
  x := 11;
except
  on E: Exception do PrintLn(E.Message);
end;
PrintLn(x);  // 5
```

The bounds must be ordered Integer constants that fit the host's signed
integer range. The default is the lower bound, including for fields, class
variables and new array elements. Variable initialization and assignment
check the full Integer at run time, even when the source is constant.
A failed write leaves the destination unchanged. An Integer copy of a
subrange value has independent storage and accepts any Integer.

For an array literal, use elements of the declared subrange type.
For example, `var a: array of T := [x];` works with `x: T` above.
An array literal such as `[5]` keeps its Integer element type and fails
the array conversion. See the [boundary and storage tests](../../pkg/dwscript/subrange_test.go).

---

## Object-Oriented Programming

### Classes

A class implementing a derived interface must list the base interface separately
to implement both. A subclass inherits its parent class’s implemented interfaces.
Listing the same interface twice is an error. Class declarations also reject cycles
and inheritance from a sealed class.

An inherited constructor can be called without a local declaration. To supply
an out-of-line implementation, declare it in the class first. Declare preconditions
on the root method of an override chain.

Override each abstract constructor with the same parameter list. A different
overload leaves that constructor abstract. Descendants inherit completed
overrides. An implicit parameterless constructor does not by itself trigger
an overload hint for an override.

Declare instance fields before inline methods that use them. This applies to
both bare names and `Self.Field`. Inherited fields remain visible. Out-of-line
implementations can use fields declared anywhere in the class.

Use `external` on a method only when its class is external. A standalone
external routine needs no `forward` directive. With hints enabled, an explicit
`forward` in a unit interface receives the usual implicit-forward hint.

Leave abstract methods without a body. Even `empty` counts as an implementation.
Supply a concrete `override` for each abstract overload in a subclass.
A new method with the same name or a `reintroduce` declaration leaves the
inherited virtual method abstract.

The compiler checks a named construction such as `TC.Create` against all
parts of `TC` and its ancestors. This also applies when go-dws knows the
class name before reading the declaration. Later fields and methods remain
unavailable at that point. An explicit forward declaration must be completed
before calling the constructor.

A `class of TC` variable can refer to a concrete descendant. In that case the
runtime checks the selected class before allocating an instance. A `try…except`
block can catch a failed construction.

Write `overload` before `virtual` or `override`. A later `overload` stops
parsing with `Name expected`. Match the declared parameters, return type
and `class` modifier in each out-of-line implementation.

Separate a method owner from its name with a dot. For a single non-overloaded
method declared as `function Read(n: Integer): Integer;`, the implementation
header `function T.Read;` inherits the parameters and result type. Writing
`function T.Read();` declares an explicit empty parameter list and requires
the result annotation.

Each concrete overload needs its own implementation, including overloaded
constructors. Implementations may appear in any order. Matching an interface
signature alone does not supply a method body. Hiding an inherited virtual
method without `override` or `reintroduce` produces a warning. A plain method
hides earlier overloads of that name. A subclass can extend the visible set with
`overload`. Calls with omitted parentheses follow the same visibility rule.

For a method call with arguments, the compiler first excludes inaccessible
overloads. If a class has a private `Pick(Integer)` and a public `Pick(Float)`,
an outside call to `obj.Pick(1)` uses the public method. The same call inside
the declaring class can use the private method. Pedantic unused-method hints
track private overloads separately.

Classes declared in the same named unit can access each other's private
and protected members. Free routines and unrelated classes outside the
unit have public access. Descendants in other units retain protected access.

In a class method, `Self` refers to the receiver's actual class. A virtual
call through `Self` can therefore reach an override on a descendant.
Adding the `static` directive removes `Self`. In a static method, reading
or writing an instance property by its bare name stops compilation.
Use an object reference such as `obj.Prop` to access the property.

Testing unrelated classes with `is` gives a warning and returns false.
An object cast with `as` accepts `nil` and raises a catchable exception for
an incompatible instance. A nonvirtual call such as `(obj as TBase).Show`
uses the implementation selected by `TBase`. Virtual calls still dispatch
on the instance.

You can use `flags` as a parameter name and read it in the routine body.
In a declaration such as `type TOptions = flags(Read, Write);`, it still
introduces a flag enumeration.

[Optional collections](host-units.md#classes) include `TStringBuilder`,
`TStrings`, `TStringList` and `TList`. Their host suite also exercises
[in-memory ZIP and DEFLATE](host-units.md#in-memory-compression). The
12 ClassesLib comparisons run separately from the language fixtures.

**Test Evidence**: `ClassesLib/`, Core OOP tests

#### DWScript Class Features
- Class declarations: `type TFoo = class ... end;`
- Inheritance: `type TBar = class(TFoo) ... end;`
- Fields (instance variables)
- Methods (functions, procedures)
- Constructors: `constructor Create;`
- Destructors: `destructor Destroy; override;`
- A discarded object result releases its reference at the end of the
  statement. Variables, fields, array elements and bound method pointers
  can keep the object alive. See [interface lifetimes](interfaces-guide.md#interface-variables-and-lifetime)
  for cleanup order, finalization limits and an executable example.
- Virtual methods: `procedure Foo; virtual;`
- Abstract methods: `procedure Bar; virtual; abstract;`
  A bare `abstract` in an ordinary class reports a declaration error and
  leaves the method in need of an implementation. Explicitly abstract
  classes accept the shorter form as a go-dws extension.
- Abstract classes
- Method override: `procedure Foo; override;`
  A bare `inherited` calls the overridden method. Calling an abstract
  ancestor method is an error. For an explicit `inherited ClassType`,
  the result identifies the dynamic class of the receiver. If `C` inherits
  `B.Run` and `B` overrides `A.Run`, calling `C.Run` enters `B.Run`.
  Both `inherited` and `inherited Run` there reach `A.Run` with `C` as
  the class receiver.
- `reintroduce` keyword
- Static fields: `class var FCount: Integer;`
- Class methods such as `class function GetCount: Integer;` can also be declared `static`.
- Visibility: `public`, `private`, `protected`, `published`
- Forward class declarations
- `Self` reference
- `inherited` keyword
- Polymorphism and dynamic dispatch
- Virtual constructors
- Class references (meta-classes): `TMyClassClass = class of TMyClass;`
- `is` operator (type checking)
- `as` operator (type casting)

#### go-dws Status
- ✅ Classes, inheritance, fields, methods
- ✅ Constructors, destructors
- ✅ Virtual/abstract/override
- ✅ Abstract classes
- ✅ Static fields/methods
- ✅ Visibility (public/private/protected)
- ✅ Self, inherited
- ✅ Polymorphism
- ✅ is/as operators
- ⏸️ `reintroduce` keyword
- ⏸️ `published` visibility
- ✅ Virtual constructors
- ✅ Constructor calls through class-reference (metaclass) variables

Calling a constructor on an existing instance runs its body and returns
the same instance. A virtual constructor dispatches through the runtime
class. The compiler warns about instance calls outside constructors.
A named metaclass type such as `type TRef = class of TItem` denotes its
bound class when used as a value. For example, `var c := TRef` allows
`c.Create()` to construct a TItem. An array can also store class references. Its
elements can hold a compatible class or `nil`.

A constructor marked `overload` keeps inherited candidates visible.
If several constructors match the arguments equally well, the one
declared closest to the receiver's static type wins. An empty subclass
keeps that order. In this example all three calls run `A.Create`, printing
`778`. The empty calls use the declared 7. Removing `= 7` leaves
`TObject.Create` available for empty calls and only the last call prints.

```pascal
type A = class
  constructor Create(N: Integer = 7); overload; begin Print(N); end;
end;
type B = class(A) end;
type C = class(B) end;
C.Create;
C.Create();
C.Create(8);
```

An unmarked constructor hides inherited constructors of the same name.
Declaring two overloads on one class that both accept no arguments is
ambiguous. For `new` the compiler looks for a `default` constructor, then
`Create`, at each level before moving to the parent. A written `.Create()`
always selects the name `Create`. Through a metaclass, the static signature
supplies omitted arguments even when a virtual override runs.

A declaration such as `Count: Integer; readonly;` allows initialization
and assignment in the declaring class's constructor. Other methods and
descendant constructors cannot assign the field directly. A property can
read the field but cannot name it as its writer.

Constructor results can receive a field or property assignment directly:
`TItem.Create.Value := 42` and `TItem.Create().Value := 42` both construct an
instance and assign its `Value`. The receiver and constructor run once for both
simple and compound member assignments, such as `TItem.Create.Value += 2`.
Bare inherited and named constructors work too, including calls through a
metaclass variable. Bare free-function receivers also work: `Make.Value := 42`
matches `Make().Value := 42`.

A field passed as a `var` argument, such as `Mutate(TItem.Create.Value)`, stays
bound to the instance created for that argument. Reads observe changes made to
the field through other aliases. Receiver failures stop the assignment or call;
failed property reads, right-hand sides, and compound operations skip the write.

---

### Properties

**Test Evidence**: `PropertyExpressionsPass/`, `PropertyExpressionsFail/`, Core OOP tests

#### DWScript Property Features
- Simple properties: `property Name: String read FName write FName;`
- Field-backed: `property Count: Integer read FCount;`
- Method-backed: `property Value: Integer read GetValue write SetValue;`
- Read-only: `property ID: Integer read FID;`
- Write-only: `property Output: String write SetOutput;`
- Indexed properties: `property Items[i: Integer]: String read GetItem write SetItem;`
- Default indexed properties: `property Items[i: Integer]: String ...; default;`
- Multi-dimensional indexed: `property Data[x, y: Integer]: Float ...;`
- Expression-based getters: `property Doubled: Integer read (FValue * 2);`
- Expression-based setters: `property Half: Integer write (FValue := Value * 2);`
- Class properties (static): `class property Count: Integer read FCount;`
- External names (JSON key): `property Test: Integer external 'test' read FTest;`
- Descriptions: `property Value: Integer read FValue description 'The current value';`
- Property arrays
- Property overriding in inheritance

#### go-dws Status
- ✅ Simple properties (field/method-backed)
- ✅ Read-only, write-only
- ✅ Auto-properties (a bare `property Alpha: Integer;` gets a synthesized `FAlpha`)
- An ordinary property can read a class constant, use a class variable or
  invoke a class method. The getter and setter are checked independently.
  An instance field still needs an object. Class storage belongs to its
  declaring class, while virtual class accessors dispatch on the receiver.
- Class variable assignments are visible to nested calls immediately. An
  exception or runtime error later in a property accessor leaves earlier
  writes visible to the handler. [Record class variables](records.md)
  follow the same rule.
- A field-backed instance property needs an object even when it returns
  a class reference. A class constant or class variable can supply that
  reference through the class name.
- ✅ Property inheritance
- A subclass method can hide an inherited property. A receiver declared
  as the base class or cast to it still selects the property.
- Inside a record method, `Prop := value` and `Prop[i] := value` use the
  record's setter unless a local declaration shadows the property.
- For `outer.Sub[key] := value`, the receiver is evaluated once before the
  index and value. A nonvirtual indexed getter or method-backed setter
  can run with nil `Self`. Accessing an instance field inside the method
  raises an error. Virtual accessors require an instance.
- Reads and writes of reintroduced properties accept empty parentheses in
  `obj.Prop()`, `Prop()` and `inherited Prop()`. For an indexed property,
  `obj.Prop()[i, j]` supplies both arguments to the accessor. A subsequent
  bracket group indexes the getter result. The receiver is evaluated once.
  Use [a second pair of parentheses](error-messages.md#compatibility-writes-and-callback-properties)
  to invoke a returned callback explicitly.
- A property can declare a constant such as `property Size: Integer read FSize default 7;`.
  The compiler checks it against the property type and retains it as metadata.
  The backing field keeps its own initial value. A separate `; default;` after
  an indexed property makes it the default indexer.
- A grouped receiver can be an assignment target, as in
  `(obj as TTest).Prop := 2` or `(obj).Items[i].Prop := 42`. The latter
  evaluates the receiver and index once before calling the setter.
- An external class cannot declare parenthesized expression getters or setters.
  A property in an ordinary class can still combine an external JSON name
  with expression accessors.
- A routine declared with `external property` needs a result type and accepts
  zero or one parameter. The optional external name precedes `property`.
- Reading a non-callable property as a standalone statement is invalid.
  Use its value in an expression or assign to a writable property.
- A class property declaration can combine explicit indices with a typed
  constant, as in `property Items[I: String]: String index 7 read GetItem write SetItem;`.
  The getter receives `I` and then `7`. The setter receives the assigned value
  next. [Trailing defaults](error-messages.md#property-and-operator-declarations)
  fill any remaining parameters. The same order applies to a default indexer.
- ✅ Indexed properties, including multi-index `Data[x, y: Integer]`
- ✅ Class/interface/record index declarations preserve grouped `var`/`const` modes,
  validate accessor mode agreement and round-trip through source printing.
- ✅ Named, inline and anonymous record index declarations retain names, types,
  modes and class/default flags. Record accessor checks preserve type, mode,
  default-value and count priority, including forwarded accessor signatures.
  [Named and default accesses](records.md#indexed-property-declarations) pass
  writable indices through getters and setters, including through type aliases,
  expression accessors and forwarded properties.
- ✅ Class accessor index defaults must match the property declaration after
  type/mode agreement; setter Value and implicit index defaults remain exempt.
  Selected inherited/forwarded signatures own these checks. Interface declaration
  default metadata remains incomplete.
- ✅ Ordinary class named/default `var` indices retain live caller storage. Eligible
  method/expression setters capture their receiver and indices before the RHS;
  later container rebinding keeps the captured slot and index exceptions skip the RHS.
  Checked and unchecked calls preserve the declared receiver type through
  fields and indexed results. An applicable helper can hide a class property.
  Opaque unchecked default receivers, general cast-index dispatch and
  indexed field writers remain open.
- ✅ Interface named/default indices retain live caller storage, using the static
  interface accessor contract. Eligible writes capture receiver and indices before
  the RHS; existing Go compound paths reuse those references. Checked inherited and
  compatibility reads retain lexical accessor ownership and original errors.
- ✅ Checked default interface indexing after typed expressions and array elements
  keeps one declared comma group and separate receiver/result brackets. Static
  accessor selection and original slots survive later receiver/container rebinding.
  Empty groups retain ordinary count recovery; declined probes record receivers once.
  Class-element interface-array coercion and opaque unchecked interface receivers
  remain open.
- ✅ Class/default/interface and inherited compatibility index checking retains
  parentheses and reports the first unread operator for a `var` index. Use `(i)`
  to retain variable storage; `(i + 1)` consumes the expression but cannot supply
  writable storage. Late type, mode, parameter-name and count checks use the
  selected accessor. Field writers keep their separate assignment rules.
- ✅ Default properties (`obj[i]` for read and write)
- ✅ Expression-based getters and setters, on plain and indexed properties.
  An indexed accessor expression sees the index parameters by name:
  `property Arr[i: Integer]: Integer read (F[i]) write (F[i]);`
- ✅ Tested expression writers support compound assignments, blocks, conditionals,
  loops, case and try instructions. Empty writers remain writable no-ops without
  backing storage. Class/record writer grouping survives printing and execution.
  Remaining instruction optimization, record/helper constant classification and
  malformed record recovery are open.
- ✅ Class properties, reachable through the metaclass and through an instance.
  They are not virtual: `TBase(sub).ClassProp` reads `TBase`'s declaration.
- ✅ An indexed property whose accessor is a `class function` / `class procedure` is
  readable and writable both through an instance and through the class name
  (`TConvert.Prop[i]`). Reaching an indexed property through the class name when its
  accessor is an *instance* method is a compile-time error, the same one the
  non-indexed path reports.
- ✅ A write specifier that names an lvalue rather than an accessor is shorthand for
  assigning to it: `write (FBase.Prop)` means `write (FBase.Prop := Value)`.
- ✅ `external 'name'` renames the property's key in JSON serialization
- ✅ Literal property descriptions, including empty text, quotes and line breaks.
  The description precedes `reintroduce` and the declaration semicolon; source
  printing preserves its text and presence.
- ✅ A read/write specifier can name another property
  (`property Mapped: Integer read Prop write Prop`). The referenced property must
  support the requested access mode.

---

### Interfaces

**Test Evidence**: `InterfacesPass/`, `InterfacesFail/`

#### DWScript Interface Features
- Interface declarations: `type IFoo = interface ... end;`
- Interface methods
- Interface properties
- Interface inheritance: `type IBar = interface(IFoo) ... end;`
- Multiple interface implementation
- Interface GUIDs: `type IFoo = interface ['{GUID}'] ... end;`
- `implements` clause (interface delegation)
- Interface as/is operators
- Interface method resolution clauses
- Interface helpers

#### go-dws Status
- ✅ Interface declarations
- ✅ Interface methods
- ✅ Interface inheritance
- ✅ Multiple implementation
- ✅ as/is operators
- ✅ Named/default indexed interface properties, including checked typed
  expression/aggregate receivers and caller references
- ⏸️ Remaining interface property contexts
- ⏸️ GUIDs
- ⏸️ `implements` (delegation)
- ⏸️ Method resolution clauses
- The compiler checks the target of an `interface helper` declaration.

---

### Inner Classes

**Test Evidence**: `InnerClassesPass/`, `InnerClassesFail/`

#### DWScript Feature
- Nested class declarations
- Inner classes can access outer class members
- Outer class can instantiate inner classes

#### go-dws Status
- ⏸️ Inner/nested classes

---

### Partial Classes

**Test Evidence**: `SimpleScripts/partial_class*.pas`, compile/run continuation regressions

#### DWScript Feature
- Split class declaration across multiple files/sections
- `type TFoo = partial class ... end;`

#### go-dws Status
- Partial declarations share fields, initializers and methods in one class.
- A declaration without `partial` can extend an existing partial class and emits
  the hint `Previous declaration of class was "partial"`.
- The class remains partial, so later declarations can continue extending it.
- Both `partial class` and `class partial` work. Put modifiers before the
  trailing `partial`, as in `class abstract partial(TBase)`. Later declarations
  may omit or repeat existing modifiers. Adding a modifier or changing the
  ancestor reports an error.
- Member names are case-insensitive across all parts. A field and a property
  cannot share a name. The diagnostic names the earlier member.
- Declare local method overloads with `overload`. A second local declaration
  without the directive can trigger a hint even when both declarations use
  `override`. Supply a body for each concrete prototype.

---

### Helpers

**Test Evidence**: `HelpersPass/`, `HelpersFail/`

#### DWScript Helper Features
- Class helpers: `type TObjectHelper = class helper for TObject`
- Record helpers: `type TPointHelper = record helper for TPoint`
- Type helpers: Extend primitive types
- Helper methods
- Helper properties
- Multiple helpers (last wins)

#### go-dws Status
- [Helper declarations](helpers.md#syntax) check class, record and interface targets.
- Public type helpers become available through a unit's `uses` clause.
  Among unrelated helpers, local declarations take priority, followed by
  directly imported helpers and then helpers from transitive dependencies.
  A helper's `class const` can initialize another constant through the target
  type, as in `const Message = TMyArray.Hello;`. The constant keeps its own
  type and uses the values in scope where the helper was declared.
- Private helpers and helpers from ordinary transitive dependencies stay
  hidden. A routine declared before an import cannot use that import's helper.

---

## Advanced Language Features

### Operator Overloading

**Test Evidence**: `OperatorOverloadPass/`, `OperatorOverloadFail/`

#### DWScript Operator Overloading Features
- Binary operators: `operator + (a, b: TVector): TVector;`
- Unary operators: `operator - (a: TVector): TVector;`
- Comparison operators: `operator = (a, b: TVector): Boolean;`
- Implicit conversions: `operator implicit (x: Float): TVector;`
- Explicit conversions: `operator explicit (v: TVector): String;`
- `in` operator overloading
- Assignment operators (not directly overloadable, but via properties)
- Global operator declarations
- Class operator declarations
- Operator symbols: `+`, `-`, `*`, `/`, `=`, `<>`, `==`, `!=`, `<`, `>`, `<=`, `>=`, `<<`, `>>`, `**`, `in`, `[]`

#### go-dws Status
- ✅ Binary operators
- ✅ Unary operators
- ✅ Comparison operators
- ✅ Implicit/explicit conversions
- ✅ `in` operator
- ✅ Global and class operators
- The compiler checks local operator declarations in their enclosing block
  or routine. Runtime dispatch still uses a global registry.
- ✅ `==`, `!=`, `<<`, and `>>` expressions with matching operator overloads
- ✅ Qualified helper bindings (`uses THelper.Method`) and builtin conversion bindings
- ⏸️ `**` (power) operator
- ⏸️ `[]` (indexer) operator overloading

---

### Generics

**Test Evidence**: `GenericsPass/`, `GenericsFail/`

#### DWScript Generic Features
- Generic classes: `type TList<T> = class ... end;`
- Generic records: `type TPair<K, V> = record ... end;`
- Generic interfaces: `type IComparable<T> = interface ... end;`
- Generic methods: `function Max<T>(a, b: T): T;`
- Type constraints: `type TList<T: TObject> = class ...`
- Multiple type parameters: `type TDictionary<K, V> = class ...`
- Generic type inference
- Generic operators

#### go-dws Status
- ✅ Generic classes, records, interfaces and array aliases; multiple type
  parameters; nested type arguments (`TA<TB<Integer>>`, in both type and
  expression position); generic instantiations in a class inheritance list
  (`class (ITest<Integer>)`); generic function-pointer types; and out-of-line
  generic method bodies (`function TTest<T>.Foo`), including constructors and
  class methods. Measured: GenericsPass 23/23.
- Use `T: record` for a record argument or `T: TBase` for a class and its
  descendants. Separate constrained parameters with a semicolon, as in
  `TPair<T: TBase; U: record>`. The compiler checks argument counts, repeated
  parameter names and constraint names. A failed operator specialization
  in a generic class can point to the instantiation and then to the assignment
  in the original body.
- Repeat the declared type parameter names in an out-of-line method header.
  A spelling mismatch reports an error even on an unused template. Case-only
  differences can produce a hint.
- Declare a generic type once per scope. If you declare `TBox<T>` and then
  `tBox<U>` in the same scope, the compiler reports the second name even
  if you already used the first declaration. The check also runs with
  type checking disabled. You can use both `TBox<Integer>` and
  `TBox<String>` from one declaration. Separate `begin … end` blocks can
  each define a local `TBox<T>` with different fields.
  A forward declaration such as `TBox<T> = class;` or `IBox<T> = interface;`
  can be completed once, with the same number of type parameters.
- A template resolves other templates where it was declared. For example,
  if `TOuter<T>` has a field of type `TBox<T>`, declaring a different
  `TBox<T>` inside a procedure leaves that field unchanged. You can still
  pass a local type explicitly, as in `TOuter<TLocal>`.
- In `TBox<T>`, the compiler substitutes the concrete type for `T` in type
  references such as `Default(T)`. A selector such as `item.T` keeps its
  original name. Local variables can shadow a type parameter in expressions.
- A specialization may refer to itself. For example, a field of type
  `TG<T>` in `TG<T>` reuses the current specialization. A field of type
  `TG<TG<T>>` keeps demanding new ones. The compiler allows up to 32 active
  expansions, 1,024 distinct specializations and 1 MiB of normalized
  specialization names per program. Structured type arguments copied into a
  single specialization are limited to 1 MiB of names as well. The compiler
  reports `E_GENERICS_LIMIT` at the reference that exceeds a limit, even with
  type checking disabled.
- Generic types pass all 23 GenericsPass and eight GenericsFail fixtures.
  Generic methods on a non-generic type such as `function Max<T>(a, b: T): T`
  remain unsupported. The fixtures do not establish full type inference or
  coverage of all combinations of constraints.

---

### Lambda Expressions / Anonymous Methods

**Test Evidence**: `LambdaPass/`, `LambdaFail/`

#### DWScript Lambda Features
- Anonymous procedures: `procedure (x: Integer) begin ... end`
- Anonymous functions: `function (x: Integer): Integer begin ... end`
- Lambda syntax: `x => x * 2`
- Closures (capture variables)
- Method references
- Lambda as parameters
- Lambda as return values

#### go-dws Status
- ⏸️ Lambdas/anonymous methods

---

### Delegates

**Test Evidence**: `DelegateLib/`

#### DWScript Delegate Features
- Delegate type declarations
- Event handlers
- Multicast delegates
- Delegate invocation

#### go-dws Status
- [Single-handler events](host-units.md#holding-an-event-between-calls)
  and typed callbacks match all 13 DelegateLib drivers with the optional
  test host. The comparison does not cover multicast delegates.

---

### Function/Method Pointers

**Test Evidence**: Language docs, core tests

#### DWScript Features
- Procedural types: `type TProc = procedure(x: Integer);`
- Function types: `type TFunc = function(x: Integer): Integer;`
- Method pointers: `type TMethod = procedure(x: Integer) of object;`
- Assignment to variables
- Pass as parameters
- Call through pointer

#### go-dws Status
A nested routine can initialize a procedure variable through its name or
explicit address. Both forms count as references. See the [local delegate
compatibility note](../decisions/known-divergences.md#supported-extensions).

Typed function pointers can select a signature for `@IntToStr`, `@StrToInt`
and `@FloatToStr`. An inferred variable keeps both signatures until a typed
use selects one. Reading the inferred variable directly in `Assigned` or calling
it without first selecting a signature reports ambiguous overloads.

```pascal
type TDecimal = function(i: Integer): String;
type TBase = function(i, base: Integer): String;
var p := @IntToStr;
var decimal: TDecimal := p;
var convert: TBase := p;
PrintLn(decimal(5));    // 5
PrintLn(convert(5, 2)); // 101
```

This selection applies to these three builtins. User-defined overload sets
still need separate dispatch support. `IntToHex` accepts optional arguments
through a single function pointer.

---

### Exception Handling

**Test Evidence**: Core exception tests

#### DWScript Exception Features
- `try..except..end` blocks
- `try..finally..end` blocks
- `try..except..finally..end` combined
- `on E: ExceptionType do` handlers
- Multiple exception handlers
- Bare `except` (catch-all)
- `raise` statement
- Bare `raise` (re-throw)
- Exception class hierarchy
- Custom exception classes
- Exception properties: Message, StackTrace

#### go-dws Status
- ✅ try/except/finally
- ✅ on E: Type do handlers
- ✅ Bare except
- ✅ raise statement
- ✅ Bare raise
- ✅ Exception hierarchy
- `EDelphi.Create(Cls, Msg)` sets `ExceptionClass` and `Message`. The
  `ExceptionClass` property is writable. An `on e: EDelphi do` handler
  shadows an outer `e` only for the duration of that handler.
- ⏸️ StackTrace property (basic support)

---

### Associative Arrays / Dictionaries

**Test Evidence**: `AssociativePass/`, `AssociativeFail/`

#### DWScript Features
- Associative array syntax: `array[String] of Integer`
- Key-value access: `myDict['key'] := value;`
- Built-in dictionary methods
- Iteration over keys/values

#### go-dws Status
- ✅ Declaration, key-value read/write, `Keys`, `Length`/`Count`, `Clear`, `Delete(key)`
- ✅ A Variant index is converted to the declared key type, so a slot written through a
  Variant holding `123` in an `array [String] of T` is found again as `a['123']`
- ✅ Object lifetime (ARC): the map holds a reference to every key and value it stores.
  Overwriting a slot destroys the displaced value, `Delete` and `Clear` destroy the entries
  they remove, and a map still bound at program end releases what it owns. An object that a
  variable still references is not destroyed by any of these.
- ✅ Nested lvalue vivification through a key (`a[k].field := v`, `a[k][j] := v`)
- ⏸️ DWScript's hash iteration order for `Keys`

##### Associative-array key vivification

Reading a key that is not present yields the element type's zero value and leaves the map
untouched, so a plain read never grows it:

```dws
var a : array[String] of Integer;
PrintLn(a['nope']);   // 0
PrintLn(a.Length);    // 0
```

Reaching a missing key from an **lvalue**, or from a receiver whose method mutates it in place,
inserts the slot first, so the nested write is stored rather than lost:

```dws
type TRec = record S : String; end;
var r : array[Integer] of TRec;
r[2].S := 'hello';            // inserts key 2, then writes the field
PrintLn(r[2].S);              // hello

var m : array[String] of array of String;
m['alpha'].Add('beta');       // inserts 'alpha', then appends to the stored array
PrintLn(m.Keys.Join(','));    // alpha
```

The same rule applies to nested indexing (`sa[1][1] := 123`) and to JSON values reached through
an index or a member (`a[0].TEST := 3`, `v.List[0] := 'zero'`), which are always the live node.

---

### Contracts (Design by Contract)

The evaluator and compiled targets implement routine preconditions (`require`),
postconditions (`ensure`) and snapshots (`old`). See the [contract guide](contracts.md)
and [execution tests](../../internal/lower/contracts_test.go).

The [class `invariants` clause](contracts.md#class-invariants) is a parser-only
extension. `Invariants` can also name an ordinary field.

---

### Attributes

See [diagnostics](../../internal/frontend/attribute_diagnostics_test.go),
[member bindings](../../internal/frontend/member_attributes_test.go) and
[formatter checks](../../pkg/printer/attributes_test.go).

#### DWScript Features
- Attribute declarations: `[AttributeName]`
- Class attributes
- Method attributes
- Property attributes
- RTTI access to attributes

#### go-dws Status
A bracketed constructor can precede a type name or a class field, property
or method. Write the brackets after the visibility keyword and before any
`class` modifier. The compiler tries `AuditAttribute` for `[Audit]` when it
derives from `TCustomAttribute`. Repeated attributes keep their order.

```pascal
type AuditAttribute = class(TCustomAttribute);
type [Audit] TEntry = class
   published
      [Audit][TCustomAttribute()] Value: Integer;
      [Audit] property Item: Integer read Value;
end;
```

The AST stores each list on the declaration's `Identifier.Attributes`.
Names grouped in a single field declaration share the list. Both formatter
profiles preserve the brackets and keep auto-properties in their original
shorthand. A constant, visibility change or class end cannot receive
pending attributes. Checking an attribute does not execute its constructor.
Install [script reflection](host-units.md#script-reflection) to inspect
class attributes through `TypeOf` and `RTTIRawAttributes`.

---

### Units and Namespaces

**Test Evidence**: `uses` clause in scripts

#### DWScript Features
- `unit` declarations
- `uses` clauses
- Unit initialization/finalization sections
- Namespaces (dot notation): `MyNamespace.MyClass`
- Unit aliasing: `uses MyUnit as MU;`

#### go-dws Status
- ✅ Unit declarations and program-level `uses`, with dependency-ordered semantic analysis
- ✅ Exported types, constants, variables, and functions; implementation-private declarations
- ✅ Unit initialization/finalization and qualified function calls
  - Acyclic dependencies initialize before their importers. For independent units,
    `uses A, B;` initializes B then A. Finalization runs in reverse order.
- Each run creates separate storage for each unit's exported variables.
  In a program with `uses A, B;` where both export `Value`, the bare name
  refers to `B.Value` until a local declaration shadows it. `A.Value := 1`,
  `Inc(A.Value)` and passing `A.Value` to a `var` parameter all update the
  same variable in A. Unit routines and lifecycle sections keep access to
  their own variables even when the caller uses the same names.
- Units may import each other when at least one import in each cycle is in an
  explicit `implementation` section. The compiler makes the required interfaces
  available before checking routine bodies. An interface-only cycle reports
  the import that closes the loop.
- A method body belongs in the unit that declares its class. A local
  continuation of a partial class can implement methods there.
- An imported routine gets its default arguments from the selected interface
  declaration. For example, `procedure P(x: Integer = 7);` can be implemented
  as `procedure P(x: Integer);`. Both `P()` and `MyUnit.P()` supply 7.
  An explicit argument is evaluated in the calling scope.
- In an embedding application, `engine.CompileNamed(filename, source)` searches the
  main file's directory for units. Pass `dwscript.WithUnitSearchPaths` to choose
  the search directories explicitly. The CLI searches the script directory and its
  configured unit paths. Both engines check unit dependencies at compilation.
- Unit file lookup prefers exact spelling within each extension and accepts mixed
  case. A missing dependency points to its name in the importing unit. The compiler
  continues through the remaining imports so one run can report multiple missing units.
- A namespace unit such as `unit namespace Lib.All; uses Lib.Text, Lib.Math;`
  makes its public dependencies visible to importers. Ordinary units keep those
  dependencies private. An import of a deprecated unit produces a warning.
- Declare a generic type in the interface to let importers specialize it.
  For example, if `Boxes` exports `TBox<T>`, a script can write
  `uses Boxes; var b: TBox<Integer>;`. A template declared in the
  implementation stays private. Two units can each have a private
  `TBox<Integer>` with different fields and independent class variables.
  A public generic method can call a private helper in its own unit.
- Everything a template names itself, including ancestors, interfaces, constants
  and helpers, comes from its declaring unit. The caller does not need to import
  those names and cannot replace them. `TBox<TVal>` is one class in every unit,
  so `is`, `as` and class variables work across units. Complete a generic forward
  declaration in the section that contains it.
- The caller must be able to name the type it passes to a template.
  The compiler resolves a constraint such as `T: TBase` in the unit
  that declares the template. With `dwscript.WithTypeCheck(false)`,
  compilation still loads imports and specializes templates. A missing
  unit now fails during `Compile` before an application calls `Run`.
- Dotted unit names can qualify calls. With both `Lib` and `Lib.Text` imported,
  `Lib.Text.FormatValue()` selects the routine in `Lib.Text`. A local variable
  named `Lib` takes precedence. Classes can use a qualified ancestor name.
- A unit can serve as the main source. The CLI and embedding API load
  dependencies from both its interface and implementation sections.
- A routine implementation must match its interface declaration in parameter
  order, resolved types, parameter modes (value, `var`, `const` or `lazy`) and
  result type. A type alias is allowed. Adding `var` only in the implementation
  produces a compile error even when the caller passes a variable.
- Each exported overload takes one implementation. Bodies can appear in
  any order. A second body for the same signature produces an error at
  that body, even when the names differ only in case. A different overload
  that still needs a body gets its own missing-implementation diagnostic.
- Public routines marked `overload` can contribute signatures from several
  directly imported units. A private implementation overload remains local.
  Calls retain the routine or builtin visible where the call was written.
- Declare methods in the unit interface and put their bodies in the
  implementation section. Inline and qualified method bodies in the
  interface both produce a diagnostic.
- Inside an explicit implementation section, a routine can declare local
  procedures and functions before its `begin`. An explicit `forward` on an
  imported interface routine produces a hint when hints are enabled.
- A unit's initialization section can read every entry in a grouped
  `resourcestring` declaration. Assigning to an entry reports an error at its name.
- Variables in an explicit `implementation` section belong to that unit.
  Initialization, routines and finalization share their values for one execution.
  Running the compiled program again starts with fresh values.
- A private class can share its name with a public class in another unit.
  A unit that continues a partial class in its interface exports the merged class.
- Executable statements belong in routine bodies, initialization or finalization
  when a unit has explicit sections. The compiler reports misplaced statements
  and repeated implementation sections, then checks for missing routine bodies.
  Unknown compiler switches in imported units include the unit name and position.
- Explicit `uses MyUnit as MU` aliases remain incomplete.

---

### RTTI (Runtime Type Information)

**Test Evidence**: `FunctionsRTTI/`

#### DWScript RTTI Features
- `TypeOf(obj)` - Get type information
- `ClassOf(class)` - Get class reference
- Type name access
- Property enumeration
- Method enumeration
- Field enumeration
- Attribute access
- Dynamic instantiation
- Dynamic method invocation

#### go-dws Status
The opt-in [System.RTTI unit](host-units.md#script-reflection) supports
all six `FunctionsRTTI` examples. Use `TypeOf` and `RTTIRawAttributes` for
class attributes, published fields, properties, method calls and event
assignment. The unit exposes script declarations only. Delphi RTTI and
reflection over Go objects are outside its scope.

---

## Built-in Libraries

### String Functions

**Test Evidence**: `FunctionsString/`

#### DWScript String Functions
- `Length(s)` - String length
- `Copy(s, start, count)` - Substring
- `Concat(s1, s2, ...)` - Concatenation
- `Pos(substr, s)` and `Pos(substr, s, offset)` return the first match
  at or after the one-based starting position, or 0 for no match. Positions
  count [Unicode code points](../decisions/string-encoding.md), just like
  `Copy`. Both `Pos('b', 'äbc')` and `Pos('b', 'äbc', 1)` return 2, so
  `Copy('äbc', Pos('b', 'äbc'), 1)` returns `'b'`. A supplementary character
  such as `😀` also occupies one position.
  An empty search string returns 1 for a nonempty source only when the
  offset is omitted. Otherwise an empty search string returns 0.
- `Insert(source, s, pos)` - Insert string
- `Delete(var s, pos, count)` - Delete substring
- `UpperCase(s)` - Convert to uppercase
- `LowerCase(s)` - Convert to lowercase
- `Trim(s)`, `TrimLeft(s)`, `TrimRight(s)` - Remove whitespace
- `StringReplace(s, old, new)` - Replace substring
- `Format(fmt, args)` - String formatting
- `IntToStr(i)`, `FloatToStr(f)`, `BoolToStr(b)` - Type to string
- Use `StrToInt`, `StrToFloat` and `StrToBool` to parse strings. A direct
  cast from String to those scalar types is a compile error. go-dws retains
  `String(42)` and `String(3.14)` for numeric formatting. Use `BoolToStr`
  for Boolean values.
- `StrToInt(s)`, `StrToFloat(s)`, `StrToBool(s)` - String to type
- `Chr(i)`, `Ord(c)` - Char/ASCII conversion
- `StringOfChar(c, count)` - Repeat character
- `ReverseString(s)` - Reverse string
- `CompareStr(s1, s2)`, `CompareText(s1, s2)` - String comparison
- `AnsiUpperCase`, `AnsiLowerCase` - Locale-aware case conversion

#### go-dws Status
- ✅ Length, Copy, Concat, Pos, UpperCase, LowerCase
- ✅ `s.Low`, `s.High`, and `s.Length`, each also callable with `()`; string bounds are
  one-based, and `High` is zero for an empty string. Length follows go-dws's rune-based
  [string encoding decision](../decisions/string-encoding.md).
- ✅ IntToStr, StrToInt, FloatToStr, StrToFloat
- ✅ Insert, Delete, Trim, TrimLeft, TrimRight, StringReplace, Format
- ✅ Chr, Ord, StringOfChar, ReverseString, CompareStr, CompareText

---

### Math Functions

**Test Evidence**: `FunctionsMath/`, `FunctionsMath3D/`, `FunctionsMathComplex/`, `BigInteger/`

#### DWScript Math Functions
- **Basic**: `Abs`, `Sqrt`, `Sqr` (square), `Power`, `Exp`, `Ln`, `Log10`, `Log2`
- **Trigonometric**: `Sin`, `Cos`, `Tan`, `ArcSin`, `ArcCos`, `ArcTan`, `ArcTan2`
- **Hyperbolic**: `Sinh`, `Cosh`, `Tanh`
- **Rounding**: `Round`, `Trunc`, `Ceil`, `Floor`, `Frac` (fractional part), `Int` (integer part)
- **Random**: `Random`, `RandomInt(max)`, `Randomize`, `RandSeed`, `RandG` / `RandG(mean, stdDev)`
- **Geodesy**: `Haversine(lat1, lon1, lat2, lon2 [, radius])` (default radius 6371 km)
- **Min/Max**: `Min`, `Max`, `MinInt`, `MaxInt`
- **Sign**: `Sign` (returns -1/0/1)
- **Angles**: `DegToRad`, `RadToDeg`
- **3D Math**: Vector/matrix operations
- **Complex**: Complex number operations
- **Statistics**: `Mean`, `Variance`, `StdDev`
- **BigInteger**: Arbitrary precision integers

#### go-dws Status
- ✅ Abs, Sqrt, Sin, Cos, Tan, Ln, Exp, Round, Trunc, Random, Randomize
- Numeric constants support `Trunc`, `Round`, `Ceil` and `Floor`. `Trunc`
  discards the fractional part toward zero. `Round` rounds ties to the
  nearest even integer, so `Round(2.5)` is 2 and `Round(3.5)` is 4.
- ✅ `Abs` of a Variant; `Succ`/`Pred(x, delta)` and `Inc`/`Dec` with Variant deltas; `Haversine` radius; `RandG(mean, stdDev)`
- ✅ RandomInt, SetRandSeed, RandSeed (deprecated, warns like upstream): the generator is
  DWScript's xorshift64, so a seeded script reproduces upstream's sequence exactly. An unseeded
  run starts from the `SetRandSeed(0)` state rather than a random one, so it is reproducible.
- ✅ Sqr, Power, Log10, Log2, ArcSin, ArcCos, ArcTan, Sinh, Cosh, Tanh
- ✅ Ceil, Floor, Frac, Int, Min, Max, Sign, DegToRad, RadToDeg
- ✅ [Optional numeric units](host-units.md#numeric-libraries) supply
  four-component vectors, complex arithmetic and arbitrary-precision integers.
  Each unit requires explicit registration.
- ⏸️ Matrices and additional statistical functions

---

### Array Functions

**Test Evidence**: `ArrayPass/`

#### DWScript Array Functions
- `Length(arr)` - Array length
- `SetLength(var arr, len)` - Resize dynamic array
- `Low(arr)`, `High(arr)` - Bounds
- `Copy(arr)` - Copy array
- `Reverse(var arr)` - Reverse in place
- `IndexOf(arr, value)` - Find index
- `Contains(arr, value)` - Test membership
- `Sort(var arr)` - Sort array
- `Map(arr, func)` - Map function over array
- `Filter(arr, predicate)` - Filter array
- `Reduce(arr, func, init)` - Reduce array

#### go-dws Status
- ✅ Length, SetLength, Low, High, Add, Delete
- ✅ Copy, Reverse, IndexOf, Contains, Sort
- ✅ Map, Filter, Reduce

---

### DateTime Functions

**Test Evidence**: `FunctionsTime/`

#### DWScript DateTime Functions
- `Now` - Current date/time
- `Date` - Current date
- `Time` - Current time
- `EncodeDate(y, m, d)` - Create date
- `EncodeTime(h, m, s, ms)` - Create time
- `DecodeDate(dt)` - Extract year/month/day
- `DecodeTime(dt)` - Extract hour/minute/second
- `DateToStr(dt)`, `TimeToStr(t)`, `DateTimeToStr(dt)` - Format
- `StrToDate(s)`, `StrToTime(s)`, `StrToDateTime(s)` - Parse
- `FormatDateTime(fmt, dt)` - Custom formatting
- `DayOfWeek(dt)`, `DayOfYear(dt)` - Calculations
- `IncYear/Month/Day/Hour/Minute/Second` - Date arithmetic
- `YearsBetween`, `MonthsBetween`, `DaysBetween` - Differences
- `Sleep(ms)` - Delay execution

#### go-dws Status
- ⏸️ DateTime functions (not started)

---

### File I/O Functions

**Test Evidence**: `FunctionsFile/`

#### DWScript File Functions
- **Text files**: `AssignFile`, `Reset`, `Rewrite`, `Append`, `CloseFile`, `ReadLn`, `WriteLn`, `Eof`
- **Binary files**: `BlockRead`, `BlockWrite`, `Seek`, `FilePos`, `FileSize`
- **File system**: `FileExists`, `DirectoryExists`, `DeleteFile`, `RenameFile`, `CreateDir`, `RemoveDir`
- **File attributes**: `GetFileSize`, `GetFileDate`, `SetFileDate`
- **Path functions**: `ExtractFilePath`, `ExtractFileName`, `ExtractFileExt`, `ChangeFileExt`
- **Directory listing**: `FindFirst`, `FindNext`, `FindClose`

#### go-dws Status
- `LoadTextFromFile(path)` and `SaveTextToFile(path, text)` use the
  [platform filesystem](../../README.md#filesystem-access). Native builds
  use the host filesystem by default.
- [System.FilePaths](host-units.md#pure-path-operations) supplies the four
  path routines without filesystem access. The optional host check compares
  `changefileext` and `extract` and lists 13 other file drivers separately.
- [System.IniFiles](host-units.md#in-memory-ini-files) provides
  `TIniFile.CreateInMemory` for the two IniFileLib drivers. It has no
  backing file.

---

### Variant Functions

**Test Evidence**: `FunctionsVariant/`

An uninitialized Variant and one cleared by `VarClear` both represent
`Unassigned`. Scalar casts and typed initializers use these values.

| Variant state | Integer | Float | Boolean | String |
| --- | --- | --- | --- | --- |
| `Unassigned` | 0 | 0.0 | False | `''` |
| `Null` | 0 | 0.0 | False | `'Null'` |

For example, after `var v: Variant;`, both `Integer(v)` and
`v as Integer` give zero. An enumeration cast such as `TKind(v)` gives the
value with ordinal 0 for either state. `Ord(v)` requires an ordinal or another
supported payload. It raises a script error for an empty or null Variant.
Clearing a Variant preserves its declared type. After `VarClear(v)` and
`v := 3.5`, `Ord(v)` returns 4. A Boolean cast of a numeric string such
as `'001'` gives True, but only for an unpadded run of digits: `'-3'`,
`'0.5'` and `' 1'` give False, as in DWScript. A bare Variant condition
tests whether a string is nonempty, so `if v then` can differ from `if Boolean(v) then`.

#### DWScript Variant Features
- `VarType(v)` - Get variant type
- `VarIsNull(v)`, `VarIsEmpty(v)` - Test variant state
- `VarToStr(v)`, `VarToInt(v)`, `VarToFloat(v)` - Conversions
- `VarArrayCreate(bounds, varType)` - Create variant array
- Variant arrays, Variant records

#### go-dws Status
- ✅ A Variant stored into an `Integer` or `Float` variable, parameter or result takes the
  declared type (DWScript's `VariantToInt64`): Floats round half to even, Booleans become 0/1,
  numeric strings are parsed. A `Variant` parameter holds a boxed value like a `Variant` variable.
- ⏸️ Variant support (remainder)

---

### ByteBuffer Functions

**Test Evidence**: `FunctionsByteBuffer/`

#### DWScript Features
- Binary data manipulation
- Byte buffer creation
- Read/write operations
- Encoding/decoding

#### go-dws Status
- ⏸️ ByteBuffer

---

### Database Functions

**Test Evidence**: `DataBaseLib/`

#### DWScript Features
- Database connectivity
- SQL query execution
- Result sets
- Parameters

#### go-dws Status
- ⏸️ Database (out of scope for core language)

---

### Encoding Library

**Test Evidence**: `EncodingLib/`

#### DWScript Features
- Base64 encode/decode
- URL encode/decode
- HTML encode/decode
- UTF-8/UTF-16 conversions

#### go-dws Status
- ⏸️ Encoding library

---

### Crypto Library

**Test Evidence**: `CryptoLib/`

#### DWScript Features
- Hash functions: MD5, SHA1, SHA256
- Encryption: AES, DES
- Random bytes
- HMAC

#### go-dws Status
- ⏸️ Crypto library

---

### JSON Support

**Test Evidence**: `JSONConnectorPass/`, `LinqJSON/`

#### DWScript JSON Features
- JSON parsing
- JSON generation
- JSON queries (LINQ)
- JSON object manipulation

#### go-dws Status
- Use `JSON.NewObject` or `JSON.NewArray` to create a `JSONVariant`. The
  sealed static class `JSON` cannot be instantiated or used as a variable type.
- Connector calls check argument counts and types. For example, `v.Add(1, 2)`
  accepts multiple values and `v.Extend(other)` requires one JSONVariant.
- Enable [queries on JSON values](json-type-mapping.md#in-memory-json-queries)
  on the checked AST interpreter with `dwscript.WithJSONQueries(true)`.
- Bare members remain dynamic. Use `v.count := v.count + 1` to update a field.
  Compound assignment such as `v.count += 1` is rejected.

---

### Web Library

**Test Evidence**: `WebLib/`

#### DWScript Features
- HTTP requests
- Web scraping
- URL manipulation
- HTML parsing

#### go-dws Status
- The [optional request unit](host-units.md#weblib-request) exposes the
  method and headers of an injected request without network access.

---

### Graphics Library

**Test Evidence**: `GraphicsLib/`

#### DWScript Features
- 2D graphics primitives
- Canvas operations
- Image manipulation
- Color functions

#### go-dws Status
- ⏸️ Graphics (out of scope)

---

### System Info Library

**Test Evidence**: `SystemInfoLib/`

#### DWScript Features
- OS detection
- CPU information
- Memory information
- Environment variables

#### go-dws Status
- ⏸️ System info

---

### DOM Parser

[`UCodeDOMTests.pas`](../../testdata/fixtures/UCodeDOMTests.pas) reads
Pascal source and compares the resulting syntax tree.

#### DWScript Features
- Verbose and compact outlines of expressions, statements and declarations
- Preservation of source spelling, comments and compiler directives
- Syntax-only parsing of scripts and units with unresolved names

#### go-dws Status

Run [`just codedom-check`](pascal-outlines.md#running-the-checks) to
compare the 23 outline pairs and 46 inline examples and check 870 parses.

---

### LINQ

**Test Evidence**: `Linq/`, `LinqJSON/`

#### DWScript LINQ Features
- Query syntax
- Method chaining
- Select, Where, OrderBy
- Group, Join
- Aggregate functions

#### go-dws Status
- [In-memory JSON queries](json-type-mapping.md#in-memory-json-queries)
  support `from`, `where`, `group by`, `order by`, `select` and `into` with
  `dwscript.WithJSONQueries(true)`. The host check covers all six LinqJSON
  programs. Database-backed queries and joins require a separate provider.

---

## Platform Integration

### COM Connector

**Test Evidence**: `COMConnector/`, `COMConnectorFailure/`

#### Features
- COM object instantiation
- COM method calls
- COM property access
- Early/late binding

#### go-dws Status
- ❌ Out of scope (Windows-specific)

---

### JavaScript Code Generation

See the [measured JavaScript coverage](../decisions/compiler-backends.md#feature-coverage-for-plan-23).

#### Features
- Compile DWScript to JavaScript
- JavaScript interop
- Browser compatibility

#### go-dws Status
- `dwscript compile --target js script.dws` generates a standalone Node.js
  program. Run it with `node script.js`. It supports classes, interfaces,
  arrays, callbacks, properties and exceptions in the checked subset.
- Inline JavaScript, general host interop and browser output remain outside
  this target.

---

### External Declarations

**Test Evidence**: `External/`

#### Features
- `external` keyword for functions
- FFI (Foreign Function Interface)
- Platform-specific implementations

#### go-dws Status
- ✅ External classes (foundation)
- Go hosts can [register functions](ffi.md#registering-functions) with
  `Engine.RegisterFunction`. Scripts call registered functions directly
  without an `external` declaration. [The External comparison](host-units.md#external)
  uses explicit script declarations and runs separately in `just host-check`.

---

## Compatibility and open work

See the [generated fixture results](../../testdata/fixtures/TEST_STATUS.md)
for measured coverage by suite, [known divergences](../decisions/known-divergences.md)
for intentional differences and [the work plan](../../PLAN.md) for open tasks.
