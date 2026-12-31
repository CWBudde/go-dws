# Records and record type values

A record annotation declares an instance with its own fields. Using the record
name as a value produces a record type value, whose inferred type is
`meta of <record name>`:

```pascal
type TCounter = record
  Value: Integer;
  class var Count: Integer;
  class procedure Add(amount: Integer);
  begin
    Count += amount;
  end;
end;
type TAlias = TCounter;

var item: TAlias;             // Record instance
var counter := TCounter;     // Record type value
var aliasCounter := TAlias;  // Same record type, accessed through its alias
var copiedCounter := counter;

counter.Count := 1;
aliasCounter.Add(2);
PrintLn(copiedCounter.Count); // 3
```

Aliases and copied type values share the record's class variables and class
methods. Record instances remain values: copying an instance copies its fields.
A record type value cannot be assigned a record instance, and distinct record
declarations have distinct metatypes even when their fields are identical.

Record type values expose class variables, class constants, class methods, and
properties with class-side accessors. Instance fields and instance methods
require a record instance. Named and default indexed properties retain their
read/write behavior through inferred type values, including compound assignment.

An assignment to a class variable takes effect immediately. In a class
property getter, a nested call sees the change through the record type.
If the getter later raises an exception or fails during an operation such
as division, the handler still sees the completed assignment.

```pascal
var zero := 0;
type TCounter = record
   class var Count: Integer;
   class function ReadValue: Integer;
   begin
      Count := 1;
      Result := 10 div zero;
   end;
   class property Value: Integer read ReadValue;
end;

try
   PrintLn(TCounter.Value);
except
   PrintLn(TCounter.Count);  // 1
end;
```

## Method calls and defaults

Native instance and class methods accept omitted default parameters, including
calls by bare method name inside another record method:

```pascal
type TPrinter = record
  procedure WriteValue(value: Integer = 7);
  begin
    PrintLn(value);
  end;
  class procedure WriteStatic(value: Integer = 8);
  begin
    PrintLn(value);
  end;
  procedure Run;
  begin
    WriteValue();
    WriteStatic();
  end;
end;
var printer: TPrinter;
printer.Run();       // 7, then 8
TPrinter.WriteStatic(); // 8
```

Defaults use the record declaration's constant scope, so a caller-local variable
with the same name cannot replace a constant default. Out-of-line implementations
retain defaults from their declarations.

Declare `overload` to select among same-named signatures by argument types and
available defaults. An instance context can select either an instance or class
method from the same set; a class context selects class methods. Parenthesized
implicit calls use those signatures too.
Count and overload diagnostics identify the written method name. Instance
method type diagnostics count the implicit receiver as argument 0; see
[Error messages](error-messages.md) for their positions.

## Indexed property declarations

Named, inline and anonymous records accept grouped value, `var` and `const` index
parameters. Each modifier applies to its comma-separated names and resets after
the semicolon:

```pascal
type TLookup = record
  function Get(var key, offset: Integer; const limit: Integer): Integer;
  begin
    Result := key + offset + limit;
  end;
  property Item[var a, b: Integer; const c: Integer]: Integer read Get;
end;
```

Accessor parameter names may differ from the property's names. Types, passing
modes and default presence must agree; declaration errors check them in that
order. Getter result checks come first, and setter Value modes/defaults are
outside index equality. Forwarded properties validate the selected underlying
accessor while retaining their own index signature. Record property printing
preserves class/default flags and index groups.

Use `r.P[i]` to call a getter by name. With `default;` on the declaration,
`r[i]` calls the same getter. The compiler checks the whole comma-separated
list. A `var` index needs writable storage, which the getter can change.

```pascal
type TCounter = record
  function Next(var n: Integer): Integer;
  begin Inc(n); Result := n; end;
  property P[var a: Integer]: Integer read Next; default;
end;
var r: TCounter;
var i := 3;
PrintLn(r.P[i]);
PrintLn(i);
PrintLn(r[i]);
PrintLn(i);
```

