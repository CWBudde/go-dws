// Package ast defines the Abstract Syntax Tree node types for DWScript.
package ast

import (
	"bytes"
	"strings"

	"github.com/cwbudde/go-dws/pkg/token"
)

// Node is the base interface for all AST nodes.
// Every node in the AST must be able to provide its token literal,
// position information, and a string representation for debugging.
type Node interface {
	// TokenLiteral returns the literal value of the token this node is associated with.
	TokenLiteral() string

	// String returns a string representation of the node for debugging and testing.
	String() string

	// Pos returns the start position of the node in the source code for error reporting.
	Pos() token.Position

	// End returns the end position of the node in the source code for error reporting.
	// This enables precise error underlining and source range tracking.
	End() token.Position
}

// Expression represents any node that produces a value.
// All expression nodes must implement this interface.
type Expression interface {
	Node
	expressionNode()
}

// Statement represents a node that performs an action but doesn't produce a value.
// All statement nodes must implement this interface.
type Statement interface {
	Node
	statementNode()
}

// Program is the root node of the AST.
// It contains a slice of statements that make up the entire program.
type Program struct {
	Comments   CommentMap
	Statements []Statement
	EndPos     token.Position
}

func (p *Program) TokenLiteral() string {
	if len(p.Statements) > 0 {
		return p.Statements[0].TokenLiteral()
	}
	return ""
}

func (p *Program) String() string {
	var out bytes.Buffer

	for _, stmt := range p.Statements {
		out.WriteString(stmt.String())
	}

	return out.String()
}

func (p *Program) Pos() token.Position {
	if len(p.Statements) > 0 {
		return p.Statements[0].Pos()
	}
	return token.Position{Line: 1, Column: 1, Offset: 0}
}

func (p *Program) End() token.Position {
	if p.EndPos.Line != 0 {
		return p.EndPos
	}
	if len(p.Statements) > 0 {
		return p.Statements[len(p.Statements)-1].End()
	}
	return token.Position{Line: 1, Column: 1, Offset: 0}
}

// Identifier represents an identifier (variable name, function name, etc.)
//
// TypeArgs is set only where an identifier position may carry a generic
// instantiation that has no TypeAnnotation to hold it — currently a class
// declaration's parent/interface list, e.g. `class (ITest<Integer>)`. Value
// stays the base name until the monomorphizer replaces it with the mangled
// specialization name and clears TypeArgs.
type Identifier struct {
	// QualifierPos starts a qualified name when Token anchors diagnostics at
	// the last component, as in new TOuter.TInner(). Nil when Token starts the name.
	QualifierPos *token.Position
	// Attributes holds the constructor expressions preceding a type or class member, in source order.
	Attributes []Expression
	Value      string
	TypeArgs   []TypeExpression
	BaseNode
	// NextTokenPos is the parser's lookahead anchor for symbol-directed punctuation.
	// At EOF it points to the last real token. Programmatically built nodes may omit it.
	NextTokenPos token.Position
}

func (i *Identifier) expressionNode() {}
func (i *Identifier) String() string  { return i.Value }

// Pos returns the start of the entire identifier, including any qualifier.
func (i *Identifier) Pos() token.Position {
	if i.QualifierPos != nil {
		return *i.QualifierPos
	}
	return i.Token.Pos
}

// End prefers the parsed span or physical token end. For synthesized names,
// measure the final component at its token when available, otherwise the
// entire Value at the start of the identifier.
func (i *Identifier) End() token.Position {
	if i.EndPos.IsValid() || i.Token.EndPos.IsValid() {
		return i.BaseNode.End()
	}
	if i.QualifierPos != nil && i.Token.Literal != "" {
		return i.Token.End()
	}
	return token.NewToken(token.IDENT, i.Value, i.Pos()).End()
}

// IntegerLiteral represents an integer literal value.
type IntegerLiteral struct {
	BaseNode
	Value int64
}

func (il *IntegerLiteral) expressionNode() {}
func (il *IntegerLiteral) String() string  { return il.Token.Literal }

// FloatLiteral represents a floating-point literal value.
type FloatLiteral struct {
	BaseNode
	Value float64
}

