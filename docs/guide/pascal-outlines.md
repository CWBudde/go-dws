# Pascal source outlines

[UCodeDOMTests.pas](../../testdata/fixtures/UCodeDOMTests.pas) has three
independent syntax comparisons. The scripts can use unknown names. They
are input to a parser and never run as part of this check.

## Running the checks

Run `just codedom-check` from the repository root. This is the
[fixture CI command](../../.github/workflows/test-fixtures.yaml).
The `TestCodeDOM/Totals` lines report the drivers that actually passed.
They must match the independent inventory in name, order and number.
The targets are 23/23 verbose, 46/46 compact and 870/870 error-free parses.

Use the Go subtest name to reproduce a single outline. The verbose and
compact comparisons print the actual outline on success with `-v`.
On a mismatch they identify the first different line or node.

```bash
go test -count=1 -v -run '^TestCodeDOM$/^Verbose$/^class_decl$' ./internal/testutil/codedom
go test -count=1 -v -run '^TestCodeDOM$/^Compact$/^SimpleClassDecl$/^2$' ./internal/testutil/codedom
go test -count=1 -v -run '^TestCodeDOM$/^ParseWithoutErrors$/^SimpleScripts$/^external[.]pas$' ./internal/testutil/codedom
```

In the last command, success means that the parser produced no messages.
It makes no claim about the tree layout or the behaviour of the program.
Check the `PASS` line for the intended name. Go accepts a filter that
selects no drivers. Run the full command to check coverage.

## Inputs

- **ParsePascal** pairs each of the 23 [DOMParser](../../testdata/fixtures/DOMParser/)
  sources with its sibling `.txt`. The comparison decodes the files, converts
  CRLF to LF and trims characters through U+0020 at the end of the whole
  outline. Spaces at the ends of interior lines matter.
- **Compact** uses the expected strings in all 46 inline `CheckEquals`
  calls, including concatenations and character codes. The case name is
  the test method followed by its one-based assertion number.
- **ParseWithoutErrors** starts with all 874 Pascal files in the 14 upstream
  directories, including the 54 units and scripts under `BuildScripts`.
  It omits only `SimpleScripts/conditionals_ifndef.pas`,
  `SimpleScripts/include_expr.pas`, `BuildScripts/Sections.pas` and
  `BuildScripts/UnfinishedDirective.pas`.

Run `go test -count=1 -run '^TestCodeDOM$/^Inventory$' ./internal/testutil/codedom`
to check the [driver names](../../internal/testutil/codedom/testdata/)
and the Pascal test unit's selection rules. When updating upstream fixtures,
review the names and exclusions as well as the expected text. These checks
are independent of the [interpreter scores](../../testdata/fixtures/TEST_STATUS.md).

## Source text

The [outline reader](../../internal/codedom/source.go) parses the source
without preprocessing. The parser sees one literal in `#9"φ"#$0A`. A second
pass with [raw comments and literal pieces](../../internal/lexer/lexer.go)
keeps the original spelling of all three parts, the punctuation and
escaped names such as `&begin`. Positions use byte offsets after the
initial UTF-8 BOM, with one-based lines and character columns.

`[LF]` marks a line break after a token. `[PL]` marks an intervening blank
line before a token. A final comment ends its own line. A switch such as
`{$ifdef A}` contributes its introducer, argument and closing brace. Both
branches are source text. Includes stay in place, even if a named file
exists. The reader does no unit lookup or semantic analysis.

In [`SimpleScripts/external.pas`](../../testdata/fixtures/SimpleScripts/external.pas)
the `JS_CODEGEN` branch contains an [`asm` block](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/SourceUtils/dwsCodeDOMPascalParser.pas#L445-L449).
CodeDOM keeps the individual tokens up to the next `end` keyword.
An `end` inside a string or comment leaves the block open. No JavaScript
bindings are evaluated and the following Pascal statements still parse.

## Reading an outline

A verbose outline indents each child by three spaces. Compact output writes
the same nodes in the same order with decimal depth prefixes. For example,
`f(1)` gives the following verbose outline.

```text
Main
   Call
      Reference
         Token name <<f>>
      Parameters
         Token (
         Token Integer Literal <<1>>
         Token )
```

A semicolon after this call adds a `StatementList` containing the call
and the separator. `a.b()` has a dotted reference. In `a().b` the field
access follows a completed call. The [outline grammar](https://github.com/EricGrange/DWScript/blob/1dbf8a90329cc3f2638516e89c0668f916c1ddb9/Source/SourceUtils/dwsCodeDOMPascalParser.pas#L356-L406)
groups repeated binary operators of the same precedence from the right.
This is a display convention. Evaluation order follows the language parser.

## Declarations and diagnostics

A script declaration such as `type T = class;` produces a `TypeInline`
node followed by the semicolon. In a unit, `TypeSection` groups successive
declarations and their separators under the interface or implementation.
Class members stay in source order, including empty visibility sections.
In `procedure P; forward;`, the first semicolon belongs to the qualifier
and the second separates the declaration from the next statement.

The [outline parser](../../internal/parser/parser.go) accepts fragments
such as `type T = class(Base)` and `type T = class X: Integer end`.
The last separator can be absent at the end of a fragment or immediately
before the closing `end` of a class. A missing separator between declarations
still produces a message. The compiler and formatter retain their usual rules.

Both layouts start with any lexer and parser messages in source order,
then print the recovered tree. `ErrorsOnly()` returns just the messages.
For example, `a := ;` reports `Syntax Error: Expression expected [line: 1, column: 6]`.
An unresolved call such as `Unknown(Missing)` parses without errors.
Switch arguments are still tokenized. In `{$I 'oops}` the unterminated
string is reported at column 5. A well-formed `{$I 'missing.pas'}` needs
no file on disk.
