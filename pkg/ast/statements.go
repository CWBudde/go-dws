// Package ast defines the Abstract Syntax Tree node types for DWScript.
package ast

import (
	"bytes"
	"strings"

	"github.com/cwbudde/go-dws/pkg/token"
)

// VarDeclStatement represents a variable declaration statement.
// Examples:
//
//	var x: Integer;
//	var x: Integer := 42;
//	var x := 5;
//	var x, y, z: Integer;                 // Multi-identifier declaration
//	var y: String; external;
//	var z: Integer; external 'externalZ';
type VarDeclStatement struct {
	Value        Expression
	Type         TypeExpression
	ExternalName string
	Names        []*Identifier
	BaseNode
	IsExternal bool
	Inferred   bool
	// EqualsInitializer records a source "=" so formatting preserves it.
	EqualsInitializer bool
}

func (vds *VarDeclStatement) statementNode() {}

func (vds *VarDeclStatement) String() string {
	var out bytes.Buffer

	out.WriteString("var ")

	// Join multiple names with ", "
	names := []string{}
	for _, name := range vds.Names {
		names = append(names, name.String())
	}
	out.WriteString(strings.Join(names, ", "))

	typeStr := ""
	if vds.Type != nil {
		typeStr = vds.Type.String()
	}

	if typeStr != "" {
		out.WriteString(": ")
		out.WriteString(typeStr)
	}

	if vds.Value != nil {
		separator := " := "
		if vds.Inferred && typeStr == "" {
			separator = " = "
		}
		out.WriteString(separator)
		out.WriteString(vds.Value.String())
	}

	return out.String()
}

// AssignmentStatement represents an assignment statement.
// Examples:
//
//	x := 10;             // simple variable assignment
//	x := x + 1;          // assignment with expression
//	x += 5;              // compound assignment
//	arr[i] := 42;        // array element assignment
//	obj.field := value;  // member assignment
//	matrix[i][j] := 99;  // nested array assignment
type AssignmentStatement struct {
	Target Expression
	Value  Expression
	BaseNode
	// ValueStart is the first token after the operator, including an opening
	// parenthesis that is absent from Value. Synthetic writers leave it zero.
	ValueStart token.Token
	Operator   token.TokenType
}

func (as *AssignmentStatement) statementNode() {}

func (as *AssignmentStatement) String() string {
	var out bytes.Buffer

	// Handle different target types
	if as.Target != nil {
		out.WriteString(as.Target.String())
	}

	// Use compound operator if set, otherwise use :=
	switch as.Operator {
	case token.PLUS_ASSIGN:
		out.WriteString(" += ")
	case token.MINUS_ASSIGN:
		out.WriteString(" -= ")
	case token.TIMES_ASSIGN:
		out.WriteString(" *= ")
	case token.DIVIDE_ASSIGN:
		out.WriteString(" /= ")
	default:
		out.WriteString(" := ")
	}

	if as.Value != nil {
		out.WriteString(as.Value.String())
	}

	return out.String()
}

// CallInterruption retains punctuation for a named call that might be a
// reintroduced property. Only Truncated indicates an actual parser stop.
// Otherwise the property reader can still reject a nonempty argument list.
type CallInterruption struct {
	// First follows the opening parenthesis and may remain unread.
	First token.Token
	// ByDirective distinguishes a fatal directive from an ordinary EOF.
	ByDirective bool
	// UnclosedGroup means an enclosing group or call also needs a closer
	// if the property reader leaves First unread.
	UnclosedGroup bool
}

// CallExpression represents a function call expression.
// Examples:
//
//	PrintLn('hello')
//	Add(3, 5)
//	Foo()
type CallExpression struct {
	Interruption *CallInterruption `ast:"skip"`
	// ArgumentCommas preserves separator positions for intrinsic closing-parenthesis checks.
	ArgumentCommas []token.Position `ast:"skip"`
	// ParenPos retains the opener of a direct empty or interrupted call.
	ParenPos token.Position
	// Truncated marks a call whose argument list was cut short by a compiler
	// stop. Arguments holds the completed prefix and may end in an
	// interrupted call retained for diagnostics. Never check this list's arity.
	Truncated bool
	Function  Expression
	Arguments []Expression
	BaseNode
}