func (fl *FloatLiteral) expressionNode() {}
func (fl *FloatLiteral) String() string  { return fl.Token.Literal }

// StringLiteral represents a string literal value.
type StringLiteral struct {
	Value string
	BaseNode
}

func (sl *StringLiteral) expressionNode() {}
func (sl *StringLiteral) String() string  { return "\"" + sl.Value + "\"" }

// BooleanLiteral represents a boolean literal value (true or false).
type BooleanLiteral struct {
	BaseNode
	Value bool
}

func (bl *BooleanLiteral) expressionNode() {}
func (bl *BooleanLiteral) String() string  { return bl.Token.Literal }

// CharLiteral represents a character literal value.
// Supports three forms: 'H' (single char string), #13 (decimal), #$41 (hex).
type CharLiteral struct {
	BaseNode
	Value rune
}

func (cl *CharLiteral) expressionNode() {}
func (cl *CharLiteral) String() string  { return cl.Token.Literal }

// BinaryExpression represents a binary operation (e.g., a + b, x < y).
type BinaryExpression struct {
	Left     Expression
	Right    Expression
	Operator string
	BaseNode
}

func (be *BinaryExpression) expressionNode() {}

// End returns the end position, preferring Right's end if EndPos not set.
func (be *BinaryExpression) End() token.Position {
	if be.EndPos.Line != 0 {
		return be.EndPos
	}
	if be.Right != nil {
		return be.Right.End()
	}
	return be.Token.Pos
}

func (be *BinaryExpression) String() string {
	var out bytes.Buffer

	out.WriteString("(")
	out.WriteString(be.Left.String())
	out.WriteString(" " + be.Operator + " ")
	out.WriteString(be.Right.String())
	out.WriteString(")")

	return out.String()
}

// UnaryExpression represents a unary operation (e.g., -x, not b).
type UnaryExpression struct {
	Right    Expression
	Operator string
	BaseNode
}

func (ue *UnaryExpression) expressionNode() {}

// End returns the end position, preferring Right's end if EndPos not set.
func (ue *UnaryExpression) End() token.Position {
	if ue.EndPos.Line != 0 {
		return ue.EndPos
	}
	if ue.Right != nil {
		return ue.Right.End()
	}
	return ue.Token.Pos
}

func (ue *UnaryExpression) String() string {
	var out bytes.Buffer

	out.WriteString("(")
	out.WriteString(ue.Operator)

	// Add space after operator if it's a word (like "not")
	if len(ue.Operator) > 0 && (ue.Operator[0] >= 'a' && ue.Operator[0] <= 'z' || ue.Operator[0] >= 'A' && ue.Operator[0] <= 'Z') {
		out.WriteString(" ")
	}

	out.WriteString(ue.Right.String())
	out.WriteString(")")

	return out.String()
}

// InvalidExpression is a recoverable placeholder used when parsing encounters a
// malformed subexpression but keeps enough structure to continue parsing.
type InvalidExpression struct {
	// DeferredAssignment requires an expression stop only if the assignment
	// reads its value. A rejected read-only property never reaches it.
	DeferredAssignment bool
	// MemberReceiver retains a completed member before a dangling dot.
	// Only statement recovery may resolve it. It is not an executable child.
	MemberReceiver *MemberAccessExpression `ast:"skip"`
	Reason         string
	BaseNode
}

func (ie *InvalidExpression) expressionNode() {}

func (ie *InvalidExpression) String() string {
	if ie.Reason != "" {
		return "<invalid:" + ie.Reason + ">"
	}
	return "<invalid>"
}

// GroupedExpression represents an expression wrapped in parentheses.
type GroupedExpression struct {
	Expression Expression
	BaseNode
	// NextTokenPos anchors a callback invoked after the complete group.
	NextTokenPos token.Position
}

func (ge *GroupedExpression) expressionNode() {}

// End returns the end position after the closing parenthesis.
func (ge *GroupedExpression) End() token.Position {
	if ge.EndPos.Line != 0 {
		return ge.EndPos
	}
	// End position is after the closing parenthesis
	if ge.Expression != nil {
		pos := ge.Expression.End()
		pos.Column++ // For the ')'
		pos.Offset++
		return pos
	}
	return ge.Token.Pos
}

