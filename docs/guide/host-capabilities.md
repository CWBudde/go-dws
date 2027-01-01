# Host services in the Go API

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

Set `SourceRoots` to existing host directories. An explicit
`WithUnitSearchPaths` may narrow or reorder those directories. Relative
configuration paths are resolved at `New`. `HostCalls` takes individual
DWScript registration names, without wildcards. Granting a name does
not install the function or an optional library. No optional library
is installed by this API.

`New` rejects multiple policies, duplicate roots or names, malformed
names, invalid roots and search paths outside the grants. It copies both
lists. Keep them stable until construction returns, including when reusing
the same option. `WithPlatform` works in either order. The Go host retains
direct access to `Engine.Platform()` and `Engine.FS()`.
