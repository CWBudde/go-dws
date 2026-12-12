package semantic

import (
	"fmt"
	"sort"
	"strings"

	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
	"github.com/cwbudde/go-dws/pkg/token"
)

type unusedSymbolCandidate struct {
	sym  *Symbol
	name string
	pos  token.Position
}

func blockEndStart(pos token.Position) token.Position {
	if pos.Column > 4 {
		pos.Column -= 4
	}
	if pos.Offset > 4 {
		pos.Offset -= 4
	}
	return pos
}

// recordSymbolUsage marks a symbol as used in the current or outer scope.
func (a *Analyzer) recordSymbolUsage(name string, pos token.Position) {
	if a == nil || a.symbols == nil {
		return
	}
	a.symbols.RecordUsage(name, pos)
}

// emitUnusedWarningsOnCompletion must be deferred directly, before restoring
// the current scope. A compiler stop abandons this scope's completion checks;
// rethrow the original panic so the stop boundary (or caller) still handles it.
// Do not consult a.stopped: earlier deferred bodies can finish normally after
// a stop in a later declaration and must retain their completion hints.
func (a *Analyzer) emitUnusedWarningsOnCompletion() {
	if interrupted := recover(); interrupted != nil {
		panic(interrupted)
	}
	a.emitUnusedWarningsForCurrentScope()
}

// emitUnusedWarningsForCurrentScope emits DWScript-style warnings for
// unused locals in the current scope. It intentionally skips parameters,
// constants, read-only bindings, and injected symbols such as Self.
func (a *Analyzer) emitUnusedWarningsForCurrentScope() {
	if !a.symbolDictionaryDiagnosticsEnabled() || a.symbols == nil {
		return
	}
	if a.currentFunction == nil && !a.inLambda {
		return
	}
	if a.currentFunction != nil && (a.currentFunction.Body == nil || a.currentFunction.Body.Truncated) {
		// A routine whose body was cut short by a compiler stop was never
		// left upstream, so the hints for its locals were never made.
		return
	}
	a.emitReferenceVarParamHints()

	candidates := make([]unusedSymbolCandidate, 0)
	a.symbols.symbols.Range(func(name string, sym *Symbol) bool {
		if sym == nil {
			return true
		}
		if sym.SuppressUnusedWarning || sym.IsConst || sym.ReadOnly {
			return true
		}
		if sym.Name == "" || sym.DeclPosition.Line == 0 || sym.DeclPosition.Column == 0 {
			return true
		}
		// Compiler-synthesized names (the implicit enum behind an inline
		// `set of (a, b)`, for instance) are spelled with a leading '$' and must
		// never surface in a diagnostic — the user did not write them.
		if strings.HasPrefix(sym.Name, "$") {
			return true
		}
		if ident.Equal(sym.Name, "Self") {
			return true
		}
		if a.currentFunction != nil && ident.Equal(sym.Name, a.currentFunction.Name.Value) {
			return true
		}
		if len(sym.Usages) > 0 {
			return true
		}

		candidates = append(candidates, unusedSymbolCandidate{
			name: name,
			sym:  sym,
			pos:  sym.DeclPosition,
		})
		return true
	})

	sort.SliceStable(candidates, func(i, j int) bool {
		left := candidates[i].pos
		right := candidates[j].pos
		if left.Line != right.Line {
			return left.Line > right.Line
		}
		if left.Column != right.Column {
			return left.Column > right.Column
		}
		return candidates[i].name > candidates[j].name
	})

	for _, candidate := range candidates {
		if a.hintsLevelAt(candidate.pos) < HintsLevelPedantic {
			continue
		}
		if ident.Equal(candidate.name, "Result") {
			a.addHintAt(candidate.pos, "Result is never used [line: %d, column: %d]",
				candidate.pos.Line, candidate.pos.Column)
			continue
		}
		a.addHintAt(candidate.pos, "Variable \"%s\" declared but not used [line: %d, column: %d]",
			candidate.sym.Name, candidate.pos.Line, candidate.pos.Column)
	}
}

func (a *Analyzer) recordClassFieldUsage(classType *types.ClassType, name string) {
	if classType == nil {
		return
	}
	classType.MarkFieldUsed(name)
}

