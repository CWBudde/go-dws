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

// ShareUnitMemberUsage lets a resolved use in one source credit a declaration
// in another. Each analyzer still owns its pending types and hint positions.
func (a *Analyzer) ShareUnitMemberUsage(main *Analyzer) {
	if !main.symbolDictionaryDiagnosticsEnabled() {
		return
	}
	if main.unusedRecordFields == nil {
		main.unusedRecordFields = make(map[*types.RecordType]map[string]*ast.Identifier)
	}
	a.unusedRecordFields = main.unusedRecordFields
}

// Keep the declaration on the candidate. A field in another record or an
// imported unit may have the same spelling and even the same position.
func (a *Analyzer) trackPrivateRecordField(owner *types.RecordType, field *ast.Identifier) {
	if a.currentFunction != nil || !a.symbolDictionaryDiagnosticsEnabled() {
		return
	}
	if a.unusedRecordFields == nil {
		a.unusedRecordFields = make(map[*types.RecordType]map[string]*ast.Identifier)
	}
	if a.unusedRecordFields[owner] == nil {
		a.pendingPrivateTypes = append(a.pendingPrivateTypes, owner)
		a.unusedRecordFields[owner] = make(map[string]*ast.Identifier)
	}
	a.unusedRecordFields[owner][ident.Normalize(field.Value)] = field
}

func (a *Analyzer) useRecordField(owner *types.RecordType, name string) {
	if fields := a.unusedRecordFields[owner]; fields != nil && name != "" {
		delete(fields, ident.Normalize(name))
	}
}

// A bare reference marks only the resolved field binding. Parameters and
// locals that shadow a field carry neither owner.
func (a *Analyzer) recordResolvedSymbolFieldUsage(sym *Symbol) {
	if a == nil || sym == nil {
		return
	}
	a.recordClassFieldUsage(sym.ClassFieldOwner, sym.Name)
	a.useRecordField(sym.recordFieldOwner, sym.Name)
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

// PrivateMemberHint is a declaration that has no reference when the entire
// compilation finishes. Imported units retain their own source positions.
type PrivateMemberHint struct {
	Message string
	Pos     token.Position
}

func (h PrivateMemberHint) String() string {
	return fmt.Sprintf("Hint: %s [line: %d, column: %d]", h.Message, h.Pos.Line, h.Pos.Column)
}

// TakePrivateMemberHints settles the pending types in declaration order.
// The frontend waits for the main script before collecting a unit's hints.
func (a *Analyzer) TakePrivateMemberHints() []PrivateMemberHint {
	defer func() {
		a.pendingPrivateTypes = nil
		a.unusedRecordFields = nil
	}()
	if a.compileStopped() || !a.symbolDictionaryDiagnosticsEnabled() {
		return nil
	}
	var out []PrivateMemberHint
	hasErrors := a.hasActualErrors()
	for _, owner := range a.pendingPrivateTypes {
		var warnings []PrivateMemberHint
		switch typ := owner.(type) {
		case *types.RecordType:
			if !hasErrors {
				for _, field := range a.unusedRecordFields[typ] {
					warnings = append(warnings, PrivateMemberHint{
						Pos: field.Pos(), Message: fmt.Sprintf("Private field %q declared but never used", field.Value),
					})
				}
			}
		case *types.ClassType:
			if !hasErrors {
				warnings = unusedPrivateClassFields(typ)
			}
			warnings = append(warnings, a.unusedPrivateClassMethods(typ, hasErrors)...)
		}
		sortPrivateHints(warnings)
		for _, hint := range warnings {
			if a.hintsLevelAt(hint.Pos) >= HintsLevelPedantic {
				out = append(out, hint)
			}
		}
	}
	return out
}

func unusedPrivateClassFields(classType *types.ClassType) []PrivateMemberHint {
	var warnings []PrivateMemberHint
	for name, vis := range classType.FieldVisibility {
		if vis != int(ast.VisibilityPrivate) {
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
		warnings = append(warnings, PrivateMemberHint{
			Pos:     pos,
			Message: "Private field \"" + declName + "\" declared but never used",
		})
	}

	return warnings
}

func (a *Analyzer) unusedPrivateClassMethods(classType *types.ClassType, hasErrors bool) []PrivateMemberHint {
	var warnings []PrivateMemberHint
	for name, vis := range classType.MethodVisibility {
		overloads := classType.GetMethodOverloads(name)
		if len(overloads) > 0 && overloads[0].HasOverloadDirective {
			for _, method := range overloads {
				if decl := a.unusedPrivateOverloads[method]; decl != nil {
					warnings = append(warnings, PrivateMemberHint{
						Pos:     decl.Pos(),
						Message: fmt.Sprintf("Private method %q declared but never used", decl.Value),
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
		warnings = append(warnings, PrivateMemberHint{
			Pos:     pos,
			Message: "Private method \"" + declName + "\" declared but never used",
		})
	}

	return warnings
}

func sortPrivateHints(warnings []PrivateMemberHint) {
	sort.SliceStable(warnings, func(i, j int) bool {
		left := warnings[i].Pos
		right := warnings[j].Pos
		if left.Line != right.Line {
			return left.Line < right.Line
		}
		if left.Column != right.Column {
			return left.Column < right.Column
		}
		return warnings[i].Message < warnings[j].Message
	})
}
