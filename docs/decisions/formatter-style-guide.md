# Formatter profiles

`dwscript fmt` defaults to `detailed`. Select a profile with `--style`.
For example, the table shows how each profile formats
`var i:=1;begin PrintLn('ok');end;`. The escapes `\t` and `\n` stand for
a tab and a line feed.

| Profile | Indentation and layout | Output |
| --- | --- | --- |
| `detailed` | Two spaces per level, statement breaks and normalized expression literals | `var i := 1;\nbegin\n  PrintLn("ok");\nend;` |
| `compact` | No indentation, with separators where adjacent tokens could merge | `var i:=1;begin PrintLn("ok");end;` |
| `multiline` | Statement breaks and two spaces per level. Currently shares the detailed layout rules. | `var i := 1;\nbegin\n  PrintLn("ok");\nend;` |
| `upstream` | One tab per level, source spelling and DWScript AutoFormat layout | `var i := 1;\nbegin\n\tPrintLn('ok');\nend;\n` |

## Choosing indentation

An explicit `--indent=N` selects spaces. The CLI accepts 1 through 16 and
validates the width even with `--tabs`. An explicit `--tabs` or `--tabs=false`
selects tabs or spaces in either flag order. Without a width, spaces use three
columns for `upstream` and two for `detailed` and `multiline`. Compact output
has no indentation.

```sh
dwscript fmt --style upstream -d script.dws
dwscript fmt --style upstream --indent 2 -w script.dws
dwscript fmt --style upstream --tabs=false -l -r src/
```

With no paths, the CLI reads standard input and writes to standard output,
including with `-w`. A recursive walk visits `.dws` files. Explicit paths can
also name `.pas` files. A successful `-l` lists changed names and exits 0.
A diff exits 1 on changes and 0 when clean. Neither mode edits files.
If both `-l` and `-d` are present, listing takes precedence. Use `-d` alone
when a changed file should fail a check.

## Upstream layout

The targets are the [AutoFormat suite](../../testdata/fixtures/UAutoFormatTests.pas)
and the [five expected files](../../testdata/fixtures/AutoFormat/).
The [pinned formatter](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/SourceUtils/dwsAutoFormat.pas#L47-L55)
uses a tab per level. Its [column counter](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/SourceUtils/dwsCodeDOM.pas#L876-L913)
measures a tab as three columns. The Go profile uses the desired width of 80
for wrapping decisions throughout. Lists between 81 and 90 columns may wrap
earlier than in upstream contexts with a 90-column tolerance. Count UTF-16
code units, so `π` takes one column and `🌍` takes two.

- Use lowercase keywords, `True`, `False` and the original spelling of
  identifiers, numeric bases, strings and escaped names. Preserve parentheses
  and optional separators, including a missing semicolon before `end`.
- Indent visibility sections inside the type and their members one level
  further. Keep attributes with their declaration and place a routine's
  `begin` on a new line. For a block after `then` or `do`, keep `begin` with
  the keyword. Indent a single statement on the next line.
- Break long calls inside the parentheses, one argument per line. A broken
  routine header keeps the closing parenthesis at parameter depth. Indent
  continuations by one level. Pack long arrays and `uses` lists at commas,
  preserving explicit rows. Align existing breaks before binary operators.
  Long literals, single identifiers, unbroken binary expressions and existing
  rows may exceed 80 columns.
- Keep up to one blank line between statements, and separate sections and
  routine implementations with a blank line. A routine can end with a blank
  line even at EOF, as in `SimpleFuncs`.
- Use the first input line ending (LF or CRLF), defaulting to LF. Preserve
  the UTF-8 BOM, literal contents, comments and inactive source. In a mixed
  file, joining lines can discard the first break. If preserved text supplies
  the first output break, use its ending for generated lines too. Empty input
  stays empty. End formatted code with a newline.

| Input | Upstream output |
| --- | --- |
| `BeGiN MyVar:=true;END;` | `begin\n\tMyVar := True;\nend;\n` |
| Same, with `--indent=2` | `begin\n  MyVar := True;\nend;\n` |
| `var a :=\nb;` | `var a :=\n\tb;\n` |
| `a;\n\n\nb` | `a;\n\nb\n` |
| `procedure P;begin X end;` | `procedure P;\nbegin\n\tX\nend;\n\n` |

See [function_params](../../testdata/fixtures/AutoFormat/function_params.fmt.pas)
for an overlong parameter and call, [unit](../../testdata/fixtures/AutoFormat/unit.fmt.pas)
for section spacing and [try](../../testdata/fixtures/AutoFormat/try.fmt.pas)
for typed exception handlers.

## Source and write checks

Use [`printer.FormatSource(source, printer.UpstreamOptions())`](../../pkg/printer/source.go)
to retain original tokens. The [AST audit](formatter-ast-audit.md) describes the
syntax a tree alone cannot recover. `Printer.Print` on a complete program can
apply upstream layout to generated syntax. AST fragments use ordinary tree-to-source
printing. Tree and JSON output are independent of this profile.

All writes check the token sequence, including comments and disabled code,
and reparse the result. The upstream profile applies the same checks to
previews, lists and diffs. The other profiles also check previews containing
comments or directives. Plain AST previews can contain rewrites that fail
the write checks. The formatter leaves includes in place without reading
their targets and refuses expression macros, even in disabled code.
[Rejected writes](../guide/error-messages.md#formatter-refusals) leave the
original file untouched.

## How compatibility is measured

- [CLI pairs](../../cmd/dwscript/autoformat_test.go) compare preview and
  temporary write copies using the upstream line-ending and trailing-space
  rules. A second write must be byte-identical.
- The [printer tests](../../pkg/printer/upstream_test.go) and [refusal tests](../../cmd/dwscript/cmd/fmt_upstream_test.go)
  cover all 44 inline assertions. One case repeats. The two unfinished block
  comments in `SimpleClass` are rejected to protect the input file.
- The [corpus check](../../internal/interp/autoformat_test.go) verifies the
  13 folders from `SetUp` and the existing [source inventory](../../testdata/fixtures/interpreter-sources.json).
  It uses the fixture decoder and isolated workers. Of 820 trusted inputs, 819
  pass a byte-identical second formatting, compile with matching diagnostics
  and preserve output and runtime failures. Reported line and column changes
  must follow the same token boundaries. The one expected refusal,
  [SimpleScripts/include_expr.pas](../../testdata/fixtures/SimpleScripts/include_expr.pas),
  uses expression includes such as `{$I %LINE%}`. A new refusal fails the test
  by name. These results are separate from v1 fixture scores.
- [Bounded fuzzing](../../CONTRIBUTING.md#bounded-fuzz-tests) checks all four
  profiles. Generated programs are parsed and reformatted without execution.

## Historical proposal

The [earlier design](https://github.com/CWBudde/go-dws/blob/1e942d5193f0f7fbdc00af19e6f5995ed3a54105/docs/decisions/formatter-style-guide.md)
proposed four spaces, a 100-column soft limit and additional editor
integrations. Those defaults were never adopted. Use `--indent=4` to select
four spaces explicitly. The profiles above describe the CLI and Go API.
