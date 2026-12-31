package frontend

import (
	"sort"
	"strings"

	"github.com/cwbudde/go-dws/internal/parser"
)

// restoreDeclarationDiagnosticOrder places visibility and legacy modifier diagnostics,
// recovered names, semicolons and parser stops at their source boundaries. Other diagnostics
// retain their relative order, including child-first errors and deferred checks.
// Pass diagnostics from one source before merging imported units.
func restoreDeclarationDiagnosticOrder(diags []Diagnostic) {
	// A token may fail several consecutive expectations. Move the whole
	// group with the parser stop, so earlier hints precede all of them.
	var stop *Diagnostic
	for i := range diags {
		if diags[i].Phase == PhaseParsing && diags[i].Stop {
			stop = &diags[i]
			break
		}
	}
	boundaries := make([]Diagnostic, 0)
	remaining := make([]Diagnostic, 0, len(diags))
	for _, diag := range diags {
		atStop := diag.Phase == PhaseParsing && stop != nil && diag.position() == stop.position()
		missingName := diag.Phase == PhaseParsing && diag.Code == parser.ErrExpectedIdent && diag.Message == "Name expected"
		missingSemi := diag.Phase == PhaseParsing && diag.Code == parser.ErrMissingSemicolon
		// Punctuation at a deferred boundary already follows the semantic
		// check at that token. Keep it together and ahead of completion hints.
		if diag.boundaryFollowup && !diag.lexerDirective {
			remaining = append(remaining, diag)
			continue
		}
		if isDeclarationBoundaryDiagnostic(diag) || atStop || missingName || missingSemi || diag.boundaryFollowup {
			boundaries = append(boundaries, diag)
		} else {
			remaining = append(remaining, diag)
		}
	}
	sort.SliceStable(boundaries, func(i, j int) bool {
		return diagnosticPositionBefore(boundaries[i], boundaries[j])
	})
	for _, boundary := range boundaries {
		at := len(remaining)
		for i, diag := range remaining {
			if diagnosticDeferredBucket(diag) != 0 ||
				(diag.Line > 0 && diagnosticPositionBefore(boundary, diag)) {
				at = i
				break
			}
		}
		remaining = append(remaining, Diagnostic{})
		copy(remaining[at+1:], remaining[at:])
		remaining[at] = boundary
	}
	copy(diags, remaining)
}

func diagnosticPositionBefore(left, right Diagnostic) bool {
	return left.Line < right.Line || (left.Line == right.Line && left.Column < right.Column)
}

func isDeclarationBoundaryDiagnostic(diag Diagnostic) bool {
	if diag.Phase != PhaseSemantic {
		return false
	}
	return strings.HasPrefix(diag.Render(), "Hint: OF OBJECT modifier is legacy") ||
		strings.HasPrefix(diag.Render(), "Hint: REFERENCE TO modifier is legacy") ||
		strings.HasPrefix(diag.Render(), "Hint: Redundant specifier, visibility is already ") ||
		diag.Message == `Helpers do not supported "protected" visibility specifier` ||
		diag.Message == `Records do not supported "protected" visibility specifier`
}
