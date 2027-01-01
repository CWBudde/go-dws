// Package ast defines the Abstract Syntax Tree node types for DWScript.
// This file contains AST nodes for object-oriented programming features.
package ast

import (
	"bytes"
	"strings"

	"github.com/cwbudde/go-dws/pkg/token"
)

// ============================================================================
// Visibility
// ============================================================================

// Visibility represents the access level of class members (fields and methods).
// DWScript supports three visibility levels: private, protected, and public.
type Visibility int

const (
	// VisibilityPrivate allows access from the declaring class and peer classes in its named unit.
	VisibilityPrivate Visibility = iota

	// VisibilityProtected extends private access to descendant classes in other units and scripts.
	VisibilityProtected

	// VisibilityPublic means the member is accessible from anywhere.
	VisibilityPublic
)

// String returns the string representation of the visibility level.
func (v Visibility) String() string {
	switch v {
	case VisibilityPrivate:
		return "private"
	case VisibilityProtected:
		return "protected"
	case VisibilityPublic:
		return "public"
	default:
		return "unknown"
	}
}

// ============================================================================
// Class Declaration
// ============================================================================

// ClassDecl represents a class declaration in DWScript.
// DWScript syntax:
//
//	type TClassName = class(TParent)
//	  // fields and methods
//	end;
//	type TAbstract = class abstract
//	  // abstract class (cannot be instantiated)
//	end;
//	type TPartial = partial class
//	  // partial class (can be declared multiple times)
//	end;
type ClassDecl struct {
	// IsAnonymous marks an inline class constructed at its expression site.
	IsAnonymous bool
	// SpecializationPos anchors diagnostics at the first use of a concrete generic class.
	SpecializationPos token.Position
	Constructor       *FunctionDecl
	Name              *Identifier
	EnclosingClass    *Identifier
	Parent            *Identifier
	Destructor        *FunctionDecl
	Invariants        *InvariantClause
	ExternalName      string
	DeprecatedMessage string
	Methods           []*FunctionDecl
	Interfaces        []*Identifier
	Operators         []*OperatorDecl
	Fields            []*FieldDecl
	Constants         []*ConstDecl
	NestedTypes       []Statement
	Properties        []*PropertyDecl
	TypeParams        []string
	TypeConstraints   []GenericConstraint
	// VisibilitySections records every visibility specifier written in the class
	// body, in source order, so the analyzer can diagnose a section that repeats
	// the visibility already in effect. It shares the record body's element type
	// because the two carry the same information.
	VisibilitySections []RecordVisibilitySection `ast:"skip"`
	BaseNode
	// CompletionPos marks end or the semicolon of a short declaration.
	CompletionPos token.Position
	// PartialHintPos anchors a continuation hint after modifiers and before ancestry.
	PartialHintPos token.Position
	// ModifierEndPos marks the final modifier or class keyword before ancestry.
	ModifierEndPos token.Position
	// AncestryEndPos marks the closing parenthesis of an explicit ancestor list.
	AncestryEndPos token.Position
	IsAbstract     bool
	IsSealed       bool
	IsPartial      bool
	IsForward      bool
	IsDeprecated   bool
	IsStaticClass  bool
	IsExternal     bool
	// AncestryTruncated marks an ancestry list cut short by a compiler stop.
	// Its reached names are retained; the body and class completion checks
	// were never reached.
	AncestryTruncated bool
}

func (cd *ClassDecl) statementNode() {}

