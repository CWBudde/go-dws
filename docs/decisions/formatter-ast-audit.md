# Source positions for the formatter

This Phase 13 audit replaces the [early design inventory](https://github.com/CWBudde/go-dws/blob/1e942d5193f0f7fbdc00af19e6f5995ed3a54105/docs/decisions/formatter-ast-audit.md).
The [node contract](../../pkg/ast/ast.go) now includes `Pos()` and `End()`.
A position can be a diagnostic anchor inside a larger construct. A token's
[physical end](../../pkg/token/token.go) is exclusive. Its byte offset
excludes the initial UTF-8 BOM. Decoded text and display columns cannot
be used to slice the source.

## Observations from the parser

| Construct | Available data | What still requires source tokens |
| --- | --- | --- |
| Program | Statements and end position | The parser consumes a program header, empty separators and a final dot. A unit need not have an explicit `end.` in the input. |
| Class and record | Declaration name, sections, fields and routines, class completion position | In `class.pas`, the class starts at `class`, after `type TTest =`. Member slices are grouped by kind. A field span can end at its name. |
| Function | Name, header and body positions, parameters | `class` can precede the routine token. Parameter spans for `a,b:Integer` overlap because they share a type. Empty parentheses and separator spelling matter. |
| Block | Explicit `begin` and end position, statement spans | Some blocks are synthetic. Optional separators before `end`, `until` and `else` belong to the written source. |
| Expressions and labels | Group nodes, case branch tokens and expression ends | Assignments and binary expressions can start at the operator. Adjacent quoted text and character codes can form one decoded token. |
| Comments and preprocessor | [Raw comments](../../internal/lexer/raw_comments_test.go) and ordinary active tokens | The parser sees only the active branch. A node comment map alone cannot recover directives, disabled code or their exact order. |

## Formatting contract

[Source formatting](../../pkg/printer/source.go) parses with no include
resolver and retains the original byte ranges. The [upstream layout](../../pkg/printer/upstream.go)
pairs delimiters in the active stream, uses the tree to distinguish
declaration headers and blocks, and emits the source spelling of each
token except for keyword case. This keeps runs such as `#9"abc"#10`,
escaped identifiers, optional semicolons and original parentheses.

The [token check](../../pkg/printer/source_tokens.go) compares counts,
kinds and values in order, including comments and disabled code. The result
must also parse. The [syntax tests](../../cmd/dwscript/cmd/fmt_upstream_test.go)
exercise both preview and write, with a second checked write. Only temporary
copies are changed. See [formatter refusals](../guide/error-messages.md#formatter-refusals)
for the file replacement policy.
