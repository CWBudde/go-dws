package printer

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/token"
)

// Format specifies the output format for the printer.
type Format int

const (
	// FormatDWScript produces valid DWScript source code (default).
	FormatDWScript Format = iota

	// FormatTree produces a hierarchical AST structure visualization.
	FormatTree

	// FormatJSON produces a JSON representation of the AST.
	FormatJSON
)

// String returns the string representation of the format.
func (f Format) String() string {
	switch f {
	case FormatDWScript:
		return "dwscript"
	case FormatTree:
		return "tree"
	case FormatJSON:
		return "json"
	default:
		return "unknown"
	}
}

// Style specifies the formatting style for the printer.
type Style int

const (
	// StyleDetailed uses full indentation and spacing (default).
	StyleDetailed Style = iota

	// StyleCompact minimizes whitespace for single-line output.
	StyleCompact

	// StyleMultiline ensures every statement is on a new line.
	StyleMultiline

	// StyleUpstream selects DWScript AutoFormat conventions for source formatting.
	StyleUpstream
)

// String returns the string representation of the style.
func (s Style) String() string {
	switch s {
	case StyleDetailed:
		return "detailed"
	case StyleCompact:
		return "compact"
	case StyleMultiline:
		return "multiline"
	case StyleUpstream:
		return "upstream"
	default:
		return "unknown"
	}
}

// Options configures the printer behavior.
type Options struct {
	// Format specifies the output format (DWScript, Tree, JSON).
	Format Format

	// Style specifies the DWScript formatting style.
	Style Style

	// IndentWidth specifies the number of spaces per indent level.
	// The default is 2, or 3 for the upstream source profile.
	IndentWidth int

	// UseSpaces specifies whether to use spaces (true) or tabs (false) for indentation.
	// Default is true (spaces).
	UseSpaces bool

	// IncludePositions includes source position information in output (Tree and JSON formats only).
	IncludePositions bool

	// IncludeTypes includes type information in output (Tree and JSON formats only).
	IncludeTypes bool

	// JSONQueries enables in-memory JSON query syntax in FormatSource and PreviewSource.
	JSONQueries bool
}

// DefaultOptions returns the default printer options.
func DefaultOptions() Options {
	return Options{
		Format:           FormatDWScript,
		Style:            StyleDetailed,
		IndentWidth:      2,
		UseSpaces:        true,
		IncludePositions: false,
		IncludeTypes:     false,
	}
}

// Printer formats AST nodes into text output.
type Printer struct {
	buf    bytes.Buffer
	opts   Options
	indent int
}

// New creates a new Printer with the given options.
func New(opts Options) *Printer {
	return &Printer{opts: opts.withDefaults()}
}

func (opts Options) withDefaults() Options {
	if opts.IndentWidth <= 0 {
		opts.IndentWidth = 2
		if opts.Format == FormatDWScript && opts.Style == StyleUpstream {
			opts.IndentWidth = UpstreamOptions().IndentWidth
		}
	}
	return opts
}

// Print formats the given node and returns the output as a string.
// This is a convenience function that creates a printer with default options.
func Print(node ast.Node) string {
	p := New(DefaultOptions())
	return p.Print(node)
}

// Print formats the given node using the printer's configuration. For a
// complete program StyleUpstream lays out the generated syntax if it parses.
// Fragments use ordinary AST printing. To keep original tokens and comments,
// use FormatSource with the full source text.
func (p *Printer) Print(node ast.Node) string {
	p.buf.Reset()
	p.indent = 0

	switch p.opts.Format {
	case FormatDWScript:
		p.printDWScript(node)
		if _, ok := node.(*ast.Program); ok && p.opts.Style == StyleUpstream {
			if formatted, err := FormatSource(p.buf.String(), p.opts); err == nil {
				return formatted
			}
		}
	case FormatTree:
		p.printTree(node)
	case FormatJSON:
		p.printJSON(node)
	default:
		p.printDWScript(node)
	}

	return p.buf.String()
}

