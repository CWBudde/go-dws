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
