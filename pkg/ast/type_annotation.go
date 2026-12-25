package ast

import "github.com/cwbudde/go-dws/pkg/token"

// TypeAnnotation represents a type annotation in the AST.
// This is used for variable declarations, parameters, and return types.
// Example: `: Integer` in `var x: Integer := 5;`
type TypeAnnotation struct {
	// ColonPos is the declaration separator preceding a named type, when present.
	ColonPos token.Position
	// ArgumentSeparator is the preceding < or comma in a generic argument list.
	ArgumentSeparator token.Position
	InlineType        TypeExpression
	Name              string
	// TypeArgs holds generic type arguments for a specialized type reference
	// such as `TTest<Integer, String>`. Nil for ordinary type names. When Name
	// refers to a collected generic template, monomorphization rewrites Name to
	// the mangled specialized name (e.g. "TTest<Integer,String>") and clears this
	// field; references whose base is not a known generic template are left as-is.
	TypeArgs []TypeExpression
	Token    token.Token
	EndPos   token.Position
	Strict   bool
	// UnitBound marks a type resolved at the source of a cloned unit template.
	UnitBound bool
}

// String returns the string representation of the type annotation
func (ta *TypeAnnotation) String() string {
	if ta == nil {
		return ""
	}
	if len(ta.TypeArgs) > 0 {
		return MangleGenericName(ta.Name, ta.TypeArgs)
	}
	return ta.Name
}

// TokenLiteral returns the literal value of the token
func (ta *TypeAnnotation) TokenLiteral() string {
	return ta.Token.Literal
}

// Pos returns the position of the type annotation
func (ta *TypeAnnotation) Pos() token.Position {
	return ta.Token.Pos
}

// End prefers the parsed span, the end of the wrapped inline type or a single
// token's physical end. For synthesized annotations, count columns and bytes
// from Name, which can differ from the token.
func (ta *TypeAnnotation) End() token.Position {
	if ta.EndPos.IsValid() {
		return ta.EndPos
	}
	if ta.InlineType != nil {
		// Name is a normalized rendering here, not the source spelling.
		if end := ta.InlineType.End(); end.IsValid() {
			return end
		}
	}
	if ta.Token.EndPos.IsValid() && ta.Token.Literal == ta.Name {
		return ta.Token.EndPos
	}
	return token.NewToken(token.IDENT, ta.Name, ta.Token.Pos).End()
}

// typeExpressionNode marks this as a type expression
func (ta *TypeAnnotation) typeExpressionNode() {}

// ============================================================================
// Type Declarations
// ============================================================================

// TypeDeclaration represents a type declaration statement in DWScript.
// This can be either a type alias, subrange type, or a full type definition.
//
// Type alias examples:
//
//	type TUserID = Integer;
//	type TFileName = String;
//	type TIntArray = array of Integer;
//
// Subrange type examples
//
//	type TDigit = 0..9;
//	type TPercent = 0..100;
//	type TTemperature = -40..50;
//
// Full type definitions (enums, records, classes) will use specialized
// declaration nodes (EnumDecl, RecordDecl, ClassDecl) but may eventually
// be unified under this node.
type TypeDeclaration struct {
	AliasedType         TypeExpression
	LowBound            Expression
	HighBound           Expression
	Name                *Identifier
	FunctionPointerType *FunctionPointerTypeNode
	// TypeParams holds the generic type-parameter names for a generic alias/array
	// type (e.g. ["T"] for `type TArr<T> = array of T;`). Empty otherwise.
	TypeParams      []string
	TypeConstraints []GenericConstraint
	BaseNode
	IsAlias           bool
	IsSubrange        bool
	IsFunctionPointer bool
}

func (t *TypeDeclaration) End() token.Position {
	if t.EndPos.Line != 0 {
		return t.EndPos
	}
	return t.Token.Pos
}

func (td *TypeDeclaration) statementNode()       {}
func (td *TypeDeclaration) TokenLiteral() string { return td.Token.Literal }
func (td *TypeDeclaration) Pos() token.Position  { return td.Token.Pos }

// String returns the string representation of the type declaration.
// For type aliases, this returns: "type Name = Type;"
// For subrange types, this returns: "type Name = LowBound..HighBound"
// For function pointer types, this returns: "type Name = function(...): ReturnType"
// For full type definitions, this will be extended in future tasks.
func (td *TypeDeclaration) String() string {
	if td.IsSubrange {
		// Subrange type: type TDigit = 0..9;
		return "type " + td.Name.String() + " = " + td.LowBound.String() + ".." + td.HighBound.String()
	}

	if td.IsFunctionPointer {
		// Function pointer type: type TFunc = function(x: Integer): Boolean;
		return "type " + td.Name.String() + " = " + td.FunctionPointerType.String()
	}

	if td.IsAlias {
		// Type alias: type TUserID = Integer;
		return "type " + td.Name.String() + " = " + td.AliasedType.String()
	}

	// For now, only aliases, subranges, and function pointers are supported
	// Future: Handle full type definitions
	return "type " + td.Name.String()
}
