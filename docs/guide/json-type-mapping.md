# JSON ↔ DWScript Type Mapping

**Task**: 9.103
**Status**: Complete
**Related Tasks**: 9.25-9.31, 9.89-9.90, 9.97-9.102, 9.104

---

## Overview

This document describes how JSON types are mapped to DWScript types when parsing JSON strings and how DWScript values are converted to JSON during serialization. Understanding these mappings is critical for working with JSON data in DWScript programs.

**Key Points**:
- JSON parsing uses Go's `encoding/json` library internally
- Most JSON primitive types map directly to DWScript primitives
- JSON arrays and objects are preserved as `JSONValue` types for reference semantics
- All JSON operations support `Variant` wrapping for dynamic typing

---

## Type Mapping Tables

### JSON Namespace: Global Storage and Associative Arrays

The `JSON.Parse`, `JSON.Stringify`, `JSON.Serialize` and `JSON.PrettyStringify`
namespace methods provide the DWScript JSON connector API. `JSON.Parse` preserves
JSON identity inside a Variant, including primitive JSON values. `JSON.Stringify`
returns JSON text; `JSON.Serialize` returns a JSON value built from the supplied
DWScript value.

Global-variable storage converts a JSON string to its decoded text. Explicit
serialization continues to quote and escape that string:

```dws
var text := JSON.Parse('"hello"');
WriteGlobalVar('greeting', text);
PrintLn(ReadGlobalVar('greeting'));  // hello
PrintLn(JSON.Stringify(text));       // "hello"

WriteGlobalVar('items', JSON.Parse('["hello"]'));
PrintLn(ReadGlobalVar('items'));     // ["hello"]
```

The same extraction preserves empty strings and decoded escape characters. Arrays
and objects stored in globals retain their serialized-text representation.

Associative arrays serialize as JSON objects, including empty maps as `{}`. Keys
become JSON member names and values are converted recursively:

```dws
var number : JSONVariant := 1;
var counts : array [String] of Integer;
counts['test'] := number;
PrintLn(JSON.Stringify(counts));      // {"test":1}

var rows : array [String] of array of Integer;
rows['abc'] := [1, 2, 3];
PrintLn(JSON.Stringify(rows));        // {"abc":[1,2,3]}
```

`JSON.Stringify`, `JSON.StringifyUTF8`, `JSON.Serialize` and `JSON.PrettyStringify` use
the map's existing bucket traversal order, the same order exposed by its `Keys`/`Values` operations.
They do not alphabetically sort associative keys. Nested records and objects use
the connector's normal serialization rules, including readable properties and
custom `Stringify` methods where applicable. Serialization must preserve the
source map and any JSON nodes stored inside it.

Base scalar keys (String, Integer, Float, Boolean) and Variant keys, including
aliases, become member names, following DWScript's base-type key check (note
that `array [Boolean] of T` declares a static array, which serializes as a JSON
array);
unsupported record or object keys produce an empty object. Distinct Variant keys
such as Integer `1` and String `'1'` retain both member names in `Stringify`,
`StringifyUTF8`, and `PrettyStringify`, including nested maps and custom
`Stringify` results. `JSON.Serialize` parses that text into a JSON object:
duplicate names keep the last emitted value, in its last occurrence's position.
`JSON.Parse` applies the same overwrite rule.

These operations are implemented in `internal/interp/evaluator/json_namespace.go`
and `json_serialize.go`; global-storage conversion is in
`internal/builtins/globalvars_funcs.go`. Inline record types work as elements
of static and dynamic arrays, including nested arrays and named array types.

### In-memory JSON queries

Pass `dwscript.WithJSONQueries(true)` to `dwscript.New` to enable `from`
in the main source and its units. Use the checked AST interpreter. The
extension needs no database, network, filesystem or registered unit.
It is off by default. Names such as `from` and `order` remain available
as identifiers. A bare `from` followed by a name introduces a query.
If an assignment ends with a variable named `from`, use a semicolon
before the next statement or write `&from` to make the boundary explicit.
A loop's `step` still separates its bound and stride.

