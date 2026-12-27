# Variant Type in DWScript

**Status**: Implemented (Tasks 9.220-9.239)
**Compatibility**: Full DWScript/Delphi Variant semantics

## Overview

The `Variant` type in DWScript is a dynamic type that can hold values of any type at runtime with automatic type tracking. It provides runtime flexibility similar to dynamically-typed languages while maintaining compatibility with Pascal's static type system.

### Key Features

- **Dynamic Typing**: A Variant variable can hold Integer, Float, String, Boolean, or other values
- **Runtime Type Tracking**: Each Variant maintains its actual type via VarType codes
- **Automatic Boxing/Unboxing**: Values are automatically wrapped when assigned to Variants
- **Type Conversions**: Built-in functions for safe type conversion
- **Heterogeneous Arrays**: Enables `array of const` for variadic-style parameters
- **DWScript/Delphi Compatible**: Follows original DWScript and Delphi Variant behavior

### Use Cases

1. **Variadic Functions**: Format() and similar functions accepting mixed-type arguments
2. **Dynamic Data**: JSON parsing, database fields, COM/OLE automation
3. **Scripting Flexibility**: When types aren't known at compile-time
4. **Rapid Prototyping**: Defer type decisions during development

## Declaration and Initialization

### Basic Declaration

```pascal
var v: Variant;              // Uninitialized (null/empty)
var v1: Variant := 42;       // Integer variant
var v2: Variant := 3.14;     // Float variant
var v3: Variant := 'hello';  // String variant
var v4: Variant := True;     // Boolean variant
```

### Uninitialized Variants

Uninitialized Variants have the special state "empty" (VarType code 0). Empty and
Null are distinct states: `Null` is a value, so an uninitialized Variant is empty
but not null.

```pascal
var v: Variant;
PrintLn(VarIsEmpty(v));    // True
PrintLn(VarIsClear(v));    // True (alias for VarIsEmpty)
PrintLn(VarIsNull(v));     // False - Null is a value, "no value" is not Null
PrintLn(VarType(v));       // 0 (varEmpty)

v := Null;
PrintLn(VarIsEmpty(v));    // False
PrintLn(VarIsNull(v));     // True
```

## Boxing and Unboxing

### Automatic Boxing

When assigning a typed value to a Variant, the value is automatically "boxed" (wrapped):

```pascal
var i: Integer := 42;
var v: Variant;
v := i;  // Automatic boxing: i is wrapped in VariantValue
```

**Implementation**: Values are wrapped in a `VariantValue` struct containing:
- `Value`: The actual runtime value (IntegerValue, FloatValue, etc.)
- `ActualType`: The semantic type information

### Holding an interface in a Variant

An interface stays alive while a Variant holds it. Copying that Variant
creates another owner. Clearing a copy, overwriting it or leaving its
scope releases its reference, including when a routine raises.

```pascal
type TBox = class(IInterface)
  destructor Destroy; override;
  begin
    PrintLn('drop')
  end;
end;

var source: IInterface := new TBox;
var first: Variant := source;
var second := first;
source := nil;
VarClear(first);
PrintLn('held');
VarClear(second);   // prints drop
PrintLn('done');
```

Assigning a Variant back to an interface checks that the object implements
it. An incompatible object raises a catchable exception and leaves the
previous destination intact. An empty Variant, `Unassigned`, `Null` or
boxed `nil` clears the interface. The destination keeps its declared type.

