# Optional host units

The [host comparison](../../internal/testutil/hosttest/) inventories the
original Pascal drivers separately from the interpreter score. Run
`go test -count=1 -v ./internal/testutil/hosttest` from the repository root.
A planned driver contributes no passes.

## Inventory

The [manifest](../../internal/testutil/hosttest/inventory_test.go) pins the
names, setup files, unit or internal module, services and support sources for
each group. It covers 73 drivers across 13 directories in the
[fixture tree](../../testdata/fixtures/). The upstream unit names refer to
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
error, runtime error, output difference or missing result fails the check.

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
namespaces. They cannot read include files or the compiler clock.

Use the checked AST interpreter. With an explicit
[capability policy](host-capabilities.md), grant each loaded unit by name,
including its dependencies and implicit imports. Installation and grants
are independent. Finish registration before concurrent use.

The executing engine must install the same unit sources, byte for byte.
This compares the declarations, dependencies and lifecycle code before any
initializer can run. The Go implementations may differ. Separate engines
can therefore supply different services for the same program.