func (ge *GroupedExpression) String() string {
	var out bytes.Buffer

	out.WriteString("(")
	out.WriteString(ge.Expression.String())
	out.WriteString(")")

	return out.String()
}

// RangeExpression represents a range expression (e.g., A..C in set literals).
// Used primarily in set literals to specify a range of enum values.
// Example: [A..C] or [one..five]
type RangeExpression struct {
	// AfterBoundPos is the next token after an array constructor's upper bound.
	AfterBoundPos token.Position
	Start         Expression
	RangeEnd      Expression
	BaseNode
}

func (re *RangeExpression) expressionNode() {}

// End returns the end position, preferring RangeEnd's end if EndPos not set.
func (re *RangeExpression) End() token.Position {
	if re.EndPos.Line != 0 {
		return re.EndPos
	}
	if re.RangeEnd != nil {
		return re.RangeEnd.End()
	}
	return re.Token.Pos
}

func (re *RangeExpression) String() string {
	var out bytes.Buffer

	out.WriteString(re.Start.String())
	out.WriteString("..")
	out.WriteString(re.RangeEnd.String())

	return out.String()
}

// ExpressionStatement represents a statement that consists of a single expression.
// This is used when an expression appears in a statement context.
type ExpressionStatement struct {
	Expression Expression
	BaseNode
}

func (es *ExpressionStatement) statementNode() {}

// End returns the end position, preferring Expression's end if EndPos not set.
func (es *ExpressionStatement) End() token.Position {
	if es.EndPos.Line != 0 {
		return es.EndPos
	}
	if es.Expression != nil {
		return es.Expression.End()
	}
	return es.Token.Pos
}

func (es *ExpressionStatement) String() string {
	if es.Expression != nil {
		return es.Expression.String()
	}
	return ""
}

// EmptyStatement represents an explicit empty statement (a lone semicolon)
// or the source position of a generic declaration or use after specialization.
type EmptyStatement struct {
	// GenericCheck carries type checks and lexical bindings for the analyzer
	// and evaluator. Explicit empty statements leave it nil.
	GenericCheck *GenericCheck `ast:"skip"`
	BaseNode
}

func (es *EmptyStatement) statementNode() {}

func (es *EmptyStatement) String() string {
	return ""
}

// NilLiteral represents a nil literal value.
type NilLiteral struct {
	BaseNode
}

func (nl *NilLiteral) expressionNode() {}
func (nl *NilLiteral) String() string  { return "nil" }

// IsExpression represents a type check operation using the 'is' operator.
// Example: obj is TMyClass -> Boolean
// This operator performs runtime type checking to determine if an object
// is an instance of a specific class or implements a specific interface.
// Returns true if the object is of the specified type, false otherwise.
type IsExpression struct {
	Left       Expression
	TargetType TypeExpression
	Right      Expression
	BaseNode
}

func (ie *IsExpression) expressionNode() {}

// Pos returns the start position from the Left expression.
func (ie *IsExpression) Pos() token.Position { return ie.Left.Pos() }

// End returns the end position, preferring TargetType or Right if EndPos not set.
func (ie *IsExpression) End() token.Position {
	if ie.EndPos.Line != 0 {
		return ie.EndPos
	}
	if ie.TargetType != nil {
		return ie.TargetType.End()
	}
	if ie.Right != nil {
		return ie.Right.End()
	}
	return ie.Token.Pos
}

func (ie *IsExpression) String() string {
	var out bytes.Buffer
	out.WriteString("(")
	out.WriteString(ie.Left.String())
	out.WriteString(" is ")
	if ie.TargetType != nil {
		out.WriteString(ie.TargetType.String())
	} else if ie.Right != nil {
		out.WriteString(ie.Right.String())
	}
	out.WriteString(")")
	return out.String()
}

// AsExpression represents a type cast operation using the 'as' operator.
// Example: obj as IMyInterface
// This operator casts an object to an interface type, creating an InterfaceInstance
// wrapper at runtime. The semantic analyzer validates that the object's class
// implements the target interface.
type AsExpression struct {
	Left       Expression
	Right      Expression
	TargetType TypeExpression
	BaseNode
}

