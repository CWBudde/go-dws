# Pascal source outlines

[UCodeDOMTests.pas](../../testdata/fixtures/UCodeDOMTests.pas) has three
independent syntax comparisons. The scripts can use unknown names. They
are input to a parser and never run as part of this check.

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