// Helper methods for building output
// ============================================================================

// write keeps DWScript tokens separate even where compact mode omits a
// newline or where two unary operators are printed without a call to space.
// Write compound operators and encoded literals in one call.
func (p *Printer) write(s string) {
	if p.opts.Format == FormatDWScript && needsTokenSeparator(p.buf.Bytes(), s) {
		p.buf.WriteByte(' ')
	}
	p.buf.WriteString(s)
}

func needsTokenSeparator(buf []byte, next string) bool {
	if len(buf) == 0 || next == "" {
		return false
	}
	left, _ := utf8.DecodeLastRune(buf)
	right, _ := utf8.DecodeRuneInString(next)
	if isWordOrLiteralRune(left) && (isWordOrLiteralRune(right) || right == '&') {
		return true
	}
	// An ampersand immediately before an identifier escapes its name.
	if left == '&' && (right == '_' || unicode.IsLetter(right)) {
		return true
	}

	// These pairs start compound tokens or comments in the lexer.
	switch string([]byte{buf[len(buf)-1], next[0]}) {
	case "++", "--", "**", "//", "/*", "(*", "..", "??", "?.", "&&", "||",
		":=", "+=", "-=", "*=", "/=", "%=", "^=", "@=", "~=", "==", "=>",
		"<>", "<=", "<<", ">=", ">>", "!=":
		return true
	}
	return false
}

// Quoted runs and character codes concatenate when immediately adjacent.
func isWordOrLiteralRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune("_'\"#$%", r)
}

// writeIndent writes the current indentation.
func (p *Printer) writeIndent() {
	if p.opts.Style == StyleCompact {
		return // No indentation in compact mode
	}

	indentStr := p.getIndentString()
	p.buf.WriteString(indentStr)
}

// getIndentString returns the string for the current indent level.
func (p *Printer) getIndentString() string {
	return p.opts.indentation(p.indent)
}

func (opts Options) indentation(depth int) string {
	if opts.Style == StyleCompact {
		return ""
	}
	if opts.UseSpaces {
		return strings.Repeat(" ", depth*opts.IndentWidth)
	}
	return strings.Repeat("\t", depth)
}

// newline writes a newline (unless in compact mode).
func (p *Printer) newline() {
	if p.opts.Style != StyleCompact {
		p.buf.WriteByte('\n')
	}
}

// space writes a space (unless in compact mode).
func (p *Printer) space() {
	if p.opts.Style == StyleCompact {
		return
	}
	p.buf.WriteByte(' ')
}

// requiredSpace writes a space that is syntactically necessary, even in compact mode.
// Use this for spaces between keywords and identifiers, or other mandatory spaces.
func (p *Printer) requiredSpace() {
	p.buf.WriteByte(' ')
}

// incIndent increases the indentation level.
func (p *Printer) incIndent() {
	p.indent++
}

// decIndent decreases the indentation level.
func (p *Printer) decIndent() {
	if p.indent > 0 {
		p.indent--
	}
}

// DWScript Format Printer
// ============================================================================

// Double embedded quotes and put character codes between quoted runs. Keep
// empty runs so a lone code stays a string and cannot absorb following digits.
var stringLiteralEscapes = strings.NewReplacer(
	`"`, `""`,
	"\x00", `"#0"`,
	"\r", `"#13"`,
	"\n", `"#10"`,
)

func (p *Printer) printStringLiteral(value string) {
	p.write(`"` + stringLiteralEscapes.Replace(value) + `"`)
}

// Directive strings conventionally use single quotes. Avoid a triple
// apostrophe opener and use the same character codes as expression literals.
func (p *Printer) printDirectiveString(value string) {
	if strings.HasPrefix(value, "'") || strings.ContainsAny(value, "\x00\r\n") {
		p.printStringLiteral(value)
		return
	}
	p.write("'" + strings.ReplaceAll(value, "'", "''") + "'")
}

