# Optional host units

The [host comparison](../../internal/testutil/hosttest/) inventories the
original Pascal drivers separately from the interpreter score. Run
`just host-check` from the repository root. CI checks the same inventory
and required counts. For each installed driver the runner compiles the
original file once and runs the program twice on the checked AST interpreter.
It also checks that a fresh engine without the library rejects the driver.

| Installed suite | Required matches | Installation |
| --- | ---: | --- |
| External | 1/1 | [Helper and typed bindings](#external) |
| DelegateLib | 13/13 | [Test.Delegate and Factory](#callbacks-and-named-routines) |
| WebLib | 1/1 offline request | [System.Net](#weblib-request) |
| ClassesLib | 12/12 | [Classes](#classes) and [System.Zip](#in-memory-compression) |
| IniFileLib | 2/2 | [System.IniFiles](#in-memory-ini-files) |
| FunctionsFile | 2/2 selected paths | [System.FilePaths](#pure-path-operations) |
| FunctionsRTTI | 6/6 | [System.RTTI](#script-reflection) |
| FunctionsMathComplex | 6/6 | [System.MathComplex](#complex-numbers) |
| FunctionsMath3D | 2/2 | [System.Math3D](#vectors) |
| BigInteger | 16/16 | [System.BigIntegers](#arbitrary-precision-integers) |
| LinqJSON | 6/6 | [WithJSONQueries](#in-memory-json-queries) |
| TimeSeriesLib | 5/5 | [System.Data.TimeSeries](#time-series) |
| TabularLib | 1/16 | [System.Data.Tabular](#in-memory-tables) for `newcolumns_compute` |

The two upstream test harnesses, External and DelegateLib, live in the
test package. The public embedding API provides the types and registration
methods they use. Ten suites use the opt-in packages described below.
LinqJSON uses a compiler option. The check requires a matching result
for each of the 73 distinct offline drivers. All installations are explicit.

## Inventory

The [manifest](../../internal/testutil/hosttest/inventory_test.go) pins the
names, setup files, unit or internal module, services and support sources for
each group. It covers 73 drivers across 13 directories in the
[fixture tree](../../testdata/fixtures/). The upstream names refer to
[the pinned DWScript revision](https://github.com/EricGrange/DWScript/tree/1dbf8a90329cc3f2638516e89c0668f916c1ddb9).
A listed upstream module can contain services beyond those exercised here.

| Phase | Selected drivers | Count |
| --- | --- | ---: |
| 21 | External, DelegateLib, WebLib request | 15 |
| 22 | ClassesLib, IniFileLib and two path operations | 16 |
| 23 | FunctionsRTTI | 6 |
| 24 | FunctionsMathComplex, FunctionsMath3D and BigInteger | 24 |
| 25 | LinqJSON | 6 |
| 26 | TimeSeriesLib and one table computation | 6 |

The runner reads sources and expectations itself. The scripts need no
network or filesystem services. It accounts separately for the two DNS
drivers, 13 file-service drivers and 15 database-backed table drivers.
Four delegate drivers import `factory.pas`. That unit has no result of its
own. Only `External/simple.pas` requires silence without a companion file,
as specified by [the upstream test](../../testdata/fixtures/UExternalFunctionTests.pas).

A missing expected file is an inventory error. For text expectations the
runner uses the final line ending supplied by Delphi's `TStringList.Text`
and compares CRLF and LF alike. Leading, trailing and internal spaces,
blank lines and extra output matter. An unavailable service, compilation
error, runtime error, output difference, duplicate or missing result
fails the check.

## In-memory JSON queries

Enable the language extension when you construct the engine.

```go
engine, err := dwscript.New(
    dwscript.WithJSONQueries(true),
    dwscript.WithOutput(nil),
    dwscript.WithCapabilities(dwscript.Capabilities{}),
)
```

No unit registration or host grant is required. See the [query guide](json-type-mapping.md#in-memory-json-queries)
for the grammar, row fields, grouping and typed callbacks. The option
applies to the checked AST interpreter. The ordinary CLI and experimental
bytecode VM do not run this syntax.

The [six LinqJSON drivers](../../testdata/fixtures/LinqJSON/) run with
the extension enabled. The harness pins the embedding API's additional
case hints and requires the original output twice. It also checks all
82 JSONConnectorPass sources and nine JSONConnectorFail diagnostics
with the extension off and on. Only the separate `global_var` control
needs shared state. The seven database-backed `Linq` programs remain
outside this extension.

## Installing a unit

Pass a complete DWScript unit to `Engine.RegisterUnit` before compiling.
Register its dependencies first and list them in its `uses` clauses.
The standard compiler checks the interface, private implementation,
initialization and finalization. Registration checks every top-level
`external` routine against one [Go function](ffi.md#type-mapping), including
private routines and unused declarations. A failure leaves the engine
unchanged.

```go
engine, err := dwscript.New(
    dwscript.WithOutput(nil),
    dwscript.WithCapabilities(dwscript.Capabilities{HostUnits: []string{"Numbers"}}),
)
if err != nil {
    return err
}
err = engine.RegisterUnit(dwscript.HostUnit{
    Name: "Numbers",
    Source: `unit Numbers;
        interface
        function Twice(n: Integer): Integer; external 'Double';
        implementation
        end.`,
    Bindings: map[string]any{
        "Double": func(n int64) int64 { return n * 2 },
    },
})
if err != nil {
    return err
}
result, err := engine.Eval("uses Numbers; Print(Twice(21));")
if err != nil {
    return err
}
fmt.Println(result.Output) // 42
```

Names are case insensitive. A private implementation stays inside its
unit. Go bindings are local to the unit, so a separate `RegisterFunction`
with the same name keeps its own implementation and grant. Each binding
has a fixed parameter list. A final array is one argument.

`Implicit: true` imports the unit into scripts and file-backed units even
when they omit `uses`. An explicit import takes precedence. An installed
unit wins over a file with the same name. Host units themselves resolve
their own declared dependencies from registered units and the built-in
namespaces. Inside a host unit, `System`, `Internal` and `Default` always
refer to the built-ins. An importing script can separately load a file
with one of those names. Host units cannot read include files or the
compiler clock.

Use the checked AST interpreter. With an explicit
[capability policy](host-capabilities.md), grant each loaded unit by name,
including its dependencies and implicit imports. Installation and grants
are independent. Finish registration before concurrent use.

The executing engine must install the same unit sources, byte for byte.
This compares the declarations, dependencies and lifecycle code before any
initializer can run. The Go implementations may differ. Separate engines
can therefore supply different services for the same program.

## Object lifetime

Declare script classes, fields, visibility, constructors, properties and
methods in the unit. Pass `Self` to a private external routine when a
method needs Go state. This uses the same class metadata, inheritance and
destruction rules as other script objects.

A Go parameter or result of type `dwscript.Object` corresponds to
`TObject`. To require a specific class, embed just that handle in a named
struct. For example, these bindings implement the private routines
`procedure Init(c: TCounter; n: Integer)` and
`function ReadCount(c: TCounter): Integer`.

```go
type TCounter struct{ dwscript.Object }

func initCounter(c TCounter, n int64) error {
    return c.Attach(&n, nil)
}

func readCount(c TCounter) (int64, error) {
    value, err := c.State()
    if err != nil {
        return 0, err
    }
    return *value.(*int64), nil
}
```

See the [complete counter unit and tests](../../pkg/dwscript/host_object_test.go)
for a constructor, property, method and derived class. The zero handle is
script `nil`. Use `IsNil` to test for it, `==` for identity and
`ClassName` for the dynamic type. Copies borrow the same instance and
do not extend its lifetime. Use handles synchronously on the calling
goroutine in the owning execution.

An instance accepts one successful `Attach(value, release)`. The optional
release function takes no arguments and runs once when construction
fails, the script frees the instance, its final owner releases it, or
execution ends. The handle is invalid inside the release function. Capture
the resource directly. A rejected attachment leaves cleanup to the caller.
A cleanup panic does not stop other cleanups. It fails an otherwise
successful run. A released handle keeps its identity and rejects further use.

For a Go factory, take `dwscript.CallContext` as the first parameter.
This adds no script argument. `call.NewObject("TBox")` invokes the
parameterless `Create` constructor of a known concrete script class and
returns a temporary handle. Return it to the script as `TBox{obj}` to
pass ownership to the caller. A class declared `static` and its descendants
cannot be instantiated. The context expires when the Go function returns,
including on panic. A later execution rejects handles from earlier runs.
Objects are supported as direct arguments and results.

A named result from `RegisterFunction` uses the class declaration visible
in the calling program. For example, if `MakeBox()` returns the Go wrapper
`TBox`, both `MakeBox().N` and `var b := MakeBox(); Print(b.N)` can read
the public field `TBox.N`. Private members retain their usual visibility.

## External

The [External setup](../../internal/testutil/hosttest/external_test.go)
reproduces the Pascal test harness with an implicit `Helper` unit.
It exports `TBoxedString` and `TStringDynArray`. The driver declares its
own external procedures and functions. Install those with
`RegisterFunction`, list them in `Capabilities.HostCalls` and grant
`Helper` in `HostUnits`. The explicit policy ensures a missing or
incompatible call fails before the script executes. The default CLI
does not install these test bindings.

The [driver](../../testdata/fixtures/External/simple.pas) should print
nothing. The runner also compares the order, arguments and results of
the Go calls, including two caught exceptions and a single release of
the boxed string per run. It needs no external services.

## Callbacks and named routines

The [delegate setup](../../internal/testutil/hosttest/delegate_test.go)
installs `Test.Delegate` implicitly. Its `CallEvent` receives a
`func(dwscript.Object) error` and passes it the sender. A script method
keeps its original receiver, even when the sender is a different object.
`CallFunc` invokes a `func(int64) (string, error)` directly. `CallMe`
receives the name of a top-level script function and uses the same
signature to select an overload.

```go
func callMe(c dwscript.CallContext, name string, n int64) (string, error) {
    f, err := dwscript.LookupCallback[func(int64) (string, error)](c, name)
    if err != nil {
        return "", err
    }
    return f(n)
}
```

Name lookup checks the main program's declared routines. It rejects
unchecked scripts, locals, unit names, methods, external registrations
and incompatible parameter or result types. Pass a method as an explicit
callback to retain its receiver.

Call callbacks synchronously during the host call. Each nested call has
its own lifetime. Returning or panicking invalidates all callbacks supplied
to that call. A Go signature ending in `error` reports a late invocation
as an error. Without that result, callback failures panic in Go.

A unit binding can return the script callback's error, including an error
wrapped with `%w`, to propagate the same script exception object to the
caller. Handling the error in Go consumes the exception. An ordinary Go
error, an error saved from another call, or an error returned through
`RegisterFunction` raises `EHost`.

For the four drivers importing `Factory`, install the unchanged
[factory.pas](../../testdata/fixtures/DelegateLib/factory.pas) as an
explicit unit named `Factory` and grant it too. This requires no unit
search path or filesystem access. Use `end.` for new units. In this
upstream file, `end;` follows the finalization code. The compiler accepts
that terminator with a warning after initialization or finalization.
After implementation alone, the missing dot remains an error.

## Holding an event between calls

The [delegate library](../../internal/testutil/hosttest/delegate_test.go)
keeps `TFoo.OnTest` in a private script field of type `TNotifyEvent`.
A method pointer owns its receiver. Replacing the field or assigning
`nil` drops that reference. Freeing the sender releases any remaining
handler, including on automatic destruction.

`TFoo.Test` checks the field and hands the current handler and `Self` to
`CallEvent`. Go borrows a new callback for this dispatch only. The handler
can clear itself or free its sender during dispatch. A handler that raises
is disconnected before the exception propagates.

The [lifetime tests](../../internal/testutil/hosttest/retained_test.go)
show repeated runs with different executing engines. For concurrent
calls, use separate compiled programs. Serialize uses of each program,
including AST inspection. Each execution owns its handlers, senders
and attached state. Synchronize Go state shared by multiple calls.

## WebLib request

Import `github.com/cwbudde/go-dws/pkg/dwscript/weblib` to install the
read-only request members of `System.Net`. Registration implicitly imports
the static class `WebRequest`. The two members below need no network,
file access, server or JSON service.

```go
engine, err := dwscript.New(
    dwscript.WithOutput(nil),
    dwscript.WithCapabilities(dwscript.Capabilities{HostUnits: []string{"System.Net"}}),
)
if err != nil {
    return err
}
err = weblib.Register(engine, &weblib.Request{
    Method:  "GET",
    Headers: map[string]string{"Hello": "World"},
})
if err != nil {
    return err
}
result, err := engine.Eval("PrintLn(WebRequest.Method); PrintLn(WebRequest.Header['Hello']);")
if err != nil {
    return err
}
fmt.Print(result.Output) // GET and World on separate lines
```

[Registration](../../pkg/dwscript/weblib/weblib.go) copies the method and
single-valued headers. Header names are case insensitive. Duplicate names
fail registration and a missing header reads as the empty string. Only
headers supplied by the host are visible.

Use `weblib.Register(compiler, nil)` when compiling before a request
exists. Reading either member without a configured request raises
`EHost`. Register the actual request on the engine that runs the program.
Use a separate engine per request and a separate program for each
concurrent execution. The executing engine must grant `System.Net` under
an explicit policy. DNS lookups and response APIs are outside this subset.

## Classes

Import [`pkg/dwscript/classes`](../../pkg/dwscript/classes/) and call
`classes.Register(engine)` before compiling. This imports `Classes` implicitly.
With an explicit policy, include `"Classes"` in `Capabilities.HostUnits`.
No source directory, host call or file grant is needed.

```pascal
var lines := TStringList.Create;
lines.CommaText := '"first, second",last';
lines += 'another';
lines.Sort;
var b := TStringBuilder.Create;
b.Append(lines[0]).Append(': ');
b += lines.Count;
PrintLn(b.ToString);   // another: 3
```

- `TStringBuilder.Append` converts a Variant to text and returns the same
  builder. `+=`, `Clear`, `Length` and `ToString` operate on that instance.
  Like the original write stream, the builder reports its byte count in
  UTF-16. For example, appending `é😀` adds six bytes. The resulting script
  string still has [two characters](../decisions/string-encoding.md).
- `TStrings` supports zero-based `Strings[i]`, also written `list[i]`.
  Use `Count`, `Get`, `Add`, `Insert`, `Delete`, `Exchange`, `Move`, `Remove`,
  `Clear`, `IndexOf` and `Contains`. The operators `+=`, `-=` and `in`
  call the corresponding methods. Invalid indices raise an exception.
- `Text` accepts CR, LF and CRLF, and writes CRLF after each entry.
  `CommaText` accepts commas and unquoted whitespace as separators.
  Use double quotes around a field with spaces or commas and double an
  embedded quote. `Names[i]`, `Values[name]`, `ValueFromIndex[i]` and
  `IndexOfName` use the first equals sign. Assigning an empty `Values[name]`
  deletes that entry. A missing value reads as the empty string.
- `TStringList` adds `CaseSensitive` (initially false), `Sort`, `Sorted`,
  `Find` and `Duplicates`. `Find` searches ordered entries and sets its
  index argument to the match or insertion point. With `Sorted` enabled,
  use `Add` to insert in order. The default `dupIgnore` keeps an existing
  match. `dupAccept` permits duplicates and `dupError` raises an exception.
  Comparisons use the interpreter's `CompareStr` and `CompareText`.
  As in the [reference list](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Libraries/ClassesLib/dwsClasses.pas#L766-L770),
  `Exchange` can reorder a sorted list. Set `Sorted` to false and back
  to true to restore order before a binary search or sorted insertion.
  File loading and saving are unavailable.

### Objects and ownership

`TList` stores `TObject` references, including `nil`. Read and write
`Items[i]` or `list[i]` with a zero-based index. Use `Add`, `Insert`,
`Count`, `Delete`, `Clear`, `IndexOf`, `Remove` and `Contains`.
`IndexOf` and `Remove` return the first matching index or `-1`. Two
instances with equal fields still have different identities. The same
rules apply to `+=`, `-=` and `in`.

`TStrings.AddObject` and `InsertObject` store the text and object in
one entry. The pair stays together during sorting, exchange and moves.
Plain string insertion supplies a nil object. Use `Objects[i]` to get or
replace the reference and `IndexOfObject` to find its first occurrence.
Changing just the string preserves the reference. Replacing `Text` or
`CommaText` removes the old entries.

Each occupied slot holds a managed script reference. Replacing, removing
or clearing an entry drops that reference. The last owner releases the
object. A replacement is already visible to the old object's destructor.
[The lifetime tests](../../internal/testutil/hosttest/classes_test.go)
cover shared entries, subclass dispatch, self-assignment, explicit list
destruction, exception unwinding and end of execution.

## In-memory compression

Install [`ziplib.Register(engine)`](../../pkg/dwscript/ziplib/) and grant
`System.Zip` when using a capability policy. This unit is independent of
`Classes`. It supplies no file constructors, file loading or disk extraction.

```pascal
var w := TZipWriter.CreateInMemory;
w.AddData('abc', 1, 'a.txt');
w.AddData('', 0, 'empty.bin');
var r := TZipReader.FromData(w.CloseInMemory);
PrintLn(r.Names[0]);   // a.txt
PrintLn(r.Data[0]);    // abc
PrintLn(r.FullSize[1]); // 0
r.Close;
```

- `AddData` takes a [byte string](../decisions/string-encoding.md), a
  compression level and a UTF-8 entry name. Level zero stores the data.
  Levels 1–9 and the default level selector `-1` use DEFLATE. Names use
  forward slashes. The writer uses the DOS epoch for reproducible archives
  without clock access. `CloseInMemory` returns the complete archive as a
  byte string. `Close` discards it.
- Read entries in insertion order with `Count` and the zero-based
  `Names`, `ZipSize`, `FullSize` and `Data` properties. `IndexOf` returns
  the first exact name match or `-1`. The reader verifies both lengths
  and CRC on access, including the end of the compressed stream.
  Corrupt data, bad indices and use after close raise
  `EHost`, including a second close.
- `TDeflateCompressor.Create` defaults to level 7. Call `WriteData` for
  each chunk. `CRC32` and `SizeIn` track the input as it arrives. `Flush`
  returns the cached raw stream and sets `SizeOut`. Writing after a flush
  raises `EHost`. The [byte tests](../../pkg/dwscript/ziplib/deflate_test.go)
  pin the reference examples. Other valid streams can differ from zlib.
- Each archive is limited to 4,096 entries, 16 MiB of archive bytes
  and 16 MiB of uncompressed data across all entries. Each raw compressor
  buffers up to 16 MiB of input. The reader limits decompression even
  when the advertised size is wrong.

## In-memory INI files

Install [`inifiles.Register(engine)`](../../pkg/dwscript/inifiles/) and
grant `System.IniFiles` under an explicit policy. Each `TIniFile` owns its
own text. It has no backing file, file constructor or auto-save operation.

```pascal
var ini := TIniFile.CreateInMemory('[view]'#10'zoom=2');
ini.WriteString('view', 'theme', 'light');
PrintLn(ini.ReadSectionNames('view').Join(',')); // zoom,theme
PrintLn(ini.ReadString('view', 'mode', 'auto')); // auto
```

- Section and key lookup ignores case. `ReadSections` and
  `ReadSectionNames(section)` return independent arrays in insertion
  order. Updating a value keeps its key's original position and spelling.
- `ReadString` returns the supplied fallback for a missing section or key.
  The fallback defaults to the empty string. An explicitly empty value
  stays present and reads back as empty.
- `DeleteKey` preserves the section even when it removes the last key.
  `EraseSection` removes the entire section. Both ignore absent names.
- Input accepts CR, LF and CRLF. Each key and value split at the first
  equals sign. Blank lines and semicolon comments are ignored. `ToString`
  writes CRLF lines and an empty line after every section, including the
  last. An empty document serializes to the empty string.

## Pure path operations

Install [`filepaths.Register(engine)`](../../pkg/dwscript/filepaths/) and
grant `System.FilePaths` under an explicit policy. This is the Go host
unit for the four stateless routines in the upstream internal module
[`dwsFileFunctions`](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsFileFunctions.pas).

```pascal
var path := 'D:\archive.v1\demo.ini';
PrintLn(ExtractFilePath(path));       // D:\archive.v1\
PrintLn(ExtractFileName(path));       // demo.ini
PrintLn(ExtractFileExt(path));        // .ini
PrintLn(ChangeFileExt(path, '.bak')); // D:\archive.v1\demo.bak
```

The routines split at the last slash, backslash or drive separator on
every OS, preserving UNC prefixes and trailing separators. Only the last
dot in the final component starts an extension. `ChangeFileExt` appends
the replacement exactly as supplied. Pass an empty string to remove the
extension or include the dot to add one.

Both [path drivers](../../internal/testutil/hosttest/paths_test.go) run
with zero filesystem calls. The [built-in text file operations](../../README.md#filesystem-access)
still use the platform and their own grants. The host report lists the
other 13 FunctionsFile drivers as excluded. They require a temporary
directory or host file services.

## Script reflection

Import [pkg/dwscript/rtti](../../pkg/dwscript/rtti/) and register the
implicit `System.RTTI` unit before compiling. With an explicit capability
policy, grant the unit on the engine that runs the program. A second
engine needs the same installation and its own grant.

```go
e, err := dwscript.New(dwscript.WithOutput(nil),
    dwscript.WithCapabilities(dwscript.Capabilities{
        HostUnits: []string{"System.RTTI"},
    }))
if err != nil {
    return err
}
if err := rtti.Register(e); err != nil {
    return err
}
out, err := e.Eval(`
    type AuditAttribute = class(TCustomAttribute);
    type [Audit] TEntry = class end;
    var tags := RTTIRawAttributes;
    if tags[0].T = TypeOf(TEntry) then PrintLn(tags[0].A.ClassName);
`)
if err != nil {
    return err
}
fmt.Print(out.Output) // AuditAttribute
```

`TypeOf` on a class reference returns a `TRTTITypeInfo` with a read-only
`Name`. Compare the type values themselves with `=` or `<>`. Names alone
do not establish identity. The empty type has a blank name. Ordinary
scalar calls such as `TypeOf(42)` still return a string.

`RTTIRawAttributes` returns rows with a declaring type `T` and an
attribute object `A`. The first read constructs class attributes in
declaration order using their original lexical scope. Attributes on a
forward and its definition share a type identity. A transparent alias
names the same class.

Each read returns a fresh array. If a unit initializer reads the list
before the main program declares its classes, a later read adds those
declarations. Existing attribute objects and member descriptors keep
their identity. An exception discards the new entries and the next
read can retry. Recursive construction raises a script exception. Unit
finalization releases the cached objects at the end of the run.

Only checked script classes participate. Registered host units, objects
attached by Go and native Delphi metadata supply no rows. The
[attribute syntax](dwscript-features.md#attributes) also retains
member annotations in the AST. As in the original `FunctionsRTTI`
drivers, explicit constructor rows describe classes.

### Published fields and properties

After the explicit class attributes, `RTTIRawAttributes` includes one
`RTTIPropertyAttribute` per published instance field or scalar property.
Use `row.T` to identify its declaring class. To include ancestors, repeat
the comparison for each `ClassParent`. A subclass does not get duplicate
rows for inherited members. A transition to `public` ends publication.

```pascal
type TCounter = class
   published
      Value: Integer = 3;
end;
var x := new TCounter;
var rows := RTTIRawAttributes;
for var i := Low(rows) to High(rows) do begin
   var row := rows[i];
   if (row.T = TypeOf(TCounter)) and (row.A is RTTIPropertyAttribute) then begin
      var p := RTTIPropertyAttribute(row.A);
      PrintLn(p.Name + ' ' + p.Typ.Name);
      if p.Capabilities = 3 then p.Setter(x, p.Getter(x) + 1);
   end;
end;
PrintLn(x.Value);  // 4
```

`capReadable` is 1 and `capWriteable` is 2. `Getter` and `Setter` work
on the supplied instance, including through private accessors, inherited
storage and virtual overrides. A property with a constant `index`
directive passes that argument to its accessors. Properties needing
caller-supplied indices and class storage are outside this interface.
Invalid receivers, directions and values raise script exceptions before
any write. Accessor exceptions propagate to the caller.

### Published methods

Use an `RTTIMethodAttribute` to call the selected declaration. Each
overload has its own row. `Name` keeps the prototype's spelling, and
`Typ` is the return type. Procedures have an empty type. A method
implemented outside the class keeps the descriptor of its prototype.

```pascal
type TCounter = class
   private
      Count: Integer;
   published
      function Add(n: Integer): Integer;
      begin
         Count += n;
         Result := Count;
      end;
end;
var x := new TCounter;
var rows := RTTIRawAttributes;
var m := RTTIMethodAttribute(rows[0].A);
PrintLn(m.Call(x, [3]));  // 3
PrintLn(m.Call(x, [4]));  // 7
```

`VMTIndex` is -1 for a nonvirtual method. Overrides reuse a slot,
including overrides that are not published. A reintroduced virtual
method gets a new slot. When walking ancestors, skip previously seen
nonnegative indices to visit only the most derived declaration per
slot. Check `Info` with the class constants `infoOverlap`, `infoOverride`,
`infoStatic`, `infoClass`, `infoOverload`, `infoAbstract` and `infoFinal`.

`Call` takes the receiver and an array of values. A static method can
take `nil` for the receiver. Other class methods can take a class
reference. An instance method requires a live object of the declaring
class or a subclass. The evaluator applies the selected signature's
defaults and conversions before entering the method. A numeric `Variant`
can supply a string parameter, and a boxed numeric string can supply an
integer. Class reference arguments must satisfy the declared ancestry.
Invalid arity, incompatible values, abstract calls and `var` parameters
that require writable storage raise exceptions. Script exceptions from
the body keep their original message.

### Event assignment

A published event uses the same `RTTIPropertyAttribute.Setter` as other
properties. Pass a routine address in a `Variant`. In this example the
event is the only published declaration.

```pascal
type TEvent = procedure(i: Integer);
type TSource = class
   private
      FEvent: TEvent;
   published
      property Event: TEvent read FEvent write FEvent;
end;
procedure Show(i: Integer); begin PrintLn(i); end;
procedure DoubleIt(i: Integer); begin PrintLn(2 * i); end;

var x := new TSource;
x.Event := Show;
x.Event(1);  // 1
var rows := RTTIRawAttributes;
var p := RTTIPropertyAttribute(rows[0].A);
p.Setter(x, Variant(@DoubleIt));
x.Event(2);  // 4
p.Setter(x, nil);
```

The assignment checks parameter types, passing modes and the return type
before calling a setter. A `procedure of object` requires a bound receiver.
An incompatible handler raises a script exception and leaves the previous
handler installed. Bound methods keep their receiver alive until the last
reference is released. Replacing the handler or clearing it with `nil`
releases the reference held by the event.

## Numeric libraries

Register the libraries individually before compiling. With an explicit
[capability policy](host-capabilities.md), list the installed unit names in
`HostUnits` on the executing engine. The implicit imports work in the
checked AST interpreter with both default and DWScript compatibility
settings. They require no files or network.

The host comparison also runs the numeric drivers across distinct engines.
It checks all 40 FunctionsMath scripts, eight passing overload scripts and
six expected compile failures with each of the eight possible library
combinations. The extra hints from the embedding API are checked separately
from the ordinary fixture expectations. The math suites use the reference
runner's `Errors >>>>` and `Result >>>>` sections when messages are present.
The BigInteger suite puts messages directly before the output.

Existing scalar calls and callbacks such as `@Abs`, `@Odd` and `@IsPrime`
keep their signatures. A typed callback can also select an exact script
overload, such as `function(z: TComplex): Float` for `Abs`.

### Complex numbers

Call [`mathcomplex.Register(engine)`](../../pkg/dwscript/mathcomplex/mathcomplex.go)
to install `System.MathComplex`. The two fields of a `TComplex` record
are `Re` and `Im`, both Float. A default value has two zero components.
Use `Complex(real, imaginary)` or a typed record constant. Operators
`+`, `-`, `*` and `/` take two records. To use a real scalar, construct
`Complex(scalar, 0)`. Division by a zero record gives two NaNs.

```pascal
const i = Complex(0, 1);
const z: TComplex = (Re: 3; Im: -4);
PrintLn(Abs(z));                  // 5
PrintLn((z * i).ToString);        // 4.00 + 3.00i
PrintLn(z.Conjugate.Imag);        // 4
PrintLn(ComplexToStr(i * i));     // -1.00
```

`ComplexToStr` and `.ToString` show two fractional digits and omit a zero
imaginary part. Use `.Real.ToString(3)` or `.Imag.ToString(3)` for finer
precision. Other helpers are `Negate`, `Conjugate`, `Add`, `Sub`, `Mult`,
`Div` and `Exp`. The corresponding functions start with `Complex`,
including `ComplexReal`, `ComplexImag` and `ComplexNeg` for `Negate`.
`Abs` returns the magnitude as Float and retains scalar overloads.

The [reference implementation](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsMathComplexFunctions.pas)
assigns the sine result to the real part of `ComplexExp` and the cosine
result to the imaginary part. Thus `Complex(1, 2).Exp.ToString` produces
`2.47 - 1.13i`, as in [exp.txt](../../testdata/fixtures/FunctionsMathComplex/exp.txt).

### Vectors

Call [`math3d.Register(engine)`](../../pkg/dwscript/math3d/math3d.go)
to install `System.Math3D`. A `TVector` has four Float fields. The fourth
argument to `Vector` defaults to zero. Assigning a record copies its
components. `VectorToStr` prints all four with two decimal places.

```pascal
const a: TVector = (X: 3; Y: 4; Z: 0; W: 9);
PrintLn(a * a);                           // 25
PrintLn(VectorToStr(VectorNormalize(a))); // [0.60 0.80 0.00 0.00]
PrintLn(VectorToStr(0.5 * a));            // [1.50 2.00 0.00 4.50]
```

`VectorAdd`, `VectorSub` and both `VectorScale` overloads operate on all
four components. The same operations are available as `a + b`, `a - b`,
`a * f` and `f * a` for two vectors and a Float. `VectorDotProduct(a, b)`
or `a * b` uses only X, Y and Z. `VectorNormalize` returns the unit direction
with W cleared, or zero for a zero-length direction. These rules follow
[the pinned 3D math unit](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/dwsMath3DFunctions.pas).

### Arbitrary-precision integers

Call [`biginteger.Register(engine)`](../../pkg/dwscript/biginteger/biginteger.go)
to install `System.BigIntegers`. A `BigInteger` starts at zero. Assignment,
by-value parameters and arithmetic preserve independent values. Ordinary
`Integer` stays signed and 64 bits wide on 386 and amd64.

```pascal
var a := BigInteger('18446744073709551616');
var b := a;
b += 7;
PrintLn(a.ToHex);         // 10000000000000000
PrintLn(b);               // 18446744073709551623
PrintLn(BigInteger(-17) div 5);  // -3
PrintLn(BigInteger(-17) mod 5);  // 3
```

Construct a value from an Integer, a finite Float or a decimal String.
Use `'ff'.ToBigInteger(16)` or `HexToBigInteger('ff')` for other bases.
The empty string denotes zero. `ToString` defaults to decimal and accepts
a base from 2 through 62. Up to base 36, letter case is ignored on input
and output uses lowercase. In bases 37 through 62, `A` through `Z` stand
for 10 through 35 and `a` through `z` for 36 through 61. Whitespace between
digits is ignored. The equivalent functions are `StringToBigInteger`,
`BigIntegerToString` and `BigIntegerToHex`.

A `Variant` assigned to a `BigInteger` variable, argument, field or array
element undergoes the same conversion as an explicit cast. For arithmetic
on boxed operands, cast before calculating to select arbitrary precision.

The operators `+`, `-`, `*`, `div`, `mod` and comparisons accept an Integer
on either side of a BigInteger. The quotient truncates toward zero.
The residue is nonnegative, even with a negative divisor. Use `+=`, `-=`
and `*=` on a BigInteger variable. Both directions of Float conversion
truncate toward zero. `Integer(b)` and `Float(b)` also work as `b.ToInteger`
and `b.ToFloat`. Invalid digits, unsupported bases, out-of-range conversions
and zero divisors raise catchable script exceptions.

#### Bits and blobs

`BitLength` counts bits in the absolute value. Zero has length and
`PopCount` zero. `TestBit` uses zero-based indexing with sign extension,
so negative numbers have a `PopCount` of −1. `SetBit(i)`, `SetBit(i, flag)`
and `ClearBit(i)` update the chosen variable. Array entries and writable
fields work too. A saved helper keeps the selected storage location.
For example, saving `items[i].n.ClearBit` evaluates the index once and
updates the current record at that index when called. Removing that slot
makes the call raise an exception.

Negative indices raise an exception. To keep lengths
representable on 386, writes require an index below 2,147,483,647 on both
architectures. Larger reads still return the sign bit.

```pascal
var a := BigInteger(9);
var b := a;
b.SetBit(65);
PrintLn(b.ToHex);      // 20000000000000009
PrintLn(b.BitLength);  // 66
PrintLn(b.PopCount);   // 3
PrintLn(a);            // 9
```

`BigIntegerToBlobParameter(b)` and `b.ToBlobParameter` return a Variant
holding a DWScript data string. `BlobFieldToBigInteger` reverses this
conversion in memory. The bytes are the big-endian magnitude. A negative
value starts with a sign byte of FF. Prefix a positive magnitude that
starts with FF with one 00 byte. Zero uses an empty string. Each data
character holds one byte, including NUL and FF.

| Integer | Bytes in hexadecimal |
| ---: | --- |
| 128 | `80` |
| 255 | `00 FF` |
| −255 | `FF FF` |
| 65,280 | `00 FF 00` |

#### Modular arithmetic and random values

`ModInv` returns the inverse modulo the absolute value of the modulus, or
zero if none exists. `ModPow` accepts an Integer or BigInteger exponent.
A negative exponent requires an inverse. A missing inverse for a negative
power or a zero modulus in either operation raises a script exception.

```pascal
var a := BigInteger(3);
var m := BigInteger(11);
PrintLn(a.ModInv(m));       // 4
PrintLn(ModPow(a, -2, m));  // 5
PrintLn(a.IsOdd);           // True
PrintLn(m.IsPrime);         // True
```

`Odd(a)` tests the low bit. `IsPrime(a)` runs Go's `math/big.Int.ProbablyPrime`
with 25 rounds by default. It returns False for values below two. An optional
round count must be between 0 and 256 inclusive. The bound applies on both
32-bit and 64-bit hosts. Both functions also have method forms.

`RandomBigInteger(limit)` samples uniformly from zero up to but excluding
the BigInteger limit. For limits of one or less it returns zero. This
operation leaves the script's `Random` sequence and `SetRandSeed` alone.
By default it reads from `crypto/rand.Reader`. A platform can implement
[`platform.BigIntegerRandomSource`](../../pkg/platform/platform.go)
to provide a fresh `io.Reader` for every run. Only the executing engine's
platform is used. A missing reader or failed read raises a script exception
when a draw needs bytes.

## Time series

Call [timeseries.Register](../../pkg/dwscript/timeseries/) before compilation.
Import `System.Data.TimeSeries` in the script. With a capability policy,
grant that name in the executing engine's `HostUnits`. Each `TimeSeries.Create`
owns independent sequences on a single timeline of signed Integer timestamps.

```pascal
uses System.Data.TimeSeries;
var ts := TimeSeries.Create;
ts.AddSequence('load', 1);
ts.StoreSample('load', 9, 2.5);
ts.StoreSample('load', 3, 1.5);
var t := 0;
while ts.NextTimeStamp(t) do
   PrintLn(t.ToString + ' = ' + ts.GetSample('load', t).ToString);
```

This prints `3 = 1.5` and `9 = 2.5`. The [unit interface](../../pkg/dwscript/timeseries/timeseries.pas)
exposes these operations.

- `AddSequence(name, decimals)` returns a zero-based index. `SequenceCount`
  counts every addition. Names are exact strings. Repeated names resolve
  to the first sequence. An unknown name raises `EHost`. The unit
  accepts `decimals` from −20 through 20, following the digit range of
  [RoundTo](https://docwiki.embarcadero.com/Libraries/Alexandria/en/System.Math.RoundTo).
  An invalid precision raises `EHost` before adding the sequence.
- `StoreSample(name, timestamp, value)` replaces an earlier value for
  the same name and time. Values round on write to the specified decimal
  places, with ties going to even. Negative precision rounds to tens,
  hundreds and larger units. `GetSample(name, timestamp)` returns NaN for
  a missing sample. The timestamp can exist in another sequence.
- `NextTimeStamp(var t)` advances from before the first timestamp or
  from an existing one. An empty timeline, a gap between timestamps and
  the end of the timeline return `False` and leave `t` unchanged.
- `ExtractSamples(name, first, last, times, values, options)` includes
  both endpoints and appends to the two dynamic arrays in time order.
  Its result counts only the appended pairs. Use `[]` to include missing
  values or `[tseoIgnoreNulls]` to omit them. The option belongs to
  `TimeSeriesExtractionOption` and the set to `TimeSeriesExtractionOptions`.
  Accessing a sequence at an existing timestamp prepares it and the
  earlier sequences. A later untouched sequence has no rows yet.
- `Optimize` compacts each sequence into a sorted slice of timestamp
  and Float pairs. A NaN keeps its place in the shared timeline. The
  next write reopens only the affected sequence. You can optimize an
  empty series or call the method repeatedly.

The [driver checks](../../internal/testutil/hosttest/timeseries_test.go)
cover all five [TimeSeriesLib](../../testdata/fixtures/TimeSeriesLib/)
programs, `basic_unnamed`, `next`, `nans`, `ranges` and `rounding`. There
is no pool, connection, persistence or index-based sample API. The
in-memory representation is private. No Delphi packed data is read
or written.

## In-memory tables

Call [tabular.Register](../../pkg/dwscript/tabular/) before compilation.
It installs `System.Data.Tabular` as an implicit unit so a script can
use `TabularData` without a `uses` clause. With an explicit policy, grant
`System.Data.Tabular` in the running engine's `HostUnits`. The standalone
driver needs no `System.Data` unit or database provider.

```pascal
var tab := new TabularData;
tab.AddColumn('v', [1.0, 2.0, 3.0]);
tab.EvaluateNewColumn('square', ['"v"', 'sqr']);
tab.EvaluateNewColumn('difference', ['"square"', '"v"', '-']);
tab.DropColumn('v');
tab.DropColumn('square');
PrintLn(tab.EvaluateAggregate('sum', ['"difference"']));
```

This prints `8`, the sum of 0, 2 and 6. The
[unit interface](../../pkg/dwscript/tabular/tabular.pas) supports
`TabularData.Create` and the following methods.

| Method | Behaviour |
| --- | --- |
| `AddColumn(name, values)` | Takes a snapshot of a dynamic Float array. The first column fixes the row count, including zero. |
| `EvaluateNewColumn(name, opcodes)` | Stores one computed value per row. The function returns the default Float value 0. |
| `DropColumn(name)` | Returns `False` for a missing column. Dropping the last column lets the next one set the row count. |
| `EvaluateAggregate('sum', opcodes)` | Evaluates the expression for each row and adds the results in row order. A valid expression over zero rows yields 0. |

Each expression is an array of strings in postfix order. A double-quoted
name such as `'"v"'` reads the row's value. `'sqr'` squares the top value.
`'-'` subtracts the right operand from the left. Supply exactly one final
value. Names, operations and `'sum'` match case exactly. Column names
must be distinct and nonempty. The expression syntax cannot reference
a name containing a double quote.

An unknown column, unequal length, duplicate or empty destination name,
invalid expression or unsupported aggregate raises `EHost`. A failed
calculation leaves the table unchanged. Only the string operations above
and a whole-table sum are supported. The unit has no dataset constructor,
sharing, JIT, file export or database connection.

The [newcolumns_compute driver](../../testdata/fixtures/TabularLib/newcolumns_compute.pas)
uses 1,000 values and must print `333333000`. This accounts for 1/16
[TabularLib drivers](../../testdata/fixtures/TabularLib/). The other 15
require SQLite and are listed separately in the host report.

### Data isolation and limits

Register the same units on both engines when compiling and running
separately. The executing engine supplies the grants. Each object owns
its data until release, even when two objects use the same column or
sequence names. An unhandled calculation error ends the run and releases
the remaining handles. A new run starts with fresh objects.

Neither package opens files or registers a database driver. The
[isolation tests](../../internal/testutil/hosttest/data_test.go) check
the file and database boundaries, separate engine policies, concurrent
runs and release after failure.

Host grants control access to services. They impose no CPU or memory
quota. Allow space for the shared timeline, stored samples and both
extraction arrays. Out-of-order insertion can move later timestamps.
For a table, each retained column holds one Float per row. Evaluation
executes each opcode once per row and reuses a stack sized for the
deepest point in the expression.
