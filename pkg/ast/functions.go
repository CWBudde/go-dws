// Package ast defines the Abstract Syntax Tree node types for DWScript.
package ast

import (
	"strings"

	"github.com/cwbudde/go-dws/pkg/token"
)

// Parameter represents a function parameter.
// Examples:
//
//	x: Integer
//	var s: String
//	const data: array of Integer
//	lazy expr: Integer
//	a, b: Float
//	prefix: String = 'Hello'  // optional parameter with default value
//
// Lazy parameters capture expressions, not values. The expression is re-evaluated
// each time the parameter is accessed within the function body, enabling patterns
// like Jensen's Device, conditional evaluation, and deferred computation.
//
// Const parameters are passed by const-reference, preventing modification while
// avoiding copy overhead for large types like arrays and records.
//
// Optional parameters have default values. When a function is called without
// providing a value for an optional parameter, the default expression is evaluated
// in the caller's context. Optional parameters must come after all required parameters.
type Parameter struct {
	DefaultValue Expression
	Name         *Identifier
	Type         TypeExpression // Can be TypeAnnotation, ArrayTypeNode, FunctionPointerTypeNode, etc.
	Token        token.Token
	EndPos       token.Position
	// DefaultValueSeparatorPos is the '=' before a parameter initializer.
	DefaultValueSeparatorPos token.Position
	IsLazy                   bool
	ByRef                    bool
	IsConst                  bool
}

func (p *Parameter) statementNode() {}

func (p *Parameter) TokenLiteral() string {
	return p.Token.Literal
}

func (p *Parameter) Pos() token.Position {
	return p.Token.Pos
}

func (p *Parameter) End() token.Position {
	if p.EndPos.Line != 0 {
		return p.EndPos
	}
	// End position is after the type, or after default value if present
	if p.DefaultValue != nil {
		return p.DefaultValue.End()
	}
	if p.Type != nil {
		return p.Type.End()
	}
	return p.Token.Pos
}

func (p *Parameter) String() string {
	result := ""
	if p.IsConst {
		result += "const "
	}
	if p.IsLazy {
		result += "lazy "
	}
	if p.ByRef {
		result += "var "
	}

	// Handle shorthand syntax (no parameter name)
	if p.Name == nil {
		result += p.Type.String()
	} else {
		result += p.Name.String() + ": " + p.Type.String()
	}

	// Add default value if present
	if p.DefaultValue != nil {
		result += " = " + p.DefaultValue.String()
	}

	return result
}

