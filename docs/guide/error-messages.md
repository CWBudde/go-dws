# Error Message Format Documentation

**Tasks**: 9.110-9.118
**Status**: ✅ COMPLETE
**Date**: 2025-11-04

## Overview

This document describes the error message format and improvements implemented in go-dws. The enhanced error messages provide clear, actionable information to help developers quickly identify and fix issues.

## Error Message Structure

All errors in go-dws follow a consistent format with rich contextual information:

```
[Error Type] in <filename>:<line>:<column>
  <line-number> | <source code line>
                  <position marker>
<detailed error message>
[optional: additional context]
```

### Components

1. **Error Type**: Classification (Error, Runtime Error, etc.)
2. **Location**: Filename, line number, column number
3. **Source Context**: The actual line of code that caused the error
4. **Position Marker**: Visual indicator (`^`) pointing to the error location
5. **Detailed Message**: Clear explanation of what went wrong
6. **Additional Context**: Optional extra information (values, types, suggestions)

## Error Categories

### Routine signatures

Routine type diagnostics retain the declared name, routine kind, and parameter
modifiers. Examples include `class function ClassType: TClass`,
`function IntToHex(Integer, Integer): String`, `destructor Destroy`, and
`procedure Test(const String)`. Parameterless routines omit parentheses; unnamed
types retain the space after their kind, as in `procedure (String)`.

Assignments between incompatible routine pointers report both signatures, target
first, at the supplied expression. Parameter passing modes (`const`, `var`, and
`lazy`) participate in compatibility. An incompatible reference with required
parameters can also report `More arguments expected` before the type mismatch,
matching DWScript's diagnostic recovery.

### Call arguments and duplicate methods

Call argument mismatches report `Argument N expects type "X" instead of "Y"`
at the supplied expression, with zero-based numbering. A procedure call has no
value, so its diagnostic ends after the expected type. An argument with its own
error does not receive an additional type-mismatch diagnostic. Strict parameters
declared with `type` reject implicit conversions, including in class methods and
constructors; ordinary parameters retain expected-type inference and conversions.

Record instance methods and helper instance methods reserve argument zero for their receiver.
Their first written argument is numbered one, and the shifted index selects the
next written argument's position, or the method name when none remains. Methods on classes,
record class methods, constructors, and set `Include`/`Exclude` use ordinary
argument numbering.

Regular named routines reject nonvariables and immutable storage with
`Argument N (name) cannot be passed as Var-parameter`, using the parameter's
declared casing, a zero-based index, and the written argument's position.
Constants, `const` and `lazy` parameters, and object `Self` cannot supply a
writable slot. Record `Self` fields, mutable array elements, JSON members,
helper class variables and record static fields retain their storage semantics.
A bare non-callable class property passed to a regular `var` parameter
produces `Invalid Instruction - function or assignment expected` at the
property name, followed by the reference error at the argument. This also
applies when both accessors use the same field. Pass the field itself or
use a temporary variable and assign its value back to the property.
Go-dws preserves a special case for a field-backed property on a freshly
constructed receiver, such as `Mutate(TTarget.Create().Prop)`. The evaluator
captures the new instance once for both the read and the write.

A class variable passed by reference must have the declared parameter type.
A type alias works. Passing a subclass variable to a base-class `var`
parameter would allow the callee to store a different subclass in that slot.
Ordinary value and `const` arguments still accept subclasses.

`Inc` and `Dec` use the same reference sentence for their first argument,
with index zero and parameter name `a`. A writable operand of the wrong type
reports `Integer expected` at that operand. Nested calls report the inner
storage error first. An assignment to a `lazy` parameter reports the error
at its name. Combining parameter modifiers, as in `lazy var`, stops at the
second modifier with `Name expected`.

Assignments to object `Self` report
`Cannot assign a value to the left-side argument` at the assignment operator
and continue semantic analysis, preserving surrounding diagnostics and hints.
Broader method/constructor/helper/indirect-call reference checks remain under
audit. Explicit `@Routine` var arguments retain their existing rejection:
upstream permits writable routine-reference data, but Go-dws still needs
runtime support for those temporary reference slots.

A named routine marked `overload` reports
`There is no overloaded version of "X" that can be called with these arguments`
for an argument-count mismatch, even if only one overload is currently visible.
Unmarked routines retain `More arguments expected`, `Too many arguments`, or
`No arguments expected`. A duplicate class-method signature reports
`There is already a method with name "X"` at the completed header: its semicolon
when no directive follows, otherwise the token after the last directive.

Repeating a plain routine implementation with the same signature reports
`Name "X" already exists` at the second identifier. The compiler still checks
the second body for errors and warnings. A repeated overload uses the completed
header position like a duplicate class method.

Class member calls, including implicit `Self`, named `inherited` calls, and
constructors, use `More arguments expected` or `Too many arguments` for unmarked
signatures. Parameterless class members use `Too many arguments`; specialized
helper and regular-routine policies are separate. A marked class-member or
constructor set uses the overload sentence above, even for a sole marked method.

