# Helpers

**Fixture coverage** — 27 HelpersPass and 18 HelpersFail cases pass.

Helpers are a powerful DWScript feature that allows you to extend existing types (basic types, records, and classes) with additional methods and properties without modifying the original type declarations. This is similar to extension methods in C# or Swift.

## Table of Contents

- [Overview](#overview)
- [Syntax](#syntax)
- [Features](#features)
- [Examples](#examples)
- [Implementation Details](#implementation-details)
- [Limitations](#limitations)

## Overview

Helpers enable you to:
- Add methods to built-in types (String, Integer, Float, Boolean)
- Extend records with additional functionality
- Enhance classes without modifying their definitions
- Define class constants and variables within helpers
- Add properties to existing types

Multiple helpers can extend the same type. Each call uses one declaring helper.

## Syntax

Use a plain helper for a general target or a qualified helper to require a specific kind of target.

### Basic Helper Syntax

```pascal
type THelperName = helper for TargetType
  // Methods, properties, class vars, class consts
end;
```

### Record Helper Syntax

```pascal
type THelperName = record helper for TargetType
  // Methods, properties, class vars, class consts
end;
```

A `record helper` accepts records and primitive types such as `String` and
`Integer`. A `class helper` requires a class or class reference, and an
`interface helper` requires an interface. For example, given an interface
`IExample`, declare `type H = interface helper for IExample end;`.

The compiler rejects helpers for delegates and function pointers, including
aliases. It reports an incompatible target at `for`. A helper name can
identify a parent helper in `helper(TParent)`. Using that name as a variable
type, parameter type or target after `for` produces an error at the name.
A standalone routine marked `helper` needs a first parameter for the receiver.

## Features

### Overloaded implementations

Each overload needs its own body. You can write the bodies in either order.
The compiler reports each missing implementation at its original method name.
An `empty` method has an empty body, and `abstract` and `external` declarations
do not require a script implementation.

```pascal
type H = helper for Integer
  procedure Pick(x: Integer); overload;
  procedure Pick(x: String); overload;
end;
procedure H.Pick(x: String); begin Print(x); end;
procedure H.Pick(x: Integer); begin Print(Self + x); end;
var n := 4;
n.Pick('answer=');
n.Pick(3); // answer=7
```

### Built-in string replacement

`String.Replace(sub: String; newSub: String): String` returns a string with all
nonoverlapping occurrences of `sub` replaced by `newSub`. Matching is case-sensitive;
an empty `sub` leaves the string unchanged. The receiver is not modified:

```pascal
var text := 'banana';
PrintLn(text.Replace('na', 'NA')); // baNANA
PrintLn(text);                     // banana
text.Replace('a', 'o');            // Result may be ignored; text is still banana
```

The helper accepts exactly two arguments. It uses the same replacement behavior as
the standalone `StrReplace` function with its default replacement count.

### Built-in numeric and array helpers

Integer values provide `TestBit(index): Boolean`, `PopCount: Integer`, and
`Compare(other): Integer`. Float values also provide `Compare`. Comparisons return
−1, 0, or 1; Integer pairs retain all 64 bits of precision, while mixed pairs use
floating-point comparison. A comparison involving NaN returns 1. `TestBit` returns
False for indices outside 0–63, and `PopCount` counts all 64 bits, including the sign bit.

Dynamic Float arrays provide `Offset(amount)`, `Multiply(factor)`,
`MultiplyAdd(factor, offset)`, and `Reciprocal`. These mutate and return the same array:

```pascal
var values: array of Float := [1, 2, 4];
values.Offset(1).Multiply(2); // [4, 6, 10]
values.MultiplyAdd(2, 1);     // [9, 13, 21]
values.Reciprocal;
```

`MultiplyAdd` multiplies and then adds, without a fused operation. `Reciprocal`
uses floating-point division, so signed zero produces signed infinity. Empty
Float arrays return immediately without evaluating the scalar arguments.

Dynamic String arrays provide `Pack`, which removes empty strings in place while
preserving the order of the remaining strings. Whitespace-only strings remain.
It also returns the same array, so `names.Pack.Join(',')` is valid. References to
an array observe these mutations. Parameterless helpers also accept parentheses,
for example `value.PopCount()`, `values.Reciprocal()`, and `names.Pack()`.

### 1. Methods

Helpers can define methods that operate on the target type. The `Self` keyword refers to the instance of the target type.

```pascal
type TIntegerHelper = helper for Integer
  function IsEven: Boolean;
  begin
    Result := (Self mod 2 = 0);
  end;

  function Square: Integer;
  begin
    Result := Self * Self;
  end;
end;

var n: Integer;
begin
  n := 42;
  PrintLn(n.IsEven());    // True
  PrintLn(n.Square());    // 1764
end.
```

### Explicit helper calls

Call a particular helper by name and pass the instance as its first argument:

```pascal
PrintLn(TIntegerHelper.Square(7)); // 49
```

Any declared method arguments follow the instance. Instance methods always require
an instance, even when they declare no parameters. A non-static class method in a
helper for a class takes a class reference instead: `THelper.Method(TObject, args…)`.
A non-static class method in a record helper takes a record type value in that
position, including the record type name, an alias, or an inferred value such as
`var recordType := TRecord`. Its `Self` is that type value. See
[Records and record type values](records.md).
Static class methods and class methods on primitive, interface and class-reference
targets take only their declared arguments. A parameterless one can be called as
`THelper.Method` or `THelper.Method()`.

A named array type can also expose a helper class function through its type name:

```pascal
type TStrings = array of String;
type TStringsHelper = helper for TStrings
  class function Create(values: array of String): TStrings; static;
  begin
    Result := values;
  end;
end;

var items := TStrings.Create(['one', 'two']);
```

`TStrings.Create(...)` calls the helper. `new TStrings(...)` still denotes class
construction and does not call the helper. Within a helper method that overrides
`ClassName`, `Self.ClassName` reads the underlying object's class name.

Naming a helper selects its methods, including inherited methods, independently
of other helpers for the same target type. Helper and method names remain
case-insensitive. The instance and ordinary arguments are evaluated once, in source
order; lazy arguments are evaluated when the method reads them.

### Helper inheritance

Helper inheritance is a supported go-dws extension:

```pascal
type TBase = helper for Integer
  function Twice: Integer; begin Result := Self * 2; end;
end;
type TChild = helper(TBase) for Integer
  function FourTimes: Integer; begin Result := Twice * 2; end;
end;

PrintLn(TChild.FourTimes(3)); // 12
```

The child inherits methods and properties and can override methods. Multiple
inheritance levels and `record helper(ParentHelper) for T` are also supported.
This syntax is preserved for existing programs; it is not an upstream diagnostic
compatibility claim. See [Known divergences](../decisions/known-divergences.md#supported-extensions).

### 2. Properties

Helpers can define properties with getter (and optionally setter) methods.

```pascal
type TPointHelper = record helper for TPoint
  property Sum: Integer read GetSum;

  function GetSum: Integer;
  begin
    Result := Self.X + Self.Y;
  end;
end;

var p: TPoint;
begin
  p.X := 3;
  p.Y := 4;
  PrintLn(p.Sum);  // 7
end.
```

An accessor may also be an expression rather than a method name, and a helper may
declare a `class property`. A class property is reachable through an instance, through
the extended type's name, and through a cast — where it binds the cast's *static* class:

```pascal
type TBase = class
  class var Field: Integer = 1;
end;

type TBaseHelper = class helper for TBase
  class property MultBy2: Integer read (2 * Field) write (Field := Value div 2);
end;

type TSub = class(TBase)
end;

var b := TBase.Create;
var s := TSub.Create;
begin
  PrintLn(TBase.MultBy2);      // 2   — through the class name
  PrintLn(b.MultBy2);          // 2   — through an instance
  PrintLn(TBase(s).MultBy2);   // 2   — through a cast, binding TBase's helper
  TBase.MultBy2 := 10;
  PrintLn(TBase.Field);        // 5
end.
```

A write specifier that names an lvalue rather than an accessor method is shorthand for
assigning to it — `write (FBase.MultBy2)` means `write (FBase.MultBy2 := Value)`.

An instance property declared in a helper still needs an instance receiver: it is not
reachable through the extended type's name.

### 3. Class Constants

Helpers can define class-level constants that are accessible within helper methods.

```pascal
type TMathHelper = helper for Float
  class const PI = 3.14159;
  class const E = 2.71828;

  function TimesPi: Float;
  begin
    Result := Self * PI;
  end;
end;

var radius: Float;
begin
  radius := 2.0;
  PrintLn(radius.TimesPi());  // 6.28318
end.
```

### 4. Class Variables

Helpers can define class-level variables that are shared across all instances.

```pascal
type TIntegerHelper = helper for Integer
  class var DefaultValue: Integer;

  function GetDefault: Integer;
  begin
    Result := DefaultValue;
  end;
end;
```

**Note:** Class variables are initialized to their default values (0 for Integer, empty string for String, etc.).

### 5. Visibility Sections

Helpers support `private` and `public` visibility sections:

```pascal
type TStringHelper = helper for String
  private
    function InternalHelper: String;
    begin
      Result := 'internal';
    end;
  public
    function PublicMethod: String;
    begin
      Result := InternalHelper();
    end;
end;
```

### 6. Multiple Helpers

Multiple helpers can extend the same type, and all their methods will be available:

```pascal
type TIntHelper1 = helper for Integer
  function Double: Integer;
  begin
    Result := Self * 2;
  end;
end;

type TIntHelper2 = helper for Integer
  function Triple: Integer;
  begin
    Result := Self * 3;
  end;
end;

var n: Integer;
begin
  n := 5;
  PrintLn(n.Double());  // 10
  PrintLn(n.Triple());  // 15
end.
```

## Examples

### String Helper

```pascal
type TStringHelper = helper for String
  function IsEmpty: Boolean;
  begin
    Result := (Self = '');
  end;

  function ToUpper: String;
  begin
    // Simplified uppercase implementation
    Result := 'UPPER:' + Self;
  end;
end;

var s: String;
begin
  s := 'hello';
  PrintLn(s.ToUpper());    // UPPER:hello
  PrintLn(s.IsEmpty());    // False
end.
```

### Record Helper

```pascal
type TPoint = record
  X, Y: Integer;
end;

type TPointHelper = record helper for TPoint
  function DistanceFromOrigin: Float;
  begin
    Result := Sqrt(Self.X * Self.X + Self.Y * Self.Y);
  end;

  function IsOrigin: Boolean;
  begin
    Result := (Self.X = 0) and (Self.Y = 0);
  end;
end;

var p: TPoint;
begin
  p.X := 3;
  p.Y := 4;
  PrintLn(p.DistanceFromOrigin());  // 5.0
  PrintLn(p.IsOrigin());             // False
end.
```

### Class Helper

```pascal
type TPerson = class
  private
    FName: String;
    FAge: Integer;
  public
    constructor Create(name: String; age: Integer);
    function GetAge: Integer;
end;

// ... TPerson implementation ...

type TPersonHelper = helper for TPerson
  function IsAdult: Boolean;
  begin
    Result := Self.GetAge() >= 18;
  end;

  function IsTeenager: Boolean;
  begin
    Result := (Self.GetAge() >= 13) and (Self.GetAge() <= 19);
  end;
end;

var person: TPerson;
begin
  person := TPerson.Create('Alice', 25);
  PrintLn(person.IsAdult());      // True
  PrintLn(person.IsTeenager());   // False
end.
```

## Implementation Details

### Method Resolution Priority

For a helper call the compiler first finds the closest eligible target that
declares the name. A helper for a base class extends its descendants unless
declared `strict`. A strict helper for a scalar alias applies only to that
alias. At the same target a local helper precedes an imported helper. If the
chosen helper lacks a matching overload, the call fails there.

```pascal
type B = class end;
type C = class(B) end;
type H = helper for B
  function Pick(n: Integer): String; overload; begin Result := 'base'; end;
end;
var o := C.Create;
Print(o.Pick(1));   // base
Print(H.Pick(o,1)); // base
```

The separate `helper(ParentHelper)` extension inherits a whole overload set
when the child has no declaration of that name. A declaration in the child
hides the parent's set. You can still call the parent helper by name.

### Self Binding

In an instance method, `Self` is the extended value. In a nonstatic class
method on a class or record it is the type value. An object held in a base
variable supplies its dynamic class. Static methods and class methods without
a metatype have no `Self`.

When overloads mix those roles, the first member found by the compiler's
sorted lookup determines whether the receiver enters the argument list.
Adding a member can change which declaration that lookup finds. Use explicit
helper calls for predictable argument lists. For instance, if `Pick(Integer)`
is an instance method on `T` and `Pick(Boolean)` is static, write
`H.Pick(obj, 1)` and `H.Pick(true)`.

### Type Resolution

Checked calls preserve the helper declaration, overload slot and receiver
role chosen at compilation. This also applies inside a helper body and when a
unit supplies the implementation. A parameter with the same name as a method
can shadow it. Unchecked execution uses runtime lookup.

### Choosing an overload

The compiler ranks each argument by its declared type. Given these two
choices, a `Variant` holding `1` selects `Float`. Adding an exact `Variant`
overload would select that overload for `v`.

```pascal
type H = helper for Integer
  function Pick(x: Integer): String; overload; begin Result := 'I'; end;
  function Pick(x: Float): String; overload; begin Result := 'F'; end;
end;
var n := 1;
var v: Variant := 1;
Print(n.Pick(1));
Print(n.Pick(1.5));
Print(n.Pick(v));  // Together these print IFF.
```

If the best helper candidates tie, the compiler keeps the first one it
visits and emits an ambiguity hint when hints are enabled. Give `nil`
and `[]` a typed variable when more than one declaration could accept
them. A shared callback parameter lets the compiler infer the parameter
types of `lambda(i) => i*2` or choose an overload of a named routine.
When the callback signatures disagree, supply the type in the lambda
or assign the routine to a typed callback first.

An instance call evaluates its receiver once. A static helper without a
receiver discards that expression, including any side effects. A `var`
argument identifies one storage location. A `lazy` argument runs each time
its value is read and can go unused.

### Storage

- **Runtime:** Helpers are stored in a map indexed by target type name: `map[string][]*HelperInfo`
- **Compile-time:** Helpers are tracked in the semantic analyzer: `map[string][]*types.HelperType`

## Limitations

### Current Limitations

1. **No Operator Overloading:** Helpers cannot override operators (use regular operator overloading instead)
2. **No Field Access:** Helpers cannot directly access private fields of classes (must use public methods/properties)
3. **No record-type metaclass access:** a record helper's class property is reachable
   through a record *instance*, but not through the record type's name (`TRec.ClassProp`)
4. **Accessor expressions are not type-checked:** a helper property's `read (...)` /
   `write (...)` expression is evaluated at runtime but not analyzed semantically

### Future Enhancements

Potential future improvements:
- Indexed properties in helpers
- Helper composition
- Conditional helper compilation
- Performance optimizations for helper method dispatch

## Testing

Comprehensive test suites are available:

- **Unit Tests:** `internal/interp/helpers_test.go` (12 test functions)
- **Integration Tests:** `cmd/dwscript/helpers_integration_test.go`
- **Test Scripts:** `testdata/helpers/*.dws`

Run tests with:
```bash
go test ./internal/interp -run TestHelper
go test ./cmd/dwscript -run TestHelpers
```

## References

- Original DWScript Documentation: https://www.delphitools.info/2012/05/02/helpers-added-to-dwscript/
- AST Definition: `internal/ast/helper.go`
- Parser: `internal/parser/helpers.go`
- Semantic Analyzer: `internal/semantic/analyze_helpers.go`
- Interpreter: `internal/interp/helpers.go`

## See Also

- [Interfaces](interfaces-guide.md) - Interface declaration and implementation
- [Enums](enums.md) - Enumerated types
- [Operators](operators.md) - Operator overloading