func (ce *CallExpression) expressionNode() {}

// Pos returns the start position from the Function expression.
func (ce *CallExpression) Pos() token.Position { return ce.Function.Pos() }

// CallbackPosition identifies the invocation of a stored routine. DWScript's
// GetFuncExpr has read the pointer, so it reports the following token (the
// opening parenthesis on an explicit call). Ordinary calls retain their Pos.
func CallbackPosition(site Node) token.Position {
	switch n := site.(type) {
	case *Identifier:
		if n.NextTokenPos.IsValid() {
			return n.NextTokenPos
		}
		return n.End()
	case *MemberAccessExpression:
		return CallbackPosition(n.Member)
	case *GroupedExpression:
		if n.NextTokenPos.IsValid() {
			return n.NextTokenPos
		}
		return n.End()
	case *CallExpression:
		if n.ParenPos.IsValid() {
			return n.ParenPos
		}
		return n.Function.End()
	case *MethodCallExpression:
		if n.ParenPos.IsValid() {
			return n.ParenPos
		}
		return n.Method.End()
	case *InheritedExpression:
		if n.ParenPos.IsValid() {
			return n.ParenPos
		}
		if n.AfterNamePos.IsValid() {
			return n.AfterNamePos
		}
	case *IndexExpression:
		return n.End()
	case nil:
		return token.Position{}
	}
	return site.Pos()
}

func (ce *CallExpression) String() string {
	var out bytes.Buffer

	out.WriteString(ce.Function.String())
	out.WriteString("(")

	args := []string{}
	for _, arg := range ce.Arguments {
		args = append(args, arg.String())
	}
	out.WriteString(strings.Join(args, ", "))

	out.WriteString(")")

	return out.String()
}

// Condition represents a single contract condition (precondition or postcondition).
// A condition consists of a test expression (must be boolean) and an optional message.
// Examples:
//
//	x > 0
//	x > 0 : 'x must be positive'
//	a.Length = b.Length : 'arrays must have same length'
type Condition struct {
	Test    Expression
	Message Expression
	BaseNode
}

func (c *Condition) statementNode() {}

func (c *Condition) String() string {
	var out bytes.Buffer

	if c.Test != nil {
		out.WriteString(c.Test.String())
	}

	if c.Message != nil {
		out.WriteString(" : ")
		out.WriteString(c.Message.String())
	}

	return out.String()
}

// PreConditions represents a collection of preconditions for a function/method.
// Preconditions are checked before the function body executes.
// Example:
//
//	require
//	   x > 0;
//	   y <> 0 : 'y cannot be zero';
type PreConditions struct {
	Conditions []*Condition
	BaseNode
}

func (pc *PreConditions) statementNode() {}

func (pc *PreConditions) String() string {
	var out bytes.Buffer

	out.WriteString("require\n")
	for i, cond := range pc.Conditions {
		out.WriteString("   ")
		out.WriteString(cond.String())
		if i < len(pc.Conditions)-1 {
			out.WriteString(";")
		}
		out.WriteString("\n")
	}

	return out.String()
}

// PostConditions represents a collection of postconditions for a function/method.
// Postconditions are checked after the function body executes, before returning.
// They can reference 'old' values captured before execution.
// Example:
//
//	ensure
//	   Result > 0;
//	   Result = old x + 1 : 'result must be one more than original x';
type PostConditions struct {
	Conditions []*Condition
	BaseNode
}

func (pc *PostConditions) statementNode() {}

func (pc *PostConditions) String() string {
	var out bytes.Buffer

	out.WriteString("ensure\n")
	for i, cond := range pc.Conditions {
		out.WriteString("   ")
		out.WriteString(cond.String())
		if i < len(pc.Conditions)-1 {
			out.WriteString(";")
		}
		out.WriteString("\n")
	}

	return out.String()
}

// OldExpression represents a reference to a pre-execution value in a postcondition.
// The 'old' keyword captures the value of a variable/parameter before function execution.
// Syntax: old identifier (no parentheses)
// Examples:
//
//	old x
//	old val
//	Result = old count + 1
type OldExpression struct {
	Identifier *Identifier
	BaseNode
}

func (oe *OldExpression) expressionNode() {}

func (oe *OldExpression) String() string {
	return "old " + oe.Identifier.String()
}