The option applies during compilation. An already checked program can run
on another engine under that engine's capabilities.

A query starts with `from` followed by a named `JSONVariant` source.
The source can include a call, member access or index. A parameterless
function or stored callback returning `JSONVariant` also works without
parentheses. A plain query returns a deep copy. Changing even a nested
field in the result leaves the source intact.

```dws
var rows := JSON.Parse('[{"item":{"id":1}},{"item":null}]');
var snapshot := from rows;
snapshot[0].item.id := 99;
PrintLn(JSON.Stringify(snapshot));  // [{"item":{"id":99}},{"item":null}]
PrintLn(JSON.Stringify(rows));      // [{"item":{"id":1}},{"item":null}]
```

Use `where` with `=`, `<>`, `<`, `<=`, `>` or `>=`. Combine comparisons
with `and` or `or`. Each bare name on the left reads a field on the
current row. On the right a declared name supplies a script value and
an undeclared name reads another field. The checker resolves implicit
calls before checking for a result and rejects procedures and calls
with missing arguments. The spelling of a JSON key matters. Field names
never become variables outside the query.

```dws
var rows := JSON.Parse('[{"V":0},{"V":1},{"V":2},{},{"V":null}]');
var minimum := 0;
var kept := from rows where V > minimum order by V desc;
PrintLn(JSON.Stringify(kept));     // [{"V":2},{"V":1}]
var missing := from rows where V = Unassigned;
var empty := from rows where V = Null;
PrintLn(JSON.Stringify(missing));  // [{}]
PrintLn(JSON.Stringify(empty));    // [{"V":null}]
```

The interpreter evaluates and snapshots the source once before the first
comparison. Filtering walks array elements or object values in source
order. It returns an array, even when no rows match. In a predicate,
missing fields, explicit nulls and zero are distinct. Neither missing nor
null values participate in ordered comparisons. Mixed integer and float
comparisons follow the usual Variant promotion rules. A float can lose
precision for integers beyond 2^53.

`order by` sorts an array on one or more comma-separated fields. Each
key defaults to `asc` and accepts `desc`. Equal keys preserve input order.
Non-object rows come first. Missing, array and object keys precede scalar
keys in either direction. For a stable ordering across types, ascending
keys sort as null, booleans, numbers and then strings. Numbers sort
numerically and strings sort lexically.

Write `group by` before `order by`. The interpreter sorts the rows before
forming groups. The first occurrence of each key fixes its position in
the result. Each group contains an array in the same row order, including
duplicates. `select` keeps matching fields on each row after grouping.

```dws
var rows := JSON.Parse('[{"K":1,"ID":3},{"K":1,"ID":3},{"K":2,"ID":4}]');
var groups := from rows group by K order by ID desc select ID;
PrintLn(JSON.Stringify(groups));
// {"K":{"2":[{"ID":4}],"1":[{"ID":3},{"ID":3}]}}
```

- Group fields use exact JSON keys. Multiple fields form nested groups.
  Strings supply their contents as group names. Other scalar values use
  their JSON spelling, so the number `1` and the string `"1"` share a
  bucket. A null value groups under `"null"`.
- A non-object row or a missing, object or array key goes into
  `GROUP_FAIL` at that level. A real field of that name works unless
  the query also needs a failure bucket there. That collision raises
  an error at the field. Grouping an empty array returns `{}`.
- With or without grouping, `select` matches names case-insensitively
  and preserves the spelling and order of fields in each object.
  Missing fields are omitted. An object with no matching fields becomes
  `{}` and non-object rows pass through unchanged. Without `where`,
  a non-array source passes through as a copy. To project grouped rows,
  put `select` in the same query as `group by`.

An optional final `into @processor` calls a function once with the completed
result, including an empty array or group object. The function must take
one `JSONVariant` parameter by value or `const` and return a value. A type
alias works. The checker rejects procedures, `var` and `lazy` parameters,
a plain `Variant` and extra parameters, even optional ones.

