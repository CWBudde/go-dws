package bytecode

import (
	"fmt"
	"strings"

	"github.com/cwbudde/go-dws/internal/backend"
	"github.com/cwbudde/go-dws/internal/backend/compiled/rt"
	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// Lowering reserves these names for a unit's three top-level sections.
// Recompute the same classification for a freshly loaded DWC module.
func unitPhase(f *ir.Function) backend.UnitPhase {
	if f.Unit == "" || f.Builtin {
		return 0
	}
	prefix, name, ok := strings.Cut(f.Name, "_")
	if !ok || !ident.Equal(name, f.Unit) {
		return 0
	}
	switch prefix {
	case "$declare":
		return backend.UnitDeclaration
	case "$init":
		return backend.UnitInitialization
	case "$final":
		return backend.UnitFinalization
	}
	return 0
}

type unitFailure struct {
	cause   *rt.Exception
	section *routine
}

func (u *unitFailure) annotate(f *backend.Failure) {
	f.UnitPhase = u.section.phase
	kind := "error"
	if u.cause.UserRaised() || u.cause.Position.Routine != "" {
		kind = "exception"
	}
	switch f.UnitPhase {
	case backend.UnitDeclaration:
		if kind == "exception" {
			kind += " while"
		}
		kind += " importing symbols from"
	case backend.UnitInitialization:
		kind += " in initialization of"
	case backend.UnitFinalization:
		kind += " in finalization of"
	}
	f.Message = fmt.Sprintf("%s unit '%s': %s", kind, u.section.unit, f.Message)
}
