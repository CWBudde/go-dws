# Comment Preservation in go-dws

This document describes the comment preservation feature implemented in go-dws as part of task 25.1.3.

## Overview

The lexer can retain comments. Tools building ASTs by hand can use a comment map. The source formatter uses the physical gaps between tokens.

## Architecture

### Comment Storage

Comments are stored using a multi-layered architecture:

1. **Comment** - Represents a single comment with:
   - `Text`: The comment text including delimiters
   - `Pos`: Position in source code
   - `Style`: Type of comment (line, curly block, paren block)

2. **CommentGroup** - Groups consecutive comments together
   - Useful for multi-line comment blocks
   - Provides combined text representation

3. **NodeComments** - Stores leading and trailing comments for a node
   - `Leading`: Comments before the node
   - `Trailing`: Comments after the node (on same line)

4. **CommentMap** - Maps AST nodes to their comments
   - Stored in `Program.Comments`
   - Non-intrusive design - doesn't modify existing AST nodes

### Comment Styles

DWScript supports four comment styles:

1. **Line comments**: `// comment text`
2. **Curly brace block comments**: `{ comment text }`
3. **Parenthesis block comments**: `(* comment text *)`
4. **C-style block comments**: `/* comment text */`

All styles are preserved with their original delimiters.

## Usage

### Enabling Comment Preservation in Lexer

```go
import "github.com/cwbudde/go-dws/internal/lexer"

l := lexer.New(source)
l.SetPreserveComments(true)  // Enable comment preservation

for {
    tok := l.NextToken()
    if tok.Type == token.EOF {
        break
    }
    if tok.Type == token.COMMENT {
        // Process comment
        fmt.Println("Comment:", tok.Literal)
    }
}
```

### Using CommentMap in AST

```go
import "github.com/cwbudde/go-dws/pkg/ast"

// Create a comment map
comments := ast.NewCommentMap()

// Add leading comment to a node
node := &ast.Identifier{Value: "myVar"}
comment := &ast.Comment{
    Text:  "// This is my variable",
    Pos:   token.Position{Line: 1, Column: 1},
    Style: ast.CommentStyleLine,
}
comments.AddLeadingComment(node, comment)

// Retrieve comments for a node
nodeComments := comments.GetComments(node)
if nodeComments != nil && nodeComments.Leading != nil {
    fmt.Println("Leading comments:", nodeComments.Leading.Text())
}
```

## Source formatting

The parser skips comments. It leaves `Program.Comments` for tools that
choose to populate it. [Source formatting](../../pkg/printer/source.go)
also scans with `lexer.WithRawComments()` to retain physical positions and
the text hidden by compiler directives. Includes stay in place without
a resolver. A position-dependent expression include stops formatting.

The upstream profile [attaches each comment](../../pkg/printer/upstream_trivia.go)
to its original pair of neighbouring tokens. A break goes after trailing
comments and before the next standalone comment. A line comment always
ends before the next token. Comments inside expressions, before a closing
`end` and at the end of the file retain their delimiters and contents.

A directive gap keeps the original text, including nested inactive branches.
For an inline conditional the formatter can insert spaces between the outer
switches and the disabled body, as in `{$ifdef A} b; {$endif}`. See the
[AST audit](../decisions/formatter-ast-audit.md) for the token checks that
protect the result.

## Design Rationale

### Why CommentMap Instead of Node Fields?

The CommentMap approach was chosen over adding comment fields to every AST node for several reasons:

1. **Non-intrusive**: Doesn't require modifying hundreds of existing AST node types
2. **Optional**: Comments can be enabled/disabled without changing AST structure
3. **Backward compatible**: Existing code using the AST continues to work
4. **Memory efficient**: Only nodes with comments consume extra memory
5. **Flexible**: Easy to add/remove/modify comments without restructuring AST

### Why Preserve Comment Delimiters?

Comments are stored with their original delimiters (`//`, `{`, `(*`, `/*`) because:

1. **Fidelity**: Preserves original source code style
2. **Style preferences**: Different projects may prefer different comment styles
3. **Semantic meaning**: In some cases, comment style may indicate intent
4. **Round-trip accuracy**: Can reconstruct exact original source

## Testing

Comprehensive tests are provided:

- **Lexer tests** (`internal/lexer/comment_test.go`):
  - Comment preservation on/off
  - All comment styles
  - Multi-line comments
  - Position tracking
  - Unterminated comments

- **AST tests** (`pkg/ast/comment_test.go`):
  - Comment structures
  - CommentGroup operations
  - CommentMap operations
  - Helper functions

Run tests with:
```bash
go test ./internal/lexer -run TestComment
go test ./pkg/ast -run TestComment
go test ./pkg/printer ./cmd/dwscript/cmd -run 'TestUpstream(Comments|Refusals)'
```

## Examples

### Example 1: Line Comments

```dwscript
// This is a line comment
var x := 42;  // trailing comment
```

Preserved as:
- Comment 1: `"// This is a line comment"` at line 1
- Comment 2: `"// trailing comment"` at line 2

### Example 2: Block Comments

```dwscript
{
  Multi-line block comment
  with multiple lines
}
var y := "hello";
```

Preserved as:
- Comment 1: Full block including delimiters and newlines

### Example 3: Mixed Comments

```dwscript
(* Header comment *)
// Function documentation
function Add(a, b: Integer): Integer;
begin
  Result := a + b; { inline comment }
end;
```

The three comments keep their original delimiters and neighbouring tokens.

## See Also

- [Progress log](../history/progress-log-2026-07.md) and `docs/history/` - implementation history
- [formatter-style-guide.md](../decisions/formatter-style-guide.md) - Formatting profiles
- [Token types](../../pkg/token/token.go) - COMMENT token definition
- [AST comment structures](../../pkg/ast/comment.go) - Comment data types
