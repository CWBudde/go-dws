package semantic

import (
	"slices"
	"strings"

	"github.com/cwbudde/go-dws/pkg/ast"
)

// unitReceiver resolves the entire receiver before analyzing individual member
// reads. In A.B.F with both A and A.B imported, B is part of the unit name.
// A lexical declaration of A hides the whole namespace.
func (a *Analyzer) unitReceiver(object ast.Expression) (string, *SymbolTable) {
	if len(a.unitSymbols) == 0 {
		return "", nil
	}
	var name string
	switch node := object.(type) {
	case *ast.Identifier:
		name = node.Value
	case *ast.MemberAccessExpression:
		var parts []string
		for {
			if node.Member == nil {
				return "", nil
			}
			parts = append(parts, node.Member.Value)
			parent, nested := node.Object.(*ast.MemberAccessExpression)
			if !nested {
				break
			}
			node = parent
		}
		root, ok := node.Object.(*ast.Identifier)
		if !ok {
			return "", nil
		}
		if symbol, found := a.symbols.resolveIdentity(root.Value, true); found && !symbol.isUnitName {
			return "", nil
		}
		parts = append(parts, root.Value)
		slices.Reverse(parts)
		name = strings.Join(parts, ".")
	default:
		return "", nil
	}
	unit, active := a.importedUnitNamespace(name)
	if !active {
		return "", nil
	}
	a.semanticInfo.SetUnitReceiver(object, name)
	return name, unit
}

// resolveUnitMember binds the public declaration selected by unitReceiver.
// The receiver keeps its source spelling, while storage uses its declaring unit.
func (a *Analyzer) resolveUnitMember(name string, unit *SymbolTable, member *ast.Identifier) *Symbol {
	sym, found := unit.Resolve(member.Value)
	if !found {
		a.addCompilerStop(NewUnknownNameError(member.Pos(), name+"."+member.Value))
	}
	if sym.storageUnit != "" {
		a.semanticInfo.SetUnitStorage(member, sym.storageUnit)
	}
	return sym
}

// ReadName precedes ReadArguments even when the latter never completes.
// Retain the lookup and any qualifier hint without selecting an overload.
func (a *Analyzer) bindTruncatedUnitCall(object ast.Expression, member *ast.Identifier) bool {
	if name, unit := a.unitReceiver(object); unit != nil {
		// A type cast also starts with a unit-local name. Its declaration
		// need not have an entry in the unit's table of callable values.
		if _, found := unit.findLocalIdentity(member.Value); !found {
			a.addCompilerStop(NewUnknownNameError(member.Pos(), name+"."+member.Value))
		}
		return true
	}
	if unit := a.builtinNamespace(object); unit != "" {
		a.bindUnitBuiltin(unit, object, member, 0)
		return true
	}
	return false
}

// unitMember returns the export named by a unit-qualified expression, or nil
// when the receiver is not a unit or has no such public declaration.
func (a *Analyzer) unitMember(expr *ast.MemberAccessExpression) *Symbol {
	if expr.Member == nil {
		return nil
	}
	if _, unit := a.unitReceiver(expr.Object); unit != nil {
		if sym, found := unit.Resolve(expr.Member.Value); found {
			return sym
		}
	}
	return nil
}

func isWritableUnitMember(sym *Symbol) bool {
	// Manually provided symbol tables may have no source unit metadata.
	return sym.Type != nil && !sym.IsOverloadSet && !sym.IsEnumTypeName &&
		!sym.IsRecordTypeName && sym.EnumElement == nil && isWritableVarSymbol(sym)
}
