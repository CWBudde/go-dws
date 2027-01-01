# Rendering trusted DWScript templates

Use the AST interpreter to turn a trusted template into text. The CLI writes
the result to standard output. Go callers can capture the same bytes. Neither
path launches a browser or needs Node.js. Ordinary scripts keep their usual
meaning, regardless of filename.

```bash
dwscript run --template -e '<p><?pas=6*7?></p>'
dwscript run --template --compile-only page.html
dwscript run --template page.html > rendered.html
```

The first command writes `<p>42</p>`. The second compiles both languages and
reports compiler messages on stderr without running server code. Templates
are incompatible with `--bytecode`, precompiled DWC files and Go's
`CompileModeBytecode`.

## What runs where

| Region | Effect |
| --- | --- |
| Literal text | Copies text, including tabs and line endings, into the output. The compiler strips a leading BOM. |
| `<?pas … ?>` | Executes DWScript on the server. Blocks share declarations, scope and control flow. |
| `<?pas= … ?>` | Evaluates a server expression and writes its value verbatim. |
| `<%pas2js … %>` | Compiles checked DWScript to JavaScript at this position. Supply the surrounding script element and page functions. |

```html
<?pas var label := 'Tea & coffee'; ?>
<ul><?pas for var i := 1 to 2 do begin ?>
  <li><?pas=i?>. <?pas=StrToHtml(label)?></li>
<?pas end; ?></ul>
```

The loop spans literal HTML and prints two list items. `Print` and `Send`
write server output. `PrintLn` and `SendLn` append CRLF, matching the DWScript
HTML result unit. Existing newlines in the text stay intact. A block without
a closing delimiter runs to the end of the source.

**Treat templates, units and includes as executable code.** Server blocks can
call registered Go functions and access the host services available to that
engine. Never concatenate untrusted input into the source. Escape untrusted
HTML text explicitly with `StrToHtml`. Attribute, URL and JavaScript contexts
require their own encoding. Rendering performs no automatic sanitization.

## From Go

```go
package main

import (
    "fmt"
    "log"

    "github.com/cwbudde/go-dws/pkg/dwscript"
)

func main() {
    engine, err := dwscript.New(dwscript.WithOutput(nil))
    if err != nil {
        log.Fatal(err)
    }
    program, err := engine.CompileTemplate("<p><?pas=6*7?></p>", dwscript.TemplateOptions{
        OnDiagnostic: func(d dwscript.TemplateDiagnostic) {
            log.Printf("%s %s", d.Filename, d.Rendered)
        },
    })
    if err != nil {
        log.Fatal(err)
    }
    result, err := engine.Run(program)
    if err != nil {
        log.Fatal(err)
    }
    fmt.Print(result.Output)
}
```

`CompileTemplate` takes the main source as a string. Reuse the compiled
program for successive runs. The usual [output and concurrency rules](ffi.md#output-from-separate-evaluations)
apply. The optional diagnostic callback receives compiler messages in order
with the original filename, line and column, including messages from included
files. Server runtime errors use the original line and column too. Check
the returned error as well. For example, an unsupported JavaScript
backend operation can stop emission after type checking.

## Includes and units

- Write `<?pas {$F 'parts/header.html'} ?>` to process a nested template.
  Use `{$I 'helpers.inc'}` inside a code block to insert plain DWScript.
  The page compiler accepts ordinary includes. Filtered includes belong in
  server blocks.
- File input and `TemplateOptions.Filename` default the include root to the
  file's directory. Override it with `--include-dir` or `IncludeDir`. Inline
  and unnamed templates require an explicit root for includes. Nested paths
  resolve relative to the including file within that root. Cycles, paths
  outside the root and nesting beyond 1,024 includes fail compilation.
  Set `MaxIncludeDepth` to choose a lower limit.
- Use `-I` or `dwscript.WithUnitSearchPaths` for unit directories. Without
  explicit unit paths the compiler searches the include root. Page units
  use `.pas` files. Set conditional symbols with repeated `--define` flags
  or `TemplateOptions.Defines`.
- Compilation reads dependencies from the host filesystem independently of
  `dwscript.WithPlatform`. Choose trusted roots. In Go, [source grants](host-capabilities.md#source-access-during-compilation)
  cover both server and page dependencies. With a policy, the compiler
  also searches granted roots for units unless you supply explicit unit
  paths. A time macro needs `Clock`. Server blocks use the executing engine's
  runtime grants, including `HostCalls` for Go functions.

## Browser scripts

The Go engine's grants end at the server. Page JavaScript and inline
`asm` execute with the permissions of the page in the browser.

Provide the page bindings before the code that uses them. In this example
the browser writes `42` into the output element. The Go process only renders
the document.

```html
<body>
<output id="answer"></output>
<script>
  function Print(value) {
    document.getElementById("answer").append(String(value))
  }
  function PrintLn(value) {
    Print(value)
    Print("\n")
  }
  <%pas2js var n := 40; %>
  <%pas2js Print(n + 2); %>
</script>
</body>
```

Page blocks in one source share declarations and execute in document order.
Keep the blocks in order and execute each once. A plain `begin … end` can
span blocks. Keep a loop, conditional or routine inside one block so that
the browser can resume at each boundary exactly once. Intervening page
JavaScript can update external bindings.

Page code always runs through the type checker, even when server checking
is disabled. Go callbacks are server-only. Browser `external` declarations
refer to the page. A native class uses its JavaScript prototype chain for
`is` checks. An external root is separate from the DWScript `TObject`
hierarchy. Accessing a JavaScript object through a `Variant` preserves
case-sensitive keys. Both `v.add(x)` and `v['add'](x)` bind `this` to `v`.

Use `await` directly on a result-producing async function inside an async
routine, as in `var value := await Fetch();`. A call used as a statement
can start work without waiting. The surrounding script continues to run
while the promise is pending.

Embedded JavaScript in `asm … end` runs with the page's privileges. Use
`@name` for a DWScript binding, including inside the expression part of a
JavaScript template literal. Quoted text stays literal. Inspect the
rendered document before opening it or sending it to a browser.

Use `dwscript run --template --template-release page.html` or
`dwscript.TemplateOptions{Release: true}` for the release profile. This
optimizes code, removes unused routines and shortens private names. It also
omits browser source positions, explicit range, instantiation and loop-step
checks, contracts and unit finalizers. Keep the default profile when relying
on these checks. Release settings leave server execution unchanged.

For the upstream comparisons, see [template filter checks](../../testdata/fixtures/README.md#template-filter-checks).