```dws
function Extract(items: JSONVariant): array of Integer;
begin
   for var i := 0 to items.High() do
      Result.Add(JSON.Stringify(items[i].Value).ToInteger);
end;

var rows := JSON.Parse('[{"Value":1},{"Value":0},{"Value":2}]');
var values := from rows where Value > 0 order by Value desc into @Extract;
for var n in values do PrintLn(n);  // 2, then 1
```

The query takes the function's return type. In this example `values` is an
array of integers. Exceptions propagate through normal `try` and `except`
handling. An earlier error in the source or predicate skips the callback.
A bound method or a stored function pointer can also supply the processor.
The executing engine controls any host calls in that function.

For source formatting, set `JSONQueries` on `printer.Options` before
calling `printer.FormatSource` or `printer.PreviewSource`. The formatter
checks both the input and the resulting source with the same grammar.
The extension does not enable SQL, joins or the database-backed `Linq`
library.

### JSONVariant Conversion and Comparison

Declared JSONVariant variables and parameters materialize the JSON representation
for primitive arguments. Null remains JSON Null; an unassigned Variant becomes
Undefined. JSONVariant aliases behave identically, and existing JSON containers
keep their identity. Assigning a JSON scalar to a typed scalar slot converts to
the slot's declared type.

Routine pointers, method pointers and class references cannot be boxed into a
JSONVariant. A bare callable in an assignment value context supplies one call's
result. If that result is another callable, JSON boxing rejects that returned
value without invoking it again. Assignments to compatible callable slots retain
the reference instead of calling it.

Associative keys convert to their declared key type: a JSON number `123` used
against `array [String] of T` addresses the same entry as `'123'`, for reads,
writes, deletion, and membership. Variant-keyed arrays retain distinct key types.

JSON/Variant comparisons and array membership coerce numeric strings when the
other operand is numeric. Integer comparisons retain Int64 precision before
falling back to floating point. Two strings compare lexically, so JSON number
`1` equals JSON string `"01"`, but JSON strings `"1"` and `"01"` differ. A number
and a nonnumeric string are unequal and unordered: `<>` is true and the other
five comparisons are false. Membership evaluates each visited operand once.

The following sections also describe the older standalone helpers, such as
`ParseJSON` and `ToJSON`; their conversion and formatting paths are separate from
the context-aware `JSON` namespace serializer.

### JSON → DWScript (Parsing Direction)

When you call `ParseJSON(jsonString)`, the following mappings apply:

| JSON Type | JSON Example | DWScript Type | DWScript Value | Notes |
|-----------|--------------|---------------|----------------|-------|
| `null` | `null` | Nil | `NilValue` | Represents absence of value |
| Boolean | `true`, `false` | Boolean | `BooleanValue` | Direct 1:1 mapping |
| Number (whole) | `42`, `-5`, `1000` | Integer | `IntegerValue` (Int64) | When parseable as int64 |
| Number (decimal) | `3.14`, `1.5e10` | Float | `FloatValue` (Float64) | Decimal or scientific notation |
| String | `"hello"`, `""` | String | `StringValue` | UTF-8, escape sequences handled |
| Array | `[1, 2, 3]` | **JSONValue** | `JSONValue` (array) | **Not converted to ArrayValue** |
| Object | `{"key": "value"}` | **JSONValue** | `JSONValue` (object) | **Not converted to RecordValue** |

See the [JSON parser](../../internal/jsonvalue/parse.go) and
[script entry points](../../internal/interp/evaluator/json_namespace.go).

#### Why Arrays/Objects Stay as JSONValue

Arrays and objects remain as `JSONValue` (not converted to `ArrayValue`/`RecordValue`) to preserve **reference semantics**:

```dws
var json := ParseJSON('{"items": [1, 2, 3]}');
var items := json['items'];  // Both json['items'] and items point to same array
items[0] := 99;              // This modifies the original JSON structure
PrintLn(ToJSON(json));       // Outputs: {"items":[99,2,3]}
```

If converted to `ArrayValue`, this would create a copy and mutations wouldn't be visible through other references.

#### Single Ownership (Reparenting)

