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
