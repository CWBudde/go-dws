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
	if main.unusedPrivateMethods == nil {
		main.unusedPrivateMethods = make(map[*types.MethodInfo]*ast.Identifier)
	}
	a.unusedPrivateMethods = main.unusedPrivateMethods
}

// Keep the declaration on the candidate. A field in another record or an
// imported unit may have the same spelling and even the same position.
func (a *Analyzer) trackPrivateRecordField(owner *types.RecordType, field *ast.Identifier) {
	if a.currentFunction != nil || !a.symbolDictionaryDiagnosticsEnabled() {
		return
	}
	a.queuePrivateRecord(owner)
	a.unusedRecordFields[owner][ident.Normalize(field.Value)] = field
}

func (a *Analyzer) queuePrivateRecord(owner *types.RecordType) {
	if a.unusedRecordFields == nil {
		a.unusedRecordFields = make(map[*types.RecordType]map[string]*ast.Identifier)
	}
	if a.unusedRecordFields[owner] == nil {
		a.pendingPrivateTypes = append(a.pendingPrivateTypes, owner)
		a.unusedRecordFields[owner] = make(map[string]*ast.Identifier)
	}
}

func (a *Analyzer) trackPrivateMethod(owner types.Type, info *types.MethodInfo, decl *ast.FunctionDecl) {
	if decl.Visibility != ast.VisibilityPrivate || decl.ClassName != nil ||
		a.currentFunction != nil || !a.symbolDictionaryDiagnosticsEnabled() {
		return
	}
	if record, ok := owner.(*types.RecordType); ok {
		a.queuePrivateRecord(record)
	}
	if a.unusedPrivateMethods == nil {
		a.unusedPrivateMethods = make(map[*types.MethodInfo]*ast.Identifier)
	}
	a.unusedPrivateMethods[info] = decl.Name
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
	// A ranked call, even one without parentheses, credits its selected
	// overload in bindMemberOverload. Do not also credit the first one.
	if methods := classType.GetMethodOverloads(name); len(methods) == 1 {
		delete(a.unusedPrivateMethods, methods[0])
	}
}

// recordMethodSignatureUsage finds the declaration selected by GetMethod.
// Only its owner supplies class flags and only this overload is referenced.
func (a *Analyzer) recordMethodSignatureUsage(class *types.ClassType, name string, signature *types.FunctionType) *types.ClassType {
	for owner := class; owner != nil; owner = owner.Parent {
		for _, method := range owner.GetMethodOverloads(name) {
			if method.Signature == signature {
				delete(a.unusedPrivateMethods, method)
				return owner
			}
		}
	}
	return class
}

// PrivateMemberHint is a declaration that has no reference when the entire
// compilation finishes. Imported units retain their own source positions.
type PrivateMemberHint struct {
	Message string
	name    string
	Pos     token.Position
}

func unusedMember(kind, name string, pos token.Position) PrivateMemberHint {
	return PrivateMemberHint{
		Pos: pos, name: ident.Normalize(name), Message: fmt.Sprintf("Private %s %q declared but never used", kind, name),
	}
}

func (h PrivateMemberHint) String() string {
	return fmt.Sprintf("Hint: %s [line: %d, column: %d]", h.Message, h.Pos.Line, h.Pos.Column)
}

// reportPrivateMemberHints walks the main table or a unit's public and
// implementation tables separately, as in HintUnusedPrivateSymbols.
// The main script's final hint level also governs imported declarations.
func (a *Analyzer) reportPrivateMemberHints(end token.Position) {
	defer func() {
		a.pendingPrivateTypes = nil
		a.privateUnitBoundary = 0
		a.unusedRecordFields = nil
		a.unusedPrivateMethods = nil
	}()
	if a.compileStopped() || !a.symbolDictionaryDiagnosticsEnabled() || a.hintsLevelAt(end) < HintsLevelNormal {
		return
	}
	a.reportPrivateTable(a.pendingPrivateTypes[:a.privateUnitBoundary])
	a.reportPrivateTable(a.pendingPrivateTypes[a.privateUnitBoundary:])
}

func privateOwnerName(typ types.Type) string {
	switch t := typ.(type) {
	case *types.ClassType:
		return ident.Normalize(t.Name)
	case *types.RecordType:
		return ident.Normalize(t.Name)
	}
	return ""
}

func (a *Analyzer) reportPrivateTable(owners []types.Type) {
	// FindLocal maintains a name-sorted table. Its enumerator starts at
	// Count and decrements before returning each symbol.
	sort.SliceStable(owners, func(i, j int) bool {
		return privateOwnerName(owners[i]) > privateOwnerName(owners[j])
	})
	for _, owner := range owners {
		var warnings []PrivateMemberHint
		switch typ := owner.(type) {
		case *types.RecordType:
			for _, field := range a.unusedRecordFields[typ] {
				warnings = append(warnings, unusedMember("field", field.Value, field.Pos()))
			}
			warnings = a.appendPrivateMethods(warnings, typ.MethodOverloads)
			warnings = a.appendPrivateMethods(warnings, typ.ClassMethodOverloads)
		case *types.ClassType:
			warnings = unusedPrivateClassFields(typ)
			warnings = a.appendPrivateMethods(warnings, typ.MethodOverloads)
			warnings = a.appendPrivateMethods(warnings, typ.ConstructorOverloads)
		}
		sortPrivateHints(warnings)
		for _, hint := range warnings {
			a.addStructuredError(&SemanticError{
				Type: HintUnusedPrivateMember, Severity: SeverityHint, Pos: hint.Pos, Message: hint.Message,
			})
		}
	}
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
		warnings = append(warnings, unusedMember("field", declName, pos))
	}

	return warnings
}

func (a *Analyzer) appendPrivateMethods(warnings []PrivateMemberHint, methods map[string][]*types.MethodInfo) []PrivateMemberHint {
	for _, overloads := range methods {
		for _, method := range overloads {
			if decl := a.unusedPrivateMethods[method]; decl != nil {
				warnings = append(warnings, unusedMember("method", decl.Value, decl.Pos()))
			}
		}
	}

	return warnings
}

func sortPrivateHints(warnings []PrivateMemberHint) {
	sort.SliceStable(warnings, func(i, j int) bool {
		if warnings[i].name != warnings[j].name {
			return warnings[i].name > warnings[j].name
		}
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
