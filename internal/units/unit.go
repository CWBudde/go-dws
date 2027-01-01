// Package units manages DWScript units (modules) and their dependencies.
// Units enable multi-file projects with proper encapsulation and namespace management.
package units

import (
	"fmt"
	"strings"

	"github.com/cwbudde/go-dws/internal/lexer"
	"github.com/cwbudde/go-dws/internal/parser"
	"github.com/cwbudde/go-dws/internal/semantic"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
	"github.com/cwbudde/go-dws/pkg/token"
)

// Unit represents a DWScript unit (module).
// A unit consists of an interface section (public declarations) and an
// implementation section (private implementation), along with optional
// initialization and finalization code.
//
// Example DWScript unit:
//
//	unit MyUnit;
//	interface
//	  uses OtherUnit;
//	  function Add(x, y: Integer): Integer;
//	implementation
//	  function Add(x, y: Integer): Integer;
//	  begin
//	    Result := x + y;
//	  end;
//	initialization
//	  // Setup code
//	finalization
//	  // Cleanup code
//	end.
type Unit struct {
	// Host marks a unit provided in memory by the embedding application.
	Host bool
	// Implicit marks a compiler-provided namespace with no source file.
	Implicit bool
	// DirectiveDiagnostics retains lexer messages for the shared compile frontend.
	DirectiveDiagnostics []lexer.LexerError
	// SectionErrors retain recoverable errors for the compile frontend.
	SectionErrors []*parser.ParserError
	// SectionWarnings contains non-fatal parser messages for the same source.
	SectionWarnings []*parser.ParserError
	// RecoveryError prevents a strict load from reusing a unit kept only for analysis.
	RecoveryError error
	// Declaration and Source preserve the exact parsed input for semantic analysis.
	Declaration *ast.UnitDeclaration
	Source      string
	// InterfaceSection contains the public declarations (types, functions, etc.)
	// Symbols in the interface section are visible to units that use this unit.
	InterfaceSection *ast.BlockStatement
	// ImplementationSection contains the private implementation code.
	// Symbols here are only visible within this unit.
	ImplementationSection *ast.BlockStatement
	// InitializationSection contains code that runs when the unit is loaded.
	// Runs before the main program begins execution.
	InitializationSection *ast.BlockStatement
	// FinalizationSection contains cleanup code that runs when the program exits.
	// Runs in reverse order of initialization (last unit initialized is finalized first).
	FinalizationSection *ast.BlockStatement

	// Symbols is the symbol table containing exported symbols from the interface section.
	// Only symbols defined in the interface section are added to this table.
	Symbols *semantic.SymbolTable

	// FunctionSymbols contains functions owned by this unit, keyed case-insensitively
	// by function name. Interface declarations are replaced by matching implementation
	// declarations when the implementation section is imported.
	FunctionSymbols *ident.Map[[]*ast.FunctionDecl]

	// Name is the unit's name (case-insensitive in DWScript)
	Name string

	// FilePath is the absolute path to the unit's source file.
	// Used for error reporting and relative path resolution.
	FilePath string

	// Uses lists the names of units imported by this unit.
	// These dependencies must be loaded before this unit can be used.
	Uses []string
}

// NewUnit creates a new Unit with the given name and file path.
// The name is normalized to lowercase for case-insensitive comparison.
func NewUnit(name, filePath string) *Unit {
	return &Unit{
		Name:            name,
		FilePath:        filePath,
		Uses:            []string{},
		Symbols:         semantic.NewSymbolTable(),
		FunctionSymbols: ident.NewMap[[]*ast.FunctionDecl](),
	}
}

// NormalizedName returns the unit name in lowercase for case-insensitive comparison.
// DWScript is case-insensitive, so "MyUnit", "MYUNIT", and "myunit" are the same.
func (u *Unit) NormalizedName() string {
	return ident.Normalize(u.Name)
}

// HasDependency checks if this unit depends on another unit (directly).
// Returns true if unitName appears in the Uses list.
func (u *Unit) HasDependency(unitName string) bool {
	for _, dep := range u.Uses {
		if ident.Equal(dep, unitName) {
			return true
		}
	}
	return false
}