Reference semantics do **not** mean a node can be in two containers at once. Like
DWScript's `TdwsJSONValue.Owner`, every JSON node knows the container it lives in,
and inserting it somewhere else *moves* it: it is first detached from its previous
owner. Detaching from an object drops the key; detaching from an array removes the
slot, shrinking the array.

```dws
var o := JSON.NewObject;
o.Dati := JSON.Parse('{"Campo":{"IDValue":5}}');
o.SottoOggetto := o.Dati.Campo;   // moves Campo out of Dati
PrintLn(o);  // {"Dati":{},"SottoOggetto":{"IDValue":5}}
```

Use `Clone()` to get a copy that leaves the original in place:

```dws
o.SottoOggetto := o.Dati.Campo.Clone();
PrintLn(o);  // {"Dati":{"Campo":{"IDValue":5}},"SottoOggetto":{"IDValue":5}}
```

The same rule applies to `Add`/`Push`, `a[i] := node`, and `AddFrom` (a move that
empties the source array). `Extend` and `Clone` insert copies, so the source keeps
its nodes. `Swap` exchanges two slots in place and reparents nothing.

Self and transitive cycles raise `JSON circular reference` before detaching a
node, replacing a member, or extending an array. A rejected insertion preserves
both its source and destination. Multiargument `Add` and `AddFrom` retain any
successful earlier transfers; self-`AddFrom` leaves the array unchanged.

Writing beyond the end of a JSON array fills the gap with nulls. A single
assignment can grow the array by up to 1,048,576 slots. Larger jumps raise
an error before moving a node or changing the array. This also applies
when the index comes from a flag enumeration.

Deleting an invalid array index raises a catchable bounds exception and preserves
the array. Deleting an absent object member remains harmless. Writing members or
indices on primitive-backed JSONVariants raises the connector's `Immediate` or
scalar-type diagnostic, including when the value came from a typed initializer.

A variable that still references a moved node keeps working — it points at the same
node, now reachable through its new owner:

```dws
var a := JSON.NewArray;
var b := JSON.NewObject;
a.Add(b);
var a2 := JSON.NewArray;
a2.Add(a[0]);        // b moves from a to a2
b.test := '1';
PrintLn(JSON.Stringify(a));   // []
PrintLn(JSON.Stringify(a2));  // [{"test":"1"}]
```

**Implementation**: `internal/jsonvalue/value.go` (`Owner()`, `Detach()`, and the
adopting `ObjectSet`/`ArraySet`/`ArrayAppend`).

---

### DWScript → JSON (Serialization Direction)

When you call `ToJSON(value)` or `ToJSONFormatted(value, indent)`, the following mappings apply:

| DWScript Type | DWScript Example | JSON Output | Notes |
|---------------|------------------|-------------|-------|
| Nil | `nil` | `null` | Empty/undefined values |
| Boolean | `True`, `False` | `true`, `false` | Lowercase in JSON |
| Integer | `42`, `-5` | `42`, `-5` | No decimal point |
| Float | `3.14`, `1.0` | `3.14`, `1.0` | May include `.0` |
| String | `'hello'` | `"hello"` | Double quotes, escaped |
| **JSONValue** | (from ParseJSON) | Original structure | Unwraps to JSON |
| **ArrayValue** | `[1, 2, 3]` | `[1,2,3]` | Recursive conversion |
| **RecordValue** | `{x: 1, y: 2}` | `{"x":1,"y":2}` | Field names → keys |
| VariantValue | `Variant(42)` | `42` | Unwraps then converts |
| Other types | Custom objects | `null` | Unsupported types |

**Implementation**: `internal/interp/builtins_json.go:212-227` (ToJSON), `internal/interp/json_conversion.go:69-113` (valueToJSONValue)

#### ArrayValue vs JSONValue Arrays

```dws
// DWScript array → JSON array (value semantics)
var arr: array of Integer := [1, 2, 3];
PrintLn(ToJSON(arr));  // [1,2,3]

// JSON array → stays as JSONValue (reference semantics)
var json := ParseJSON('[1, 2, 3]');
PrintLn(ToJSON(json));  // [1,2,3]
```