// The lexer removes the leading '&' from an escaped identifier's literal,
// but includes it in the source span. Contextual keywords can occur both
// escaped and unescaped.
func (p *Printer) printIdentifier(name string, tok token.Token) {
	if tok.Type == token.IDENT && tok.End().Offset-tok.Pos.Offset == len(tok.Literal)+1 {
		p.write("&" + name)
	} else {
		p.write(name)
	}
}

// printDWScript prints the node in DWScript source format.
// Uses a single type switch for O(1) dispatch, with helper methods for code organization.
//
//nolint:gocyclo // Type switch with many cases is intentional for O(1) dispatch
func (p *Printer) printDWScript(node ast.Node) {
	if node == nil {
		return
	}

	switch n := node.(type) {
	// Program
	case *ast.Program:
		p.printProgram(n)

	// Literals
	case *ast.IntegerLiteral:
		p.write(n.Token.Literal)
	case *ast.FloatLiteral:
		p.write(n.Token.Literal)
	case *ast.StringLiteral:
		p.printStringLiteral(n.Value)
	case *ast.BooleanLiteral:
		p.write(n.Token.Literal)
	case *ast.CharLiteral:
		p.write(n.Token.Literal)
	case *ast.NilLiteral:
		p.write("nil")

	// Basic expressions
	case *ast.Identifier:
		p.printIdentifier(n.Value, n.Token)
		p.printTypeArguments(n.TypeArgs)
	case *ast.BinaryExpression:
		p.printBinaryExpression(n)
	case *ast.UnaryExpression:
		p.printUnaryExpression(n)
	case *ast.GroupedExpression:
		p.write("(")
		p.printDWScript(n.Expression)
		p.write(")")
	case *ast.RangeExpression:
		p.printRangeExpression(n)

	// Statements
	case *ast.ExpressionStatement:
		p.printDWScript(n.Expression)
	case *ast.BlockStatement:
		p.printBlockStatement(n)
	case *ast.VarDeclStatement:
		p.printVarDeclStatement(n)
	case *ast.AssignmentStatement:
		p.printAssignmentStatement(n)
	case *ast.ConstDecl:
		p.printConstDecl(n)
	case *ast.ReturnStatement:
		p.printReturnStatement(n)

	// Control flow
	case *ast.IfStatement:
		p.printIfStatement(n)
	case *ast.IfExpression:
		p.printIfExpression(n)
	case *ast.JSONQueryExpression:
		p.printJSONQuery(n)
	case *ast.JSONOrderNode:
		p.printDWScript(n.Field)
		if n.Direction.Literal != "" {
			p.requiredSpace()
			p.write(n.Direction.Literal)
		}
	case *ast.WhileStatement:
		p.printWhileStatement(n)
	case *ast.RepeatStatement:
		p.printRepeatStatement(n)
	case *ast.ForStatement:
		p.printForStatement(n)
	case *ast.ForInStatement:
		p.printForInStatement(n)
	case *ast.CaseStatement:
		p.printCaseStatement(n)
	case *ast.BreakStatement:
		p.write("break")
	case *ast.ContinueStatement:
		p.write("continue")
	case *ast.ExitStatement:
		p.printExitStatement(n)

	// Exception handling
	case *ast.TryStatement:
		p.printTryStatement(n)
	case *ast.RaiseStatement:
		p.printRaiseStatement(n)

	// Declarations
	case *ast.FunctionDecl:
		p.printFunctionDecl(n)
	case *ast.ClassDecl:
		p.printClassDecl(n)
	case *ast.RecordDecl:
		p.printRecordDecl(n)
	case *ast.EnumDecl:
		p.printEnumDecl(n)
	case *ast.ArrayDecl:
		p.printArrayDecl(n)
	case *ast.SetDecl:
		p.printSetDecl(n)
	case *ast.InterfaceDecl:
		p.printInterfaceDecl(n)
	case *ast.TypeDeclaration:
		p.printTypeDeclaration(n)
	case *ast.UnitDeclaration:
		p.printUnitDeclaration(n)
	case *ast.HelperDecl:
		p.printHelperDecl(n)
	case *ast.OperatorDecl:
		p.printOperatorDecl(n)
	case *ast.RecordPropertyDecl:
		p.printRecordPropertyDecl(n)
	case *ast.RecordTypeNode:
		p.printRecordBody(&ast.RecordDecl{Fields: n.Fields, Methods: n.Methods, Properties: n.Properties, Constants: n.Constants, ClassVars: n.ClassVars, VisibilitySections: n.VisibilitySections})

	// Collection expressions
	case *ast.ArrayLiteralExpression:
		p.printArrayLiteral(n)
	case *ast.IndexExpression:
		p.printIndexExpression(n)
	case *ast.NewArrayExpression:
		p.printNewArrayExpression(n)
	case *ast.SetLiteral:
		p.printSetLiteral(n)
	case *ast.EnumLiteral:
		p.printEnumLiteral(n)

	// Object-oriented expressions
	case *ast.NewExpression:
		p.printNewExpression(n)
	case *ast.MemberAccessExpression:
		p.printMemberAccessExpression(n)
	case *ast.MethodCallExpression:
		p.printMethodCallExpression(n)
	case *ast.CallExpression:
		p.printCallExpression(n)
	case *ast.InheritedExpression:
		p.printInheritedExpression(n)

	// Type expressions
	case *ast.IsExpression:
		p.printIsExpression(n)
	case *ast.AsExpression:
		p.printAsExpression(n)
	case *ast.ImplementsExpression:
		p.printImplementsExpression(n)

	// Other expressions
	case *ast.AnonymousRecordExpression:
		p.printAnonymousRecord(n)
	case *ast.RecordLiteralExpression:
		p.printRecordLiteral(n)
	case *ast.LambdaExpression:
		p.printLambdaExpression(n)
	case *ast.AddressOfExpression:
		p.printAddressOfExpression(n)
	case *ast.OldExpression:
		p.printOldExpression(n)

	// Type annotations
	case *ast.TypeAnnotation:
		p.printTypeAnnotation(n)
	case *ast.ArrayTypeAnnotation:
		p.printArrayTypeAnnotation(n)
	case *ast.ArrayTypeNode:
		p.printArrayTypeNode(n)
	case *ast.SetTypeNode:
		p.printSetTypeNode(n)
	case *ast.ClassOfTypeNode:
		p.printClassOfTypeNode(n)
	case *ast.FunctionPointerTypeNode:
		p.printFunctionPointerTypeNode(n)

	default:
		// Fallback: use the node's String() method
		p.write(fmt.Sprintf("%v", node))
	}
}

