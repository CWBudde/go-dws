package ast

import (
	"bytes"
	"strings"

	"github.com/cwbudde/go-dws/pkg/token"
)

// ============================================================================
// Property Declarations (Stage 8, Tasks 8.30-8.35)
// ============================================================================

// PropertyDecl represents a property declaration in a class.
// Properties provide syntactic sugar for getter/setter access.
//
// DWScript syntax examples:
//
//	property Name: String read FName write FName;                      // Field-backed
//	property Count: Integer read GetCount write SetCount;              // Method-backed
//	property Size: Integer read FSize;                                 // Read-only
//	property Items[index: Integer]: String read GetItem write SetItem; // Indexed
//	property Data[x, y: Integer]: Float read GetData;                  // Multi-index, read-only
//	property Items[i: Integer]: String read GetItem; default;          // Default property
//	class property Version: String read GetVersion;                    // Class property (static)
type PropertyDecl struct {
	ReadSpec  Expression
	WriteSpec Expression
	// WriteStmt holds an expression-based write specifier, e.g.
	//   property P: Integer read (2*F) write (F := Value div 2);
	// or a parenthesized lvalue write, e.g. write (FSub.Field), which the
	// parser normalizes to the assignment statement `FSub.Field := Value`.
	// When WriteStmt is non-nil, WriteSpec is nil.
	// WriteSourceExpression retains the source term before writer lowering.
	// It aliases nodes in WriteStmt and is syntax provenance only, never an
	// accessor-kind or writability authority.
	WriteSourceExpression Expression `ast:"skip"`
	WriteStmt             Statement
	Type                  TypeExpression
	Name                  *Identifier
	IndexParams           []*Parameter
	IndexValue            Expression
	// AfterIndexPos is the token after the index directive expression.
	AfterIndexPos token.Position
	// DefaultValue is the constant before the semicolon, independent of IsDefault.
	DefaultValue Expression
	// DefaultValuePos records the keyword for constant conversion diagnostics.
	DefaultValuePos token.Position
	// ExternalName holds the quoted external name, which replaces the declared
	// name when the object is serialized (JSON.Stringify).
	ExternalName string
	// DeprecatedMessage is the text of a `deprecated 'msg'` directive written
	// after the declaration; a bare `deprecated;` leaves it empty and sets
	// IsDeprecated alone.
	DeprecatedMessage string
	// Description is the decoded literal text of the description directive.
	Description string
	// HasDescription distinguishes an empty description from an absent directive.
	HasDescription bool
	BaseNode
	// DefaultPos is the position immediately following the default directive.
	DefaultPos token.Position
	// Visibility is the access level of the enclosing class section.
	Visibility Visibility
	IsDefault  bool
	// IsExternal is true for `property Name: Type external 'JsonKey' ...`.
	IsExternal      bool
	IsDeprecated    bool
	IsClassProperty bool
	// IsAutoProperty is true when the property was declared without read/write
	// specifiers (e.g. `property Alpha: Integer;`). The parser desugars it to
	// read/write the synthesized backing field `F<Name>` and, while assembling
	// the class body, also synthesizes the matching private backing FieldDecl
	// (see Parser.addAutoPropertyBackingField).
	IsAutoProperty bool
	// IsPromotion is true for a bare redeclaration `property Prop;` in a
	// subclass, which promotes an inherited property (inheriting its type and
	// accessors) under the subclass's current visibility.
	IsPromotion bool
	// IsReintroduce accepts a legacy empty () pair immediately after this property.
	IsReintroduce bool
}

func (pd *PropertyDecl) statementNode() {}

// String returns the string representation of the property declaration.
func (pd *PropertyDecl) String() string {
	var out bytes.Buffer

	if pd.IsClassProperty {
		out.WriteString("class property ")
	} else {
		out.WriteString("property ")
	}
	out.WriteString(pd.Name.String())

	// Indexed property: property Items[index: Integer]
	if len(pd.IndexParams) > 0 {
		out.WriteString("[")
		params := make([]string, len(pd.IndexParams))
		for i, param := range pd.IndexParams {
			params[i] = param.String()
		}
		out.WriteString(strings.Join(params, "; "))
		out.WriteString("]")
	}

	// Property type (a bare promotion `property Prop;` has no explicit type)
	if pd.Type != nil {
		out.WriteString(": ")
		out.WriteString(pd.Type.String())
	}

	// Index directive
	if pd.IndexValue != nil {
		out.WriteString(" index ")
		out.WriteString(pd.IndexValue.String())
	}

	// Read specifier
	if pd.ReadSpec != nil {
		out.WriteString(" read ")
		out.WriteString(pd.ReadSpec.String())
	}

	// Write specifier
	if pd.WriteSpec != nil {
		out.WriteString(" write ")
		out.WriteString(pd.WriteSpec.String())
	} else if pd.WriteStmt != nil {
		out.WriteString(" write (")
		if pd.WriteSourceExpression != nil {
			out.WriteString(pd.WriteSourceExpression.String())
		} else {
			out.WriteString(pd.WriteStmt.String())
		}
		out.WriteString(")")
	}

	if pd.DefaultValue != nil {
		out.WriteString(" default ")
		out.WriteString(pd.DefaultValue.String())
	}
	if pd.HasDescription {
		out.WriteString(" description \"")
		out.WriteString(strings.ReplaceAll(pd.Description, "\"", "\"\""))
		out.WriteString("\"")
	}
	if pd.IsReintroduce {
		out.WriteString(" reintroduce")
	}
	out.WriteString(";")

	// Default keyword
	if pd.IsDefault {
		out.WriteString(" default;")
	}

	return out.String()
}