Both produce the same JSON output, but the internal representation differs.

---

## Variant Integration

### VarType Codes for JSON Values

When JSON values are wrapped in `Variant`, they report specific `VarType` codes:

| JSON Type | VarType Code | VarType Name | Notes |
|-----------|--------------|--------------|-------|
| null (in JSONValue) | `0x0180` | varNull | Inside JSONValue wrapper |
| boolean (in JSONValue) | `0x0181` | varBoolean | Inside JSONValue wrapper |
| number (in JSONValue) | `0x0182` or `0x0183` | varNumber or varInt64 | Depends on parsing |
| string (in JSONValue) | `0x0184` | varString | Inside JSONValue wrapper |
| array (in JSONValue) | `0x0185` | varArray | JSONValue array |
| object (in JSONValue) | `0x0186` | varObject | JSONValue object |
| Primitive types | Standard codes | varInteger, varDouble, etc. | When not in JSONValue |

**Implementation**: `internal/interp/json_conversion.go:158-179` (jsonKindToVarType)

### Wrapping Examples

```dws
// Primitives are unwrapped when parsed
var num := ParseJSON('42');        // IntegerValue(42)
PrintLn(VarType(num));             // varInteger (standard code)

// Arrays/objects stay wrapped
var arr := ParseJSON('[1, 2, 3]'); // JSONValue(array)
PrintLn(VarType(arr));             // varArray (0x0185)

// You can access elements which unwrap primitives
PrintLn(VarType(arr[0]));          // varInteger (element unwrapped)
```

---

## Edge Cases

### Large Numbers

Whole numbers in the signed 64-bit range retain their exact value. Larger
integers, decimals and exponents use `float64` and may lose precision.

```dws
var big := ParseJSON('9223372036854775807');
PrintLn(big);  // 9223372036854775807 (as Integer)

var tooBig := ParseJSON('9223372036854775808');
PrintLn(tooBig);  // As Float (precision loss for numbers beyond int64)
```

If conversion overflows, `JSON.Parse`, `JSON.ParseUTF8`, `ParseJSON` and
the typed array parsers report a JSON parse error. A bad number anywhere
in the document fails the parse. Quote the number to store it as text.
`JSON.ParseIntegerArray` also rejects integers outside the signed 64-bit range.
The standalone `ParseJSON` reads only the first JSON value. Use `JSON.Parse`
when trailing content must also be rejected.

```dws
try
   PrintLn(JSON.Parse('[1e400]'));
except
   on E: Exception do PrintLn(E.Message);
end;
PrintLn(JSON.Stringify(JSON.Parse('["1e400"]')));  // ["1e400"]
```

### Unicode and Escaping

Standard JSON escape sequences are fully supported via Go's `encoding/json`:

```dws
// Unicode escapes
var text := ParseJSON('"\u0048\u0065\u006C\u006C\u006F"');
PrintLn(text);  // "Hello"

// Standard escapes: \n, \t, \", \\, etc.
var escaped := ToJSON('Line 1\nLine 2');
PrintLn(escaped);  // "Line 1\nLine 2"
```

### Empty Values

Empty strings, arrays, and objects are all supported:

```dws
PrintLn(ParseJSON('""'));                   // ""
PrintLn(JSONLength(ParseJSON('[]')));       // 0
PrintLn(JSONKeys(ParseJSON('{}')).Length);  // 0
```

### Limitations

**NaN/Infinity**: Not supported by JSON specification. Use `null` or string constants (`"NaN"`, `"Infinity"`) as workarounds.

**Circular References**: JSON mutations reject direct and transitive cycles with a catchable `JSON circular reference` exception before changing ownership or array size.

---

## Design Decisions

### Reference Semantics for JSON Collections

**Decision**: JSON arrays and objects remain as `JSONValue` (not converted to `ArrayValue`/`RecordValue`)