// String returns a full class declaration string.
// For formatted output, use the printer package.
func (cd *ClassDecl) String() string {
	var out bytes.Buffer

	out.WriteString("type ")
	out.WriteString(cd.Name.String())
	out.WriteString(" = ")

	// Add modifiers before "class"
	if cd.IsPartial {
		out.WriteString("partial ")
	}
	if cd.IsDeprecated {
		out.WriteString(" deprecated")
		if cd.DeprecatedMessage != "" {
			out.WriteString(" '")
			out.WriteString(cd.DeprecatedMessage)
			out.WriteString("'")
		}
	}

	out.WriteString("class")

	// Add modifiers after "class"
	if cd.IsAbstract {
		out.WriteString(" abstract")
	}
	if cd.IsSealed {
		out.WriteString(" sealed")
	}
	if cd.IsExternal {
		out.WriteString(" external")
	}
	if cd.IsStaticClass {
		out.WriteString(" static")
	}

	// Add parent and/or interfaces
	if cd.Parent != nil || len(cd.Interfaces) > 0 {
		out.WriteString("(")
		items := []string{}
		if cd.Parent != nil {
			items = append(items, cd.Parent.String())
		}
		for _, intf := range cd.Interfaces {
			items = append(items, intf.String())
		}
		out.WriteString(strings.Join(items, ", "))
		out.WriteString(")")
	}

	out.WriteString("\n")

	// Add constants
	for _, constant := range cd.Constants {
		out.WriteString("  ")
		out.WriteString(constant.String())
		out.WriteString(";\n")
	}

	// Add fields
	for _, field := range cd.Fields {
		out.WriteString("  ")
		out.WriteString(field.String())
		out.WriteString(";\n")
	}

	// Add properties
	for _, property := range cd.Properties {
		out.WriteString("  ")
		out.WriteString(property.String())
		out.WriteString(";\n")
	}

	// Add constructor
	if cd.Constructor != nil {
		out.WriteString("  ")
		methodStr := cd.Constructor.String()
		out.WriteString(strings.ReplaceAll(methodStr, "\n", "\n  "))
		out.WriteString(";\n")
	}

	// Add methods
	for _, method := range cd.Methods {
		out.WriteString("  ")
		methodStr := method.String()
		out.WriteString(strings.ReplaceAll(methodStr, "\n", "\n  "))
		out.WriteString(";\n")
	}

	// Add destructor
	if cd.Destructor != nil {
		out.WriteString("  ")
		methodStr := cd.Destructor.String()
		out.WriteString(strings.ReplaceAll(methodStr, "\n", "\n  "))
		out.WriteString(";\n")
	}

	// Add operators
	for _, operator := range cd.Operators {
		out.WriteString("  ")
		out.WriteString(operator.String())
		out.WriteString(";\n")
	}

	// Add invariants
	if cd.Invariants != nil {
		out.WriteString("  ")
		invariantStr := cd.Invariants.String()
		out.WriteString(strings.ReplaceAll(invariantStr, "\n", "\n  "))
		if !strings.HasSuffix(invariantStr, "\n") {
			out.WriteString("\n")
		}
	}

	out.WriteString("end")

	return out.String()
}

// ============================================================================
// Field Declaration
// ============================================================================

// FieldDecl represents a field (member variable) declaration in a class.
// DWScript syntax:
//
//	FFieldName: Type;                // instance field
//	Field: String = 'hello';         // instance field with initializer
//	class var Count: Integer;         // class variable (static field)
//	class var Count: Integer := 42;   // class variable with initialization
//	property PropertyName: Type read FFieldName write FFieldName;
type FieldDecl struct {
	// ExternalName preserves the case-sensitive JavaScript binding.
	ExternalName string
	// InitCheckPos is the token after the initializer, where DWScript checks inference.
	InitCheckPos token.Position
	Type         TypeExpression
	InitValue    Expression
	Name         *Identifier
	BaseNode
	Visibility Visibility
	IsClassVar bool
	ReadOnly   bool // Instance field marked readonly after its declaration.
	// AutoPropertyBacking marks storage synthesized for a field-less property.
	AutoPropertyBacking bool
}

func (fd *FieldDecl) statementNode()       {}
func (fd *FieldDecl) TokenLiteral() string { return fd.Name.TokenLiteral() }
func (fd *FieldDecl) Pos() token.Position  { return fd.Name.Pos() }
func (fd *FieldDecl) String() string {
	var out bytes.Buffer

	if fd.IsClassVar {
		out.WriteString("class var ")
	}
	out.WriteString(fd.Name.String())
	if fd.Type != nil {
		out.WriteString(": ")
		out.WriteString(fd.Type.String())
	}
	if fd.InitValue != nil {
		out.WriteString(" := ")
		out.WriteString(fd.InitValue.String())
	}
	if fd.ReadOnly {
		out.WriteString("; readonly")
	}

	return out.String()
}

// ============================================================================
// Object Creation Expression
// ============================================================================

