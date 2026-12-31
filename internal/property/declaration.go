// Package property builds the declaration metadata shared by semantic
// analysis and the unchecked evaluator. Each caller resolves its own types.
package property

import (
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/token"
)

// IndexNames returns the declared names in argument order.
func IndexNames(params []*ast.Parameter) []string {
	if len(params) == 0 {
		return nil
	}
	names := make([]string, 0, len(params))
	for _, param := range params {
		if param == nil || param.Name == nil {
			continue
		}
		names = append(names, param.Name.Value)
	}
	return names
}

// IndexModes preserves value, const and var for each declared index.
func IndexModes(params []*ast.Parameter) []types.PropertyIndexMode {
	if len(params) == 0 {
		return nil
	}
	modes := make([]types.PropertyIndexMode, len(params))
	for i, param := range params {
		if param == nil {
			continue
		}
		if param.ByRef {
			modes[i] = types.PropertyIndexVar
		} else if param.IsConst {
			modes[i] = types.PropertyIndexConst
		}
	}
	return modes
}

// RecordInfo retains the original accessor bodies, including those from
// inline and anonymous records, for use in their declaring scope.
func RecordInfo(prop *ast.RecordPropertyDecl, typ types.Type, indices []types.Type) *types.RecordPropertyInfo {
	info := &types.RecordPropertyInfo{
		Name: prop.Name.Value, Type: typ, Visibility: int(prop.Visibility),
		ReadField: prop.ReadField, WriteField: prop.WriteField,
		IsDefault: prop.IsDefault, IsIndexed: len(prop.IndexParams) > 0,
		IsClassProperty: prop.IsClassProperty, ExternalName: prop.ExternalName,
		DeprecatedMessage: prop.DeprecatedMessage, IsDeprecated: prop.IsDeprecated,
		IndexParamTypes: indices, IndexParamNames: IndexNames(prop.IndexParams),
		IndexParamModes: IndexModes(prop.IndexParams),
	}
	if prop.ReadField != "" {
		info.ReadKind = types.PropAccessField
	} else if prop.ReadExpr != nil {
		info.ReadKind, info.ReadExpr = types.PropAccessExpression, prop.ReadExpr
	}
	if prop.WriteField != "" {
		info.WriteKind = types.PropAccessField
	} else if prop.WriteStmt != nil {
		info.WriteKind, info.WriteExpr = types.PropAccessExpression, prop.WriteStmt
	}
	return info
}

// RecordIndex binds a single bracket group. Select each direction
// separately since forwarding may lead to two distinct declarations.
func RecordIndex(receiver ast.Expression, owner *types.RecordType, prop *types.RecordPropertyInfo, indices []ast.Expression) *ast.RecordIndexBinding {
	return &ast.RecordIndexBinding{
		Receiver: receiver, Owner: owner, Property: prop, Indices: indices,
		Reader: owner.IndexAccessor(prop, false), Writer: owner.IndexAccessor(prop, true),
	}
}

// RecordMember selects a named property or the default for an empty name.
func RecordMember(owner *types.RecordType, name string) *types.RecordPropertyInfo {
	if owner == nil {
		return nil
	}
	if name != "" {
		return owner.GetProperty(name)
	}
	for _, prop := range owner.Properties {
		if prop != nil && prop.IsDefault {
			return prop
		}
	}
	return nil
}

// Promote creates a new public declaration around existing accessors. The
// compatibility parentheses and deprecation notice belong to the old name.
func Promote(parent *types.PropertyInfo, visibility ast.Visibility) *types.PropertyInfo {
	promoted := *parent
	promoted.Visibility = int(visibility)
	promoted.IsReintroduce = false
	promoted.IsDeprecated = false
	promoted.DeprecatedMessage = ""
	return &promoted
}

// Method assembles a single accessor call. In particular a missing bracket
// argument shifts the directive and the assigned expression left. Defaults
// fill only the remaining trailing positions.
func Method(owner *types.ClassType, name string, prop *types.PropertyInfo, indices []ast.Expression, stmt *ast.AssignmentStatement, count int, defaultAt func(int) ast.Expression) *ast.PropertyMethodBinding {
	args := make([]ast.Expression, 0, count)
	args = append(args, indices...)
	if prop.HasIndexValue {
		directive, ok := prop.IndexExpr.(ast.Expression)
		if !ok || directive == nil {
			return nil
		}
		args = append(args, directive)
	}
	if stmt != nil {
		args = append(args, stmt.Value)
	}
	supplied := len(args)
	for i := supplied; i < count; i++ {
		expr := defaultAt(i)
		if expr == nil {
			break
		}
		args = append(args, expr)
	}
	return &ast.PropertyMethodBinding{Owner: owner, Name: name, Arguments: args, Supplied: supplied}
}

// ReceiverSite locates a failed dispatch at the written name. A default
// indexer has only a synthetic member based on the opening bracket, so its
// runtime errors refer to the receiver as in an ordinary subproperty call.
func ReceiverSite(site *ast.MemberAccessExpression) ast.Node {
	if site.Member.Token.Type == token.LBRACK {
		return site.Object
	}
	return site.Member
}
