# Host services in the Go API

Use `dwscript.WithCapabilities` to select the services a script may use
when you compile and run it. Start with an empty policy and add the grants
the program needs.

```go
engine, err := dwscript.New(
    dwscript.WithCapabilities(dwscript.Capabilities{}),
    dwscript.WithOutput(nil),
)
if err != nil {
    return err
}
result, err := engine.Eval("Print(6 * 7);")
if err != nil {
    return err
}
fmt.Println(result.Output) // 42
```

Run the examples from the repository root with
`go test -count=1 -v -run '^ExampleWithCapabilities_' ./pkg/dwscript`.

| Example | What to look for |
| --- | --- |
| [Restricted evaluator](../../pkg/dwscript/examples_test.go) | Printing works. Reading the clock gives a script error. |
| [Read-only unit root](../../pkg/dwscript/example_units_test.go) | A native compiler imports `Numbers.pas`. A second engine with no grants runs the program. |
| [Granted callback](../../pkg/dwscript/examples_test.go) | Go's `Apply` calls the script's `Answer` synchronously. Only `Apply` needs a registration and grant. |

## Without a capability policy

The engine separates source dependencies from the platform supplied by
[`WithPlatform`](../../pkg/dwscript/options.go). The following table describes
the defaults. A checked program can run on a different engine.

| Operation | When it happens | Unchecked AST | Checked AST | Bytecode VM |
| --- | --- | --- | --- | --- |
| Named source includes and imported units | Compilation, on the host filesystem | Yes | Yes | Yes |
| Template files, filtered includes and page units | Template compilation, on the host filesystem | Yes, page checked | Yes | Unsupported |
| `%DATE%`, `%TIME%`, `%TIMESTAMP%` | Compilation, on the system clock | Yes | Yes | Yes |
| Go function and bound method signatures | Compilation and validation before initialization | Lookup at invocation | Yes | Host calls rejected |
| [Registered in-memory units](host-units.md) | Compile-time declarations and per-run bindings | Unsupported | Yes | Unsupported |
| Go invocation | Execution, including unit code | Yes | Yes | Unsupported |
| `LoadTextFromFile`, `SaveTextToFile`, current time, positive `Sleep` | Execution, through the running platform | Yes | Yes | Yes |
| Scalar global variables | Execution | Process store | Process store | Per run, supported subset |
| Global queues and unit-private variables | Execution | Process stores | Process stores | Unsupported |
| `Print` and `PrintLn` | Execution, through the running engine's writer | Yes | Yes | Yes |

`ShareGlobalVars` supplies an explicit store for globals and queues. Unit-private
variables have their own store. Native file builtins use the OS by default.
The Wasm platform has a virtual filesystem local to the engine. A configured
writer receives output independently of file access. See the [API tests](../../pkg/dwscript/platform_test.go)
for the order of effects across initialization, the main body and finalization.

## Selecting a policy

