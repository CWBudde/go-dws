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