// NewExpression represents CLASS instantiation in DWScript using the 'new' keyword.
// This AST node is ONLY for creating objects from classes, not arrays.
//
// DWScript syntax:
//   - new TClassName(arg1, arg2)         // Create object with constructor arguments
//   - new TClassName()                   // Create object with no arguments
//   - TClassName.Create(arg1, arg2)      // Alternative syntax (also supported)
//
// For array instantiation with 'new', see NewArrayExpression instead.
//
// Related AST nodes:
//   - NewArrayExpression: for array instantiation (new Integer[16])
//   - ClassDeclaration: for class type definitions
//   - ConstructorDeclaration: for constructor method definitions
type NewExpression struct {
	// MissingTypeArgs marks a generic class used without a parameter list.
	MissingTypeArgs bool
	// InvalidTypeArgs marks a construction rejected by the generic arity check.
	InvalidTypeArgs bool
	ClassName       *Identifier
	// Operand holds a parenthesized operand expression for the forms
	// `new (Type)(args)` / `new (classRefExpr)(args)` where the constructed
	// class is given by an arbitrary expression (a parenthesized type/alias,
	// a class-reference variable, or a call returning a metaclass) rather than
	// a bare class-name identifier. Nil for the common `new ClassName(...)`
	// form, in which case ClassName is used. When Operand is set, ClassName is nil.
	Operand    Expression
	OperandPos token.Position // Opening parenthesis of new (expr)
	Arguments  []Expression
	// Truncated marks a call whose argument list was cut short by a compiler
	// stop. Arguments holds the completed prefix and may end in an
	// interrupted call retained for diagnostics. Never check this list's arity.
	Truncated bool
	// TypeArgs holds the generic type arguments for `new TTest<Integer>(...)`.
	// Nil for non-generic instantiations. When ClassName refers to a collected
	// generic template, monomorphization rewrites ClassName to the mangled
	// specialized name and clears this field; if the base is not a known generic
	// template the reference is left unchanged.
	TypeArgs []TypeExpression
	BaseNode
	// ConstructorPos is the source position of the constructor *name* token in
	// the `TClassName.Create(...)` spelling (the `Create` identifier). DWScript
	// reports a call site at the callee's name token, so raise sites and stack
	// frames use this position rather than Pos() (the class name) or End().
	// Zero for the `new TClassName(...)` spelling, which has no name token.
	ConstructorPos token.Position
}

// ConstructorNamePos returns the position of the constructor name token when the
// expression was written as `TClassName.Create(...)`, falling back to Pos().
func (ne *NewExpression) ConstructorNamePos() token.Position {
	if ne.ConstructorPos.Line > 0 {
		return ne.ConstructorPos
	}
	return ne.Pos()
}

func (ne *NewExpression) expressionNode() {}

// TokenLiteral returns the class name's token literal
func (ne *NewExpression) TokenLiteral() string {
	if ne.ClassName != nil {
		return ne.ClassName.TokenLiteral()
	}
	if ne.Operand != nil {
		return ne.Operand.TokenLiteral()
	}
	return ne.Token.Literal
}

// Pos anchors construction at the class name's final token or the operand.
func (ne *NewExpression) Pos() token.Position {
	if ne.ClassName != nil {
		return ne.ClassName.Token.Pos
	}
	if ne.Operand != nil {
		return ne.Operand.Pos()
	}
	return ne.Token.Pos
}
func (ne *NewExpression) String() string {
	var out bytes.Buffer

	if ne.ClassName != nil {
		out.WriteString(ne.ClassName.String())
	} else if ne.Operand != nil {
		out.WriteString("(")
		out.WriteString(ne.Operand.String())
		out.WriteString(")")
	}
	out.WriteString(".Create(")

	args := []string{}
	for _, arg := range ne.Arguments {
		args = append(args, arg.String())
	}
	out.WriteString(strings.Join(args, ", "))

	out.WriteString(")")

	return out.String()
}

// ============================================================================
// Member Access Expression
// ============================================================================

// MemberAccessExpression represents accessing a field or method of an object.
// DWScript syntax:
//
//	obj.field
//	obj.method
//	obj.field1.field2
type MemberAccessExpression struct {
	Object Expression
	Member *Identifier
	BaseNode
}

func (ma *MemberAccessExpression) expressionNode() {}

// Pos returns the start position from the Object expression
func (ma *MemberAccessExpression) Pos() token.Position {
	return ma.Object.Pos()
}
func (ma *MemberAccessExpression) String() string {
	var out bytes.Buffer

	out.WriteString(ma.Object.String())
	out.WriteString(".")
	out.WriteString(ma.Member.String())

	return out.String()
}

// ============================================================================
// Method Call Expression
// ============================================================================