Pass `dwscript.WithCapabilities(dwscript.Capabilities{})` to select an
explicit policy. Each grant starts off. The output writer is separate.
For example, `WithOutput(nil)` captures each run in `Result.Output`, and
`WithOutput(&buf)` also sends those bytes to a `bytes.Buffer`.
Default stdout and other streaming writers only forward output. Use
`WithOutput(io.Discard)` to discard it. Captured bytes remain available
on runtime errors. A failure before execution returns a nil result.
See [output handling](ffi.md#output-from-separate-evaluations).

Set `SourceRoots` to existing host directories. An explicit
`WithUnitSearchPaths` may narrow or reorder those directories. Relative
configuration paths are resolved at `New`. `HostCalls` takes individual
DWScript registration names, without wildcards. Granting a name does
not install the function or an optional library. `HostUnits` grants
separately [registered units](host-units.md#installing-a-unit) by name.
Include each dependency in this list. Each unit owns its Go bindings.
Other services and calls to standalone Go functions need their own grants.

`New` rejects multiple policies, duplicate roots or names, malformed
names, invalid roots and search paths outside the grants. It copies the
lists. Keep them stable until construction returns, including when reusing
the same option. `WithPlatform` works in either order. The Go host retains
direct access to `Engine.Platform()` and `Engine.FS()`.

## Source access during compilation

`SourceRoots` grants directory trees for reading dependencies. It covers
unit discovery, directory listings, ordinary and filtered includes, and
the browser compiler used by templates. It is independent of the runtime
filesystem. Supplying a filename never grants its directory or causes the
compiler to load the main source from disk.

- Use `CompileNamed` for file includes. A relative filename is interpreted
  under the first grant. `%MAINFILE%` retains the spelling you supplied.
  Nested includes resolve from their parent. With a policy, active file
  includes in unnamed source and display names such as `<eval>` are errors.
  Inactive directives need no grant.
- The default unit search tries the source directory if granted, then the
  roots in order. `WithUnitSearchPaths` replaces that list. There is no
  fallback to the current directory, home directory or `DWSCRIPT_PATH`.
  Exact filenames win. Multiple case-insensitive matches for the same
  extension without an exact match produce an error.
- Template `IncludeDir` and the page's directory are subject to the same
  grants. An include must also stay within its template root. Under a policy,
  an imported template unit resolves its includes within its own directory.
- Restricted lookup uses [Go's rooted file operations](https://pkg.go.dev/os@go1.24.13#Root)
  and checks that the opened root still identifies the configured directory.
  A relative symlink can stay inside the root. Absolute symlinks and links
  leading outside are rejected. Choose directories whose contents and mount
  points you control. Go's root boundary permits mount points and special
  files. The [JavaScript implementation](https://go.dev/blog/osroot)
  cannot guarantee confinement during concurrent renames, so an explicit
  policy on js/wasm rejects nonempty host source roots. Source strings,
  implicit language units and the runtime virtual filesystem remain available.
- Each restricted compilation resolves dependencies afresh. Reusing the
  resulting program needs neither those files nor new source grants.
  Code and literals already included in a program are part of that program.

## Files during execution

`ReadFiles` allows `LoadTextFromFile` and `WriteFiles` allows
`SaveTextToFile`. Each grant covers the **entire filesystem of the
executing platform**. For a smaller set of files, provide a platform
whose filesystem enforces that limit. The native default can reach
files accessible to the process. The Wasm default grants access to the
engine's virtual files.

The engine checks each operation before asking the platform for its
filesystem. A denied operation returns a positioned script error and
leaves the destination intact. Earlier captured output is still available
in the result. A runtime grant does not allow source lookup, and a source
root alone does not grant runtime access to any file in it.

## Clock and sleep

With an explicit policy, `Clock` grants the configured platform's
`Now` method. During compilation, `%DATE%`, `%TIME%` and `%TIMESTAMP%`
need it, including in units and template code. This also applies to
`Engine.Parse`. An active macro without a grant gives a compile error.
An inactive macro does nothing. Parser lookahead can revisit an occurrence
without reading the host clock again. A compiled timestamp is a literal.
Template expansion uses the same value to choose conditional includes and
to compile the resulting code.

During execution, the grant covers direct time functions, `Randomize`,
expiration and date calculations that actually need the current instant.
For example, `YearOf(0)` means the current year. Interpreting a two-digit
year or converting a time without a date to UTC also needs the clock.
Even a conversion with a default value reports a denied clock read.
Arithmetic on explicit dates stays available.

`Sleep` independently grants positive delays. A zero or negative delay
is a no-op. See [host clocks and delays](date-time.md#host-clocks-and-delays)
for the supported range and time zones.

## Globals, private variables and queues

`SharedState` grants the [variable and queue functions](global-vars.md).
With an explicit policy, each run starts with empty stores. This includes
repeated execution of one program on one engine. Units can exchange globals
and queues during the run. Each unit has its own private variables.
`ReadPrivateVar` evaluates its default only on an authorized miss.
Ordinary script variables need no grant.

To share globals and queues across executions, create one
`shared := dwscript.ShareGlobalVars(host)` and pass `dwscript.WithPlatform(shared)`
to each engine. Each restricted participant needs `SharedState`. The wrapper
does not share restricted private variables. Give separate wrappers to
callers whose data must stay separate. The [VM](../decisions/bytecode-vm.md)
supports scalar reads, writes, deletes, cleanup, increments, compare-exchange
and comma-separated names. Queues, private variables, snapshots and
`TryReadGlobalVar` require the AST evaluator.

Positive lifetimes also need `Clock`. A clockless run can work with untimed
entries in a shared store. It cannot test the liveness of a timed key, even
when overwriting it, listing matching names or saving a snapshot. The check
and the operation use the same lock. Restoring a snapshot with a positive
lifetime fails before replacing any entries. Bulk cleanup and replacing
all globals with an untimed snapshot need only `SharedState`, since neither
operation checks the old entries' lifetimes.

Saving a snapshot uses one clock reading to check expiration and compute
the remaining lifetime of every timed entry. Reloading starts each saved
lifetime again from the time of restoration.

## Registered calls

Give `HostCalls` the names supplied to `RegisterFunction` and
`RegisterMethod`. Matching uses the registry's case-insensitive lookup.
Registering the same Go function or receiver method twice gives it two
independently controlled names. An `external` routine in the script uses
the name after `external`, or its own name if omitted. A local script
routine that shadows a registration needs no grant for that registration.

For example, given `function Show: Integer; external 'GoValue';`,
grant `GoValue` for `Show()` or a reference to `@Show`. For
`Apply(@Show)`, also grant `Apply` if it is registered in Go. The callback
runs with the current script's grants. A Go registration by itself does
not make `@GoValue` a supported script reference. See the [FFI callback
example](ffi.md#parameterless-calls-and-callbacks).

With type checking, the compiler records selected bindings. Before any
unit or script effects, `Run` checks the executing engine's registrations,
signatures and grants, including recorded calls in dead branches. With a
policy this check also covers referenced `external` declarations. Unused
declarations grant nothing and require nothing. A missing or changed
binding, a newly shadowed compiled call or a denial returns a
`*dwscript.RuntimeError` and a nil result.

For a declared external, use ordinary value parameters for Go inputs.
A `lazy` parameter cannot bind to an eager Go value. A record passed by
value can bind to a [string-keyed Go map](ffi.md#type-mapping) when its
fields fit the map's element type. This input conversion does not apply
to writable arguments or results. Replacing a checked direct Go binding
with another map element type still requires recompilation.

Unchecked execution resolves calls as it runs. The interpreter checks the
actual registration immediately before calling Go, including on callback
re-entry. Earlier output and effects can already have occurred. A granted
Go function retains the host process's authority, including any filesystem
or other services it calls directly. Review what each registration exposes.

## Reusing a program

`Eval` compiles and runs on one engine. With separate `Compile` and `Run`
calls you can give those steps different permissions. The same applies
to `CompileNamed` and `CompileTemplate`. The program keeps compiled units,
expanded includes, macro values and checked signatures. The compiler
discards its dependency readers and clock callback. A run never searches
for additional units. Files can change or disappear after compilation
without changing the program.

Treat compiled code as carrying **data**. For example, text inserted by an
include can appear in the output of a run with no file grants. Compile
with only the sources and clock access you intend to expose to that run.

Each `Run` uses the executing engine's grants, platform, registrations and
writer, from unit initialization through finalization. A more permissive
engine can execute a file operation compiled under an empty policy. Moving
the program in the other direction can deny that operation. Serialize uses
of a program, including inspection of its AST.

A checked program can be lowered lazily on its first VM execution. Cached
bytecode and [DWC files](../decisions/bytecode-vm.md) contain no runtime
grants. Each execution supplies fresh services. Running an artifact with
the CLI uses the CLI's settings. A Go engine's policy does not travel with
the file. The experimental VM rejects templates and registered host calls
even if their names are granted.

## What the policy covers

The Go engine checks its own services. Use trusted code and inputs even
with an empty policy. These checks do not set CPU, memory or output limits.
Go callbacks, platform implementations and writers can act with the
permissions of the process. A registered function can read a file directly
in Go even when `ReadFiles` is off. Grant it only if that behavior is intended.

For [templates](templates.md), source grants apply to both server and
browser dependencies. Server blocks run under the executing engine's
policy. Page JavaScript, including inline `asm`, runs with browser
permissions. Writing HTML does not escape or sanitize it. Code generated
for a standalone JavaScript or native target runs under its own host.
Configure that host separately.

In a Go application built for js/wasm the same runtime grants apply to
the virtual filesystem or the platform the application supplies. The
[JavaScript wrapper](../wasm/API.md#setfilesystemfs) exposes a filesystem
adapter and uses the existing defaults. Its JavaScript options do not
accept Go's `Capabilities` value.