These class calls read all written arguments before validating types and count.
A supplied parameter's type mismatch suppresses the count error. An error inside
an argument is reported first and can still be followed by the count error, even
when the argument is on a later line. Omitted default parameters remain optional
and execute normally. Constructor dispatch respects an unmarked constructor's
hiding of same-named ancestor constructors. An inherited all-optional
`Create` remains callable through empty subclasses. The declaring class
breaks a tie with `TObject.Create`. Two competing default constructors on
the same class can still produce a [declaration conflict](../history/progress-log-2026-12.md#155-inherited-constructor-selection).

Count and overload diagnostics anchor at the method or constructor name,
including the name following `inherited`. For `new T(...)`, the anchor is `T`
(or the written metaclass expression). Existing result-type recovery is retained.
Parenthesized native record calls follow the same type-before-count policy,
including implicit `Self` calls and class methods. Unmarked record signatures
use the count sentences; marked overloads use the overload sentence even when
only one declaration exists. These calls read every supplied argument, retain
defaulted parameters, and anchor count/overload errors at the method name.

A record instance method's receiver is argument 0 in DWScript, so its first
written parameter is reported as argument 1. For a type error, DWScript uses
that shifted index to look up the written argument positions: the next written
argument, or the method name when no next argument exists. Record class methods
have no receiver argument and report ordinary indices and argument positions.

Direct parenthesized native interface calls, including inherited methods, use
`More arguments expected` or `Too many arguments` at the method name. Their
receiver stays outside the argument list: argument indices start at 0 and type
errors anchor at the supplied expression. All supplied children are read before
count validation, and supplied type mismatches suppress count errors. The method's
return type remains available for subsequent assignment checks.

For a [stored callback](lambdas.md#calling-a-stored-callback), the opening
parenthesis identifies the call. In `r.cb()` a missing required argument
points at `(`, and in `(r.cb)()` it points at the second `(`. Calling a
nil pointer reports `Function pointer is nil` at the same position.
Argument numbers start at zero even for callbacks stored in records.
An ordinary method such as `rec.Ord(1.5)` uses the method's own signature.
Inside that method's class or record, bare `Ord` still names the intrinsic.

Unmarked parenthesized helper calls through a receiver use the same child-before-count
and supplied-type-before-count policy. Count errors anchor at the member name
and parameterless helpers use `Too many arguments`. Instance helpers, including
function helpers, reserve argument 0 for Self; nonstatic class helpers for
records/classes do so too. Their type errors use the shifted position described
above. Static helper methods and class helpers for primitive/interface targets
have no Self argument and use ordinary indices and supplied-expression anchors.
Receiver ownership follows the selected overload, even when instance and static
methods share a name. Implicit Self helper fallback uses the same policy.

Explicit helper-name calls use the same child-before-count and type-before-count
policy. An explicitly supplied Self uses its written argument index and position.
Record class helpers require the matching record metatype, including aliases and
inferred metatype copies; a Variant cannot supply that receiver.

Calls bound to a helper member inside its body use the selected signature's
implicit receiver role, including class/static methods and out-of-line bodies.
Local bindings that shadow the member keep their own call diagnostics.
Inline declaration visibility is retained. A marked helper declaration uses overload
selection even when it is the only visible candidate. Failed receiver, explicit-name,
and bound-body matches report `There is no overloaded version of "X" that can be
called with these arguments` at the member, using its declared name. A found
helper's failed match does not add an inaccessible-member error. Recoverable
child errors precede the enclosing no-match; declaration-case hints and independent
instance-versus-type receiver errors remain visible before ranking.

Successful selection proceeds to ordinary argument checking and execution of that
same declaration and declaring helper. Lazy arguments remain deferred, var arguments
retain their caller's storage, and a statically typed Variant does not choose a new
overload from its contained value. Receiver and ordinary arguments are evaluated once.
Inline helper-body calls retain the declarations visible where the body was written.
For unrelated helpers on the same target, the first declaring helper supplies the
candidate set; a failed match does not try a later helper. Alias-specific lookup
retains precedence. The port's parent-helper extension preserves the complete
inherited overload set and its declaring storage owner when a child has no local
member of that name; a local declaration hides the parent set.

General mixed/inherited candidate collection and ambiguity/Variant ranking remain
under audit; details and bounded runtime acceptance evidence are in the
[helper overload measurement](../architecture/helper-overload-measurement-2026-10.md).

Bare user-helper members are invocations unless a compatible callable type is
expected. Missing required arguments report `More arguments expected` at the
member name while retaining the result type. Compatible references capture the
receiver and helper owner and defer execution; helper-name references include
written Self, while references inside helper bodies bind it implicitly.

Grouping reads the inner helper name as a value before the outer call. A scalar
result reports `Not a method` at the outer opening parenthesis as a compiler stop;
the outer arguments and later diagnostics are suppressed. A callable result is
invoked once by the outer call, with supplied types and children checked before
argument count. A returned callable stored in a variable is retained as a value.

Helper overload selection, helper/interface declaration defaults, bare native
record/interface member reference contexts, and bare inherited-call arity remain
under audit. Imported-helper and metaclass-target
lookup also remain open. Specialized intrinsic helpers retain
their own argument policies.

### Parameter defaults and Swap

A `lazy`, `var`, or `const` parameter with a default reports
`lazy/var/const parameter cannot have a default value` at `=`. Parsing continues
through the initializer and following declarations. The rejected default does
not make the parameter optional. Regular-routine defaults must be constant;
`Constant expression expected` uses the cursor after the initializer, while
incompatible folded scalar constants report their type pair at `=`. Pure calls
and constant aggregates/casts remain valid defaults. An open `array of const`
parameter must use the `const` parameter modifier.

`Swap` checks each argument for writable data and reports `Variable expected`
at the invalid argument. Ordinary variables, array elements, and fields retain
their storage semantics; getter calls and immutable data are rejected. Type
mismatches report `Incompatible types: "X" and "Y"` at `Swap`, with the first
argument's type first. Both types must match, including Variant; invalid
arguments suppress the enclosing pair. A single argument reports `"," expected`
at the closing parenthesis. Explicit `@Print` and `@PrintLn` references expose
DWScript's one-Variant procedure signature.

Assigning to a constant or read-only binding reports
`Cannot assign a value to the left-side argument` at the assignment operator.

### Type-directed punctuation

Completion hints are emitted only when their routine or block finishes. A semantic
stop suppresses unused-local hints for interrupted work while preserving hints from
earlier bodies that finish before a later-source stop.

An interrupted `try` retains the handler types and statements reached before its
syntax stop. A non-class handler type reports `Class reference expected` before
`END expected`; class aliases such as `TAlias = Exception` are accepted. An
interrupted class ancestry list likewise checks reached interface names before
reporting its missing `)`. A reached semantic error at the same position as the
parser stop appears first, with positions compared within the same source.

Ordinary and routine-local record-typed constants require parenthesized field
initializers. Missing `(`
reports `"(" expected` at the first initializer token and stops compilation,
including through record aliases and local constants. Scalar constants and ordinary
calls such as `F(;` retain `Expression expected`. An initializer interrupted after
its opening parenthesis retains the parser's own stop. Retained scalar initializer
fragments do not acquire additional declaration checks.

Checked compilation reserves the special function names below and
`DebugBreak` for variable, ordinary class field, class and standalone routine
declarations. The check ignores case. Rename the declaration and its uses.
Methods, properties and external class fields can still use these names.
`Default` is exempt. During error recovery a rejected declaration can still
resolve later references, avoiding extra punctuation errors.

A forward class declaration such as `type T = class;` needs a definition.
The final diagnostic points to its semicolon. A repeated forward also
reports a duplicate at the later semicolon. Declare the class body before
accessing members such as `T.ClassName`. A short subclass declaration such
as `type TChild = class(TBase);` is already complete.

Unqualified special functions require `(`: `Assert`, `Assigned`, `High`,
`Length`, `Low`, `Ord`, `SizeOf`, `Defined`, `Declared`, `Inc`, `Dec`, `Succ`,
`Pred`, `Include`, `Exclude`, `Swap`, and `ConditionalDefined`. A casing hint
precedes the punctuation stop, anchored at the next token after comments or
whitespace, or at the last real token at EOF. This applies in value, statement,
callback, grouped-callee, range-bound, and unresolved assignment-target contexts.
Existing lexical values/routines and implicit members keep their lookup priority;
qualified user members and explicit calls retain their existing resolution.
Later parser punctuation at the semantic stop is suppressed.

Compiler stops skip program-end unused private field and method hints, even
when the member's declaration precedes the stop. Hints from an earlier completed
routine remain visible. A provisional index stop is resolved before these end checks.

Taking the address of an unshadowed bare special name reads that child's opening
parenthesis first. `@Length` stops with `"(" expected` before creating a callback
or reporting a result-level address error. Grouped/indexed operands preserve this
reading and stop before reading indices. A scalar expected type can emit
`unexpected "@"` before the child is read, as upstream does. Bare `Default`
follows ordinary name lookup without an intrinsic casing hint. Its parenthesized
intrinsic retains its existing behavior.

Taking the address of a bare scalar type reports its missing `(` first, followed
by `unexpected "@"` at the address operator. Scalar variables report the latter
sentence alone. These errors allow subsequent statements to be checked; declared
routines, ordinary builtin references, and callable variables remain valid.

`DebugBreak` is a reserved, valueless intrinsic. Both `DebugBreak;` and
`DebugBreak()` execute as a no-op. If `(` is present, the next token must be `)`;
otherwise compilation stops with `")" expected` at that token before reading an
argument. Comments/newlines do not change this rule; EOF uses the opening `(`.
A malformed call retains its earlier pedantic casing hint, even inside
another argument. For `PrintLn(debugbreak(;` the hint at 1:9 precedes
`")" expected` at 1:20. Strict, normal and disabled hints leave only
the error. A stop in an earlier argument prevents both messages.
Qualified member calls such as `obj.DebugBreak(1)` retain method lookup.

Value and grouped uses report `Expression expected` at the following token.
Taking its address reports that child error before `unexpected "@"`; it does not
create a callback. Constant recovery substitutes null and keeps the declared name
available to later checks, including through unary/binary constant operators.

### Default result namespace

The standard `Default` namespace contains `Print` and `PrintLn`. Other globals
and special functions do not become its members: `Default.Low(Integer)` and
`Default.Length('abc')` stop with `Unknown name "Default.Low"` or
`Unknown name "Default.Length"`, anchored at the member token. Later argument
and statement diagnostics are suppressed. A pedantic casing hint checks the
qualifier (`default` versus `Default`). Qualified member spelling has no separate
casing hint.

The compiler [looks up the member](../architecture/compile-stops.md) before
reading the arguments. Even `Default.Low(;` stops at `Low` (1:9) with
`Unknown name "Default.Low"`. Parsing alone reports `Expression expected` at
the semicolon (1:13). When the member exists, as in `Default.PrintLn(;`,
the compiler reaches the missing expression (1:17). Diagnostics from
completed arguments survive, but the incomplete list has no arity check.
A block's `end` cannot close a call. At EOF, `PrintLn(1 {$HINT 'seen'}`
reports the hint at 1:13 and then `")" expected` at 1:9. The scanner
has reached the hint even though the error points back to the last token.

On an enumeration type name, `TElement.Name(…)` stops with
`There is no accessible method with name "Name" for type TElement` at the member token, before
the arguments are read, unless the call is `ByName(…)` or an empty `()` pair. This also applies
when the argument list is cut short (`TElement.low(;`).

Qualified output bypasses routines and callback variables named `Print` or
`PrintLn`. Compilation records the namespace receiver so a caller's local
`Default` cannot change the binding inside a routine or method. Ordinary local
receivers, parameters, types and implicit members named `Default` keep their
own member resolution.

`Default.PrintLn;` and `Default.PrintLn()` print an empty line. A compatible
`procedure(V: Variant)` context captures `Default.PrintLn` as a callback;
`@Default.PrintLn` also captures a reference. Without that context, the bare
procedure is a call: `var P := Default.PrintLn;` reports
`Assignment's right-side-argument has no return type`. Inferred valueless
initializers anchor at the scanner token following the variable name; typed
initializers anchor at the variable name.
The declaration remains available after that error, retaining an explicit type
or recovering as Variant when inferred. Procedure calls, including bare output
procedures, cannot supply a value argument to another call.

### Qualified builtins

`Internal.Abs(-3)` returns `3`. `System.Abs(-3)` stops with
`Unknown name "System.Abs"` at the `A` in column 8. The qualifier selects
the unit's own declarations, even when the caller declares another `Abs`.
A parameter, field or imported source unit named `Internal` takes precedence
over the implicit unit. A pedantic spelling hint checks the qualifier alone.

```pascal
type TAbs = function(x: Integer): Integer;
var f: TAbs := Internal.Abs;
Default.PrintLn(f(-3));
Default.PrintLn((-3).Abs());
```

Both lines print `3`. A compatible callback type or `@` captures a
reference. An ordinary value read invokes the routine without arguments,
so `Internal.Pi` yields a number and `Internal.Abs` alone has no matching
overload. `Print` and `PrintLn` belong to `Default`. The special forms
`Low`, `High`, `Length` and `SizeOf` take no unit prefix. A missing
member stops lookup before any argument or later statement is checked.

Call routines with `var` parameters directly so the output reaches the
caller. For example, `Internal.DivMod(9,4,q,r)` stores `2` in `q` and `1`
in `r`. A literal in place of `q` gives
`Argument 2 (result) cannot be passed as Var-parameter`. The compiler
reads the argument list before checking the output slots. An unknown
name in place of `r` stops the call before that check.
`@Internal.DivMod` and `@Internal.VarClear` report `unexpected "@"`.
With type checking disabled the evaluator rejects these addresses at runtime.
See the [examples and source comparison](../history/progress-log-2026-12.md#171-qualified-builtins).

### Class, record and helper member headers

An invalid member after `class` reports `PROCEDURE or FUNCTION expected` at
the offending token and stops compilation. This also applies to top-level
`class` routine headers. At EOF, the diagnostic anchors at the final real
token, including when comments or whitespace follow it.

An unknown ancestor reports `Unknown name` at the written name. The compiler
uses `TObject` to check subsequent members. Nested class and type names share
the member namespace with fields. A nested class named after its owner can
draw an ambiguity hint before a later duplicate-name error.

Only a constructor can carry the `default` directive. A second default in
the same class reports the first constructor's name at the second directive.
A subclass can select its own default or inherit its parent's choice.

A bare declaration such as `property Value;` keeps an inherited property's
accessors and may widen its visibility. Reducing visibility reports
`Cannot demote property visibility` at the name. A visible field or method
with that name produces a separate error saying it is not a property.

Use `type TInner = class ... end;` for a nested class. Without `type`, the
compiler reads an anonymous class initializer and reports the disabled
anonymous class at `class`. It consumes the inner body before resuming the
outer declaration.

Unterminated record and helper bodies report `END expected` as compiler
stops. A helper body also expects `END` where an unsupported member starts.
Earlier declaration errors and visibility hints remain before the stop;
later declarations and deferred unimplemented-method checks are suppressed.
Record fields missing a colon retain Variant recovery types. Duplicate record
fields report `There is already a field with name "Name"` at the duplicate,
using the earlier declaration's casing.

Helpers begin with public visibility. Repeated visibility sections produce
normal-level `Redundant specifier` hints, and `protected` reports
`Helpers do not supported "protected" visibility specifier` without changing
the visibility in effect.

### Reintroduced property reads

A scalar class property declared with `reintroduce` accepts an empty `()` pair
immediately after its name. The explicit read `obj.Prop()` returns the same value
as `obj.Prop`. Within instance and class methods, a directly written `Prop()`
also reads the scalar property, including class properties in class methods.
At normal hint level it reports
`Property "Prop" reintroduced a method, you should remove empty brackets ()`
at the opening `(`. Bare reads have no compatibility hint. Pedantic hints report
wrong member casing before the compatibility hint, using declaration casing.
`{$HINTS OFF}` and disabled hints suppress the hint.

For a reintroduced scalar property the closing parenthesis must come
immediately after the opener. In `obj.Prop(1)` the compiler reports
`")" expected` at `1`, leaving that token for the enclosing statement or
argument list. A second `")" expected` can therefore come from an outer
call at the same position. This also applies to implicit and inherited reads.

Inside a method, `inherited Prop` reads the property selected from that method
owner's parent. If that descriptor has `reintroduce`, `inherited Prop()` is also
accepted with the same compatibility hint at `(`. Named inherited reads do not
emit a pedantic member-casing hint. They keep the parent descriptor and backing
storage when descendants shadow names. Nonvirtual getters stay bound to the
selected accessor; virtual instance/class getters dispatch on dynamic Self,
including when a grandchild inherits the method containing the read. A restarted
same-named virtual chain keeps the original chain's intermediate overrides.
Forwarded accessors and expression getters retain their lexical storage owner.
An ordinary property backed by a class getter or constant can be read inside a
class method. Nonvirtual getters may execute on nil Self when their body does
not dereference it; field reads and virtual dispatch require an instance. Scalar
properties with an `index` directive pass its constant argument to the getter.

For inherited write-only reads, a flagged empty call reports its read error at
`)`, after the compatibility hint. A flagged bare read uses the following token;
an ordinary property uses its name. An ordinary write-only empty call reports
that read error before the `Not a method` stop at `(`. A deprecated inherited
property reports its warning at the member name before the compatibility hint.

An explicitly named indexed class property accepts `obj.Prop()[i, j]` when its
declaration has `reintroduce`, including a named property marked `default`.
The empty pair precedes the declared indices; ordinary `obj.Prop[i, j]` and
default `obj[i, j]` reads have no compatibility hint. Explicit Self, instance,
class and metaclass receivers retain the selected descriptor and accessor.
The receiver and indices execute once, from left to right, and exceptions stop
the remaining indices and getter. Virtual getters retain dynamic dispatch;
indexed getters may recurse with different arguments. A subsequent bracket group
indexes the returned value, so `obj.Prop()[i][j]` also works with array results.

Inside an instance or class method, directly named indexed reads accept
`Prop[i, j]` and, with `reintroduce`, `Prop()[i, j]`. Lookup keeps the lexical declaring class's descriptor while
virtual getters dispatch on dynamic Self. Local callable variables, parameters,
ordinary member shadows and helper methods retain their call behavior. Class
methods may read properties backed by class getters, including ordinary properties;
static methods have no Self and stop at the property name before the compatibility
hint or index expressions. This applies to both inline and out-of-line method
bodies. A deprecated property warns at its name before the compatibility hint.
Flagged write-only indexed reads report the read error at `)`, then
`Array expected` at `[`, without analyzing the indices.

Named inherited indexed reads accept both `inherited Prop()[i, j]` and
`inherited Prop[i, j]`. They select the lexical method owner's parent descriptor,
retain the accessor's storage owner and dispatch virtual getters on dynamic Self.
They bypass member-casing hints; deprecation precedes the compatibility hint.
Static methods have no implicit `Self`. Both inherited indexed forms remain
unsupported in a static caller. The [reference source comparison](../history/progress-log-2026-12.md#168-property-declaration-visibility)
did not establish the upstream diagnostic for this case.

Only the first bracket group supplies property arguments. For a getter with
two indices, use `obj.Grid[i, j]`. Writing `obj.Grid[i][j]` supplies one
index and then tries to index the result. A getter returning an array accepts
`obj.Rows[i][j]`, and a getter returning a function accepts `obj.Prop()[i](x)`.
In both cases the getter runs before the last index or call.

`obj[i]` selects the object's default property. `obj()[i]` stops at `(` with
`Not a method` when `obj` is an ordinary instance. For a parameterless
function or function variable returning that instance, `F()[i]`, `F[i]`
and `F.Prop()[i]` each call `F` once.

An explicitly destroyed receiver raises `Object already destroyed` before
an accessor method evaluates the indices or assigned value. A nonvirtual
instance method can run with nil `Self` until it dereferences the object.
Virtual dispatch needs a live object before the arguments run. A direct
field store checks the instance after evaluating the assigned value.
The error points to the property name, or to the receiver in `obj[i]`.

A missing or empty declared index group reports `More arguments expected` at the
consumed compatibility `)` if the accessor still needs arguments after insertion
of an `index` constant and trailing defaults. An unfinished group keeps child-expression diagnostics
then stops with `")" expected` at the unexpected token, before getter eligibility
or argument checks. Ordinary array indexing retains its own `"]" expected`
recovery. Parser-only clients keep provisional errors until semantic analysis
resolves the particular index node as a property read. Checked compilation retains
later directive messages after a recoverable empty property group. An ordinary
empty array group remains a compiler stop and suppresses end-of-compilation
forward checks, including imported-unit forward obligations.

Indexed argument type and count errors use the closing compatibility `)` as
their anchor. Diagnostics from index expressions precede class-getter eligibility
and accessor argument checks; a type error suppresses the count error. An ordinary
indexed property called with
`()` reports `More arguments expected` at the member name, then stops with
`Not a method` at `(` without reading the bracket arguments. The source printer
preserves class-property declarations, declared index parameters, and comma
groups separately from successive bracket groups.

For `var A := obj.Prop(;`, `")" expected` is a recoverable error at `;`.
The declaration retains the property's type, and compilation can report later
semantic errors. Comments/newlines preserve the next-token anchor. An ordinary scalar
property called with `()` instead stops with `Not a method` at `(` before reading
arguments. Actual methods and ordinary function-valued properties retain their
existing call paths.

### Read-only property writes

An assignment to a property without a setter reports `Cannot set a value for a read-only property`
at the property name. The compiler consumes `:=` and leaves the value unread.
For `t.Prop := 1`, the next message stops compilation at `1`. Its wording
identifies the statement list.

| Where the write appears | Stop |
| --- | --- |
| Script scope | `Unexpected "Integer Literal"` |
| Inside `begin…end` | `"end" expected but "Integer Literal" found` |
| Directly inside a routine body | `"ensure" or "end" expected but "Integer Literal" found` |
| Inside `repeat` | `"until" expected but "Integer Literal" found` |
| Inside `try` | `"except" or "finally" expected but "Integer Literal" found` |
| Inside `except` | `"finally" or "end" expected but "Integer Literal" found` |
| Inside `finally` | `"end" expected but "Integer Literal" found` |

With `begin t.Prop := Missing; end;`, the compiler reports
`"end" expected but identifier found` without resolving `Missing`. With
`begin t.Prop := ; end;`, the semicolon finishes the rejected write. A
writable property still requires a value and reports `Expression expected`.
An implicit assignment in `write (ReadOnly)` has no explicit value. Its
read-only error is followed by `Property writer does nothing`.

### Compatibility writes and callback properties

A property marked `reintroduce` also accepts `obj.Prop() := value` or
`obj.Prop()[i] := value`. The empty pair gives the same hint at `(` as a
read. The receiver and indices run once before the assigned expression.
A plain write calls only the setter. An exception in an earlier operand
skips the rest of the assignment. A read-only property reports its error
at `)`. The default engine also supports combined assignments. Compatibility
mode rejects those at the operator after reporting the hint.

When `Prop` returns a callback, the first empty pair belongs to the property.
Given `TFunc = function: Integer`, `var f: TFunc` can hold the getter result.

| Expression | Effect |
| --- | --- |
| `f := obj.Prop` | Store the getter result. |
| `f := obj.Prop()` | Store the same result and report the hint. |
| `Assigned(obj.Prop())` | Inspect the result without invoking it. |
| `obj.Prop()()` | Call the returned function once. |
| `Print(obj.Prop())` | The value argument invokes the parameterless function implicitly. |

For a callback taking one argument, use `obj.Prop()(x)`. The getter runs
before the argument expression. In `obj.Prop(x)` the compiler gives the
compatibility hint at `(` and reports `")" expected` at `x`. The same rule
applies to `Prop(x)`, `Self.Prop(x)` and `inherited Prop(x)`.

A getter can return nil. Storing that reference succeeds. An explicit call
reports `Function pointer is nil` at the second `(`. For an ordinary callback
property without `reintroduce` the first pair calls the returned function,
as in `obj.Plain(x)` or `inherited Plain(x)`.

### Scalar property lookup

The receiver's declared type determines which property a read or write
uses. Given `var b: TBase := new TChild`, both `b.Prop` and `b.Prop()`
select the declaration on `TBase`. If its accessor is virtual, the override
in `TChild` can run. A new property or a new nonvirtual accessor in
`TChild` leaves the original field or method available through `b` and
`inherited Prop`. The same rules apply to indexed and class properties.

A parameter or local variable can hide an unqualified property. Class
members take priority over global routines. For dotted names, an applicable
helper takes priority over an ordinary class member. For example, if
`obj.Prop` is a helper method returning an array, `obj.Prop[1]` indexes
the result of one call even when the class declares a property called
`Prop` with an index. A promotion (`property Prop;`) exposes the inherited
accessors and declared parameters with the new visibility. It does not
copy `reintroduce` or the deprecation message. A generic specialization
keeps the message and also drops `reintroduce`.

A private named property can hide an ancestor inside its own class while
callers outside it still see the public ancestor. If the default indexer
is private, `obj[i]` gives a visibility error. An explicit `TBase(obj)[i]`
can select the public base indexer. When no declaration is accessible,
the visibility error precedes the spelling hint. Deprecation
warnings point to the name and precede the hint at `(`. Named inherited
access omits the spelling hint. A static method has no implicit receiver
and stops before the bracket hint. An exception while evaluating the
receiver prevents index, getter, value and setter evaluation.

The source printer preserves the declaration marker. When an opening
parenthesis lacks its immediate closer, the property reports `")" expected`
and leaves the next token for the enclosing reader. This applies to
`Prop(`, `Self.Prop(` and `inherited Prop(` as well as a named receiver.

- In `var a := t.Prop2(;`, the semicolon lets the declaration finish.
  The compiler still reads following directives and statements.
- In `var a := t.Prop2(1;`, the declaration reports `";" expected` and
  the script stops at the unread integer with `Unexpected "Integer Literal"`.
  Both errors and the missing closer point to the integer.
- At EOF, the missing closer and the required declaration semicolon point
  to the opener. Before `end`, both point to `end`. An assignment can omit
  its final semicolon in a block.
- In `PrintLn(t.Prop2(;`, both readers report a missing closer at the same
  semicolon. The outer call stops compilation there.

Parsing alone retains the provisional `Expression expected` at a boundary
or the call's own missing closer after a nonempty argument. See the
[ordered examples](../../internal/frontend/property_interruption_test.go).

### Routine export declarations

An ordinary procedure or function may have one `export` directive with an
optional string name. An invalid name token stays unread: the ordinary
`";" expected` error precedes a genuine `BEGIN expected` compiler stop at that
token. A missing directive semicolon leaves a valid `begin` available to the
routine body. An exported routine also requires a body at EOF, anchored at the
last real token, except when external linkage, forwarding or the unit-interface
context already makes it bodyless.

Earlier reached diagnostics survive the stop; later statements, lexer messages
and program-end forward checks do not add messages. Unit-interface context passes
through the common statement boundary, preserving stop checks and synthesized
type declarations. Export flags are separate from external linkage.

A routine implementing an existing local forward declaration cannot repeat
`export`: compilation stops with `BEGIN expected` at the directive, including
when the implementation has an invalid export name or ends before its body.
Earlier header/signature diagnostics remain. Genuine overload sets match the
forward signature; a new exported overload and a nested local shadow retain
their own declaration context. A matching unit-interface implementation follows
the same rule. A semantic stop wins a parser-stop tie at the same position;
an earlier parser stop still wins.

Ordinary body-required routines consume reached directive phases once: overload,
linkage, export/helper, one calling qualifier, inline, then deprecated. A late or repeated
clause stops at its keyword with `BEGIN expected`. A rejected `forward` instead
reports `There is already a forward declaration of this function` as a compiler
stop. Reached calling-convention hints remain before the stop; unreached qualifiers
do not add hints.

Missing-body recovery retains the reached header and local/contract prefix. An
earlier unknown identifier in that retained prefix owns the stop and suppresses
the provisional `BEGIN expected`. Completed contract clauses and valid locals at
EOF require a body, anchored at the last real token. The established unfinished
contract missing its condition semicolon keeps its existing semicolon-only error;
exported routines still require a body.

Interface method readers accept their header without ordinary routine directives;
forbidden export, inline or overload clauses produce an enclosing `END expected`
stop. Member, forward, external and unit-interface bodyless declarations retain
their own contexts. Recovered qualified class implementations bind their validated
prototype and preserve genuine duplicate/signature errors; existing class STATIC
handling remains distinct.

A lone explicitly overloaded forward now selects a matching signature before
replacement. A new differing-parameter-type overload preserves the original
forward; missing its `overload` directive also leaves that forward available for
its later implementation. Reaching program end without that implementation
reports the original pending-forward diagnostic. EXPORT on a genuinely new
member is reached normally; EXPORT on a matched implementation owns the existing
BEGIN stop and suppresses the terminal forward check.

Explicit-overload selection permits omission of an original default, and rejects
the reverse addition as a match. Successful binding retains the original scalar
defaults for actual omitted calls; EXPORT uses the same directional selection.
Parameter types, modes and returns retain their existing checks. Exact parameter
names/default data, remaining kind/options/level criteria, wider default-expression
binding and ambiguity parity remain open. Overloads with identical parameters
and different results produce an ambiguity error at the declaration keyword.
A duplicate body can also trigger a separate error and an unused-result hint.
Failed overload selection points to the called routine's name.

An ordinary forward binds by name. Header mismatches point at the first
token after the implementation signature's semicolon, including a local
declaration or `export`. The compiler checks the routine kind and result
before the parameter count. When the counts agree, each parameter gets at
most one mismatch, in order of name, type, passing mode and default value.
The original signature remains visible to the body and subsequent calls.
A repeated parameter name is reported at the repeated identifier itself.

Unit-local lexer cutoff and the broader unknown-expression stop policy remain
separate work.

### Property and operator declarations

Class/interface/record property indices accept semicolon-separated value, `var` and
`const` groups. A modifier applies to every comma-separated name in its group.
Empty brackets report ordinary `Parameters expected` at `]` and retain the
property for later validation. Missing names, colons and closing brackets are
compiler stops with last-real-token EOF anchors; earlier completed members and
accessor errors survive, while later statements and end checks are skipped.

Accessor index types are checked before passing modes. A mismatch reports
`Parameter N (Name) - Var-parameter expected`, `Const-parameter expected` or
`Value-parameter expected`, then one incompatible-method summary at the accessor.
The detail uses the property's parameter spelling and a zero-based index.
Count, getter result and writer value/kind checks retain their earlier priority.
Class/record accessor index defaults are checked after type/mode agreement; the setter's
assigned Value is excluded from index mode/default equality. Class checks also exempt
the implicit index directive and retain the selected lexical accessor signature.

For example, a class can declare
`property P[i: Integer]: Integer index 7 read Get write Put;`.
Reading `obj.P[3]` calls `Get(3, 7)`. Assigning `obj.P[3] := 5` calls
`Put(3, 7, 5)`. The same order applies to default, unqualified and inherited
access. The compiler folds the directive where the property is declared.
Its type must match the corresponding accessor parameter. A constant can
satisfy a value or `const` parameter. A `var` parameter requires writable
storage, including when a setter accepts the assigned value by reference.
Argument numbers start at zero and include the directive.

Defaults fill only trailing arguments after insertion. With
`Get(i: Integer; tag: Integer = 4)`, both `obj.P` and `obj.P[]` call
`Get(7, 4)`. With `Put(i: Integer; tag: Integer = 4; v: Integer = 9)`,
`obj.P := 5` calls `Put(7, 5, 9)`. Names in defaults refer to the
accessor's declaration, even with type checking disabled. In the default
language, `obj.P += 5` uses the getter and setter defaults independently.
If the getter returns `11`, the setter receives `7, 16, 9`.
Without enough defaults the empty list gives `More arguments expected`.
A parser-only result retains the provisional empty-bracket error until
compilation identifies the declared property. An ordinary array still
requires an index.

Interface signatures still need default metadata before this check can apply to
their declared defaults.
Record missing index types report
ordinary `Type expected`; unknown named index types report ordinary `Unknown name`
at the consumed type's end. Variant recovery preserves later reached checks.
Stopped record lists retain reached index annotations and earlier completed-member
diagnostics while skipping unread property types/accessors. A bad completed
property type leaves later members available in named, inline and anonymous
record declarations.
AST and source printing preserve the groups and modes. Ordinary class indexed
access retains live caller storage for `var` indices and original index errors.
Eligible method/expression setters capture receiver and indices before the RHS;
an index exception skips the RHS and setter. Interface named/default calls also
retain original index storage and use the static interface accessor contract. Eligible
interface setters capture before the RHS, and existing Go compound callers reuse the
prepared indices. Checked inherited/compatibility reads keep lexical accessor modes
and ownership. Original runtime errors and exception state survive preparation.

Checked default interface calls also accept already typed expression and aggregate
receivers. In `Receivers[slot][i, j][resultSlot]`, the middle group supplies the
property arguments; earlier receiver and later result brackets stay separate.
A later bracket cannot supply a missing property argument, and an extra comma
operand remains an extra argument. Default count errors report `More arguments
expected` or `Too many arguments` at the current property's opening `[`, after
reached operands and selected-signature type/storage checks. Mismatched value/const
groups use these count checks; matching-count validation keeps its existing policy.
Recognized empty groups keep ordinary count recovery and later diagnostics, while
ordinary arrays and genuine child/enclosing stops retain their cutoff. Declined
receiver probes do not repeat diagnostics or symbol usages.

With `WithTypeCheck(false)`, the interpreter can use declarations to resolve
these [record indices](records.md#indexed-property-declarations) and class
property calls at runtime. It looks up the receiver and accessor before
capturing the operands. A missing accessor, inaccessible name or bad argument
count gives a runtime error. A failing getter or callback keeps its original
error and any output already produced. Checking remains the default. Use it
when the receiver's type cannot be determined from runtime declarations.

Class-object element coercion into typed interface arrays remains incomplete.
Storing already interface-typed elements works.

A `var` index reads one term. An ungrouped outer operator reports `")" expected`
at the first unread operator, including in square brackets, and skips later
indices and the setter RHS. Parentheses consume a full expression: `(i)` retains
variable storage, while `(i + 1)` reaches the later `Argument N (name) cannot be
passed as Var-parameter` check. Operators inside a reached call or array index
belong to that child's expression. A genuine reached child stop skips subsequent
children; ordinary child errors survive before the later accessor diagnostic.

After the indices are complete, setters read the RHS before checking arguments.
Selected getter/setter types, modes and parameter names own the late checks,
including after recoverable accessor parameter errors. Expression accessors use property
parameter names. Supplied argument errors suppress the count error from that
checking pass; earlier declaration or RHS child errors do not. Numeric conversion
direction matters: Integer to Float produces a nonwritable converted value for
a var parameter; Float to Integer reports the type mismatch. General Variant and
user conversion policy remains a separate follow-up.

Field writers read the index terms but bypass method argument checks. A
parenthesized `write (F)` is an expression setter with method argument checks;
plain `write F` keeps the field assignment path. Source printing preserves this
accessor kind and grouped expressions. Explicit indexed field/class-variable/
constant readers report `Function expected` after earlier accessor type checks;
auto-field shorthand retains its separate behavior.

Class expression accessors own their outer parentheses. Missing outer closes
report ordinary punctuation errors and retain reached declarations; genuine inner
group, call, empty-reader and name errors still stop at their reached boundary.
An empty/comment-only writer remains writable and does nothing, without a backing
field. `Warning: Property writer does nothing` anchors at the opening `(` before
subsequent outer punctuation errors. Class literal/named-constant instruction
forms retain their source syntax; explicit readonly assignments remain errors.
Record/helper syntactic empty writers share the warning. Their resolved-constant
classification and malformed record boundaries remain open. Printing preserves
successful writer grouping, including record expression accessors after reparse.
Broader completed-routine hint ordering is still an open compile-stop task.

An inline `if` needs a value from each branch. A procedure call used as a
branch reports `Expression expected` before the enclosing assignment or
comparison error. To select a procedure without calling it, use explicit
addresses such as `if flag then @First else @Second`. Incompatible branch
types report `Invalid argument combination` at the `if`. An `if` statement
missing `then` retains errors from its condition and stops at `THEN expected`.

The `implements` operator accepts an interface name or an expression of
interface type. If both operands have the wrong type, `Interface expected`
comes before `Object expected` at the operator. A nil receiver returns
false without evaluating the right operand.

A method marked `override` must match an inherited virtual method.
A missing or nonvirtual target reports the error at the method name.
The compiler checks routine kind, class or instance status, result type,
parameter list and finally the inherited `final` restriction. The first
mismatch points to `override`. As an extension, go-dws permits renamed
parameters in overrides. Inherited contracts bind arguments by position.
Calls through a property retain the original accessor parameter names
in diagnostics.
Use `override; final;` to prevent further overrides. A misplaced `final`
reports an error at the directive itself.

Static classes pass that restriction on instances to descendants. Instance
methods and constructors are diagnosed at their declarations. Calling
a declared static-class constructor can produce two errors at the same
location because the receiver and the constructor owner are checked
independently. The abstract-class check runs between them.

A script subclass of an external class may declare methods, but it cannot
mark them `overload`. That restriction passes to descendants. A method
marked `reintroduce` must hide a virtual method. A nearer nonvirtual
declaration hides a more distant virtual ancestor. The property extension
also permits a method to shadow a reintroduced property or its getter.
Invalid directives can still leave a method awaiting an implementation.

When a variable declaration lacks a semicolon, hints from its initializer
appear before the missing terminator. At end of input the error points to
the last token. A missing semicolon before `begin`, `var` or `const` in a
routine implementation usually produces a warning at that keyword. Local
declarations stay in the routine. An undeclared method also receives a
syntax error for the missing semicolon.

In a `class of` alias, the compiler distinguishes an unknown name from a
known type that is not a class. A bare `class of ;` consumes the semicolon
while looking for the name, so both `Name expected` and `";" expected` can
point to the same token. A deprecated class used as a declared type warns
at the colon, even when a comment separates the colon from the type name.

A property `description` directive requires a string literal. If it is missing,
`String expected` anchors at the next token and leaves that token available for
ordinary semicolon and class-member recovery. A reached property retains its
metadata when its semicolon is missing. An unmatched root `end` reports the
ordinary `Unexpected END`; a prior compiler stop prevents that later diagnostic.
Record fields after methods produce a genuine compiler stop, retaining earlier
header diagnostics while skipping later statements and end checks.

A missing property `read` or `write` name reports `Name expected` at the token
found instead (the final real token at EOF) and stops compilation. Earlier
accessor errors survive the stop; later declarations and unimplemented-method
checks do not add diagnostics.

Named accessor validation anchors at the accessor name, using the member's
**declared casing** in messages. A getter's result type is checked before its
parameters. A function used as a setter reports `Procedure expected` first.
Index type mismatches report `Parameter N - Type "X" expected (instead of "Y")`
with a zero-based index, followed by `Method "Name" has incompatible parameters`.
Getter type errors use `Field/method "Name" has an incompatible type`; writer
field type errors use `Symbol "Name" has an incompatible type`.

An invalid class operator reports `Overloadable operator expected` at its symbol
and stops immediately. An invalid global operator reports the same ordinary
error, then attempts the operand list: `operator dummy ;` also reports
`"(" expected` at `dummy` and stops.

Global operator operand-count errors anchor at the closing parenthesis. Binding
validation checks result type, parameter count, then parameter types at the
binding name. An earlier rejected binding still participates in duplicate
checks in its local scope, but never becomes an executable overload. Existing
unary-minus overloads remain supported.

### Incompatible type pairs

Ordinary scalar and interface assignments report
`Incompatible types: Cannot assign "X" to "Y"` at the right-hand expression.
Field-backed property writers use the same assignment sentence and position;
method-backed writers retain their setter-argument diagnostic at the property.
These rules also apply to inherited fields and implicit `Self` properties.
An assignment from a class that does not implement the destination interface
reports `Class "X" does not implement interface "Y"` at `:=`. Compatibility uses
the source's declared type, including when its current object implements the
interface. Method-backed property writers retain the setter-argument diagnostic.
Array assignments retain their context-specific positions: array expressions can
anchor at their operator or literal, while indexed writes normally anchor at `:=`.
For an allocation expression (`new T[...]`), an assignment mismatch anchors at
the opening `[` even when whitespace or a comment separates it from the type.
Each invalid allocation dimension reports `Integer expression expected`; analysis
continues through the remaining dimensions and retains the nested array type.

Incompatible array constructors retain their inferred element type and size in
assignment diagnostics. A dynamic-array target reports the mismatch at `:=`;
static-array targets retain the constructor's position. Constant-array values
also report assignment mismatches at `:=`. A write to a constant array element
reports `Cannot assign a value to the left-side argument` and still checks the
supplied value, reporting an incompatible RHS at the same operator.

An untyped empty constant constructor can initialize any dynamic array. Each use
gets independent storage with the destination's element type. This does not allow
an ordinary `array of Variant` variable to be assigned to `array of Integer`.

Compound assignments check both operand types. An unsupported scalar pair reports
`Incompatible operands` at the operator, then checks the RHS assignment and reports
`Cannot assign` at the supplied expression when needed. Registered operators still
require RHS assignment compatibility: `Integer += Float` remains invalid. A missing
class operator stops compilation at the operator. Numeric targets convert a Variant
RHS before the operation. A raised conversion preserves the target and original
exception, and runs the converter once.

Routine-pointer assignments preserve compatible bare routine names and pointer
copies as references. An incompatible bare routine is read as one call, retaining
its declared result even after a missing-argument error. A procedure result normally
reports `Assignment's right-side-argument has no return type` at the assignment
operator, after child diagnostics. General scalar-to-pointer assignments report
`Incompatible operands` at the operator, followed by `Cannot assign` at the
supplying expression, using the pointer's canonical diagnostic name. Simple
dynamic-array slot writes use the element-type mismatch at `:=`, including
`Cannot assign "void"` for procedure results.

A factory returning a compatible callable runs once; its result is stored for a
later call. This also applies to typed initializers and var/lazy factory parameters.
Lazy arguments evaluate on each read. A raising supplier preserves its original
exception and destination, and coalesce skips its fallback after that raise.

Typed constants and incompatible coalesce operands report
`Incompatible types: "X" and "Y"`, with the declared or left-hand type first.
Dynamic-array coalescing accepts derived-class elements on the right when the
left array holds their base class; the reverse direction is rejected.

Passing a loop control variable to `Inc`, `Dec` or a checked `var` parameter
produces `Assignment to FOR-Loop variable` at the argument. Reading it as a
delta or passing it to `Succ` leaves it unchanged and produces no warning.
If the file ends inside a `begin` block, the compiler retains diagnostics
from its statements and reports `End of block expected` once at the last
token, ignoring trailing comments.

For-in loops report class narrowing as
`Incompatible types: Cannot assign "TBase" to "TChild"`, with the collection's
element type first and the loop variable's type second, anchored at `do`.
Other loop-variable type mismatches report `Incompatible types: "X" and "Y"`,
with the variable's type first, anchored at `in`. Widening and same-class
assignments remain accepted.

Array constructors report incompatible row sizes with the current row's type
first and the previously inferred row's type second. A procedure used as an
element where its reference does not fit is read as a call: any
`More arguments expected` diagnostic precedes the `"void" and "nil"` (first
element) or `"void" and "Integer"` (after an integer) type pair. Explicit
`@Routine` references remain references when the array's type is inferred.

These constructor errors stop compilation. Their position is the scanner cursor
before the element is read: after the first element's first token, or immediately
after a separating comma. Consequently the position may be at the closing `]`,
in whitespace, or on the previous line. Later diagnostics are omitted.

An explicit `@Routine` passed as a set element reports `unexpected "@"`, the
incompatible routine signature, and then the enclosing parameter mismatch
against the recovered `nil` value.

### Array and range diagnostics

With `--diagnostics=plain`, array diagnostics use DWScript's sentences and
`[line: N, column: N]` positions. Indexing a non-indexable value reports
`Array expected`; each excess comma-separated index reports `Too many indices`
at its comma. Constant indices outside a static array's bounds report
`Lower bound exceeded! Index N` or `Upper bound exceeded! Index N`.

Array constructor ranges require constant ordinal endpoints. Each endpoint
is checked separately. A difference greater than 1,024 in either direction
reports `Range is too large` at the token after the second endpoint. Enum
initializers likewise report a nonconstant or noninteger value at the
following separator. Boolean and single-character enum constants remain
supported extensions.

Incompatible range endpoints report
`Range start and range stop are of incompatible types: "X" and "Y"` in array
constructors, sets, membership tests, and case branches. Numeric case ranges may
mix Integer and Float. A reversed constant case range produces the hint
`Case range condition lower bound is greater than higher bound`.

Malformed array declarations and unfinished bracket literals retain diagnostics
from bounds or elements parsed before the error. An error inside an expression
is reported before the enclosing bound or range error, even when its displayed
column is later.

### Source spans in Go

For a parsed identifier or string literal in the current source, use
`source[node.Pos().Offset:node.End().Offset]` to get its original spelling.
Strip any leading UTF-8 byte order mark before slicing. The offsets count bytes
and the end is exclusive. Lines and columns start at one. Columns count Unicode
code points, so `é` takes two bytes and one column.
A multiline literal ends on the line containing its closing delimiter.

For example, the source slice of `'it''s'` includes both delimiters and the
doubled apostrophe. The decoded value is `it's`. Use `Token.End()` for the
source boundary. `Token.Length()` counts runes in the decoded value.
`Engine.Parse` can still return a partial tree with a syntax error.

For `new TOuter.TInner()`, the class name identifier spans
`TOuter.TInner` (byte offsets 4 through 16, exclusive end 17).
Use the **node** range to select the whole name. Individual tokens
cover only their own spelling. If the class is unknown, the diagnostic
still points to `TInner` at column 12. A type annotation such as `TÉ`
occupies three UTF-8 bytes and two columns, including when a Go tool
constructs the annotation without an explicit end position.

The value of an expression include such as `{$I %LINE%}` does not appear in the
source. Its slice is the whole directive, including both braces. The start offset
is at the opening brace, while the start column is that of the directive name.

### Unexpected NUL byte

A raw zero byte in the source stops compilation at that character. For example,
a zero byte immediately after `PrintLn(1);` reports `Unexpected NUL byte` at line 1,
column 12. The script produces no output. The formatter rejects the same input.
`Engine.Parse` can return a partial tree along with the error.

To include a zero in a string, use the DWScript escape `'a'#0'b'`.
In a string expression, the default formatter writes this as `"a"#0"b"`. The source contains the characters
`#0`, and the running program receives a single zero byte between the letters.
Likewise, the formatter uses `#13` for carriage return and `#10` for line
feed. It doubles embedded double quotes, so `'say "hi"'` becomes
`"say ""hi"""`. All four formatting styles preserve the decoded value.
The `upstream` profile also keeps the original quotes and character codes.
Quoted declaration values, including export names, can retain single
quotes. They also use character codes for embedded zero bytes.

### Formatter refusals

Both formatter profiles preserve grouped property indices, the `index`
directive and compatibility parentheses. For `obj.P()[]`, formatting checks
that a declared indexed property owns the empty group. That check uses
only the current source, so a declaration available only from another file
may be insufficient. An ordinary array expression `a[]` is refused.

`dwscript fmt -w` leaves a file untouched if parsing or validation fails.
The formatter keeps comments between their original tokens, including the
newline after a line comment. It preserves nested directives and inactive
branches as written. Include directives such as `{$I 'part.inc'}` stay in the
driver. Formatting does not load or validate the contents of included files.

The `upstream` profile lays out the original tokens using the parsed syntax.
It checks the entire token sequence, including inactive code, and reparses
the result for every mode, including `-l` and `-d`. If a check fails, edit
the file manually. The other [profiles](../decisions/formatter-style-guide.md)
print the AST and restore comments and directives after checking that they
can be placed between the same tokens. They check all writes and previews
of files with comments or directives.

Compact mode keeps spaces where removing one could join two tokens.
For example, `dwscript fmt --style compact` prints
`var i:=1;if i = 1 then PrintLn(i);`. The spaces after `if` and around
`then` keep the keywords separate from the variable, number and call.
Consecutive unary signs in `- -1` also stay separate. The formatter
keeps compound operators such as `+=` and ranges such as `1..3` intact.

The printer preserves inline loop variables such as `for var i`,
the `step` expression in a collection loop and the optional semicolon
before `until`. For example, compact formatting produces
`var n:=2;repeat Dec(n);until n = 0;PrintLn(n);`. An escaped keyword
such as `&begin` remains an identifier.

When using `pkg/printer` directly, pass the entire `*ast.Program` to
`printer.Print` to get complete declaration terminators. Printing a single
declaration produces a fragment. A bodyless exported procedure now follows
this convention too. The surrounding statement list supplies its semicolon.
For checked formatting with the original spelling, use
`printer.FormatSource(source, printer.UpstreamOptions())`.

All four styles keep `1 not in [0,2]` as an infix comparison. Moving `not`
before `1` would negate the integer and change the result from `True` to
`False`. A comment between `not` and `in` stays in place. Explicit parentheses
survive formatting, and the printer adds them when needed for a constructed
expression such as `8 - (4 - 1)`.

Expression includes can depend on their location. For example, formatting
`var i:=1;PrintLn({$I %LINE%});` could move the call to a different line.
Both preview and write mode refuse expression includes, even in inactive branches.
The write command reports the following error.

```text
Error processing check.dws: refusing to overwrite file (edit manually or try -d where supported): cannot preserve expression include directive at 1:18
Error: formatting failed for one or more files
```

Accepted changes go to a temporary file in the same directory, which then replaces
the original. An interrupted or failed write leaves the original intact. This needs
write access to the directory. Mode, owner and symbolic links are kept, but other
hard links to the file keep the old content.

A token mismatch means the formatter changed the order, kind, value or number
of tokens. Even a valid rewrite can trigger this conservative check. Inspect
the diff with `-d` when available. Fix any parse errors in the original file
before retrying. Avoid redirecting preview output over the source file.

### 1. Syntax Errors (Parser)

**When**: During parsing, when source code doesn't match DWScript grammar

**Format**:
```
Error in <file>:<line>:<column>
  <line> | <source code>
           ^
<syntax error message>
```

**Example**:
```
Error in script.dws:5:10
   5 | var x Integer := 42;
              ^
expected ':' after identifier, got 'Integer'
```

**Features**:
- Shows exactly where the parser got confused
- Indicates what was expected vs what was found
- Highlights the problematic token

### 2. Type Errors (Semantic Analysis)

**When**: During semantic analysis, when types don't match

**Format**:
```
Error in <file>:<line>:<column>
  <line> | <source code>
           ^
<type error message>
  Expected: <type>
  Actual: <type>
```

**Example**:
```
Error in script.dws:12:15
  12 | count := price;
                    ^
Cannot assign Float to Integer variable 'count'
  Expected: Integer
  Actual: Float
```

**Features**
- Variable names included in error messages
- Expected and actual types clearly shown
- Context-aware messages (assignment, parameter, return value, etc.)
- Suggestions when applicable

**Common Type Errors**:

| Error | Message Format |
|-------|----------------|
| Assignment mismatch | `Cannot assign <type> to <type> variable '<name>'` |
| Parameter mismatch | `Function '<name>' expects <type> as parameter N, got <type>` |
| Return type mismatch | `Function '<name>' returns <type>, expected <type>` |
| Undefined variable | `Undefined variable '<name>'` |
| Undefined function | `Undefined function '<name>'` |

### 3. Runtime Errors

**When**: During execution, when operations fail at runtime

**Format**:
```
Runtime Error: <error type>: <message> [line: N, column: M]
<source code snippet with highlighting>
  <value context>
```

**Example**
```
Runtime Error: Division by zero [line: 15, column: 12]
  15 | result := a div b;
                      ^
Division by zero: 10 / 0
  Left operand: 10
  Right operand: 0
```

**Features**:
- Shows runtime values of operands
- Source code snippet with position highlighting
- Color-coded output (red for errors)
- Contextual information about the operation

**Common Runtime Errors**:

| Error Type | Message Format | Values Shown |
|------------|----------------|--------------|
| Division by zero | `Division by zero: <left> / <right>` | Both operands |
| Array index out of bounds | `Index <N> out of bounds for array of length <M>` | Index, length |
| Nil dereference | `Nil object reference at <location>` | Object name |
| Type conversion failure | `Cannot convert <value> to <type>` | Value, types |

### 4. Exceptions

**When**: Raised explicitly via `raise` statement or by runtime errors

**Format**:
```
Runtime Error: <ExceptionClass>: <message> [line: N, column: M]
<stack trace>
```

**Example** (Tasks 9.113, 9.114):
```
Runtime Error: Exception: Error from deep in the call stack [line: 7, column: 3]
DeepFunction [line: 13, column: 3]
MiddleFunction [line: 19, column: 3]
TopFunction [line: 26, column: 1]
```

**Features**:
- Exception class name (Exception, EDivByZero, etc.)
- Exception message
- Position where exception was raised
- Complete stack trace with all function calls
- Each stack frame shows: function name, line, column

**Stack Trace Format**:
```
FunctionName [line: N, column: M]
```

Each frame is listed from most recent (where the error occurred) to oldest (entry point).

A frame pairs a **name** with a **position**, and the two do not belong to the same routine:

- the name is the routine that *contains* the call site — the caller, not the callee;
- the position is the **name token of the thing being called**. `obj.Bar` reports the column of
  `Bar`, not of `obj`; `Exception.Create('x')` reports `Create`, neither `Exception` nor the
  closing paren.

A method is named with its class, whether its implementation is written inline in the class body
or out of line: `TMyClass.Boom`, never bare `Boom`.

The outermost frame's call site lies in the main program, which has no name, so its label is
empty — the line begins with a space:

```
TMyClass.Boom [line: 46, column: 20]
 [line: 51, column: 6]
```

Read that as: the raise happened at 46:20 inside `TMyClass.Boom`, and the main program called
`Boom` at 51:6.

## Color Coding

When output to a color-capable terminal, errors use ANSI color codes:

- **Red (`\x1b[1;31m`)**: Error messages, position markers
- **Reset (`\x1b[0m`)**: Back to normal text

Example colored output:
```
Error in script.dws:12:15
  12 | count := price;
                    ^        (in red)
Cannot assign Float to Integer variable 'count'  (in red)
```

## Error Message Improvements

### Type Error Messages

**Before**:
```
Type mismatch
```

**After**:
```
Error in script.dws:12:15
  12 | count := price;
                    ^
Cannot assign Float to Integer variable 'count'
  Expected: Integer
  Actual: Float
```

**Improvements**:
- Variable name included
- Both types shown
- Exact location
- Source code context

### Runtime Error Messages

**Before**:
```
ERROR: division by zero
```

**After**:
```
Runtime Error: Division by zero [line: 15, column: 12]
  15 | result := a div b;
                      ^
Division by zero: 10 / 0
  Left operand: 10
  Right operand: 0
```

**Improvements**:
- Operand values shown
- Source code snippet
- Position highlighting
- Visual error marker

### Source Code Snippets

All errors include source code context:
- The line containing the error
- Position marker (`^`) pointing to exact location
- Optional: 1-2 lines of surrounding context

## Stack Traces (Tasks 9.113-9.116)

### Automatic Stack Traces

Unhandled exceptions automatically display stack traces:

```bash
./bin/dwscript run script.dws
```

Output:
```
Runtime Error: Exception: Error message [line: 7, column: 3]
Level3 [line: 7, column: 3]
Level2 [line: 13, column: 3]
Level1 [line: 19, column: 3]
```

Note that the position on the `Runtime Error:` line and the position of the innermost stack frame
answer different questions and can differ. The message reports the `raise` statement — just past
the raised expression — while the innermost frame reports where the exception object was
*constructed*, at the constructor's name token.

### Programmatic Stack Traces

Two built-in functions provide stack trace access:

#### GetStackTrace()

Returns formatted string:

```pascal
var trace: String;
trace := GetStackTrace();
PrintLn(trace);
```

Output:
```
FunctionName [line: 10, column: 5]
CallerFunction [line: 20, column: 3]
```

#### GetCallStack()

Returns structured array:

```pascal
var stack: array of Variant;
stack := GetCallStack();
PrintLn('Depth: ' + IntToStr(Length(stack)));
```

Each element is a record with:
- `FunctionName: String`
- `FileName: String`
- `Line: Integer`
- `Column: Integer`

## Error Context

### Variable Names

Type errors include variable names when applicable:

```
Cannot assign Float to Integer variable 'count'
```

### Function Names

Function-related errors include function names:

```
Function 'ProcessNumber' expects Integer as parameter 1, got Float
```

### Type Information

Type errors show both expected and actual types:

```
Expected: Integer
Actual: Float
```

### Runtime Values

Runtime errors show relevant values:

```
Division by zero: 10 / 0
  Left operand: 10
  Right operand: 0
```

## Best Practices

### For Developers

1. **Read the full error message**: Don't just look at the line number
2. **Check the source snippet**: The `^` marker shows exactly where the error is
3. **Review type information**: Expected vs actual types guide the fix
4. **Use stack traces**: Understand the call path that led to the error
5. **Look for suggestions**: Some errors include hints for fixes

### For Error Message Design

1. **Be specific**: Include variable/function names
2. **Show context**: Display source code and values
3. **Be actionable**: Suggest what to fix
4. **Be consistent**: Follow the standard format
5. **Provide details**: Types, values, locations

## Error Reporting Infrastructure

### CompilerError Type

Defined in `internal/errors/compiler_error.go`:

```go
type CompilerError struct {
    Position   lexer.Position
    Message    string
    SourceCode string
    FileName   string
}
```

**Methods**:
- `Format(useColor bool) string`: Formats error with source snippet
- `String() string`: Simple string representation

### RuntimeError Type

Defined in `internal/interp/errors.go`:

```go
type RuntimeError struct {
    Message    string
    Pos        *lexer.Position
    Expression string
    Values     map[string]string
    SourceCode string
    SourceFile string
    ErrorType  string
    CallStack  errors.StackTrace
}
```

**Methods**:
- `ToCompilerError() *CompilerError`: Converts to formatted error
- `String() string`: Simple string representation

### ExceptionValue Type

Defined in `internal/interp/exceptions.go`:

```go
type ExceptionValue struct {
    ClassInfo *ClassInfo
    Instance  *ObjectInstance
    Message   string
    Position  *lexer.Position
    CallStack errors.StackTrace
}
```

## Testing Error Messages

Test fixtures are available in `testdata/error_messages/`:

1. **Type errors**: 01-03
2. **Runtime errors**: 04-05
3. **Exception handling**: 06-08
4. **Combined**: 09

Run with:
```bash
./bin/dwscript run testdata/error_messages/<fixture>.dws
```

See `testdata/error_messages/README.md` for details.

## Command-Line Interface

### Choosing a compilation mode

Use `run --compile-only` to check a script without executing it. Use
`Engine.Parse` when you need an AST even if the script has errors.
For example, after `PrintLn(1); {$FATAL 'stop'}`, Parse returns the first
statement and an error. Compile returns a nil program. The formatter
refuses to print the truncated script.

| Entry point | Main source and file includes | Units and type checks | Hints and result on success |
|---|---|---|---|
| Go `Engine.Parse` | String, no file includes | Parses `uses` without loading units or checking types | AST only |
| Go `Engine.Compile` | String, no file includes | Checks units and registered host signatures. Set paths with `WithUnitSearchPaths` | Pedantic analysis, no hint list on success. Returns a reusable program for `Engine.Run` |
| Go `Engine.CompileNamed` | String and filename. A path enables host filesystem includes relative to the including file | Same checks as `Compile`. Searches the main file's directory unless `WithUnitSearchPaths` specifies paths | Same result as `Compile`. The filename sets `%MAINFILE%` and excludes the main file from unit lookup |
| Go `Engine.CompileWithDiagnostics` | Same as `CompileNamed` | Same as `CompileNamed` | Calls `report func(dwscript.Diagnostic)` once per frontend message, including hints and warnings on success. Use `Rendered` for the complete line. `Run` never replays compiler messages. |
| `run` | File or `-e`, accepts `--define` and `--include-dir` | Checks units and types | `--hints` defaults to `off`. Executes on the AST interpreter |
| `run --compile-only` | Same as `run` with an anonymous main source. Diagnostics omit the main filename and `{$I %MAINFILE%}` expands to an empty string | Same as `run` | Prints all diagnostics at the selected hint level in plain format. Stops before execution |
| `fmt` | Scans raw tokens and parses active source without expanding file includes | No unit loading or type checks | No hint report. Prints or writes formatted source |
| `compile` | File, includes relative to the script, no extra defines | Checks units and types, lowers to verified SSA | No hint report. Writes a `.dwc` file without executing it |
| `run --bytecode` | Same as `run` | Checks units and types, lowers to verified SSA | Same hints as `run`. Executes on the experimental VM |
| `run file.dwc` | Loads and verifies DWC 2.0 | No source parsing or unit lookup | No compiler hints. Executes on the VM even if the source changed |

All source modes predefine `DWSCRIPT`. Only source-based `run` modes
accept additional symbols via repeated `--define`. File inputs to `run`
resolve includes from the script directory unless you set `--include-dir`.
Inline `run -e` needs that flag to expand file includes. Without a resolver,
ordinary file includes contribute no statements. The formatter preserves
their directives and rejects expression includes such as `{$I %LINE%}`.
Before writing, it compares tokens and reparses the output.

Use `-I` (`--include`) for **unit search paths** in `run` and `compile`.
The CLI searches those directories in order, then the default paths.
Without `-I`, a script file's directory comes first. Imported units
resolve their own file includes relative to the unit file.

Source compilation specializes generics before type checking. The AST
interpreter accepts `WithTypeCheck(false)` or `run --type-check=false`.
Bytecode requires semantic analysis. Remove `--skip-type-check` from
`compile` and `--type-check=false` from VM runs. In Go, omit
`WithTypeCheck(false)` when using `WithCompileMode(dwscript.CompileModeBytecode)`.
Both the CLI and the Go API compile units with the checked program.

The CLI rejects `--compile-only` and `--test-envelope` with either
`--bytecode` or a precompiled file. `run` recognizes precompiled files by
the `.dwc` extension, so keep it when you choose a name with `compile -o`.
`compile` has no `--diagnostics`, `--hints` or `--include-dir` flag and
reports source errors in the pretty format.

### Error Display

The experimental `dwscript compile` command uses the same frontend as
`dwscript run`. Both decode the source file and resolve relative includes
from the script directory by default. In the main script and its includes,
a fatal directive, malformed literal or missing include stops compilation
before any bytecode is written.
An existing `.dwc` or explicit `-o` file stays untouched on these errors.

For `PrintLn(1); {$FATAL 'stop'} PrintLn(2);`, both commands report
`stop` at line 1, column 15. `run --compile-only` prints
`Compile Error: stop [line: 1, column: 15]`. The Go method
`Engine.Compile` returns a nil program and a compile error. It takes
source text without a filename, so a top-level file include has no
implicit directory. Imported units resolve includes relative to their
own files.

Importing a unit keeps type checking enabled for both `compile` and
`run --bytecode`. For example, declaring `procedure P(x: Integer);` in a
unit interface and implementing `procedure P(var x: Integer);` causes
a parameter mode error at the implementation in the unit file.

Use `dwscript compile --target ir script.dws` to inspect the verified
[SSA graph](../decisions/compiler-backends.md#running-backend-fixtures).
The command writes readable text to `script.ir` or the file given by
`-o`. Use `-v` for progress. A valid program may still produce a
positioned `not lowered` diagnostic if it uses an unsupported construct.
The compiler checks and verifies the graph before writing the dump.
All targets reject output paths that refer to the source file.
`--disassemble` requires the bytecode target. Every target requires type checking.
The `.ir` file shows the graph before the
[structured control-flow pass](../decisions/compiler-backends.md#structured-control-flow).
Its phi inputs identify which value each incoming path supplies.

Use `dwscript compile --target js script.dws` and `node script.js` to run
the [JavaScript subset](../decisions/compiler-backends.md#javascript-output).
A `not lowered` message identifies the first gap in the shared compiler and
names the unit file if the construct belongs to an imported unit.
An `unsupported by backend` message identifies a remaining target limitation,
such as an unavailable builtin signature. Neither produces a partial program.
An uncaught script error leaves preceding output on stdout. Node writes
the message, line and column as one JSON object on stderr and exits with
status 1. The source position is zero for synthetic instructions.

For [WebAssembly](../decisions/compiler-backends.md#webassembly-output),
run `dwscript compile --target wasm script.dws`, then `node script.wasm.js`
with Node.js 22 or 24. The same error protocol applies. A WebAssembly
validation error, an engine trap or an unexpected host exception is a
tool failure. The fixture runner stops the run in those cases. Use
`go run ./cmd/backend-report --target wasm --category Algorithms --list-fails`
to check a folder against its native `.txt` expectations. Use
`go run ./cmd/backend-report --target wasm --corpus --check` to verify
[all 16 folders](../decisions/compiler-backends.md#webassembly-fixture-scores).
The command fails if any folder falls below 90% or loses a recorded match.

For [native output](../decisions/compiler-backends.md#native-output) on
Linux/amd64, use `dwscript compile --target llvm script.dws`, then
`./script.native`. Put Go and Clang on `PATH` for compilation. A failed
build leaves any previous executable untouched. An uncaught script exception
exits with status 1 and writes the same JSON fields on stderr. A missing
tool, a failed link or a native stack frame beyond the compile-time limit
stops compilation. A deep call chain can raise a catchable stack exception.
Run `go run ./cmd/backend-report --target llvm --corpus --check` to verify
the [16 native scores](../decisions/compiler-backends.md#native-fixture-scores).

To see which production JavaScript programs stop at each stage, run
`go run ./cmd/backend-report --target js-dwscript --category SimpleScripts --list-fails`
from the repository root. Replace `--category SimpleScripts` with `--corpus --check`
to verify [all 16 folders](../decisions/compiler-backends.md#production-javascript-for-plan-23b)
against DWScript output. Use `--target js` in the report to inspect the
[upstream JS harness](../decisions/compiler-backends.md#javascript-fixture-scores)
with its own compiler settings and `.jstxt` expectations.
An expected compiler error counts as a diagnostic match. Only a program
that runs under Node.js and matches its expected output counts as a passing
execution.

The [experimental VM](../decisions/bytecode-vm.md) supports a subset of
the language. A valid script can pass `run --compile-only` and still fail
during lowering. For example, `var ext: Integer external;` reports
`external variable not lowered`. The program does not run and an existing
output file stays intact. A successful bytecode compile replaces the output
only after writing and closing the entire artifact.

An unsupported bytecode version requires recompilation from source.
`run --trace app.dwc` verifies the file before listing it. Script faults
in the VM use `Runtime Error:` with a source position and any caller lines.
The VM retains output produced before the fault. The source excerpt and
pretty exception formatting below apply to the AST interpreter.

The CLI (`cmd/dwscript/cmd/run.go`) compiles through `internal/frontend` and presents its
diagnostics in one of two styles, selected with `run --diagnostics=pretty|plain`:

1. **pretty** (default): compile errors as `CompilerError` blocks with a source excerpt via
   `errors.FormatErrors()`; runtime errors with source; unhandled exceptions with class, message,
   position and stack trace. ANSI colors are used only on a terminal and never when `NO_COLOR` is set.
   Runtime-generated messages that already end with the reported position display
   that position once. User-authored exception messages and distinct re-raise
   positions are preserved.
2. **plain**: the DWScript wire format below, one message per line, all severities in the
   compiler's order (`frontend.Result.DiagnosticStrings()`); runtime errors via
   `interp.FormatRuntimeErrorValue`. Exit code 1 on any error, nothing else printed.

Two further flags exist for test harnesses and imply `--diagnostics=plain`:

- `--test-envelope`: program output is wrapped in DWScript's test-runner framing when there is at
  least one message (`Errors >>>>`, hints/warnings, the runtime error, `Result >>>>`, output).
- `--compile-only` parses and type-checks without executing. It prints the full message
  list, including hints at the chosen `--hints` level. Like DWScript's failure runner,
  it compiles the main source anonymously. A unit name that differs from the main
  filename therefore produces no warning in this mode. Relative includes and unit
  imports still resolve from the script directory.

For `FunctionsGlobalVars/inc_expire`, `cmd/fixture-report` adds `--test-clock`
to `--test-envelope`. This gives the run its own global variables and queues.
The platform clock and global expiration advance together when the script
calls `Sleep`. A slow host cannot expire a value between two instructions.
The flag requires AST execution. Ordinary runs and `--test-envelope` alone
use real time.

For the Memory suite, `cmd/fixture-report` adds `--memory-test-host` to
`--test-envelope`. This loads the same `TExposedClass` and `TExposedBoomClass`
callbacks used by the Go harness. The option requires execution and cannot be
combined with `--compile-only` or `--bytecode`.

Both runners use pedantic hints for the categories upstream's `UScriptTests` collects, and
strict hints (the compiler default) everywhere else; see
[the fixture README](../../testdata/fixtures/README.md#evidence-for-case-mismatch-hint-settings). Missing `.txt` expectations mean empty output except for the documented
[category exclusions](../../testdata/fixtures/README.md#a-missing-txt-means-must-print-nothing-upstream);
unexpected diagnostics still fail those checks.

### Comparing Go API and CLI results

The [operation controls](../../internal/testutil/equivalence/cases.go) use
the same expected output, diagnostics and file contents for both interfaces.
Run them with `go test -count=1 -run '^TestOperationEquivalence$' ./cmd/dwscript`.

The CLI can label both parsing and type-checking errors as `Syntax Error`.
For the main-source cases in this table, the first failing command distinguishes
the phase. Each row uses `run --diagnostics=plain --hints=off`.

| Additional flags | Raw NUL byte | Invalid `var` argument | Division by zero | Success |
|---|---:|---:|---:|---:|
| `--compile-only --type-check=false` | 1 | 0 | 0 | 0 |
| `--compile-only` | 1 | 1 | 0 | 0 |
| None | 1 | 1 | 1 | 0 |

These are exit codes. The first command still processes directives and
specializes generics. Compile-only mode treats the main source as anonymous.
The Go API reports the stage in `CompileError.Stage` and collects pedantic
diagnostics. The controls compare errors by message and location separately
from hints. A division by zero at column 34 produces `ERROR: Division by zero
[line: 1, column: 34]` in `RuntimeError.Message`. The CLI uses the prefix
`Runtime Error:` and writes the diagnostic to stderr. Earlier output stays
on stdout and in the Go result.

The API reuses one compiled program for two executions. The CLI starts a
fresh process each time. The controls use `WithUnitSearchPaths` and `-I`
for the same unit sources. Native file tests use private working directories.
The WASM bridge uses a virtual filesystem by default and checks ownership of
JavaScript program handles separately in
[`smoke-programs.mjs`](../../build/wasm/smoke-programs.mjs).

### Hint levels and source controls

`run --hints off|normal|strict|pedantic` sets the initial hint level. Case-mismatch
hints require `pedantic`; name lookup remains case-insensitive at every level. Hints use
the resolved declaration's spelling, including assignments, routine references and calls,
class and helper members, and built-in registry names. Repeated analysis of the same
identifier during overload selection emits its case hint once.

Source directives control hints from that point onward:

| Directive | Effect |
| --- | --- |
| `{$HINTS OFF}` | Suppress hints |
| `{$HINTS ON}` | Restore the compiler's configured initial level |
| `{$HINTS NORMAL}` | Select normal hints |
| `{$HINTS STRICT}` | Select strict hints |
| `{$HINTS PEDANTIC}` | Select pedantic hints, including case mismatches |

These settings apply to semantic hints and explicit `{$HINT 'text'}` messages. An
include inherits the current setting and can change it for following source; a separately
compiled unit starts with the configured initial level. Inactive conditional branches do
not change settings. Case hints retain the setting at the identifier's source location even
when analysis of a routine body is deferred. Warnings and errors are independent of
`{$HINTS}`. The CLI's `--hints off` also hides hint/warning output during execution;
`--compile-only` always prints the resulting diagnostic list.

### Flow and contract warnings

`Warning: Unreachable code` identifies the first unreachable statement in a
statement list after an unconditional `exit`, `raise`, `break`, or `continue`,
including branches that all interrupt execution. Analysis continues through the
remaining statements so their errors are still reported. This follows DWScript's
unoptimized flow rules; an `if True then exit` without an `else` does not make the
next statement unreachable for this warning.

`Warning: Constant condition` identifies a constant `require` or `ensure` test.
Both warnings are independent of the hint level. Diagnostics from inline methods
and deferred routines retain declaration order, including when another statement
or routine appears between class declarations.

A function's implicit `Result` cannot be redeclared as a local variable, even in
a nested block. The error points to the redeclared name. A separate procedure or
global scope may still declare a variable named `result`; identifiers remain case
insensitive. `Result := Result` receives the ordinary self-assignment hint.

### Symbol-dictionary diagnostics

`run --symbol-dictionary-diagnostics=false` disables hints that depend on upstream's
symbol dictionary: unused locals, unused `Result`, unused private members, and
reference `var` parameters that are never written. The default is `true`, preserving
ordinary CLI behavior. This setting also applies to imported units; it does not
disable case hints, source-message directives, or other diagnostics.

For private record and class fields, a resolved read or assignment counts
as a use. A property that names its backing field also counts, even when
the script never calls the property. A method parameter named `F` can
hide a field named `F`. Reading the parameter leaves the field unused,
while `Self.F := F` refers to both. The hint names the original declaration
and includes the unit name for an import. A `class var` is a separate
symbol and receives no unused-field hint.

Private field and method hints use the hint level at the end of the script.
With the dictionary enabled, `normal`, `strict` and `pedantic` all report
unused members. A trailing `{$HINTS OFF}` suppresses those hints for the
script and its units. An ordinary type error leaves the check enabled.
A compiler stop skips the check and suppresses missing-body diagnostics.

The compiler checks the main script first, then each imported unit's
interface and implementation. Within a table it visits names in reverse
alphabetical order. It reports unused members before missing method bodies.
For example, `type T = class private F: Integer; procedure M; end;`
produces unused hints for `M` and `F`, then the error that `M` has no body.

A resolved reference counts even when it also reports a visibility error.
Record and class methods used as property accessors count as referenced.
An incompatible field type can still give a property error. The resolved
field counts as used. A call, accessor, typed method reference or interface
implementation exempts just the selected overload. See
[implementing interfaces](interfaces-guide.md).

An imported routine without a body follows the same completion rule.
If the main script stops, earlier errors in the unit remain visible and
the missing body is suppressed. When compilation reaches the end, the
diagnostic includes the unit name and points at the declaration.

The fixture harness and CLI report set this option explicitly from the same category
policy. Execution categories collected by `UScriptTests` disable it. That runner's
nonoptimized failure categories enable it. See [the fixture README](../../testdata/fixtures/README.md#symbol-dictionary-diagnostics)
for the other runners' settings.

### Example Output

```bash
$ ./bin/dwscript run script.dws
Error in script.dws:12:15
  12 | count := price;
                    ^
Cannot assign Float to Integer variable 'count'
Error: semantic analysis failed with 1 error(s)
```

## Future Enhancements

Potential improvements for error messages:

1. **Suggestions**: "Did you mean `cout` instead of `count`?"
2. **Error codes**: `E0001: Type mismatch`
3. **Multi-line errors**: Show errors spanning multiple lines
4. **Error recovery**: Continue after errors to show multiple issues
5. **IDE integration**: Machine-readable error format (JSON)
6. **Documentation links**: Link to docs for error types

## Related Documentation

- `docs/guide/exceptions.md` - Exception handling reference
- `testdata/error_messages/README.md` - Test fixtures overview

## Conclusion

The enhanced error messages in go-dws provide developers with:
- **Clear context**: Source code, positions, values
- **Actionable information**: Types, names, suggestions
- **Complete traces**: Full call stack when needed
- **Consistent format**: Easy to read and understand

These improvements significantly enhance the developer experience and make debugging faster and more effective.

## Appendix: DWScript wire format for diagnostics

The fixture corpus and the `*Fail` suites expect the exact DWScript serialization, one diagnostic per line:

```
Syntax Error: <message> [line: X, column: Y]
Error: <message> [line: X, column: Y]         (runtime errors)
Compile Error: <message> [line: X, column: Y] ({$ERROR} and {$FATAL} directives)
Hint: <message> [line: X, column: Y]
Warning: <message> [line: X, column: Y]
```

`internal/frontend.Result.DiagnosticStrings()` (via `Diagnostic.Render()` → `dwserrors.FormatDWScriptError`) produces this shape and is what the fixture harness compares against. `cmd/dwscript run --diagnostics=plain` prints exactly this; the default pretty blocks are a presentation layer on top of it. Historical standardization work: `docs/history/task-6.3-summary.md`.

### Diagnostics from compiler directives

The message directives emit diagnostics straight from the lexer:

| Directive | Output |
| --- | --- |
| `{$HINT 'text'}` | `Hint: text [line: X, column: Y]` |
| `{$WARNING 'text'}` | `Warning: text [line: X, column: Y]` |
| `{$ERROR 'text'}` | `Compile Error: text [line: X, column: Y]` |
| `{$FATAL 'text'}` | `Compile Error: text [line: X, column: Y]`, then compilation stops |

`{$ERROR}` and `{$FATAL}` share a prefix and differ only in whether compilation continues.
`{$FATAL}` halts tokenization immediately, so nothing after it is compiled, while every
message recorded before it is still reported. The compiler skips pending
implementation checks after a fatal directive. Both `'…'` and `"…"` quoting is accepted.

The position is the directive *name* — the column of `{` plus two. Argument diagnostics
(`String expected`, `ON/OFF expected`) anchor at the argument when one is present and at the
closing brace otherwise. A directive inside an inactive `{$IF}`/`{$IFDEF}` branch emits nothing.

`{$HINTS}` and `{$WARNINGS}` take `ON`, `OFF`, `NORMAL`, `STRICT` or `PEDANTIC`;
`{$R}`/`{$RESOURCE}` require a quoted string. An unrecognized switch reports
`Compiler switch "NAME" unknown`, and a directive missing its closing brace reports
`"}" expected`.

For `dwscript run`, `--include-dir DIR` sets the top-level include directory.
By default, file inputs use the script directory and inline inputs have
no include directory. Nested paths resolve relative to the including file.
`{$INCLUDE_ONCE 'a.inc'}` skips an already included file even when the
first inclusion used `{$INCLUDE}`. A spelling that differs only in case
warns at the directive name. Ordinary includes can repeat. Each inclusion
can emit its own diagnostics. A warning and an error with the same text and
position in separate includes both appear, and the error prevents execution.
Parser lookahead and backtracking report each occurrence only once, including
a missing include file.

Invalid conditional directives retain earlier diagnostics. The check for
an unclosed conditional runs after the body and before missing implementations.
A compiler stop in the body prevents that final balance check.

Expression includes such as `{$I %LINE%}` substitute a literal. `LINE`, `TIME`
and `DATE` produce strings. `LINENUM` and `TIMESTAMP` produce integers.
A malformed macro reports `Include item expected`. An unknown name reports
`Include item "NAME" unknown`, then recovers as an empty string. A missing closing
brace stops compilation at the next token, or the last consumed token at EOF.

- `%FILE%` gives `*MainModule*` in the main source and the requested name
  inside an include. Returning from a nested include restores the parent name.
- `%MAINFILE%` keeps the main filename throughout the script. File inputs
  under `run --test-envelope` use the Delphi harness name, for example
  `Test\Example.pas`. Compile-only mode uses an anonymous main source.
  Diagnostics and include resolution keep their original paths.
- `%FUNCTION%` gives `*Main*` at top level, the routine name in a function
  or procedure, and a qualified name such as `TBox.ReadIt` in a method.

`%EXEVERSION%` remains unsupported.

An inactive conditional reaching EOF after skipped tokens reports the condition's
argument position, updated to the last encountered known switch in a nested scan.
Immediate EOF, or whitespace/comments only, uses the opening switch name instead.
Active branches use their directive provenance. This explains the different
columns in `conditionals2` and `conditionals2.1`; the latter contains a skipped
statement. Boolean IF literals and active/inactive ELSE branches retain these
distinctions.

Unlike a failed `{$INCLUDE}`, these do not block semantic analysis: the source before a
`{$FATAL}` parsed correctly, so its errors are still reported alongside the fatal.

### Constants in conditional directives

An active `{$IF}` can refer to earlier constants after their terminating semicolon.
For example, this script prints `2`.

```pascal
const N = 1 + 1;
{$IF N = 1}
  PrintLn(99);
{$ELSE}
  PrintLn(N);
{$ENDIF}
```

The evaluator supports integer literals with separators, unary signs, parentheses,
`+`, `-`, `*`, `div`, `mod`, comparisons and Boolean conditions. It applies
multiplication and integer division before addition and subtraction. `not` binds to
the next term only, so `not N = 1` means `(not N) = 1`. Write `not (N = 1)` to negate
the comparison. A `deprecated` suffix on a constant does not affect its value. Unsupported
constant values such as `1 / 2` produce `Constant expression expected` at the
reference in an active condition. An unused declaration or an inactive branch
does not trigger this check. Conditional expression parsing has a recursion
limit of 256 to bound nested input.

### `Declared()`, `Defined()` and `ConditionalDefined()`

`Declared('Name')` is a compile-time predicate available both as an ordinary expression and
inside `{$IF}`. It takes a constant string, resolves it case-insensitively, and folds to a
boolean. Dotted names reach members (`Declared('TObject.Create')`), a leading `Internal.`
segment denotes the built-in unit (`Declared('Internal.Sin')`), and helper methods are visible
through the helped type. Bare member names do not resolve: a record field `Dummy` does not make
`Declared('dummy')` true. A non-String argument reports `String expected`, and a non-constant
argument inside `{$IF}` reports `Constant expression expected`.

In a script, `Defined(value)` returns false for an unassigned or cleared
Variant. An assigned value, including `Null`, returns true.

Inside `{$IF}`, `Defined('X')` checks the conditional symbols in effect at
that point. In a script, `ConditionalDefined('X')` checks the final symbol
set, so a later `{$UNDEF X}` makes even an earlier call return false.
The argument can also be a String variable. A non-String argument reports
`String expected`.

`dwscript run --define X script.dws` supplies that symbol before scanning
the script and its imported units. Repeat `--define` for additional symbols.
Inside `{$IF}`, declared names still come from a forward-only scan of the
token stream, so only names preceding the directive are visible.