// printExitStatement prints an exit statement with optional return value.
func (p *Printer) printExitStatement(n *ast.ExitStatement) {
	p.write("exit")
	if n.ReturnValue != nil {
		p.requiredSpace()
		p.printDWScript(n.ReturnValue)
	}
}

// printInheritedExpression prints an inherited expression.
func (p *Printer) printInheritedExpression(n *ast.InheritedExpression) {
	p.write("inherited")
	if n.Method != nil {
		p.space()
		p.printDWScript(n.Method)
	}
	if n.IsCall || len(n.Arguments) > 0 {
		p.write("(")
		for i, arg := range n.Arguments {
			if i > 0 {
				p.write(", ")
			}
			p.printDWScript(arg)
		}
		p.write(")")
	}
}

// printAddressOfExpression prints an address-of expression.
func (p *Printer) printAddressOfExpression(n *ast.AddressOfExpression) {
	p.write("@")
	p.printDWScript(n.Operator)
}

// printProgram prints a Program node.
func (p *Printer) printProgram(prog *ast.Program) {
	for i, stmt := range prog.Statements {
		p.printDWScript(stmt)
		if i < len(prog.Statements)-1 || needsTerminator(stmt) {
			p.write(";")
		}
		if i < len(prog.Statements)-1 {
			p.newline()
		}
	}
}

