package dwscript

import (
	"fmt"
	"maps"
	"strings"

	"github.com/cwbudde/go-dws/internal/frontend"
	"github.com/cwbudde/go-dws/internal/interp"
	"github.com/cwbudde/go-dws/internal/semantic"
	"github.com/cwbudde/go-dws/internal/sourcefs"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/internal/units"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// HostUnit is a checked, in-memory DWScript unit. Source is a complete unit
// declaration with a matching Name. Its uses clauses name dependencies,
// its interface declares exports and its implementation can hide helpers.
// Implicit imports the unit into scripts and file-backed units automatically.
// Registered units always spell out their own imports.
//
// Bindings maps each top-level external routine to its Go implementation
// by external name (the routine name unless aliased). Names are local to
// this unit and case insensitive. The same Go types as [Engine.RegisterFunction]
// are supported for fixed parameters.
type HostUnit struct {
	Bindings map[string]any
	Name     string
	Source   string
	Implicit bool
}

func validUnitName(name string) bool {
	for part := range strings.SplitSeq(name, ".") {
		if !validHostName(part) {
			return false
		}
	}
	return true
}

// RegisterUnit checks a complete unit and its Go bindings before making it
// available to subsequent compilations. Register dependencies first, before
// concurrent engine use. Registration never executes script code. Bindings
// may run concurrently. With [WithCapabilities], grant each loaded unit by
// name in [Capabilities.HostUnits] on the executing engine.
func (e *Engine) RegisterUnit(unit HostUnit) error {
	if !validUnitName(unit.Name) || semantic.IsImplicitUnit(unit.Name) {
		return fmt.Errorf("invalid host unit name %q", unit.Name)
	}
	key := ident.Normalize(unit.Name)
	if _, found := e.hostUnits[key]; found {
		return fmt.Errorf("host unit %q is already registered", unit.Name)
	}
	if !e.options.TypeCheck {
		return fmt.Errorf("host units require type checking")
	}
	opts := e.compileOptions("")
	opts.SourceRoots = &sourcefs.Roots{}
	opts.UnitSearchPaths = nil
	opts.HostUnits = units.HostSources{Sources: maps.Clone(e.hostSources.Sources)}
	if opts.HostUnits.Sources == nil {
		opts.HostUnits.Sources = map[string]string{}
	}
	opts.HostUnits.Sources[key] = unit.Source
	compiled := frontend.CompileWithOptions("uses "+unit.Name+";", opts)
	if compiled.HasFatalDiagnostics() || !compiled.SemanticSuccessful {
		return fmt.Errorf("register host unit %q: %w", unit.Name, compileErrorFromFrontend(compiled))
	}
	parsed, ok := compiled.UnitRegistry.GetUnit(unit.Name)
	if !ok || !parsed.Host {
		return fmt.Errorf("missing host unit %q", unit.Name)
	}
	bindings, err := unit.checkBindings(parsed, compiled.SemanticInfo)
	if err != nil {
		return fmt.Errorf("register host unit %q: %w", unit.Name, err)
	}

	// Commit only after the last declaration has been checked.
	if e.hostUnits == nil {
		e.hostUnits = make(map[string]map[string]interp.ExternalFunctionWrapper)
	}
	e.hostUnits[key] = bindings
	e.hostSources.Sources = opts.HostUnits.Sources
	if unit.Implicit {
		e.hostSources.Implicit = append(e.hostSources.Implicit, unit.Name)
	}
	return nil
}

func (u HostUnit) checkBindings(unit *units.Unit, info *ast.SemanticInfo) (map[string]interp.ExternalFunctionWrapper, error) {
	// These exact host units consume checked declarations and script
	// values directly in the evaluator. Neither uses Go FFI bindings.
	if unit.IsScriptRTTI() || unit.IsBigIntegers() {
		if len(u.Bindings) != 0 {
			return nil, fmt.Errorf("%s does not accept Go bindings", unit.Name)
		}
		return nil, nil
	}
	pending := make(map[string]any, len(u.Bindings))
	for name, fn := range u.Bindings {
		key := ident.Normalize(name)
		if _, ok := pending[key]; ok {
			return nil, fmt.Errorf("duplicate binding %q", name)
		}
		pending[key] = fn
	}
	bound := make(map[string]interp.ExternalFunctionWrapper, len(pending))
	for _, section := range []*ast.BlockStatement{unit.InterfaceSection, unit.ImplementationSection} {
		if section == nil {
			continue
		}
		for _, stmt := range section.Statements {
			decl, ok := stmt.(*ast.FunctionDecl)
			if !ok || !decl.IsExternal {
				continue
			}
			sig, ok := info.GetResolvedType(decl).(*types.FunctionType)
			if !ok {
				return nil, fmt.Errorf("missing signature for %s", decl.Name.Value)
			}
			name := sig.ExternalName
			key := ident.Normalize(name)
			fn, ok := pending[key]
			if !ok {
				return nil, fmt.Errorf("missing or repeated binding for %q", name)
			}
			wrapper, err := wrapFunction(name, fn)
			if err != nil {
				return nil, err
			}
			// A declared routine passes the final array as one argument.
			want := *sig
			want.IsVariadic = false
			if !matchesHostSignature(&want, wrapper.functionType) {
				return nil, fmt.Errorf("incompatible signature for %q: declared %s, got %s", name, sig, wrapper.functionType)
			}
			wrapper.unit = true
			bound[key] = wrapper
			delete(pending, key)
		}
	}
	for name := range pending {
		return nil, fmt.Errorf("no external declaration for %q", name)
	}
	return bound, nil
}

func (e *Engine) validateHostUnits(loaded []*units.Unit) error {
	for _, unit := range loaded {
		source, ok := e.hostSources.Sources[unit.NormalizedName()]
		if !ok {
			return &RuntimeError{Message: fmt.Sprintf("host unit %q is not registered", unit.Name)}
		}
		if source != unit.Source {
			return &RuntimeError{Message: fmt.Sprintf("host unit %q has incompatible declarations", unit.Name)}
		}
		if err := e.access.CheckHostUnit(unit.Name); err != nil {
			return &RuntimeError{Message: err.Error()}
		}
	}
	return nil
}