// RegisterFunction records a function as owned by this unit.
// Matching implementation declarations replace their interface declarations.
func (u *Unit) RegisterFunction(fn *ast.FunctionDecl) {
	if fn == nil || fn.Name == nil {
		return
	}
	if u.FunctionSymbols == nil {
		u.FunctionSymbols = ident.NewMap[[]*ast.FunctionDecl]()
	}

	name := fn.Name.Value
	existing, ok := u.FunctionSymbols.Get(name)
	if !ok {
		u.FunctionSymbols.Set(name, []*ast.FunctionDecl{fn})
		return
	}

	for idx, candidate := range existing {
		if !unitFunctionParametersMatch(candidate.Parameters, fn.Parameters) {
			continue
		}
		if fn.Body != nil || candidate.Body == nil || candidate == fn {
			existing[idx] = fn
			u.FunctionSymbols.Set(name, existing)
			return
		}
	}

	u.FunctionSymbols.Set(name, append(existing, fn))
}

// LookupFunction returns all function overloads owned by this unit.
func (u *Unit) LookupFunction(name string) []*ast.FunctionDecl {
	if u.FunctionSymbols == nil {
		return nil
	}
	functions, ok := u.FunctionSymbols.Get(name)
	if !ok || len(functions) == 0 {
		return nil
	}
	result := make([]*ast.FunctionDecl, len(functions))
	copy(result, functions)
	return result
}

// PublicRoutine reports whether name is exported and returns its registered
// implementation for an ordinary declaration. A nil routine with true means
// an explicit overload set still needs argument-based selection.
func (u *Unit) PublicRoutine(name string) (*ast.FunctionDecl, bool) {
	functions := u.LookupFunction(name)
	if len(functions) == 0 {
		return nil, false
	}
	for _, section := range []*ast.BlockStatement{u.InterfaceSection, u.ImplementationSection} {
		if section == nil || section.Token.Type == token.IMPLEMENTATION {
			continue
		}
		for _, stmt := range section.Statements {
			header, ok := stmt.(*ast.FunctionDecl)
			if !ok || header.ClassName != nil || header.Name == nil || !ident.Equal(header.Name.Value, name) {
				continue
			}
			if header.IsOverload {
				return nil, true
			}
			for _, fn := range functions {
				if unitFunctionParametersMatch(header.Parameters, fn.Parameters) {
					return fn, true
				}
			}
		}
	}
	return nil, false
}

// HasFunction reports whether this unit owns a function with the given name.
func (u *Unit) HasFunction(name string) bool {
	return len(u.LookupFunction(name)) > 0
}

func unitFunctionParametersMatch(left, right []*ast.Parameter) bool {
	if len(left) != len(right) {
		return false
	}
	for idx := range left {
		if left[idx].Type != nil && right[idx].Type != nil {
			if !ident.Equal(left[idx].Type.String(), right[idx].Type.String()) {
				return false
			}
			continue
		}
		if left[idx].Type != right[idx].Type {
			return false
		}
	}
	return true
}

// String returns a string representation of the unit for debugging.
func (u *Unit) String() string {
	var sb strings.Builder

	fmt.Fprintf(&sb, "unit %s;\n", u.Name)

	if len(u.Uses) > 0 {
		sb.WriteString("uses ")
		for i, dep := range u.Uses {
			if i > 0 {
				sb.WriteString(", ")
			}
			sb.WriteString(dep)
		}
		sb.WriteString(";\n")
	}

	if u.InterfaceSection != nil {
		sb.WriteString("\ninterface\n")
		sb.WriteString("  // interface declarations\n")
	}

	if u.ImplementationSection != nil {
		sb.WriteString("\nimplementation\n")
		sb.WriteString("  // implementation code\n")
	}

	if u.InitializationSection != nil {
		sb.WriteString("\ninitialization\n")
		sb.WriteString("  // initialization code\n")
	}

	if u.FinalizationSection != nil {
		sb.WriteString("\nfinalization\n")
		sb.WriteString("  // finalization code\n")
	}

	sb.WriteString("end.")

	return sb.String()
}

// ProgramImports lists direct uses clauses in source order. A compilation
// target may itself be a unit, with imports in either declaration section.
func ProgramImports(program *ast.Program) []*ast.Identifier {
	var imports []*ast.Identifier
	for _, stmt := range program.Statements {
		switch node := stmt.(type) {
		case *ast.UsesClause:
			imports = append(imports, node.Units...)
		case *ast.UnitDeclaration:
			imports = sectionImports(imports, node.InterfaceSection)
			imports = sectionImports(imports, node.ImplementationSection)
		}
	}
	return imports
}

func sectionImports(imports []*ast.Identifier, section *ast.BlockStatement) []*ast.Identifier {
	if section != nil {
		for _, decl := range section.Statements {
			if uses, ok := decl.(*ast.UsesClause); ok {
				imports = append(imports, uses.Units...)
			}
		}
	}
	return imports
}
