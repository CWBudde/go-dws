# Lambda Expressions in go-dws

Lambda expressions (also called anonymous functions or closures) allow you to define inline functions without declaring them separately. This document describes lambda support in go-dws.

With `run --dwscript-compatibility` or `dwscript.WithDWScriptCompatibility(true)`,
a statement lambda has its own closing `end`. A nested `begin … end` block
needs a second `end` to close the lambda. Arrow expressions keep their usual
syntax. With type checking enabled, the compiler also diagnoses captures
of outer variables and use of local routines as delegates. The examples
below use the default settings, which allow closures.

## Table of Contents

- [Basic Syntax](#basic-syntax)
- [Shorthand Syntax](#shorthand-syntax)
- [Parameters and Return Types](#parameters-and-return-types)
- [Closures and Variable Capture](#closures-and-variable-capture)
- [Nested Lambdas](#nested-lambdas)
- [Higher-Order Functions](#higher-order-functions)
- [Limitations and Known Issues](#limitations-and-known-issues)
- [Implementation Status](#implementation-status)

## Basic Syntax

### Anonymous functions

Assign an unnamed function directly to a routine variable. Declare its
result type and assign `Result` in the body. The closing `end` completes
the function.

```pascal
var f: function(i: Integer): Integer;
f := function(i: Integer): Integer begin Result := i + i end;
PrintLn(f(3));  // 6
f := lambda (i) => i + 1;
PrintLn(f(3));  // 4
```

When a typed arrow expression returns a bare routine name, the target
result type determines whether to call the routine. For example,
`lambda => GetVal` calls `GetVal` when the expected result is an Integer
and returns the callback itself when its signature matches the result type.

### Full Syntax

Define a lambda using the `lambda` keyword with a `begin/end` block:

```pascal
var double := lambda(x: Integer): Integer begin
  Result := x * 2;
end;

PrintLn(IntToStr(double(5)));  // Output: 10
```

### Procedure Lambda

Lambdas without a return type act as procedures:

```pascal
var printMessage := lambda(msg: String) begin
  PrintLn('Message: ' + msg);
end;

printMessage('Hello!');  // Output: Message: Hello!
```

## Shorthand Syntax

Use `=>` for an expression that returns a value. A call such as `PrintLn(msg)`
has no result, so use a [procedure body](#procedure-lambda) for it.

```pascal
var triple := lambda(x: Integer): Integer => x * 3;

PrintLn(IntToStr(triple(4)));  // Output: 12
```

The shorthand form automatically wraps the expression in a `begin/end` block with `Result :=`.

## Parameters and Return Types

### Multiple Parameters

**NOTE**: Current implementation uses comma separators (BUG - see Known Issues):

```pascal
var add := lambda(a: Integer, b: Integer): Integer => a + b;
PrintLn(IntToStr(add(3, 7)));  // Output: 10
```

### No Parameters

```pascal
var getValue := lambda(): Integer => 42;
PrintLn(IntToStr(getValue()));  // Output: 42
```

Parameterless function pointers, lambdas, and bound method pointers used as `and`
or `or` operands are invoked automatically:

```pascal
var ready: function: Boolean := lambda => True;
PrintLn(ready and True);  // Output: True
PrintLn(False or ready); // Output: True
```

Operands are evaluated from left to right. Boolean `and` skips the right operand
when the left is false; Boolean `or` skips it when the left is true. Each callback
that is needed runs once. Integer and enum results use bitwise operations and
evaluate both operands. Variant results follow the existing Variant operator rules.
Exceptions from invoked callbacks propagate normally, including nil-pointer calls;
a skipped callback is never invoked. Assigning a callback to another function
pointer still preserves the callback without invoking it.

### Testing whether a callback is assigned

Use `Assigned(f)` to inspect a routine variable. Assign `nil` to clear it.
Neither operation calls the routine. In `f = nil` and `f <> nil` the
compiler instead reads a call and compares its result.

```pascal
type TGet = function: TObject;
var calls := 0;
function Get: TObject; begin Inc(calls); Result := nil; end;
var f: TGet := @Get;
PrintLn(Assigned(f));  // True, calls = 0
PrintLn(f = nil);      // True, calls = 1
PrintLn(f() <> nil);   // False, calls = 2
f := nil;
PrintLn(Assigned(f));  // False, calls = 2
```

Calling an unassigned function raises `Function pointer is nil`. Procedures
have no result to compare, and an Integer result also gives `Invalid Operands`.
For object results keep `nil` on the right. With `nil = f` the compiler
reports `Interface expected`. A dynamic array result accepts either order
and compares equal to `nil` whenever its length is zero.

The same rules apply to an array of callbacks. `Assigned(a[i])` reads the
binding. For an object result, `a[NextIndex()] = nil` calls `NextIndex`
once and invokes the selected callback once.

### Calling a stored callback

A record or class field can hold a callback. Readable properties can
expose callbacks through a record, class or interface.

```pascal
type F = function(x: Integer = 7): Integer;
type T = record cb: F; end;
function Twice(x: Integer = 3): Integer;
begin
  Result := x * 2;
end;

var r: T;
r.cb := @Twice;
var saved: F := (r.cb);
PrintLn(r.cb(3));    // 6
PrintLn((r.cb)(4));  // 8
PrintLn(saved());    // 14
PrintLn(Twice());    // 6
```

The declared type `F` supplies the default for `r.cb()` and `saved()`.
Calling `Twice()` directly uses its own default. A required argument
stays required even if the assigned routine could supply one.

As a statement, `r.cb;` invokes the callback and discards its result.
In this example `Print(r.cb)` and `Print((r.cb))` each print 14.
Passing `r.cb` to a parameter of type `F` gives the callee the callback.
Use `Assigned(r.cb)` to test it without calling it.

Parameter modes also travel with the signature. For a callback declared
as `function(lazy x: Integer): Integer`, a body that reads `x + x`
evaluates the argument twice. If the argument reads a variable changed
between those reads, the second read sees the change.

`@r.cb` copies the current callback. A later assignment to `r.cb` leaves
the copy intact. A call reads the receiver and getter once, before the
arguments, so even an argument that replaces the field cannot change
the current call. Inside a method, a local variable or parameter named
`cb` hides the member. Use `Self.cb(3)` to call the member explicitly.
For a property, access depends on the property's visibility. A public
property may read a private field. Grouping a private property or taking
its address still requires access to the property.

### Callable return types

Callable signatures can contain other callable signatures as parameters or return
types. Named declarations and inline annotations preserve each level's parameter
modifiers and `of object` suffix. A suffix belongs to the signature where it is
written, including a nested returned method pointer.

When an assignment needs a factory's result, it invokes the outer callable once
and retains the returned callable. A compatible callable reference is copied
without invocation; `@` captures a reference explicitly:

```pascal
type TIntCallback = function: Integer;
type TFactory = function: TIntCallback;
var outerCalls := 0;
var innerCalls := 0;

function ReadValue: Integer;
begin
  innerCalls += 1;
  Result := 42;
end;

function MakeCallback: TIntCallback;
begin
  outerCalls += 1;
  Result := @ReadValue;
end;

var factory: TFactory := @MakeCallback;
var callback: TIntCallback := factory;
PrintLn(outerCalls); // 1
PrintLn(innerCalls); // 0
PrintLn(callback()); // 42
PrintLn(innerCalls); // 1
```

A returned callable cannot be boxed into a JSONVariant; the diagnostic describes
that returned type without invoking it again. See [JSON type mapping](json-type-mapping.md).

The same selection applies to a routine qualified by its imported unit name.
Reading a factory from an indexed array member evaluates the receiver and each
index once, before invoking the selected factory. Compatible reference copies
retain the reference without invoking that factory.

### Intrinsic Class Members as Pointers

`ClassName` and `ClassType` are parameterless class members, so they can be captured
as pointers instead of being read. `@` captures explicitly; a context that expects a
parameterless function captures implicitly:

```pascal
var proc := @TObject.ClassType;
PrintLn(proc.ClassName);        // Output: TObject

type TClassA = class(TObject);
var a : array of function : TClass;
a.Add(TObject.ClassType);
a.Add(TClassA.ClassType);
PrintLn(a[0]().ClassName);      // Output: TObject
PrintLn(a[1]().ClassName);      // Output: TClassA

var names : array of function : String;
names.Add(TClassA.ClassName);
PrintLn(names[0]);              // Output: TClassA (auto-invoked on read)
```

`TClassA.ClassType` yields `class of TClassA`, which a `function : TClass` slot accepts.
A class that declares its own method of the same name takes precedence over the
intrinsic. A parameterless pointer in a receiver position (`proc.ClassName`) is
invoked before the member is looked up.

### Type Inference

Return types can be inferred from the lambda body:

```pascal
var square := lambda(x: Integer) => x * x;  // Return type inferred as Integer
```

Assignments to `Result` in a lambda body also determine its return type, including
assignments in `if` branches. The name is case-insensitive; using a different case
can still produce a spelling hint under pedantic diagnostics.

An omitted parameter type is inferred when the surrounding assignment or call supplies
a function-pointer type. A standalone lambda needs explicit parameter types.

## Closures and Variable Capture

Lambdas can capture and use variables from their enclosing scope:

### Simple Capture

```pascal
var factor := 10;
var multiply := lambda(x: Integer): Integer => x * factor;

PrintLn(IntToStr(multiply(5)));  // Output: 50
```

### Reference Semantics

Captured variables use reference semantics - changes inside the lambda affect the outer scope:

```pascal
var counter := 0;
var increment := lambda() begin
  counter := counter + 1;
end;

increment();
increment();
PrintLn(IntToStr(counter));  // Output: 2
```

### Keeping a variable after a call

Saving a lambda or nested routine keeps each variable it uses alive when
the declaring call finishes, even if the call raises an exception. Siblings
from the same call share the variable. In this example, `clear` releases
the object and `show` sees the change.

```pascal
type TNotice = procedure;
type TItem = class(IInterface)
  destructor Destroy; override;
  begin
    PrintLn('released');
  end;
end;
var show, clear: TNotice;

procedure SetUp;
begin
  var item: IInterface := new TItem;
  show := lambda begin PrintLn(Assigned(item)) end;
  clear := lambda begin item := nil end;
end;

SetUp();
show();        // True
clear();       // released
show();        // False
clear := nil;
show := nil;
```

If neither callback clears `item`, the last callback to go out of scope
releases it. Another call to `SetUp` creates a fresh variable. An unrelated
local or a variable hidden by a lambda parameter retains its ordinary
lifetime. A `var` argument still aliases its caller's storage. A `lazy`
argument evaluates in the caller's scope on each read.

An unreferenced callback that captures its own storage can form a cycle.
A recursive lambda that captures its own variable is the usual case. The
evaluator reclaims the memory of such callbacks from time to time while the
program runs. If the cycle holds an object, the object's destructor runs at
program cleanup. To release it sooner, clear the callback or the captured
object explicitly.

### Multiple Lambdas Sharing Variables

Multiple lambdas can capture and modify the same variable:

```pascal
var shared := 100;

var add10 := lambda() begin
  shared := shared + 10;
end;

var subtract5 := lambda() begin
  shared := shared - 5;
end;

add10();        // shared = 110
subtract5();    // shared = 105
```

## Nested Lambdas

Lambdas can return other lambdas, enabling advanced patterns:

### Factory Pattern

```pascal
type TAdder = function(y: Integer): Integer;

function makeAdder(x: Integer): TAdder;
begin
  Result := lambda(y: Integer): Integer => x + y;
end;

var add5 := makeAdder(5);
var add10 := makeAdder(10);

PrintLn(IntToStr(add5(3)));   // Output: 8
PrintLn(IntToStr(add10(3)));  // Output: 13
```

### Counter Pattern

```pascal
type TCounter = function(): Integer;

function MakeCounter(): TCounter;
var
  count: Integer;
begin
  count := 0;
  Result := lambda(): Integer begin
    count := count + 1;
    Result := count;
  end;
end;

var counter := MakeCounter();
PrintLn(IntToStr(counter()));  // Output: 1
PrintLn(IntToStr(counter()));  // Output: 2
PrintLn(IntToStr(counter()));  // Output: 3
```

## Higher-Order Functions

go-dws provides built-in higher-order functions that work with lambdas:

### Map

Transform each element of an array:

```pascal
// NOTE: Array literal syntax not yet implemented - see Known Issues
var doubled := Map(numbers, lambda(x: Integer): Integer => x * 2);
```

### Filter

Filter array elements by a predicate:

```pascal
var evens := Filter(numbers, lambda(x: Integer): Boolean => (x mod 2) = 0);
```

### Reduce

Reduce an array to a single value:

```pascal
var sum := Reduce(numbers, lambda(acc: Integer, x: Integer): Integer => acc + x, 0);
```

### ForEach

Execute a lambda for each element (side effects):

```pascal
ForEach(items, lambda(item: String) begin
  PrintLn('- ' + item);
end);
```

## Limitations and Known Issues

### Critical Bugs

1. **Lambda parameters use comma separators instead of semicolons** (Task 9.239)
   - Current: `lambda(x: Integer, y: Integer): Integer`
   - DWScript standard: `lambda(x: Integer; y: Integer): Integer`
   - **This breaks DWScript compatibility and must be fixed**

### Missing Parser Features

2. **Inline function pointer types not supported** (Tasks 9.240-9.241)
   - Cannot use: `var f: function(x: Integer): Integer;`
   - Must use: `type TFunc = function(x: Integer): Integer; var f: TFunc;`

3. **`array of TypeName` syntax not supported** (Tasks 9.242-9.243)
   - Cannot declare: `var arr: array of Integer;`
   - Cannot use: `procedure PrintArray(arr: array of Integer);`

4. **Array literals interpreted as set literals** (Task 9.244)
   - Cannot use: `var nums := [1, 2, 3, 4, 5];`
   - Workaround: Use `SetLength()` and manual assignment

### Missing Built-in Functions

5. **BoolToStr not implemented** (Task 9.245)
   - Workaround: Use `if/then/else` to print booleans

## Implementation Status

### Completed Features

- ✅ Lambda expression parsing (shorthand and full syntax)
- ✅ Lambda evaluation and execution
- ✅ Closure capture with reference semantics
- ✅ Nested lambdas and multi-level capture
- ✅ Function pointer type compatibility
- ✅ Higher-order functions (Map, Filter, Reduce, ForEach)
- ✅ Return type inference from body
- ✅ Integration tests and documentation

### Not Yet Implemented

- ❌ Parameter type inference from context (Task 9.234-9.238)
- ❌ Semicolon parameter separators (Task 9.239 - **CRITICAL BUG**)
- ❌ Inline function pointer types (Tasks 9.240-9.241)
- ❌ Dynamic array syntax (Tasks 9.242-9.244)

### Test Coverage

- **Unit tests**: `internal/interp/lambda_test.go` (986 lines, 30+ test cases)
- **Integration tests**: `cmd/dwscript/lambda_integration_test.go`
- **Test scripts**: `testdata/lambdas/` (basic_lambda, closure, nested_lambda)

All tests pass with current workarounds.

## Examples

See `testdata/lambdas/` for comprehensive examples:

- `basic_lambda.dws` - Lambda creation, calling, types, reassignment
- `closure.dws` - Variable capture, mutations, reference semantics
- `nested_lambda.dws` - Factory patterns, counters, accumulators
- `higher_order.dws` - Map, Filter, Reduce, ForEach usage (requires array literal fix)

## See Also

- **Built-in Functions**: `docs/guide/builtins.md`
- `docs/history/progress-log-2026-07.md` for what was built
