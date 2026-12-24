# FFI Quick Start Guide

Practical examples for using the Foreign Function Interface.

## Register before compiling

The default engine checks calls to registered Go functions and bound methods
when it compiles a script. Register them before calling `Compile` or `Eval`.
This example uses the standard AST interpreter and writes `123` to stdout.

```go
engine, err := dwscript.New()
if err != nil {
    return err
}
if err := engine.RegisterFunction("HostFn", func() int64 { return 123 }); err != nil {
    return err
}
_, err = engine.Eval("PrintLn(hostfn());")
return err
```

Script names are case-insensitive. Registering `HOSTFN` on the same engine
would be a duplicate. Calling `HostFn(1)` or assigning `HostFn()` to a
`String` fails during compilation, before the Go function runs.
Use `PrintLn(HostFn())` even when the host function takes no arguments.
The bare name in `PrintLn(HostFn)` requires a script declaration.
To pass a registered function as a callback, use a
[script wrapper](ffi.md#parameterless-calls-and-callbacks).

Use different names for local variables and functions.
For example, `var isEven := IsEven(4);` hides the registered function
on the next call to `IsEven(5)`. Use `var fourIsEven := IsEven(4);`
to keep the function visible.

For a Go parameter such as `*int64`, pass writable `Integer` storage.
A literal or an expression such as `x + 1` cannot receive a write back.
A variadic parameter such as `...string` accepts zero or more individual
strings after the fixed arguments.

### Reusing a checked program

You can run a compiled program on another engine with compatible functions.
For example, the second engine can supply its own `HostFn() int64`. It can
also register extra functions that the program never calls.

Before executing the program or initializing its units, `Run` checks the
calls against the running engine. A missing function, an incompatible
signature or a new registration that would take over a built-in call
causes `Run` to return an error before any host function runs. This also
applies when you register a function on the original engine after compilation.
Recompile if you intend to change how a call resolves.

## Type Mapping Quick Reference

| Go Type | DWScript Type | Example |
|---------|---------------|---------|
| `int64` | `Integer` | `func(x int64) int64` |
| `float64` | `Float` | `func(x float64) float64` |
| `string` | `String` | `func(s string) string` |
| `bool` | `Boolean` | `func(b bool) bool` |
| `[]int64` | `array of Integer` | `func(arr []int64)` |
| `[]string` | `array of String` | `func(arr []string)` |
| `map[string]T` | Record with fields of type `T` | `func() map[string]int64` |
| `map[string]any` | Record with mixed fields | `func(config map[string]any) string` |
| `error` | Exception (EHost) | `func() (T, error)` |

## Examples

### Simple Function

```go
engine.RegisterFunction("Double", func(x int64) int64 {
    return x * 2
})
```

```pascal
var result := Double(21);  // 42
```

### Error Handling

With default type checking, use `on E: EHost do` to catch errors and
panics from registered Go functions. For a returned error, `E.Message`
contains the Go error text and `E.ExceptionClass` gives its Go type.
Other script exceptions pass through this handler. Catch the base class
`Exception` if you want to handle those too. Compilation errors occur
before the script runs.

```go
engine.RegisterFunction("Divide", func(a, b int64) (int64, error) {
    if b == 0 {
        return 0, errors.New("division by zero")
    }
    return a / b, nil
})
```

```pascal
try
    var result := Divide(10, 0);
except
    on E: EHost do
        PrintLn('Error: ' + E.Message);
end;
```

### Array Processing

```go
engine.RegisterFunction("Sum", func(numbers []int64) int64 {
    sum := int64(0)
    for _, n := range numbers {
        sum += n
    }
    return sum
})
```

```pascal
var nums := [1, 2, 3, 4, 5];
var total := Sum(nums);  // 15
```

### String Manipulation

```go
engine.RegisterFunction("ToUpper", func(s string) string {
    return strings.ToUpper(s)
})

engine.RegisterFunction("Split", func(s, sep string) []string {
    return strings.Split(s, sep)
})
```

```pascal
var upper := ToUpper('hello');  // "HELLO"
var parts := Split('a,b,c', ',');  // ["a", "b", "c"]
```

### Maps/Records

```go
engine.RegisterFunction("GetConfig", func() map[string]string {
    return map[string]string{
        "host": "localhost",
        "port": "8080",
    }
})
```

```pascal
var cfg := GetConfig();
PrintLn(cfg.host);  // "localhost"
PrintLn(cfg.port);  // "8080"
```

The compiler knows that both fields are strings. When a Go function takes
a `map[string]T`, the compiler checks the known fields of the supplied
record against `T`. Only the running program can tell which keys a returned
map contains. Reading a missing field raises a runtime error.

### Panic Recovery

```go
engine.RegisterFunction("MightPanic", func(trigger bool) string {
    if trigger {
        panic("something went wrong")
    }
    return "ok"
})
```

```pascal
try
    var result := MightPanic(true);
except
    on E: EHost do
        PrintLn('Caught panic: ' + E.Message);
end;
```

### Multiple Return Values

```go
// Returns value and error
engine.RegisterFunction("ParseInt", func(s string) (int64, error) {
    val, err := strconv.ParseInt(s, 10, 64)
    return val, err
})
```

```pascal
try
    var num := ParseInt('42');
    PrintLn(IntToStr(num));
except
    on E: EHost do
        PrintLn('Parse error');
end;
```

### File I/O Example

```go
engine.RegisterFunction("ReadFile", func(path string) (string, error) {
    data, err := os.ReadFile(path)
    return string(data), err
})

engine.RegisterFunction("WriteFile", func(path, content string) error {
    return os.WriteFile(path, []byte(content), 0644)
})
```

```pascal
try
    WriteFile('test.txt', 'Hello from DWScript!');
    var content := ReadFile('test.txt');
    PrintLn(content);
except
    on E: EHost do
        PrintLn('File error: ' + E.Message);
end;
```

### HTTP Request Example

```go
engine.RegisterFunction("HttpGet", func(url string) (string, error) {
    resp, err := http.Get(url)
    if err != nil {
        return "", err
    }
    defer resp.Body.Close()

    body, err := io.ReadAll(resp.Body)
    return string(body), err
})
```

```pascal
try
    var html := HttpGet('https://example.com');
    PrintLn('Got ' + IntToStr(Length(html)) + ' bytes');
except
    on E: EHost do
        PrintLn('HTTP error: ' + E.Message);
end;
```

### JSON Processing Example

```go
type Person struct {
    Name string
    Age  int64
}

engine.RegisterFunction("ParseJSON", func(jsonStr string) (map[string]interface{}, error) {
    var result map[string]interface{}
    err := json.Unmarshal([]byte(jsonStr), &result)
    return result, err
})
```

```pascal
try
    var data := ParseJSON('{"name":"Alice","age":30}');
    PrintLn(data.name);
except
    on E: EHost do
        PrintLn('JSON error');
end;
```

## Best Practices

### 1. Always Handle Errors

Return `error` as second return value:

```go
// Good
func(path string) (string, error)

// Avoid
func(path string) string  // Panics on error
```

### 2. Use Appropriate Types

```go
// Good - explicit int64
func(count int64) int64

// Avoid - Go's int (size varies by platform)
func(count int) int
```

### 3. Validate Inputs

```go
engine.RegisterFunction("SafeDivide", func(a, b int64) (int64, error) {
    if b == 0 {
        return 0, errors.New("division by zero")
    }
    return a / b, nil
})
```

### 4. Keep Functions Simple

```go
// Good - single responsibility
engine.RegisterFunction("ReadFile", func(path string) (string, error) { ... })
engine.RegisterFunction("WriteFile", func(path, content string) error { ... })

// Avoid - multiple operations
engine.RegisterFunction("ProcessFile", func(in, out string, op int) error { ... })
```

### 5. Use Meaningful Names

```go
// Good
engine.RegisterFunction("CalculateInterest", ...)
engine.RegisterFunction("ValidateEmail", ...)

// Avoid
engine.RegisterFunction("DoStuff", ...)
engine.RegisterFunction("F1", ...)
```

## Common Patterns

### Mixed record fields

```go
engine.RegisterFunction("Describe", func(config map[string]any) string {
    return fmt.Sprintf("%v on port %v", config["host"], config["port"])
})
```

```pascal
PrintLn(Describe((host:'localhost'; port:8080)));  // localhost on port 8080
```

In this example, Go receives a `string` and an `int64`. A returned
`map[string]any` can also contain mixed values. See the
[collection type mappings](ffi.md#collection-types) for nested values.

### Builder Pattern

```go
engine.RegisterFunction("BuildURL", func(base, path string, params map[string]string) string {
    u := base + path
    if len(params) > 0 {
        u += "?"
        first := true
        for k, v := range params {
            if !first {
                u += "&"
            }
            u += k + "=" + v
            first = false
        }
    }
    return u
})
```

### Validation

```go
engine.RegisterFunction("ValidateEmail", func(email string) (bool, error) {
    matched, err := regexp.MatchString(`^[^@]+@[^@]+\.[^@]+$`, email)
    return matched, err
})
```

## Error Messages

Errors are automatically converted to `EHost` exceptions:

```go
errors.New("file not found")          // → EHost: file not found
fmt.Errorf("invalid value: %d", x)   // → EHost: invalid value: 42
```

Panics are also caught and converted:

```go
panic("unexpected state")             // → EHost: panic: unexpected state
panic(errors.New("critical error"))  // → EHost: panic: critical error
panic(42)                             // → EHost: panic: 42
```

## Performance Tips

1. **Avoid frequent small calls**: Batch operations when possible
2. **Reuse connections**: Don't create new HTTP clients for each request
3. **Use buffering**: For file I/O and network operations
4. **Cache results**: Store computed values in Go when appropriate

## Limitations

- No support for Go channels (use callbacks or polling)
- Use concrete parameter types, with `map[string]any` for mixed records.
- Register functions with supported concrete input and result types.

## See Also

- [ffi.md](ffi.md) - Complete FFI documentation
- [examples/ffi/](../../examples/ffi/) - Working examples
- [pkg/dwscript/ffi.go](../../pkg/dwscript/ffi.go) - API source
