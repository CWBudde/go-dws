# Enumerated Types in go-dws

Enumerated types (enums) allow you to define a type with a fixed set of named constant values. This document describes enum support in go-dws.

## Table of Contents
- [Basic Syntax](#basic-syntax)
- [Ordinal Values](#ordinal-values)
- [Flag enumerations](#flag-enumerations)
- [Scoped References](#scoped-references)
- [Built-in Functions](#built-in-functions)
- [Case Statements](#case-statements)
- [Implementation Status](#implementation-status)

## Basic Syntax

Define an enum using the `type` keyword with parentheses containing the enum values:

```pascal
type TColor = (Red, Green, Blue);
```

Declare variables of enum type:

```pascal
var color: TColor;
color := Red;
```

## Ordinal Values

### Implicit Values

By default, enum values start at 0 and increment by 1:

```pascal
type TColor = (Red, Green, Blue);
// Red = 0, Green = 1, Blue = 2
```

### Explicit Values

You can assign explicit ordinal values to enum elements:

```pascal
type TStatus = (Ok = 0, Warning = 1, Error = 2);
```

### Mixed Values

You can mix implicit and explicit values. Implicit values continue from the last explicit value:

```pascal
type TPriority = (Low, Medium = 5, High);
// Low = 0, Medium = 5, High = 6
```

## Flag enumerations

Declare `flags` to assign successive powers of two. Use the type name to
qualify each flag. The compiler rejects explicit initializers.

```pascal
type TAccess = flags (CanRead, CanWrite, CanDelete);
PrintLn(TAccess.CanRead);                       // 1
PrintLn(TAccess.CanDelete);                     // 4
PrintLn(TAccess.CanRead or TAccess.CanDelete);  // 5
```

The first flag is bit 0. Bit 62 (4611686018427387904) is the highest
positive power of two in a signed 64-bit Integer, including on 32-bit
hosts. A 64th flag produces `Enumeration element overflow`. Both
`Ord` and `.Value` return the full ordinal. A `set of TAccess` stores
the individual members, while `or` combines their bits into a mask.

Static arrays use a dense index range, including the unused ordinals
between flags. A dimension indexed by flags may cover up to 1,048,576
slots. For example, bits 0 through 20 span indices 1 through 1,048,576.
Use a set for membership checks across a wider range.

The evaluator stores flag ranges in sets as intervals. For ordinary enums
it expands up to 1,048,576 range members after merging overlaps and keeps
larger spans as intervals. Printing and JSON serialization follow the
[range output rules](control-flow.md#membership-in-integer-ranges).

## Scoped References

Enum values can be referenced in two ways:

### Unscoped Reference

```pascal
type TColor = (Red, Green, Blue);
var color: TColor := Red;
```

### Scoped Reference

Use the enum type name as a qualifier for clarity or to avoid name conflicts:

```pascal
type TColor = (Red, Green, Blue);
var color: TColor := TColor.Red;
```

Both forms are equivalent and can be used interchangeably.

### Repeated element names

Different enums may declare the same unqualified element name. DWScript selects
the owning enum through its sorted local symbol table; the surrounding
declarations can affect which duplicate is selected. Use a qualified reference
such as `TColor.Red` when the owning enum matters. Names remain case-insensitive,
and repeating an element within a single enum is an error.

Compiled expressions retain their selected enum, ordinal and deprecation
metadata. Enum expressions in a routine body use the declarations visible when
that routine was declared, so later enums or `uses` clauses cannot change an
earlier expression's binding. A unit becomes visible at its `uses` clause; later imports take priority
over earlier imports, while an implementation's own interface declarations take
priority over its imported units. Lexical variables, parameters and types can
shadow a unit qualifier.

Enum variables still read their stored value. These binding rules apply to enum
constants, including constants used in ordinal expressions, array bounds and
sets.

## Built-in Functions

### Ord()

Returns the ordinal value of an enum:

```pascal
type TWeekdays = (Monday, Tuesday, Wednesday, Thursday, Friday, Saturday, Sunday);

PrintLn(Ord(Monday));    // Output: 0
PrintLn(Ord(Sunday));    // Output: 6
```

`Ord` also accepts integers, booleans, strings and Variants. An empty
string gives zero. A string gives the first Unicode code point, while a
string held in a Variant gives its first UTF-16 code unit. A Float held
in a Variant rounds to the nearest integer, with ties going to the even
integer. The compiler rejects direct Float, object and class reference
arguments.

### Integer()

Converts an enum to its integer value (same as Ord for enums):

```pascal
type TStatus = (Ok = 100, Warning = 200);

PrintLn(Integer(Ok));       // Output: 100
PrintLn(Integer(Warning));  // Output: 200
```

## Case Statements

Enums work naturally with case statements:

```pascal
type TWeekdays = (Monday, Tuesday, Wednesday, Thursday, Friday, Saturday, Sunday);

var day: TWeekdays := Wednesday;

case day of
  Monday:    PrintLn('Start of work week');
  Tuesday:   PrintLn('Tuesday');
  Wednesday: PrintLn('Midweek');
  Thursday:  PrintLn('Thursday');
  Friday:    PrintLn('End of work week');
  Saturday, Sunday: PrintLn('Weekend');
end;
```

You can use scoped references in case branches:

```pascal
case day of
  TWeekdays.Monday: PrintLn('Monday');
  TWeekdays.Sunday: PrintLn('Sunday');
end;
```

## Implementation Status

### ✅ Completed Features

- Enum type declarations
- Implicit ordinal values (starting at 0)
- Explicit ordinal values
- Mixed implicit/explicit values
- Variable declarations with enum types
- Unscoped enum value references
- Scoped enum value references (TEnum.Value)
- Ord() built-in function
- Integer() cast function
- Case statement support with enums
- Semantic validation (duplicate names/values)
- `.Value` property for enum values (returns ordinal value)
- `.Name` property for enum values (returns value name as string)
- `.QualifiedName` property (returns TypeName.ValueName)
- `High()` and `Low()` functions for enums
- For-in loops with enums
- Enum-based sets (`set of TColor`), including inline anonymous bases
  (`type TMy = set of (A, B)` and `var s : set of (A, B)`)
- Enum type casting from Integer and Float (`TEnum(ordinal)`), which may produce an
  out-of-range value; such a value is never a member of a set
- Scoped enum member access through the type (`TEnum.Value`)

### Set diagnostics

- `Element is out of set bounds` — a set literal element whose ordinal is known at compile
  time and falls outside the set's base type, e.g. `[TColor(7)]` for `set of (Red, Green, Blue)`.
- `Enumeration expected` — a `set of` whose base type is not an enumeration.
- `Set expected` — the first argument of `Include`/`Exclude` is not a set.
- `Set has too many elements for cast to integer` — a set's integer form is its ordinal
  bitmask, so `Integer(s)` and `TSet(i)` require a base type spanning at most 32 ordinals.

### ⏳ Planned Features

- Enum comparison operators

## Examples

### Basic Usage

```pascal
type TColor = (Red, Green, Blue);

var favoriteColor: TColor;
favoriteColor := Green;

PrintLn(favoriteColor);        // Output: Green
PrintLn(Ord(favoriteColor));   // Output: 1
```

### HTTP Status Codes

```pascal
type THttpStatus = (
  Ok = 200,
  Created = 201,
  BadRequest = 400,
  Unauthorized = 401,
  NotFound = 404,
  InternalServerError = 500
);

var status: THttpStatus := NotFound;
PrintLn(Integer(status));  // Output: 404
```

### Days of Week with Case

```pascal
type TWeekday = (Monday, Tuesday, Wednesday, Thursday, Friday, Saturday, Sunday);

procedure PrintDayType(day: TWeekday);
begin
  case day of
    Monday, Tuesday, Wednesday, Thursday, Friday:
      PrintLn('Workday');
    Saturday, Sunday:
      PrintLn('Weekend');
  end;
end;

PrintDayType(Friday);     // Output: Workday
PrintDayType(Sunday);     // Output: Weekend
```

## Testing

Enum functionality is thoroughly tested:

- **Unit tests**: `interp/enum_test.go`
- **Semantic tests**: `semantic/enum_test.go`
- **Integration tests**: `testdata/enums/*.dws`

Run tests:

```bash
# Unit tests
go test ./interp -run TestEnum -v
go test ./semantic -run TestEnum -v

# Integration tests
./bin/dwscript run testdata/enums/basic_enum.dws
./bin/dwscript run testdata/enums/enum_ord.dws
./bin/dwscript run testdata/enums/enum_case.dws
```

## References

- DWScript enum documentation: https://www.delphitools.info/dwscript/
- DWScript reference tests: `reference/dwscript-original/Test/SimpleScripts/enum*.pas`