This prints `4`, `4`, `5` and `5` on separate lines. Passing `(i)` also
preserves the location. A literal or a computed value such as `(i+1)`
cannot supply a `var` index.

Inside a record method, `P[i]` and `Self.P[i]` use the same property
unless a local name or parameter hides `P`. The same index modes apply
when the record comes from a field, a method or another indexed property.
For example, `box.Items[0][i]` calls `Items` once and passes `i` to the
returned record's default getter.

An indexed write evaluates the receiver first, then each index from left
to right, then the assigned value. For example, `rows[Row()].P[a[I()]] := RHS()`
passes the original array element to a `var` index even if `RHS` replaces
`a` or `rows`. A separate copy of the record keeps its old fields. If an
index raises an exception, neither `RHS` nor the setter runs.

When an index is itself a record, a value or `const` parameter captures
its value before the assigned expression runs. A `var` parameter observes
later changes to the caller's record. A setter can also take its last
parameter by reference. With `procedure Put(i: Integer; var v: Integer)`,
`r.P[2] := x` lets `Put` update `x`. A literal cannot supply `v`.

In the default language, `r.P[i] += n` calls the getter, evaluates `n`
and calls the setter with the same captured arguments. A getter that
increments a `var` index changes what the setter sees. Compatibility mode
rejects combined assignments to properties.

### Expressions and forwarding

An expression can use its own index names, the record's fields and names
visible where the record was declared. A writer also receives `Value`.

```pascal
type TLookup = record
  F: Integer;
  property P[a: Integer]: Integer read (a+1) write (F := Value+a);
  property Q[b: Integer]: Integer read P write P;
  property Last[c: Integer]: Integer read Q write Q; default;
end;
var r: TLookup;
PrintLn(r.P[3]);
r[7] := 2;
PrintLn(r.F);
```

This prints `4` and `9`. Both forwarded properties call the body declared
on `P`, where the index is named `a`. Forwarding a `var` index passes
the caller's storage all the way through. A property can forward its two
sides separately, including to private members of the same record.
Circular forwarding and attempts to use a missing getter or setter are
declaration errors.

With `WithTypeCheck(false)` or `run --type-check=false` the evaluator uses
the record declaration to find the accessor and passing modes. For example,
`Check(var row: TCounter)` can use `row.P[i]` and `row[i]` to update the
caller's `i`. A call such as `box.Give().P[i]` runs `Give` once. An
inaccessible property, a missing method or incompatible parameter modes
produce a runtime error when the property is used. Keep checking enabled
to diagnose invalid declarations even when no code reaches them.

Both [formatter profiles](../decisions/formatter-style-guide.md) preserve
the grouped parameters and the position of each declaration within its
visibility section. This also applies to an inline or anonymous record.

### Reading declaration errors

If a record index says `array of ]`, the compiler reports `Type expected`
at `]` and keeps the bracket to finish the index list. A missing element
before `;` works the same way. The compiler uses `Variant` for the missing
element while checking subsequent declarations. A named element it cannot
resolve, as in `array of Missing`, reports `Unknown name "Missing"`.

An invalid property result type leaves the other fields, methods and
properties available for checking. A missing closing bracket stops the
declaration instead. Earlier diagnostics remain visible and later code is
unread. None of these errors produces an executable program.

## Helpers

A nonstatic class method in a record helper receives a record type value as
`Self`. Its instance methods receive a record instance; static methods have no
`Self`. Ordinary record class methods also have no `Self` and can access the
record's class members by name.

Explicit helper calls accept an inferred record type value as their first
argument:

```pascal
type TCounterHelper = helper for TCounter
  class function ReadCount: Integer;
  begin
    Result := Self.Count;
  end;
end;

PrintLn(counter.ReadCount);
PrintLn(TCounterHelper.ReadCount(counter));
```

A helper declared for an alias retains that alias's helper selection when its
type value is inferred or copied. See [Helpers](helpers.md) for helper syntax and
explicit calls.