// FunctionDecl represents a function or procedure declaration.
// Examples:
//
//	function Add(a: Integer, b: Integer): Integer; begin ... end;
//	procedure Hello; begin ... end;
//	class function GetCount: Integer; static; begin ... end;  // class method
//	function DoWork(): Integer; virtual; begin ... end;  // virtual method
//	function DoWork(): Integer; override; begin ... end;  // override method
//	function GetArea(): Float; abstract;  // abstract method
//
// With contracts:
//
//	function DotProduct(a, b: array of Float): Float;
//	require
//	   a.Length = b.Length;
//	begin
//	   // ... implementation
//	end;
//	ensure
//	   Result >= 0;
type FunctionDecl struct {
	ReturnType        TypeExpression
	Name              *Identifier
	ClassName         *Identifier
	HelperName        *Identifier
	Body              *BlockStatement
	PreConditions     *PreConditions
	PostConditions    *PostConditions
	ExternalName      string
	CallingConvention string
	DeprecatedMessage string
	// ClassTypeParams holds the generic type-parameter names written on an
	// out-of-line method header, e.g. `function TTest<T>.Test(...)`. It is
	// non-empty only for a method implementation of a generic class template,
	// and the monomorphizer clears it when the body is specialized. ClassName
	// stays the base name (TTest) until then.
	ClassTypeParams []string
	// ClassTypeParamPositions and ClassTypeParamEnd retain owner parameter names'
	// source positions and the closing angle bracket before specialization.
	ClassTypeParamPositions []token.Position
	ClassTypeParamEnd       token.Position
	// DeclaringClassName is the name of the class whose body declares this
	// routine, for methods written *inline* in the class declaration. An
	// out-of-line implementation (`procedure TFoo.Bar;`) carries the qualifier
	// in ClassName instead; this field exists because an inline method has no
	// qualifier to parse. It is metadata only — it never participates in name
	// resolution — and is used to render qualified stack frames ("TFoo.Bar").
	DeclaringClassName string
	Parameters         []*Parameter
	BaseNode
	CallingConventionPos token.Position
	StaticPos            token.Position
	// HeaderEndPos is where DWScript anchors diagnostics raised once the
	// header (signature plus directives) has been read, such as "There is
	// already a method with name": the header's ';' when no directive follows,
	// otherwise the first token after the last directive's ';'.
	HeaderEndPos token.Position
	// AfterSignaturePos is the first token after the signature semicolon,
	// before directives or local declarations. Forward checks use this anchor.
	AfterSignaturePos token.Position
	// MissingHeaderSemicolon records a recovered signature before locals or BEGIN.
	MissingHeaderSemicolon bool
	// ExternalPos anchors the owner check even after earlier method directives.
	ExternalPos token.Position
	// ForwardPos is the position of the `forward` directive, if any.
	ForwardPos token.Position
	// HelperPos anchors a missing receiver diagnostic at the helper directive.
	HelperPos token.Position
	// ExportPos is the keyword anchor when a forward implementation repeats export.
	ExportPos token.Position
	// VirtualPos is the position of the `virtual` directive, if any. DWScript
	// anchors "Private virtual methods cannot be overridden" on the keyword
	// rather than on the method name.
	VirtualPos token.Position
	// OverridePos and FinalPos anchor errors at the respective directive.
	OverridePos token.Position
	FinalPos    token.Position
	// DefaultPos anchors constructor diagnostics at the default keyword.
	DefaultPos token.Position
	// AbstractPos anchors a misplaced abstract directive even after recovery.
	AbstractPos   token.Position
	Visibility    Visibility
	IsConstructor bool
	IsDestructor  bool
	IsVirtual     bool
	IsOverride    bool
	IsFinal       bool
	IsReintroduce bool
	IsAbstract    bool
	IsStatic      bool
	IsExternal    bool
	IsAsync       bool // browser routine that may suspend at an await expression
	IsExport      bool // "export;" retains the ordinary routine body
	HasExportName bool // distinguishes an explicit empty export name from no name
	IsClassMethod bool
	IsOverload    bool
	IsForward     bool
	IsDefault     bool
	IsDeprecated  bool
	IsHelper      bool
	IsInline      bool // "inline;" directive — advisory only, no code generation
	IsEmpty       bool // "empty;" directive — routine has no body; call is a no-op
	// IsExternalProperty records the property directive after an external routine name.
	IsExternalProperty bool
	// BodyMissingBegin marks a recovered header/local/contract prefix whose
	// required BEGIN was not reached. Body contains only the reached locals;
	// semantic child stops in this prefix precede the provisional body error.
	BodyMissingBegin bool
}

func (fd *FunctionDecl) statementNode() {}

// HasVarReceiver reports whether a function helper takes its receiver
// by reference as the first declared parameter.
func (fd *FunctionDecl) HasVarReceiver() bool {
	return fd != nil && fd.IsHelper && len(fd.Parameters) > 0 && fd.Parameters[0].ByRef
}

