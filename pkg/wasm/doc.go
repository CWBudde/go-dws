// Package wasm provides WebAssembly-specific functionality for go-dws,
// including JavaScript/Go interop and browser API bindings.
//
// Most of the package is guarded by the "js && wasm" build tags because it
// depends on syscall/js. The host-testable parts (path normalization, custom
// filesystem validation, and error mapping in fsbridge.go) are deliberately
// kept free of build tags so they can be unit-tested on any platform.
//
// # Compiled programs
//
// A JavaScript instance retains each successful compile() result until the
// host calls release(program) or disposes the instance. Both run() and
// release() require the original handle from that instance. After a successful
// release, both methods return a ProgramError for that handle. Other programs
// and callbacks stay available until dispose().
//
// # JavaScript errors
//
// Errors are JavaScript Error instances with a type property. compile returns
// a CompileError directly on failure. run and eval return a result containing
// success, output (including partial output), and executionTime in milliseconds.
// Only a failed result has an error property. Its value is a RuntimeError, or
// a CompileError if eval failed during compilation. A CompileError carries the
// source and, when available, the first error diagnostic's one-based line and
// column. The error listener receives the same Error instance once.
//
// Invalid arguments and stale or foreign handles return ArgumentError and
// ProgramError directly, without invoking listeners. A recovered panic returns
// InternalError. The constructor returns InitializationError if it fails.
// init always returns a Promise, resolving to null or rejecting with an
// ArgumentError or InternalError.
//
// # Synchronous input
//
// The WebAssembly bridge registers ReadLine() as a host function on each
// instance. Each read passes an empty string as the prompt to the latest
// callback registered with init({onInput: fn}) or on("input", fn). Return
// a primitive JavaScript string, including "" for an empty line.
//
// A missing callback, a thrown exception or a non-string result raises an
// EHost exception at the read. Uncaught exceptions produce a RuntimeError.
// The bridge rejects Promises immediately because awaiting one would block
// the JavaScript event loop. Go callers of Callbacks.Input must now handle
// an error alongside the string to distinguish a failed read from empty input.
//
// # Custom filesystems
//
// A JavaScript host can supply its own filesystem implementation, either via
// the "fs" option of init() or via setFileSystem(). The object must expose
// five methods that all return synchronously:
//
//	readFile(path)        -> Uint8Array | string
//	writeFile(path, data) -> any (ignored)
//	listDir(path)         -> Array<string | {name, size, isDir, modTime}>
//	delete(path)          -> any (ignored)
//	exists(path)          -> boolean
//
// Synchronous is a hard requirement: platform.FileSystem is a synchronous Go
// interface, and blocking a Go goroutine on a JavaScript Promise deadlocks the
// single-threaded WASM event loop. A method that returns a thenable therefore
// fails with an explicit error instead of hanging. Hosts that only have async
// storage (IndexedDB, fetch) must pre-load into memory and serve the cached
// copy synchronously.
package wasm
