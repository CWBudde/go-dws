package units

import (
	"fmt"
	"slices"

	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
	"github.com/cwbudde/go-dws/pkg/token"
)

// InterfaceCycle identifies the uses token that closes an interface-only loop.
type InterfaceCycle struct {
	Owner     *Unit
	Reference *ast.Identifier
}

func (c *InterfaceCycle) Error() string {
	return fmt.Sprintf("circular dependency from unit %q to %q", c.Owner.Name, c.Reference.Value)
}

// publicImports includes implicit sections, which publish all declarations.
func (u *Unit) publicImports() []*ast.Identifier {
	imports := sectionImports(nil, u.InterfaceSection)
	if impl := u.ImplementationSection; impl != nil && impl.Token.Type != token.IMPLEMENTATION {
		imports = sectionImports(imports, impl)
	}
	return imports
}

// finishLoad validates interfaces independently of the order in which the
// implementation imports were discovered. Roll back incomplete graphs.
func (r *UnitRegistry) finishLoad(start int, loadErr error) error {
	if len(r.registrationOrder) == start {
		return loadErr
	}
	added := r.registrationOrder[start:]
	if loadErr == nil {
		loadErr = r.checkInterfaces(added)
	}
	if loadErr != nil {
		for _, name := range added {
			r.units.Delete(name)
		}
		r.registrationOrder = r.registrationOrder[:start]
		return loadErr
	}
	r.propagateRecovery(added)
	if r.sources != nil {
		return nil // Cache validation uses unscoped host metadata.
	}
	for _, name := range added {
		unit, _ := r.GetUnit(name)
		if !unit.Implicit && !unit.Host && unit.RecoveryError == nil {
			r.cache.Put(ident.Normalize(name), unit, unit.FilePath)
		} else {
			r.InvalidateCache(name)
		}
	}
	return nil
}

func (r *UnitRegistry) checkInterfaces(added []string) error {
	active := make(map[*Unit]bool)
	done := make(map[*Unit]bool)
	var visit func(*Unit) error
	visit = func(unit *Unit) error {
		if done[unit] {
			return nil
		}
		active[unit] = true
		for _, ref := range unit.publicImports() {
			dep, ok := r.GetUnit(ref.Value)
			if !ok {
				return fmt.Errorf("unit %q depends on unloaded unit %q", unit.Name, ref.Value)
			}
			if active[dep] {
				return &InterfaceCycle{Owner: unit, Reference: ref}
			}
			if err := visit(dep); err != nil {
				return err
			}
		}
		delete(active, unit)
		done[unit] = true
		return nil
	}
	for _, name := range slices.Backward(added) {
		unit, _ := r.GetUnit(name)
		if err := visit(unit); err != nil {
			return err
		}
	}
	return nil
}

// orderingDependencies keeps every interface edge and all implementation
// dependencies outside a cycle. Within a cycle, only interfaces must precede
// the importer. The full Uses list remains available for lookup.
func (r *UnitRegistry) orderingDependencies(unit *Unit) []string {
	if unit.ImplementationSection == nil || unit.ImplementationSection.Token.Type != token.IMPLEMENTATION {
		return unit.Uses
	}
	public := make(map[string]bool)
	for _, ref := range unit.publicImports() {
		public[ident.Normalize(ref.Value)] = true
	}
	return slices.DeleteFunc(slices.Clone(unit.Uses), func(name string) bool {
		return !public[ident.Normalize(name)] && r.reaches(name, unit, make(map[*Unit]bool))
	})
}

func (r *UnitRegistry) reaches(name string, target *Unit, seen map[*Unit]bool) bool {
	unit, ok := r.GetUnit(name)
	if !ok || seen[unit] {
		return false
	}
	if unit == target {
		return true
	}
	seen[unit] = true
	for _, dep := range unit.Uses {
		if r.reaches(dep, target, seen) {
			return true
		}
	}
	return false
}

// propagateRecovery prevents strict loads from reusing any importer of a
// recovered unit, including peers discovered before a back edge was resolved.
func (r *UnitRegistry) propagateRecovery(added []string) {
	importers := make(map[*Unit][]*Unit)
	var invalid []*Unit
	for _, name := range added {
		unit, _ := r.GetUnit(name)
		for _, dep := range unit.Uses {
			child, _ := r.GetUnit(dep)
			if child != nil && child.RecoveryError != nil && len(importers[child]) == 0 {
				invalid = append(invalid, child)
			}
			importers[child] = append(importers[child], unit)
		}
	}
	for len(invalid) > 0 {
		child := invalid[0]
		invalid = invalid[1:]
		for _, parent := range importers[child] {
			if parent.RecoveryError == nil {
				parent.RecoveryError = fmt.Errorf("failed to load dependency '%s' for unit '%s': %w", child.Name, parent.Name, child.RecoveryError)
				invalid = append(invalid, parent)
			}
		}
	}
}