// String returns the function signature.
// For formatted output, use the printer package.
func (fd *FunctionDecl) String() string {
	var result strings.Builder

	// Add class method modifier
	if fd.IsClassMethod {
		result.WriteString("class ")
	}

	// Add function/procedure keyword
	if fd.IsConstructor {
		result.WriteString("constructor ")
	} else if fd.IsDestructor {
		result.WriteString("destructor ")
	} else if fd.ReturnType != nil {
		result.WriteString("function ")
	} else {
		result.WriteString("procedure ")
	}

	// Add function name
	result.WriteString(fd.Name.Value)

	// Add parameters (include parentheses only if there are parameters OR if there's a return type)
	if len(fd.Parameters) > 0 || fd.ReturnType != nil {
		result.WriteString("(")
		for i, param := range fd.Parameters {
			if i > 0 {
				result.WriteString("; ")
			}
			result.WriteString(param.String())
		}
		result.WriteString(")")
	}

	// Add return type for functions
	if fd.ReturnType != nil && !fd.IsConstructor {
		result.WriteString(": ")
		result.WriteString(fd.ReturnType.String())
	}

	// Add modifiers
	var modifiers []string
	if fd.IsOverload {
		modifiers = append(modifiers, "overload")
	}
	if fd.IsVirtual {
		modifiers = append(modifiers, "virtual")
	}
	if fd.IsOverride {
		modifiers = append(modifiers, "override")
	}
	if fd.IsReintroduce {
		modifiers = append(modifiers, "reintroduce")
	}
	if fd.IsAbstract {
		modifiers = append(modifiers, "abstract")
	}
	if fd.IsFinal {
		modifiers = append(modifiers, "final")
	}
	if fd.IsStatic {
		modifiers = append(modifiers, "static")
	}

	if fd.IsExternal {
		external := "external"
		if (fd.IsExport || fd.IsExternalProperty) && fd.ExternalName != "" {
			external += " " + quoteExportName(fd.ExternalName)
		}
		if fd.IsExternalProperty {
			external += " property"
		}
		modifiers = append(modifiers, external)
	}
	if fd.IsForward {
		modifiers = append(modifiers, "forward")
	}
	if fd.IsExport {
		export := "export"
		if fd.HasExportName {
			export += " " + quoteExportName(fd.ExternalName)
		}
		modifiers = append(modifiers, export)
		if fd.IsHelper {
			helper := "helper"
			if fd.HelperName != nil {
				helper += " " + fd.HelperName.Value
			}
			modifiers = append(modifiers, helper)
		}
		if fd.CallingConvention != "" {
			modifiers = append(modifiers, fd.CallingConvention)
		}
		if fd.IsInline {
			modifiers = append(modifiers, "inline")
		}
	}
	if fd.IsDeprecated {
		deprecated := "deprecated"
		if fd.IsExport && fd.DeprecatedMessage != "" {
			deprecated += " " + quoteExportName(fd.DeprecatedMessage)
		}
		modifiers = append(modifiers, deprecated)
	}

	if len(modifiers) > 0 {
		result.WriteString("; ")
		result.WriteString(strings.Join(modifiers, "; "))
		if fd.IsExport || fd.IsExternalProperty {
			result.WriteString(";")
		}
	}

	// Add preconditions if present
	if fd.PreConditions != nil {
		result.WriteString("\n")
		result.WriteString(fd.PreConditions.String())
	}

	// Add body if present
	if fd.Body != nil {
		if fd.PreConditions == nil {
			result.WriteString(" ")
		}
		result.WriteString(fd.Body.String())
	}

	// Add postconditions if present
	if fd.PostConditions != nil {
		result.WriteString("\n")
		result.WriteString(fd.PostConditions.String())
	}

	return result.String()
}

// quoteExportName preserves decoded names, including names whose newlines
// require DWScript's multiline double-quoted string syntax.
func quoteExportName(name string) string {
	if strings.ContainsAny(name, "\r\n") {
		return "\"" + strings.ReplaceAll(name, "\"", "\"\"") + "\""
	}
	return "'" + strings.ReplaceAll(name, "'", "''") + "'"
}

// ReturnStatement represents a return statement in a function.
// In DWScript, functions return via:
//   - Result := value (the Result variable)
//   - FunctionName := value (assigning to function name)
//   - exit (to exit early without explicit return)
//
// Examples:
//
//	Result := 42
//	Add := a + b
//	exit
type ReturnStatement struct {
	ReturnValue Expression
	BaseNode
}

func (rs *ReturnStatement) statementNode() {}

// End returns the end position, preferring ReturnValue's end if EndPos not set.
func (rs *ReturnStatement) End() token.Position {
	if rs.EndPos.Line != 0 {
		return rs.EndPos
	}
	if rs.ReturnValue != nil {
		return rs.ReturnValue.End()
	}
	return rs.Token.Pos
}

func (rs *ReturnStatement) String() string {
	if rs.ReturnValue == nil {
		return rs.Token.Literal
	}
	return rs.Token.Literal + " := " + rs.ReturnValue.String()
}
