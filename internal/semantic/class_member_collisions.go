package semantic

import (
	"fmt"
	"sort"

	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// Member signatures are installed by kind, but a collision names the earlier
// member in source order. Keep the first field or property for later lookup.
// A method hidden by a conflicting field or property no longer needs a body.
func (a *Analyzer) checkClassMemberCollisions(decl *ast.ClassDecl, owner *types.ClassType) map[*ast.Identifier]bool {
	seen := existingClassMembers(owner)
	var conflicts map[*ast.Identifier]bool
	for _, current := range classMembersInOrder(decl) {
		key := ident.Normalize(current.name)
		prev, found := seen[key]
		if !found && current.kind == "class" {
			a.checkNestedClassShadow(current.id)
		}
		// Nested classes can complete a forward or merge partial bodies.
		// The class declaration handles both cases and genuine redefinitions.
		if !found || (prev.kind == current.kind && (current.kind == "method" || current.kind == "class")) {
			seen[key] = current
			continue
		}
		// Class variable registration already diagnoses duplicate names.
		if prev.kind == "class variable" && current.kind == prev.kind {
			continue
		}
		err := NewGenericError(current.id.Pos(), current.collisionMessage(prev))
		err.Type = ErrorMemberCollision
		a.addStructuredError(err)
		if conflicts == nil {
			conflicts = make(map[*ast.Identifier]bool)
		}
		if current.kind != "method" {
			conflicts[current.id] = true
		}
		if prev.kind == "method" && !current.isType() {
			if prev.id == nil {
				a.suppressConflictingForward(owner, prev.name)
			} else {
				conflicts[prev.id] = true
			}
		}
	}
	return conflicts
}

func (a *Analyzer) checkNestedClassShadow(id *ast.Identifier) {
	if _, shadow := a.symbols.declarations.find(id.Value); shadow {
		pos := id.Pos()
		a.addHintAt(pos, `Name "%s" could be ambiguous in its scope context [line: %d, column: %d]`, id.Value, pos.Line, pos.Column)
	}
}

// A method in an earlier partial declaration has already been registered.
func (a *Analyzer) suppressConflictingForward(owner *types.ClassType, name string) {
	for i := len(a.forwardMethodOrder) - 1; i >= 0; i-- {
		pending := &a.forwardMethodOrder[i]
		if pending.class == owner && ident.Equal(pending.name, name) {
			pending.reported = true
			return
		}
	}
}

type classMemberName struct {
	id   *ast.Identifier
	name string
	kind string
}

func (m classMemberName) isType() bool {
	return m.kind == "type" || m.kind == "class"
}

// ReadTypeDecl checks the new spelling. Other members report the name
// already stored in the class's symbol table.
func (m classMemberName) collisionMessage(prev classMemberName) string {
	switch {
	case m.isType():
		return fmt.Sprintf(`Name "%s" already exists`, m.name)
	case prev.isType():
		return fmt.Sprintf(`Name "%s" already exists`, prev.name)
	default:
		return fmt.Sprintf(`There is already a %s with name "%s"`, prev.kind, prev.name)
	}
}

func existingClassMembers(owner *types.ClassType) map[string]classMemberName {
	seen := make(map[string]classMemberName)
	for name := range owner.Constants {
		seen[ident.Normalize(name)] = classMemberName{name: name, kind: "class const"}
	}
	for key, name := range owner.ClassVarDeclNames {
		seen[key] = classMemberName{name: name, kind: "class variable"}
	}
	for name := range owner.Fields {
		seen[ident.Normalize(name)] = classMemberName{name: name, kind: "field"}
	}
	for name := range owner.Properties {
		seen[ident.Normalize(name)] = classMemberName{name: name, kind: "property"}
	}
	for key, name := range owner.MethodDeclNames {
		seen[key] = classMemberName{name: name, kind: "method"}
	}
	return seen
}

func nestedTypeMember(stmt ast.Statement) classMemberName {
	switch n := stmt.(type) {
	case *ast.ClassDecl:
		return classMemberName{n.Name, n.Name.Value, "class"}
	case *ast.TypeDeclaration:
		return classMemberName{n.Name, n.Name.Value, "type"}
	}
	return classMemberName{}
}

func classMembersInOrder(decl *ast.ClassDecl) []classMemberName {
	entries := make([]classMemberName, 0, len(decl.Fields)+len(decl.Properties)+len(decl.Methods))
	for _, nested := range decl.NestedTypes {
		if member := nestedTypeMember(nested); member.id != nil {
			entries = append(entries, member)
		}
	}
	for _, c := range decl.Constants {
		entries = append(entries, classMemberName{c.Name, c.Name.Value, "class const"})
	}
	for _, f := range decl.Fields {
		kind := "field"
		if f.IsClassVar {
			kind = "class variable"
		}
		entries = append(entries, classMemberName{f.Name, f.Name.Value, kind})
	}
	for _, p := range decl.Properties {
		entries = append(entries, classMemberName{p.Name, p.Name.Value, "property"})
	}
	for _, m := range decl.Methods {
		entries = append(entries, classMemberName{m.Name, m.Name.Value, "method"})
	}
	sort.SliceStable(entries, func(i, j int) bool { return sourcePositionBefore(entries[i].id.Pos(), entries[j].id.Pos()) })
	return entries
}