// recordResolvedSymbolFieldUsage marks a class field used when a bare identifier
// resolved to one of the synthesized field bindings of the enclosing method or
// property-expression scope. Without it, every implicit-Self reference resolves
// through the symbol table, never reaches the currentClass.GetField fallbacks
// that do the marking, and leaves the field looking unused.
func (a *Analyzer) recordResolvedSymbolFieldUsage(sym *Symbol) {
	if a == nil || sym == nil {
		return
	}
	a.recordClassFieldUsage(sym.ClassFieldOwner, sym.Name)
}

func (a *Analyzer) recordClassMethodUsage(classType *types.ClassType, name string) {
	if classType == nil {
		return
	}
	// Name-based access (including an interface implementation or a
	// parenthesis-free call) resolves through ClassType.Methods, which
	// contains the first declaration. Ranked calls credit their own choice.
	if methods := classType.GetMethodOverloads(name); len(methods) != 0 {
		delete(a.unusedPrivateOverloads, methods[0])
	}
	classType.MarkMethodUsed(name)
}

func (a *Analyzer) queueUnusedPrivateClassMembers(classType *types.ClassType) {
	if a == nil || classType == nil {
		return
	}
	if a.pendingClassWarnings == nil {
		a.pendingClassWarnings = make([]*types.ClassType, 0)
	}
	a.pendingClassWarnings = append(a.pendingClassWarnings, classType)
}

func (a *Analyzer) collectUnusedPrivateClassMemberWarnings(classType *types.ClassType) []string {
	// Unlike routine-local hints, private member hints are collected only after
	// the whole compilation completes. Deferred index stops are settled before
	// this collector runs, so a recovered property read can still reach it.
	if a.compileStopped() || !a.symbolDictionaryDiagnosticsEnabled() || classType == nil {
		return nil
	}
	type memberWarning struct {
		message string
		pos     token.Position
	}

	warnings := make([]memberWarning, 0)

	// A rejected overload call does not use any of its private candidates.
	// Retain the existing error suppression for name-based usage records.
	hasErrors := a.hasActualErrors()
	for name, vis := range classType.FieldVisibility {
		if hasErrors || vis != int(ast.VisibilityPrivate) {
			continue
		}
		if classType.FieldUsed(name) {
			continue
		}
		pos, ok := classType.FieldDeclPositions[name]
		if !ok || pos.Line == 0 || pos.Column == 0 {
			continue
		}
		declName := classType.FieldDeclNames[name]
		if declName == "" {
			declName = name
		}
		warnings = append(warnings, memberWarning{
			pos:     pos,
			message: "Private field \"" + declName + "\" declared but never used",
		})
	}

	for name, vis := range classType.MethodVisibility {
		overloads := classType.GetMethodOverloads(name)
		if len(overloads) > 0 && overloads[0].HasOverloadDirective {
			for _, method := range overloads {
				if decl := a.unusedPrivateOverloads[method]; decl != nil {
					warnings = append(warnings, memberWarning{
						pos:     decl.Pos(),
						message: fmt.Sprintf("Private method %q declared but never used", decl.Value),
					})
				}
			}
			continue
		}
		if hasErrors || vis != int(ast.VisibilityPrivate) {
			continue
		}
		if classType.MethodUsed(name) {
			continue
		}
		pos, ok := classType.MethodDeclPositions[name]
		if !ok || pos.Line == 0 || pos.Column == 0 {
			continue
		}
		declName := classType.MethodDeclNames[name]
		if declName == "" {
			declName = name
		}
		warnings = append(warnings, memberWarning{
			pos:     pos,
			message: "Private method \"" + declName + "\" declared but never used",
		})
	}

	sort.SliceStable(warnings, func(i, j int) bool {
		left := warnings[i].pos
		right := warnings[j].pos
		if left.Line != right.Line {
			return left.Line < right.Line
		}
		if left.Column != right.Column {
			return left.Column < right.Column
		}
		return warnings[i].message < warnings[j].message
	})

	out := make([]string, 0, len(warnings))
	for _, warning := range warnings {
		if a.hintsLevelAt(warning.pos) < HintsLevelPedantic {
			continue
		}
		out = append(out, fmt.Sprintf("Hint: %s [line: %d, column: %d]",
			warning.message, warning.pos.Line, warning.pos.Column))
	}

	return out
}