**Rationale**:
1. **Mutation Visibility**: Changes to nested structures are visible through all references
2. **Performance**: Avoids deep copying large JSON structures
3. **Interoperability**: Easier to round-trip JSON without data structure changes
4. **DWScript Compatibility**: Matches original DWScript behavior

**Trade-off**: You cannot use standard DWScript array/record operations directly:
```dws
var json := ParseJSON('[1, 2, 3]');

// ❌ This won't work - json is JSONValue, not array of Integer
// var doubled: array of Integer := json;

// ✅ Instead, access via indexing
PrintLn(json[0]);  // 1
PrintLn(json[1]);  // 2
```

**When to Use Each**:
- **JSONValue**: Parsing JSON data, working with dynamic structures, need reference semantics
- **ArrayValue**: Static arrays in code, need type safety, value semantics
- **RecordValue**: Static records in code, need field validation

**Implementation**: `internal/interp/json_conversion.go:45-50` (preserves JSONValue), `docs/json_stage_9.89-90.md:186-241` (detailed rationale)

---

### Variant Wrapping Strategy

**Decision**: JSON primitives are unwrapped, collections stay wrapped

**Parsing Result Types**:
```dws
ParseJSON('42')        → IntegerValue (unwrapped primitive)
ParseJSON('3.14')      → FloatValue (unwrapped primitive)
ParseJSON('"hello"')   → StringValue (unwrapped primitive)
ParseJSON('true')      → BooleanValue (unwrapped primitive)
ParseJSON('null')      → NilValue (unwrapped primitive)
ParseJSON('[1,2,3]')   → JSONValue wrapping array (stays wrapped)
ParseJSON('{"a": 1}')  → JSONValue wrapping object (stays wrapped)
```

**Rationale**:
1. **Primitive Ergonomics**: Unwrapped primitives work with standard DWScript operators
2. **Collection Safety**: Wrapped collections prevent accidental type mismatches
3. **VarType Clarity**: Primitives report standard VarType codes, collections report JSON-specific codes

**Examples**:
```dws
// Primitives can be used directly
var x := ParseJSON('42');
PrintLn(x + 10);  // 52 (works because x is IntegerValue)

// Collections need element access
var arr := ParseJSON('[1, 2, 3]');
PrintLn(arr[0] + 10);  // 11 (element unwraps to IntegerValue)
```

**Implementation**: `internal/interp/json_conversion.go:27-54` (selective unwrapping)

---

### Number Parsing Strategy

**Decision**: Try `int64` first, fall back to `float64`

**Algorithm**:
1. Parse JSON number as Go `json.Number` (string representation)
2. Attempt `strconv.ParseInt(num, 10, 64)`
3. If successful → `IntegerValue(int64)`
4. Otherwise, try `strconv.ParseFloat(num, 64)`. Propagate a conversion
   error to the script. A successful conversion gives a floating-point number.

**Examples**:
```dws
ParseJSON('42')          → IntegerValue (exact)
ParseJSON('42.0')        → FloatValue (has decimal point)
ParseJSON('1e10')        → FloatValue (scientific notation)
ParseJSON('9999999999')  → IntegerValue (within int64)
ParseJSON('9999999999999999999')  → FloatValue (exceeds int64, precision loss)
```

**Rationale**:
- Preserves integer precision when possible
- Gracefully handles large numbers as floats
- Matches common JSON library behavior

See [number conversion in the JSON parser](../../internal/jsonvalue/parse.go).

---

### Object Key Ordering