func (ae *AsExpression) expressionNode() {}

// Pos returns the start position from the Left expression.
func (ae *AsExpression) Pos() token.Position { return ae.Left.Pos() }

// End returns the end position, preferring TargetType if EndPos not set.
func (ae *AsExpression) End() token.Position {
	if ae.EndPos.Line != 0 {
		return ae.EndPos
	}
	if ae.TargetType != nil {
		return ae.TargetType.End()
	}
	if ae.Right != nil {
		return ae.Right.End()
	}
	return ae.Token.Pos
}

func (ae *AsExpression) String() string {
	var out bytes.Buffer
	out.WriteString("(")
	out.WriteString(ae.Left.String())
	out.WriteString(" as ")
	if ae.TargetType != nil {
		out.WriteString(ae.TargetType.String())
	} else if ae.Right != nil {
		out.WriteString(ae.Right.String())
	}
	out.WriteString(")")
	return out.String()
}

// ImplementsExpression represents the 'implements' operator.
// Example: obj implements IMyInterface  -> Boolean
// This operator checks whether an object's class implements a given interface.
// Can be used at compile-time (TClass implements IInterface) or runtime
// (objInstance implements IInterface).
type ImplementsExpression struct {
	Left       Expression
	TargetType TypeExpression
	Right      Expression // Value operand when the target is not a type name.
	BaseNode
}

func (ie *ImplementsExpression) expressionNode() {}

// Pos returns the start position from the Left expression.
func (ie *ImplementsExpression) Pos() token.Position { return ie.Left.Pos() }

// End returns the end position, preferring TargetType or Right if EndPos not set.
func (ie *ImplementsExpression) End() token.Position {
	if ie.EndPos.Line != 0 {
		return ie.EndPos
	}
	if ie.TargetType != nil {
		return ie.TargetType.End()
	}
	if ie.Right != nil {
		return ie.Right.End()
	}
	return ie.Token.Pos
}

func (ie *ImplementsExpression) String() string {
	var out bytes.Buffer
	out.WriteString("(")
	out.WriteString(ie.Left.String())
	out.WriteString(" implements ")
	if ie.TargetType != nil {
		out.WriteString(ie.TargetType.String())
	} else if ie.Right != nil {
		out.WriteString(ie.Right.String())
	}
	out.WriteString(")")
	return out.String()
}

// BlockStatement represents a block of statements (begin...end).
type BlockStatement struct {
	Statements []Statement

	// SharesEnclosingScope marks a block the parser synthesized purely to group
	// statements, not a `begin … end` the source wrote. Such a block must not
	// open a scope of its own, so the declarations inside it stay visible to
	// everything that follows — for example the implicit enum hoisted out of
	// `var s : set of (a, b)`.
	SharesEnclosingScope bool

	// HasLocalBindings marks a source statement block that needs its own
	// environment. Routine bodies already own a call frame for their locals.
	HasLocalBindings bool

	// Truncated marks a block cut short by a compiler stop: it holds the
	// statements read before the stop, and its own end — the closing "end" and
	// the checks made on leaving its scope — was never reached.
	Truncated bool

	BaseNode
}

func (bs *BlockStatement) statementNode() {}

// End returns the end position, preferring EndPos if set, otherwise last statement's end.
func (bs *BlockStatement) End() token.Position {
	if bs.EndPos.Line != 0 {
		return bs.EndPos
	}
	// End position should be after the 'end' keyword
	// For now, use the last statement's end if available
	if len(bs.Statements) > 0 {
		return bs.Statements[len(bs.Statements)-1].End()
	}
	return bs.Token.Pos
}

func (bs *BlockStatement) String() string {
	var out bytes.Buffer

	out.WriteString("begin\n")
	for _, stmt := range bs.Statements {
		out.WriteString("  ")
		out.WriteString(strings.ReplaceAll(stmt.String(), "\n", "\n  "))
		out.WriteString("\n")
	}
	out.WriteString("end")

	return out.String()
}