// MethodCallExpression represents calling a method on an object.
// DWScript syntax:
//
//	obj.MethodName(arg1, arg2)
//	obj.MethodName()
type MethodCallExpression struct {
	Interruption *CallInterruption `ast:"skip"`
	// ArgumentCommas preserves separator positions for intrinsic closing-parenthesis checks.
	ArgumentCommas []token.Position `ast:"skip"`
	// ParenPos and FirstArgumentToken retain punctuation before type resolution.
	ParenPos           token.Position
	FirstArgumentToken token.Token
	// Truncated marks a call whose argument list was cut short by a compiler
	// stop. Arguments holds the completed prefix and may end in an
	// interrupted call retained for diagnostics. Never check this list's arity.
	Truncated bool
	// StopDeferred marks a truncated call cut at a statement boundary right
	// after its '(' (`obj.M(;`). Whether that is a compiler stop depends on
	// what M resolves to, so the analyzer decides and reports it.
	StopDeferred bool
	Object       Expression
	Method       *Identifier
	Arguments    []Expression
	BaseNode
}

func (mc *MethodCallExpression) expressionNode() {}

// Pos returns the start position from the Object expression
func (mc *MethodCallExpression) Pos() token.Position {
	return mc.Object.Pos()
}
func (mc *MethodCallExpression) String() string {
	var out bytes.Buffer

	out.WriteString(mc.Object.String())
	out.WriteString(".")
	out.WriteString(mc.Method.String())
	out.WriteString("(")

	args := []string{}
	for _, arg := range mc.Arguments {
		args = append(args, arg.String())
	}
	out.WriteString(strings.Join(args, ", "))

	out.WriteString(")")

	return out.String()
}

// InheritedExpression represents a call to the parent class's implementation.
// Used in overridden methods to call the base class method.
//
// DWScript syntax:
//
//	inherited MethodName(args)
//	inherited MethodName
//	inherited
type InheritedExpression struct {
	Interruption *CallInterruption `ast:"skip"`
	// ParenPos retains the opening position of an explicit inherited call.
	ParenPos token.Position
	// AfterNamePos retains the lookahead after the member name or bare keyword.
	AfterNamePos token.Position
	Method       *Identifier
	Arguments    []Expression
	BaseNode
	IsCall   bool
	IsMember bool
	// Truncated marks a call whose argument list was cut short by a compiler
	// stop. Arguments holds the completed prefix and may end in an
	// interrupted call retained for diagnostics. Never check this list's arity.
	Truncated bool
}

func (ie *InheritedExpression) expressionNode() {}
func (ie *InheritedExpression) String() string {
	var out bytes.Buffer
	out.WriteString("inherited")

	if ie.Method != nil {
		out.WriteString(" ")
		out.WriteString(ie.Method.String())

		if ie.IsCall {
			out.WriteString("(")
			args := []string{}
			for _, arg := range ie.Arguments {
				args = append(args, arg.String())
			}
			out.WriteString(strings.Join(args, ", "))
			out.WriteString(")")
		}
	}

	return out.String()
}

// SelfExpression represents the Self keyword in class methods.
// Used to refer to the current instance (in instance methods) or
// the current class (in class methods).
//
// DWScript syntax:
//
//	Self
//	Self.FieldName
//	Self.MethodName(args)
//	Self.ClassName
type SelfExpression struct {
	Token token.Token
	BaseNode
}

func (se *SelfExpression) expressionNode() {}
func (se *SelfExpression) String() string {
	return "Self"
}

// ============================================================================
// Class Invariants
// ============================================================================

// InvariantClause preserves the go-dws class clause for source tools. The
// AST engine neither type-checks nor evaluates its conditions. Compiled
// targets reject a class with this clause during lowering.
//
//	type TPoint = class
//	   FX, FY: Float;
//	   invariants
//	      FX >= 0.0 : 'X coordinate must be non-negative';
//	      FY >= 0.0 : 'Y coordinate must be non-negative';
//	end;
type InvariantClause struct {
	Conditions []*Condition
	BaseNode
}

func (ic *InvariantClause) statementNode() {}

func (ic *InvariantClause) String() string {
	var out bytes.Buffer

	out.WriteString("invariants\n")
	for i, cond := range ic.Conditions {
		out.WriteString("   ")
		out.WriteString(cond.String())
		if i < len(ic.Conditions)-1 {
			out.WriteString(";")
		}
		out.WriteString("\n")
	}

	return out.String()
}