**Parsing**: Insertion order is preserved during parsing (Go's `encoding/json` with `UseNumber()`)

**Standalone `ToJSON` serialization**: Keys are sorted **alphabetically** in output
(Go's `json.Marshal` default). The `JSON.Stringify` namespace method instead
preserves JSON object insertion order; associative arrays follow their existing
bucket traversal order, as described above.

**Example**:
```dws
var json := ParseJSON('{"z": 1, "a": 2, "m": 3}');
PrintLn(ToJSON(json));  // {"a":2,"m":3,"z":1} - alphabetically sorted

// Iteration order matches insertion
for var key in JSONKeys(json) do
    PrintLn(key);  // z, a, m (original order preserved internally)
```

**Rationale**:
- Alphabetical output ensures stable, deterministic JSON for testing/comparison
- Internal order preservation allows iteration in original sequence
- Matches Go's standard library behavior

**Note**: DWScript doesn't guarantee map ordering (implementation-dependent like most languages)

---

## Practical Examples

### Example 1: Parsing Primitives

```dws
// Null
var n := ParseJSON('null');
PrintLn(n);  // (empty/nil)
PrintLn(VarType(n));  // 0 (varEmpty)

// Boolean
var b := ParseJSON('true');
PrintLn(b);  // True
PrintLn(VarType(b));  // 11 (varBoolean)

// Integer
var i := ParseJSON('42');
PrintLn(i + 8);  // 50
PrintLn(VarType(i));  // 3 (varInteger)

// Float
var f := ParseJSON('3.14');
PrintLn(f * 2);  // 6.28
PrintLn(VarType(f));  // 5 (varDouble)

// String
var s := ParseJSON('"Hello, World!"');
PrintLn(s);  // Hello, World!
PrintLn(VarType(s));  // 8 (varString)
```

### Example 2: Parsing Arrays

```dws
var arr := ParseJSON('[1, 2, 3, 4, 5]');

// Access elements by index
PrintLn(arr[0]);  // 1
PrintLn(arr[2]);  // 3

// Get array length
PrintLn(JSONLength(arr));  // 5

// Iterate over elements
for var i := 0 to JSONLength(arr) - 1 do
    PrintLn(arr[i]);
```

### Example 3: Parsing Objects

```dws
var obj := ParseJSON('{"name": "Alice", "age": 30, "active": true}');

// Access properties
PrintLn(obj['name']);   // Alice
PrintLn(obj['age']);    // 30
PrintLn(obj['active']); // True

// Check if field exists
if JSONHasField(obj, 'email') then
    PrintLn(obj['email'])
else
    PrintLn('No email field');  // This executes

// Get all keys
var keys := JSONKeys(obj);
for var key in keys do
    PrintLn(key + ': ' + VarToStr(obj[key]));
```

### Example 4: Nested Structures

```dws
var json := ParseJSON('{
    "users": [
        {"id": 1, "name": "Alice"},
        {"id": 2, "name": "Bob"}
    ],
    "count": 2
}');

// Navigate nested structure
var users := json['users'];
PrintLn(JSONLength(users));  // 2

var firstUser := users[0];
PrintLn(firstUser['name']);  // Alice

// Modify nested values
firstUser['name'] := 'Alice Smith';
PrintLn(ToJSON(json));  // {"count":2,"users":[{"id":1,"name":"Alice Smith"},{"id":2,"name":"Bob"}]}
```

### Example 5: Serialization

```dws
// Serialize primitives
PrintLn(ToJSON(42));          // 42
PrintLn(ToJSON(3.14));        // 3.14
PrintLn(ToJSON('hello'));     // "hello"
PrintLn(ToJSON(True));        // true
PrintLn(ToJSON(nil));         // null

// Serialize arrays (from DWScript code)
var arr: array of Integer := [1, 2, 3];
PrintLn(ToJSON(arr));  // [1,2,3]

// Serialize records (from DWScript code - when records are implemented)
// type TPoint = record x, y: Integer; end;
// var pt: TPoint := {x: 10, y: 20};
// PrintLn(ToJSON(pt));  // {"x":10,"y":20}

// Round-trip: parse, modify, serialize
var data := ParseJSON('{"value": 100}');
data['value'] := data['value'] * 2;
PrintLn(ToJSON(data));  // {"value":200}
```

### Example 6: Pretty Printing

```dws
var data := ParseJSON('{"name":"Alice","scores":[95,87,92]}');

// Compact output
PrintLn(ToJSON(data));
// {"name":"Alice","scores":[95,87,92]}

// Formatted with 2-space indent
PrintLn(ToJSONFormatted(data, 2));
// {
//   "name": "Alice",
//   "scores": [
//     95,
//     87,
//     92
//   ]
// }

// Formatted with 4-space indent
PrintLn(ToJSONFormatted(data, 4));
// {
//     "name": "Alice",
//     "scores": [
//         95,
//         87,
//         92
//     ]
// }
```

### Example 7: Error Handling

```dws
// Invalid JSON syntax
try
    var bad := ParseJSON('{invalid}');
except
    on E: Exception do
        PrintLn('Parse error: ' + E.Message);
end;

// Out of bounds array access
var arr := ParseJSON('[1, 2, 3]');
PrintLn(arr[10]);  // nil (returns nil for out of bounds, doesn't error)

// Missing object key
var obj := ParseJSON('{"a": 1}');
PrintLn(obj['missing']);  // nil (returns nil for missing keys)

// Type checking before access
if JSONHasField(obj, 'a') then
    PrintLn('Has field a: ' + VarToStr(obj['a']));
```

---

## Current Limitations

- **No NaN/Infinity support**: Use `null` or string constants as workarounds
- **Standalone helper ordering**: `ToJSON` sorts object keys alphabetically;
  `JSON.Stringify` preserves JSON object insertion order and associative-map bucket order

---

## Implementation Reference

### Source Files

| Component | File Path | Key Lines |
|-----------|-----------|-----------|
| JSON Value Types | `internal/jsonvalue/value.go` | 6-18 (Kind enum), 44-61 (Value struct) |
| ParseJSON Function | `internal/interp/builtins_json.go` | 37-60 (function), 67-141 (parsing logic) |
| ToJSON Function | `internal/interp/builtins_json.go` | 212-227 |
| ToJSONFormatted Function | `internal/interp/builtins_json.go` | 253-283 |
| Type Conversions | `internal/interp/json_conversion.go` | 27-54 (JSON→DWScript), 69-113 (DWScript→JSON) |
| VarType Mapping | `internal/interp/json_conversion.go` | 158-179 |
| JSON Helper Functions | `internal/interp/builtins_json.go` | 303-507 (Has/Keys/Values/Length) |

### Test Files

| Test Type | File Path | Coverage |
|-----------|-----------|----------|
| Unit Tests - Conversions | `internal/interp/json_conversion_test.go` | 437 lines, 100% coverage |
| Unit Tests - Built-ins | `internal/interp/builtins_json_test.go` | 630 lines, all functions |
| Integration Tests | `internal/interp/json_variant_integration_test.go` | 373 lines, end-to-end |
| DWScript Tests - Basic | `testdata/json/parse_basic.dws` | Primitives |
| DWScript Tests - Arrays | `testdata/json/parse_arrays.dws` | Array parsing |
| DWScript Tests - Objects | `testdata/json/parse_objects.dws` | Object parsing |
| DWScript Tests - Edges | `testdata/json/parse_edge_cases.dws` | Large numbers, unicode, etc. |

### Related Documentation

- **`docs/guide/variant.md`**: Variant type system and boxing/unboxing
- **`docs/history/progress-log-2026-07.md`**: what was built
- **`README.md`**: User-facing JSON examples

---

## Summary

The JSON implementation in go-dws provides a robust, Go-backed JSON parsing and serialization system with the following characteristics:

**Strengths**:
- Full support for all JSON primitive types
- Reference semantics for arrays/objects (mutation-friendly)
- Seamless Variant integration
- Comprehensive Unicode and escape sequence handling
- Large number support (int64 + float64 fallback)
- Pretty-printing support

**Limitations**:
- No NaN/Infinity support (JSON spec limitation)
- Standalone `ToJSON` and namespace `JSON.Stringify` use different object key ordering
- [In-memory queries](#in-memory-json-queries) are opt-in. There is no schema validator.

**Best Practices**:
1. Always use `JSONHasField()` before accessing object properties
2. Check `JSONLength()` before iterating arrays
3. Catch mutation errors when input may contain invalid indices or ownership cycles
4. Use `nil` instead of NaN/Infinity
5. Use `ToJSONFormatted()` for debugging, `ToJSON()` for production

For additional information, see the implementation files and test cases referenced above.