// Even at EOF, declarations need their terminator and a trailing empty
// loop body or branch needs its semicolon to stand in for the statement.
func needsTerminator(stmt ast.Statement) bool {
	switch n := stmt.(type) {
	case *ast.EmptyStatement:
		return n.Token.Type == token.SEMICOLON
	case *ast.ForStatement:
		return needsTerminator(n.Body)
	case *ast.ForInStatement:
		return needsTerminator(n.Body)
	case *ast.WhileStatement:
		return needsTerminator(n.Body)
	case *ast.IfStatement:
		if n.Alternative != nil {
			return needsTerminator(n.Alternative)
		}
		return needsTerminator(n.Consequence)
	case *ast.VarDeclStatement, *ast.FunctionDecl, *ast.OperatorDecl,
		*ast.TypeDeclaration, *ast.ClassDecl, *ast.RecordDecl, *ast.InterfaceDecl,
		*ast.ArrayDecl, *ast.SetDecl, *ast.EnumDecl, *ast.HelperDecl:
		return true
	default:
		return false
	}
}

// Tree Format Printer
// ============================================================================

// printTree prints the node in tree structure format.
func (p *Printer) printTree(node ast.Node) {
	p.printTreeNode(node, "")
}

// printTreeNode recursively prints a node in tree format.
func (p *Printer) printTreeNode(node ast.Node, prefix string) {
	if node == nil {
		return
	}

	// Print node type and key information
	p.write(prefix)
	p.printTreeNodeInfo(node)
	p.newline()

	// Print children with increased indentation
	childPrefix := prefix + "  "

	switch n := node.(type) {
	case *ast.Program:
		for _, stmt := range n.Statements {
			p.printTreeNode(stmt, childPrefix)
		}
	case *ast.BinaryExpression:
		p.write(childPrefix + "Left:\n")
		p.printTreeNode(n.Left, childPrefix+"  ")
		p.write(childPrefix + "Right:\n")
		p.printTreeNode(n.Right, childPrefix+"  ")
	case *ast.UnaryExpression:
		p.printTreeNode(n.Right, childPrefix)
	case *ast.BlockStatement:
		for _, stmt := range n.Statements {
			p.printTreeNode(stmt, childPrefix)
		}
	case *ast.IfStatement:
		p.write(childPrefix + "Condition:\n")
		p.printTreeNode(n.Condition, childPrefix+"  ")
		p.write(childPrefix + "Consequence:\n")
		p.printTreeNode(n.Consequence, childPrefix+"  ")
		if n.Alternative != nil {
			p.write(childPrefix + "Alternative:\n")
			p.printTreeNode(n.Alternative, childPrefix+"  ")
		}
	case *ast.FunctionDecl:
		if n.Body != nil {
			p.write(childPrefix + "Body:\n")
			p.printTreeNode(n.Body, childPrefix+"  ")
		}
	case *ast.ClassDecl:
		for _, field := range n.Fields {
			p.printTreeNode(field, childPrefix)
		}
		for _, method := range n.Methods {
			p.printTreeNode(method, childPrefix)
		}
		// Add more cases as needed
	}
}