Records and fixed arrays inside a Variant have value semantics. After
copying one, changing an element in the source leaves the copy alone.
Dynamic arrays keep sharing their elements. A `var` argument refers to
the original variable, field or element, so `VarClear` there affects the
caller. See [interface lifetime](interfaces-guide.md#interface-variables-and-lifetime).

### Unboxing via Conversion Functions

To extract a typed value from a Variant, use conversion functions:

```pascal
var v: Variant := 42;
var i: Integer;

// Request an explicit numeric conversion
i := VarToInt(v);
```

Use `VarToInt`, `VarToFloat` and `VarToStr` to make the destination type
explicit. An implicit conversion operator declared by a script takes
precedence over ordinary boxing.

## Type Conversion Rules

### VarToInt(v: Variant): Integer

Converts a Variant to Integer with these rules:

- **Integer → Integer**: Returns value as-is
- **Float → Integer**: Truncates (3.9 → 3, not rounding)
- **String → Integer**: Parses string ("123" → 123), error if invalid
- **Boolean → Integer**: True → 1, False → 0
- **Empty → Integer**: Returns 0

```pascal
var v1: Variant := 3.9;
var v2: Variant := '123';
var v3: Variant := True;

PrintLn(VarToInt(v1));   // 3 (truncated)
PrintLn(VarToInt(v2));   // 123 (parsed)
PrintLn(VarToInt(v3));   // 1
```

### VarToFloat(v: Variant): Float

Converts a Variant to Float:

- **Float → Float**: Returns value as-is
- **Integer → Float**: Converts (42 → 42.0)
- **String → Float**: Parses string ("3.14" → 3.14), error if invalid
- **Boolean → Float**: True → 1.0, False → 0.0
- **Empty → Float**: Returns 0.0

```pascal
var v1: Variant := 42;
var v2: Variant := '2.71828';

PrintLn(VarToFloat(v1));   // 42.0
PrintLn(VarToFloat(v2));   // 2.71828
```

### VarToStr(v: Variant): String

Converts a Variant to String:

- **String → String**: Returns as-is
- **Integer → String**: "42"
- **Float → String**: "3.14"
- **Boolean → String**: "true" or "false" (lowercase)
- **Empty → String**: "" (empty string)

```pascal
var v1: Variant := 42;
var v2: Variant := 3.14;
var v3: Variant := True;

PrintLn(VarToStr(v1));   // "42"
PrintLn(VarToStr(v2));   // "3.14"
PrintLn(VarToStr(v3));   // "true"
```

### VarAsType(v: Variant, typeCode: Integer): Variant

Explicit conversion using VarType codes:

```pascal
var v: Variant := '123';
var asInt: Variant := VarAsType(v, varInteger);
var asFloat: Variant := VarAsType(v, varDouble);
var asStr: Variant := VarAsType(v, varString);

PrintLn(VarType(asInt));    // 20 (varInt64)
PrintLn(VarType(asFloat));  // 5  (varDouble)
PrintLn(VarType(asStr));    // 256 (varString)
```

The Delphi type-code constants (`varEmpty`, `varNull`, `varInteger`, `varInt64`,
`varSingle`, `varDouble`, `varBoolean`, `varString`, `varUString`, `varArray`, …)
are predeclared, so a script never has to spell the numbers out.

**VarType Codes**:
- 0 = varEmpty (uninitialized)
- 1 = varNull
- 5 = varDouble (Float)
- 11 = varBoolean
- 20 = varInt64 (what VarType reports for an Integer - DWScript integers are 64-bit)
- 256 = varString

## Array indexes

The evaluator converts a Variant index before checking the array bounds.
For example, `'0'` selects slot zero, `True` selects slot one and `0.6`
rounds to one. The same conversion applies to reads, writes, `var`
arguments and built-ins such as `Inc`, `VarClear` and `Swap`.

A value outside the signed 64-bit Integer range raises a conversion
exception. A valid Integer outside the array bounds raises a bounds
exception. On a 32-bit host, `'4294967296'` cannot change slot zero.
When passing an array element to a declared `var` parameter, a bad index
stops evaluation before the next argument runs.

## Equality and array searches

Boxing an object in a Variant preserves its identity. Two references to the same
instance compare equal. Two separately created instances of the same class compare
unequal, even when they print the same text. This also applies when searching an
array or removing an element.

```pascal
type TItem = class end;
var a := TItem.Create;
var b := TItem.Create;
var x: Variant := a;
var y: Variant := b;
var items: array of Variant := [x];
PrintLn(x = y);             // False
PrintLn(IndexOf(items, a)); // 0
PrintLn(items.Remove(y));   // -1
PrintLn(a in items);        // True
```

A Variant stores an enum as its integer ordinal, without the enum type. Two boxed
enum values with the same ordinal therefore compare equal even when they come
from different enumerations, as in the original DWScript. A numeric Variant still
matches a numeric string of the same value. For example, if `v` holds the integer
`1`, both `v = '01'` and `'01' in [v]` are true. The strict operator `===` compares payload types before values.
Declared [operator overloads](operators.md) keep precedence over built-in rules.

## Variant conditions in Assert

`Assert` accepts a Boolean or Variant condition, including aliases and function
results. Variant conditions use the Boolean
conversion applied to builtin arguments: empty and Null values are false, numeric
zero is false, and nonzero numbers are true. Strings are trimmed; `true`, `t`, `y`,
and `yes` (case-insensitive), or a nonzero numeric string, convert to true. Other
strings convert to false.

```pascal
var condition: Variant := 1;
Assert(condition); // Passes
condition := Null;
try
  Assert(condition, 'condition is false');
except
  on E: EAssertionFailed do PrintLn(E.Message);
end;
```

A false condition raises `EAssertionFailed`, including the call position and the
optional String message. Direct Integer or String conditions, such as `Assert(1)`,
remain compile errors; wrap dynamic values in a Variant when conversion is needed.

## Array of Const Pattern

The Variant type enables the `array of const` pattern for variadic-style functions with heterogeneous arguments.

### Heterogeneous Arrays

```pascal
// Array can contain mixed types
var arr: array of Variant := ['hello', 42, 3.14, True];

PrintLn(VarType(arr[0]));  // 256 (String)
PrintLn(VarType(arr[1]));  // 20 (Integer)
PrintLn(VarType(arr[2]));  // 5 (Float)
PrintLn(VarType(arr[3]));  // 11 (Boolean)
```

### Format() Function

The `Format()` function uses `array of Variant` to accept mixed-type arguments:

```pascal
// Format signature: Format(format: String, args: array of Variant): String
PrintLn(Format('Name: %s, Age: %d, Score: %.2f', ['Alice', 30, 95.5]));
// Output: Name: Alice, Age: 30, Score: 95.50
```

### Implementing Variadic Functions

To create your own variadic function:

```pascal
procedure LogValues(values: array of Variant);
var i: Integer;
begin
    for i := 0 to Length(values) - 1 do begin
        PrintLn(Format('[%d] type=%d, value=%s',
                [i, VarType(values[i]), VarToStr(values[i])]));
    end;
end;

// Call with mixed types
LogValues([42, 'hello', 3.14, True]);
```

## Built-in Variant Functions

### Type Introspection

#### VarType(v: Variant): Integer

Returns the type code identifying the actual type:

```pascal
var v1: Variant := 42;
var v2: Variant := 'hello';

PrintLn(VarType(v1));  // 20 (varInt64)
PrintLn(VarType(v2));  // 256 (varString)
```

**Type Codes** (Delphi-compatible):
- `0` (varEmpty) - Uninitialized
- `1` (varNull) - The Null value
- `5` (varDouble) - Float value
- `11` (varBoolean) - Boolean value
- `20` (varInt64) - Integer value
- `256` (varString) - String value
- `0x2000` (varArray) - Array value

Any argument is accepted: DWScript boxes a non-Variant value into a Variant for a
Variant parameter, so `VarType(123)` and `VarIsStr('x')` are legal.

#### VarIsNull(v: Variant): Boolean

Checks whether the Variant holds the Null value. An uninitialized Variant is
*not* Null:

```pascal
var v1: Variant;
var v2: Variant := Null;

PrintLn(VarIsNull(v1));  // False
PrintLn(VarIsNull(v2));  // True
```

#### VarIsEmpty(v: Variant): Boolean

Checks whether the Variant never received a value. `VarIsClear` is an alias:

```pascal
var v: Variant;
PrintLn(VarIsEmpty(v));  // True
PrintLn(VarIsClear(v));  // True

v := Null;
PrintLn(VarIsEmpty(v));  // False - Null is a value
```

#### VarIsNumeric(v: Variant): Boolean

Checks if Variant contains a numeric type (Integer or Float):

```pascal
var v1: Variant := 42;
var v2: Variant := 3.14;
var v3: Variant := 'hello';

PrintLn(VarIsNumeric(v1));  // True
PrintLn(VarIsNumeric(v2));  // True
PrintLn(VarIsNumeric(v3));  // False
```

#### VarClear(var v: Variant)

Resets a Variant variable to its uninitialized state. It is a procedure with a
`var` parameter, so it writes back to the variable:

```pascal
var v: Variant := 42;
PrintLn(VarIsEmpty(v));    // False
PrintLn(VarType(v));       // 20 (varInt64)

VarClear(v);
PrintLn(VarIsEmpty(v));    // True
PrintLn(VarType(v));       // 0 (varEmpty)
```

### Conversion Functions

See "Type Conversion Rules" section above for:
- `VarToInt(v: Variant): Integer`
- `VarToFloat(v: Variant): Float`
- `VarToStr(v: Variant): String`

`VarToStr` accepts any argument, but hints when the static type already says
which dedicated conversion applies: `IntToStr()` for an Integer, `FloatToStr()`
for a Float, and "Redundant function call" for a String.
- `VarAsType(v: Variant, typeCode: Integer): Variant`

## Comparison with Delphi/DWScript

### Compatibility

Our Variant implementation follows Delphi/DWScript semantics:

| Feature | Delphi | DWScript Original | go-dws | Notes |
|---------|---------|-------------------|---------|-------|
| VarType codes | ✅ | ✅ | ✅ | Identical codes |
| VarIsNull/VarIsEmpty | Different | Same | Same | DWScript doesn't distinguish |
| Automatic boxing | ✅ | ✅ | ✅ | On assignment |
| Variant operators | ✅ | ✅ | Runtime only | Semantic support pending |
| Array of const | ✅ | ✅ | ✅ | via array of Variant |
| COM/OLE support | ✅ | Partial | N/A | Not applicable to Go |

### Key Differences from Delphi

1. **Empty vs. Null**: In Delphi, `varEmpty` and `varNull` are distinct. In DWScript (and go-dws), they're equivalent.

2. **Uninitialized State**: Delphi Variants start as `varEmpty`. DWScript Variants start as `varEmpty` (nil value).

3. **Reference Types**: Delphi Variants can hold interfaces and objects. go-dws support is limited.

4. **Semantic Analysis**: Currently, Variant operators work at runtime but require explicit conversion in some semantic contexts.

### Migration from ConstType

**Historical Note**: Tasks 9.235-9.237 migrated from a temporary `ConstType` workaround to proper `VariantType`:

```pascal
// Old Temporary workaround
var ARRAY_OF_CONST = NewDynamicArrayType(CONST)

// New: Proper implementation
var ARRAY_OF_CONST = NewDynamicArrayType(VARIANT)
```

This migration ensures:
- Proper type safety with runtime checking
- Consistent boxing/unboxing semantics
- Better error messages
- Future-proof for additional Variant features

## Performance Considerations

### Runtime Overhead

Variants introduce performance costs compared to statically-typed variables:

1. **Boxing/Unboxing**: Wrapping values in VariantValue containers
2. **Type Checking**: Runtime type dispatch for operations
3. **Memory**: Additional metadata (ActualType field)
4. **Indirection**: Extra pointer dereference to access actual value

**Recommendation**: Use Variants only when dynamic typing is necessary. Prefer statically-typed variables for performance-critical code.

### When to Use Variants

✅ **Good Use Cases**:
- Format() and similar variadic functions
- JSON/dynamic data parsing
- Database field values of unknown types
- Prototyping and scripting
- Interfacing with dynamic systems

❌ **Avoid For**:
- Performance-critical loops
- Mathematical computations
- When types are known at compile-time
- Simple data structures

### Optimization Tips

1. **Extract Early**: Convert Variants to typed variables once, reuse:
   ```pascal
   var v: Variant := getSomeValue();
   var i: Integer := VarToInt(v);  // Convert once
   // Use i repeatedly in calculations
   ```

2. **Minimize Conversions**: Avoid repeated VarToX calls in loops:
   ```pascal
   // Bad
   for j := 1 to 1000 do
       x := VarToInt(v) + j;  // Converts 1000 times

   // Good
   var i: Integer := VarToInt(v);  // Convert once
   for j := 1 to 1000 do
       x := i + j;
   ```

3. **Type Checking**: Use VarIsNumeric() before conversion to avoid exceptions:
   ```pascal
   if VarIsNumeric(v) then
       i := VarToInt(v)
   else
       PrintLn('Not a number');
   ```

## Implementation Details

### Internal Structure

```go
// Runtime Value Representation
type VariantValue struct {
    Value      Value      // Actual wrapped value (IntegerValue, FloatValue, etc.)
    ActualType types.Type // Semantic type information
}

// Semantic Type Representation
type VariantType struct{}

func (t *VariantType) String() string { return "Variant" }
func (t *VariantType) TypeKind() string { return "VARIANT" }
```

### Type System Integration

```
Semantic Layer:        types.VARIANT (VariantType)
                              ↓
Runtime Layer:         VariantValue { Value, ActualType }
                              ↓
Actual Value:          IntegerValue | FloatValue | StringValue | ...
```

### Boxing Implementation

```go
// Automatic boxing when assigning to Variant
func boxVariant(value Value) *VariantValue {
    if value == nil {
        return &VariantValue{Value: nil, ActualType: nil}
    }

    // Map runtime type to semantic type
    var actualType types.Type
    switch value.Type() {
    case "INTEGER": actualType = types.INTEGER
    case "FLOAT":   actualType = types.FLOAT
    case "STRING":  actualType = types.STRING
    case "BOOLEAN": actualType = types.BOOLEAN
    }

    return &VariantValue{Value: value, ActualType: actualType}
}
```

### Unboxing Implementation

```go
// Unwrap Variant to get actual value
func unwrapVariant(value Value) Value {
    if variant, ok := value.(*VariantValue); ok {
        if variant.Value == nil {
            return &NilValue{}
        }
        return variant.Value
    }
    return value
}
```

## Future Work

### Planned Enhancements

1. **Semantic Operator Support**: Full semantic analysis for Variant operators (+, -, *, /, comparisons)
2. **Additional VarType Codes**: Support for varArray element type tracking
3. **Advanced Conversions**: VarCast with custom conversion rules
4. **Null Propagation**: Optional null-safe operations
5. **Performance Optimizations**: Inline boxing for common cases

### Current Limitations

- **Semantic Operators**: Variant arithmetic/comparisons work at runtime but may require `--type-check=false` in some contexts
- **Object/Interface Variants**: Limited support for class instances and interfaces
- **Variant Arrays**: Element type tracking is simplified (varArray without element type detail)

## Examples

### Complete Example

```pascal
// Variant basics demonstration
var v: Variant;

begin
    // Type introspection
    PrintLn(VarIsNull(v));        // True
    PrintLn(VarType(v));          // 0 (varEmpty)

    // Dynamic typing
    v := 42;
    PrintLn(VarType(v));          // 3 (varInteger)
    PrintLn(VarIsNumeric(v));     // True

    v := 'hello';
    PrintLn(VarType(v));          // 256 (varString)
    PrintLn(VarIsNumeric(v));     // False

    // Conversions
    v := '123';
    var i: Integer := VarToInt(v);
    PrintLn(i);                   // 123

    // Heterogeneous arrays
    var arr: array of Variant := [42, 'text', 3.14, True];
    PrintLn(Format('Values: %d, %s, %.2f, %s', arr));
    // Output: Values: 42, text, 3.14, true
end.
```

### Error Handling

```pascal
var v: Variant := 'not a number';

// Safe conversion with error handling
if VarIsNumeric(v) then begin
    var i: Integer := VarToInt(v);
    PrintLn('Converted: ' + IntToStr(i));
end else begin
    PrintLn('Cannot convert to integer');
end;
```

## Debugging & Troubleshooting

### Inspecting Variant Contents

Use built-in functions to examine Variants:

```pascal
var v: Variant := someValue;

// Check type
PrintLn('Type code: ' + IntToStr(VarType(v)));

// Check if initialized
if VarIsNull(v) then
    PrintLn('Variant is uninitialized')
else
    PrintLn('Variant contains: ' + VarToStr(v));

// Check if numeric
if VarIsNumeric(v) then
    PrintLn('Can perform arithmetic');
```

### Common Issues

#### Uninitialized Variants

**Problem**: Using a Variant before assignment.

```pascal
var v: Variant;
PrintLn(v);  // Prints empty (VarType = 0)
```

**Solution**: Always initialize Variants before use or check with `VarIsNull()`.

```pascal
var v: Variant;
if VarIsNull(v) then
    v := 0;  // Assign default value
```

#### Type Conversion Failures

**Problem**: Invalid string-to-numeric conversions raise errors.

```pascal
var v: Variant := 'hello';
PrintLn(VarToInt(v));  // ERROR: cannot convert string 'hello' to Integer
```

**Solution**: Validate before converting or use try-except.

```pascal
var v: Variant := 'hello';
if VarIsNumeric(v) then
    PrintLn(VarToInt(v))
else
    PrintLn('Not numeric');
```

#### Performance with Large Arrays

**Problem**: Boxing/unboxing has overhead for large arrays of Variant.

**Solution**: Use typed arrays when possible. Only use `array of Variant` for truly heterogeneous data.

```pascal
// Prefer typed arrays:
var nums: array of Integer := [1, 2, 3];  // Fast

// Use Variants only when needed:
var mixed: array of Variant := [1, 'two', 3.0];  // Slower
```

### Debugging Tips

1. **Print VarType codes** to understand what's stored:
   ```pascal
   PrintLn('VarType: ' + IntToStr(VarType(myVar)));
   ```

2. **Use VarToStr for inspection** (works with all types):
   ```pascal
   PrintLn('Value: ' + VarToStr(myVar));
   ```

3. **Check semantic analysis warnings** - enable with `--type-check` flag.

## Edge Cases & Gotchas

### Nested Variants

Variants **do not** nest. Assigning a Variant to another Variant unwraps then re-wraps:

```pascal
var v1: Variant := 42;
var v2: Variant := v1;
PrintLn(VarType(v2));  // 3 (Integer), NOT Variant
```

This prevents "Variant of Variant" situations.

### Empty Variant Behavior

Empty Variants convert to sensible defaults:

```pascal
var v: Variant;  // Uninitialized
PrintLn(VarToInt(v));    // 0
PrintLn(VarToFloat(v));  // 0.0
PrintLn(VarToStr(v));    // "" (empty string)
```

### Boolean Conversions

Booleans convert to numeric values:

```pascal
var v: Variant := True;
PrintLn(VarToInt(v));    // 1
PrintLn(VarToFloat(v));  // 1.0

v := False;
PrintLn(VarToInt(v));    // 0
```

### Type Code Compatibility

The `varEmpty`, `varNull`, `varInt64`, `varDouble`, `varBoolean`, `varString`
(and the remaining Delphi) type-code constants are predeclared, so compare
against them rather than against raw numbers:

```pascal
var v: Variant := 42;
if VarType(v) = varInt64 then
    PrintLn('Integer variant');
```

## Test Suite

Comprehensive tests are available in `testdata/variant/`:

- `basic.dws` - Declarations, assignments, type checking
- `conversions.dws` - Type conversions and VarToX functions
- `array_of_const.dws` - Heterogeneous arrays and Format()
- `arithmetic.dws` - Operations (requires semantic support)
- `edge_cases.dws` - VarClear(), empty Variants, boundary values

Run tests:
```bash
./bin/dwscript run --type-check=false testdata/variant/basic.dws
./bin/dwscript run --type-check=false testdata/variant/conversions.dws
./bin/dwscript run --type-check=false testdata/variant/edge_cases.dws
```

## References

- **DWScript Documentation**: https://www.delphitools.info/dwscript/
- **Delphi Variant Reference**: https://docwiki.embarcadero.com/Libraries/en/System.Variants
- **Original Implementation**: `reference/dwscript-original/Source/dwsVariant.pas`

## Related Documentation

- `docs/guide/enums.md` - Enumerated types and Ord() function
- `AGENTS.md` - Project overview and architecture

---

**Task Status**: ✅ Complete (Tasks 9.220-9.239)
**Last Updated**: 2025-01-XX
**Compatibility**: DWScript/Delphi Variant semantics