// printTreeNodeInfo prints basic information about a node for tree format.
//
//nolint:funlen
func (p *Printer) printTreeNodeInfo(node ast.Node) {
	// Get the type name without the package prefix
	typeName := fmt.Sprintf("%T", node)
	// Remove "*ast." prefix
	if len(typeName) > 5 && typeName[:5] == "*ast." {
		typeName = typeName[5:]
	}

	switch n := node.(type) {
	case *ast.Program:
		p.write(fmt.Sprintf("Program (%d statements)", len(n.Statements)))
	case *ast.Identifier:
		p.write(fmt.Sprintf("Identifier: %s", n.Value))
	case *ast.IntegerLiteral:
		p.write(fmt.Sprintf("IntegerLiteral: %d", n.Value))
	case *ast.FloatLiteral:
		p.write(fmt.Sprintf("FloatLiteral: %g", n.Value))
	case *ast.StringLiteral:
		p.write(fmt.Sprintf("StringLiteral: %q", n.Value))
	case *ast.BooleanLiteral:
		p.write(fmt.Sprintf("BooleanLiteral: %v", n.Value))
	case *ast.BinaryExpression:
		p.write(fmt.Sprintf("BinaryExpression (%s)", n.Operator))
	case *ast.UnaryExpression:
		p.write(fmt.Sprintf("UnaryExpression (%s)", n.Operator))
	case *ast.FunctionDecl:
		p.write(fmt.Sprintf("FunctionDecl: %s", n.Name.Value))
	case *ast.ClassDecl:
		p.write(fmt.Sprintf("ClassDecl: %s", n.Name.Value))
	case *ast.FieldDecl:
		p.write(fmt.Sprintf("FieldDecl: %s", n.Name.Value))
	default:
		p.write(typeName)
	}

	// Optionally include position information
	if p.opts.IncludePositions {
		pos := node.Pos()
		if pos.Line > 0 {
			p.write(fmt.Sprintf(" [%d:%d]", pos.Line, pos.Column))
		}
	}
}

// JSON Format Printer
// ============================================================================

// printJSON prints the node in JSON format.
func (p *Printer) printJSON(node ast.Node) {
	data := p.nodeToMap(node)
	var output []byte
	var err error

	if p.opts.Style == StyleCompact {
		output, err = json.Marshal(data)
	} else {
		output, err = json.MarshalIndent(data, "", strings.Repeat(" ", p.opts.IndentWidth))
	}

	if err != nil {
		p.write(fmt.Sprintf(`{"error": "failed to marshal JSON: %v"}`, err))
		return
	}

	p.write(string(output))
}

// nodeToMap converts an AST node to a map for JSON serialization.
func (p *Printer) nodeToMap(node ast.Node) map[string]interface{} {
	if node == nil {
		return nil
	}

	result := make(map[string]interface{})

	// Add type information
	result["type"] = fmt.Sprintf("%T", node)[5:] // Remove "*ast." prefix

	// Add position if requested
	if p.opts.IncludePositions {
		pos := node.Pos()
		if pos.Line > 0 {
			result["position"] = map[string]interface{}{
				"line":   pos.Line,
				"column": pos.Column,
			}
		}
	}

	// Add node-specific fields
	switch n := node.(type) {
	case *ast.Identifier:
		result["value"] = n.Value
	case *ast.IntegerLiteral:
		result["value"] = n.Value
	case *ast.FloatLiteral:
		result["value"] = n.Value
	case *ast.StringLiteral:
		result["value"] = n.Value
	case *ast.BooleanLiteral:
		result["value"] = n.Value
	case *ast.BinaryExpression:
		result["operator"] = n.Operator
		result["left"] = p.nodeToMap(n.Left)
		result["right"] = p.nodeToMap(n.Right)
	case *ast.UnaryExpression:
		result["operator"] = n.Operator
		result["operand"] = p.nodeToMap(n.Right)
	case *ast.Program:
		stmts := make([]interface{}, len(n.Statements))
		for i, stmt := range n.Statements {
			stmts[i] = p.nodeToMap(stmt)
		}
		result["statements"] = stmts
	case *ast.ExpressionStatement:
		if n.Expression != nil {
			result["expression"] = p.nodeToMap(n.Expression)
		}
		// Add more cases as needed
	}

	return result
}
