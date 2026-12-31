package semantic

import (
	"fmt"

	"github.com/cwbudde/go-dws/internal/property"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
	"github.com/cwbudde/go-dws/pkg/token"
)

// recordPropertyInfo resolves a reached declaration in all three record
// forms. A stop inside the indices leaves the result type unread. An invalid
// result type discards just that property, keeping valid siblings available.
func (a *Analyzer) recordPropertyInfo(prop *ast.RecordPropertyDecl, owner string) *types.RecordPropertyInfo {
	indices := a.resolveRecordPropertyIndexParamTypes(prop.IndexParams)
	if prop.Type == nil {
		return nil
	}
	typ, err := a.resolveTypeExpression(prop.Type)
	if err != nil {
		a.addStructuredError(NewGenericError(prop.Token.Pos, fmt.Sprintf(
			"unknown type '%s' for property '%s' in %s", getTypeExpressionName(prop.Type), prop.Name.Value, owner)))
		return nil
	}
	if typ == nil {
		return nil
	}
	return property.RecordInfo(prop, typ, indices)
}

// validateRecordPropertyDeclarations uses the record's own declaration view:
// method AST parameters already exclude Self, including instance methods.
// It reports invalid plain getters for the fieldless record diagnostic.
func (a *Analyzer) validateRecordPropertyDeclarations(record *types.RecordType, props []ast.RecordPropertyDecl, methods []*ast.FunctionDecl) (invalidGetter bool) {
	declarations := make(map[*types.RecordPropertyInfo]*ast.RecordPropertyDecl, len(props))
	for i := range props {
		declarations[record.GetProperty(props[i].Name.Value)] = &props[i]
	}
	for i := range props {
		prop := &props[i]
		info := record.GetProperty(prop.Name.Value)
		if info == nil || len(info.IndexParamTypes) != len(prop.IndexParams) {
			continue
		}
		// The named accessors refer to methods as soon as the property is
		// declared. A writer takes one additional argument for the value.
		a.useRecordAccessor(record, prop.ReadField, info.IsClassProperty, len(info.IndexParamTypes))
		a.useRecordAccessor(record, prop.WriteField, info.IsClassProperty, len(info.IndexParamTypes)+1)
		if !info.IsIndexed {
			// Binding an accessor is itself a reference, even if no one
			// reads or writes the property later.
			if !info.IsClassProperty {
				a.useRecordField(record, prop.ReadField)
				a.useRecordField(record, prop.WriteField)
			}
			for _, write := range []bool{false, true} {
				if method := recordPropertyExpressionAccessor(prop, write); method != nil {
					a.analyzeRecordPropertyExpression(record, prop, info, method, write)
				}
			}
			for _, method := range methods {
				if method.Name != nil && len(method.Parameters) == 0 && ident.Equal(method.Name.Value, prop.ReadField) {
					if !a.validateRecordPropertyMethod(prop, info, method, false) {
						invalidGetter = true
					}
					break
				}
			}
			continue
		}
		for _, write := range []bool{false, true} {
			a.validateRecordIndexAccessor(record, declarations, methods, prop, info, write)
		}
	}
	a.checkRecordIndexCycles(props)
	return invalidGetter
}

func (a *Analyzer) useRecordAccessor(record *types.RecordType, name string, class bool, count int) {
	if name == "" || len(a.unusedPrivateMethods) == 0 {
		return
	}
	for _, method := range recordCallOverloads(record, name, class) {
		if len(method.Signature.Parameters) == count {
			delete(a.unusedPrivateMethods, method)
			return
		}
	}
}

// Named forwarding is resolved before this pass. Follow Self references
// between checked expressions too, keeping the two bodies distinct so a
// writer can legitimately use its own getter.
func (a *Analyzer) checkRecordIndexCycles(props []ast.RecordPropertyDecl) {
	active := make(map[ast.Node]bool)
	var visit func(ast.Node)
	visit = func(body ast.Node) {
		if _, seen := active[body]; body == nil || seen {
			return
		}
		active[body] = true
		var target ast.Expression
		if assignment, ok := body.(*ast.AssignmentStatement); ok {
			target = assignment.Target
		}
		ast.Inspect(body, func(n ast.Node) bool {
			index, ok := n.(*ast.IndexExpression)
			if !ok {
				return true
			}
			binding := a.semanticInfo.RecordIndex(index)
			if binding == nil {
				return true
			}
			if _, self := binding.Receiver.(*ast.SelfExpression); !self {
				return true
			}
			prop, next := recordIndexBody(binding, index == target)
			if next == nil {
				return true
			}
			if active[next] {
				pos := index.Token.Pos
				if member, ok := index.Left.(*ast.MemberAccessExpression); ok {
					pos = member.Member.Pos()
				}
				a.addStructuredError(NewPropertyDeclarationError(pos, fmt.Sprintf(`Circular property reference "%s"`, prop.Name)))
			} else {
				visit(next)
			}
			return true
		})
		active[body] = false
	}
	for _, prop := range props {
		if len(prop.IndexParams) > 0 {
			visit(prop.ReadExpr)
			visit(prop.WriteStmt)
		}
	}
}

func recordIndexBody(binding *ast.RecordIndexBinding, write bool) (*types.RecordPropertyInfo, ast.Node) {
	if write && binding.Writer != nil {
		if stmt, ok := binding.Writer.WriteExpr.(ast.Statement); ok {
			return binding.Writer, stmt
		}
	} else if !write && binding.Reader != nil {
		if expr, ok := binding.Reader.ReadExpr.(ast.Expression); ok {
			return binding.Reader, expr
		}
	}
	return nil, nil
}

func (a *Analyzer) validateRecordIndexAccessor(record *types.RecordType, declarations map[*types.RecordPropertyInfo]*ast.RecordPropertyDecl, methods []*ast.FunctionDecl, prop *ast.RecordPropertyDecl, info *types.RecordPropertyInfo, write bool) {
	if write && info.WriteKind == types.PropAccessNone || !write && info.ReadKind == types.PropAccessNone {
		return
	}
	pos := recordPropertyAccessorPos(prop, write)
	owner := record.IndexAccessor(info, write)
	if owner == nil {
		a.addStructuredError(NewPropertyDeclarationError(pos, fmt.Sprintf(`Circular property reference "%s"`, info.Name)))
		return
	}
	if write && owner.WriteKind == types.PropAccessNone {
		a.addStructuredError(NewReadOnlyPropertyError(pos, owner.Name))
		return
	}
	if !write && owner.ReadKind == types.PropAccessNone {
		a.addStructuredError(NewWriteOnlyPropertyError(pos, owner.Name))
		return
	}
	target := declarations[owner]
	if target == nil {
		return
	}
	if method := recordPropertyExpressionAccessor(target, write); method != nil {
		if owner == info {
			a.analyzeRecordPropertyExpression(record, prop, info, method, write)
		} else {
			a.validateRecordPropertyMethod(prop, info, method, write)
		}
		return
	}
	a.validateNamedRecordIndexAccessor(record, methods, prop, info, target, write)
}

func (a *Analyzer) validateNamedRecordIndexAccessor(record *types.RecordType, methods []*ast.FunctionDecl, prop *ast.RecordPropertyDecl, info *types.RecordPropertyInfo, target *ast.RecordPropertyDecl, write bool) {
	pos := recordPropertyAccessorPos(prop, write)
	name := target.ReadField
	if write {
		name = target.WriteField
	}
	for _, method := range methods {
		if method.Name != nil && ident.Equal(method.Name.Value, name) {
			a.validateRecordPropertyMethod(prop, info, method, write)
			return
		}
	}
	if record.HasField(name) {
		if !write {
			a.validateRecordPropertyField(record, prop, info, target)
		} else {
			a.addStructuredError(NewPropertyDeclarationTypeMismatchError(pos, "Procedure expected"))
		}
		return
	}
	if target == prop {
		a.addStructuredError(NewPropertyDeclarationError(pos, fmt.Sprintf(`Field/method "%s" not found`, name)))
	}
}

// An expression accessor is an anonymous method in the declaring record.
// Check its body just once, even when later properties forward to it.
func (a *Analyzer) analyzeRecordPropertyExpression(record *types.RecordType, prop *ast.RecordPropertyDecl, info *types.RecordPropertyInfo, method *ast.FunctionDecl, write bool) {
	defer a.enterRecordMemberScope(record, info.IsClassProperty, prop.Pos())()
	outer, class, self := a.currentFunction, a.currentClass, a.currentSelfType
	a.currentFunction, a.currentClass, a.currentSelfType = method, nil, nil
	defer func() { a.currentFunction, a.currentClass, a.currentSelfType = outer, class, self }()
	for i, param := range prop.IndexParams {
		a.symbols.defineDeclaredParameter(param, info.IndexParamTypes[i], param.IsConst)
	}
	if write {
		a.symbols.DefineParameter("Value", info.Type, prop.WriteAccessorPos, true)
		a.analyzeStatement(prop.WriteStmt)
		return
	}
	if typ := a.analyzeExpressionWithExpectedType(prop.ReadExpr, info.Type); typ != nil && !a.canAssign(typ, info.Type) {
		a.addStructuredError(NewPropertyDeclarationTypeMismatchError(prop.ReadExpr.Pos(),
			fmt.Sprintf("property '%s' read expression has type %s, expected %s", info.Name, typ, info.Type)))
	}
}

func (a *Analyzer) validateRecordPropertyMethod(prop *ast.RecordPropertyDecl, info *types.RecordPropertyInfo, method *ast.FunctionDecl, write bool) bool {
	pos := recordPropertyAccessorPos(prop, write)
	var result types.Type
	if method.ReturnType != nil {
		var err error
		result, err = a.resolveTypeExpression(method.ReturnType)
		if err != nil {
			result = nil
		}
	}
	if write && method.ReturnType != nil {
		a.addStructuredError(NewPropertyDeclarationTypeMismatchError(pos, "Procedure expected"))
		return false
	}
	if !write && (result == nil || !recordPropertyResultCompatible(result, info.Type)) {
		a.addStructuredError(NewPropertyDeclarationTypeMismatchError(pos, fmt.Sprintf(`Field/method "%s" has an incompatible type`, method.Name.Value)))
		return false
	}
	if !a.checkRecordPropertyParameters(prop, info, method, write, pos) {
		a.addStructuredError(NewPropertyDeclarationArgumentCountError(pos, fmt.Sprintf(`Method "%s" has incompatible parameters`, method.Name.Value)))
		return false
	}
	return true
}

func (a *Analyzer) checkRecordPropertyParameters(prop *ast.RecordPropertyDecl, info *types.RecordPropertyInfo, method *ast.FunctionDecl, write bool, pos token.Position) bool {
	count := len(prop.IndexParams)
	if write {
		count++
	}
	if len(method.Parameters) != count {
		return false
	}
	if write {
		value, err := a.resolveTypeExpression(method.Parameters[count-1].Type)
		if err != nil || !types.OperatorTypesEqual(value, info.Type) {
			return false
		}
	}
	compatible := true
	for i, param := range prop.IndexParams {
		actual := method.Parameters[i]
		actualType := a.semanticInfo.GetResolvedType(actual.Type)
		if actualType == nil {
			var err error
			actualType, err = a.resolveTypeExpression(actual.Type)
			if err != nil {
				return false
			}
		}
		message := recordPropertyIndexMismatch(i, param, info.IndexParamTypes[i], actual, actualType)
		if message != "" {
			compatible = false
			a.addStructuredError(NewPropertyDeclarationTypeMismatchError(pos, message))
		}
	}
	return compatible
}

func recordPropertyAccessorPos(prop *ast.RecordPropertyDecl, write bool) token.Position {
	pos := prop.ReadAccessorPos
	if write {
		pos = prop.WriteAccessorPos
	}
	if pos.Line == 0 {
		return prop.Pos()
	}
	return pos
}

func recordPropertyIndexMismatch(i int, param *ast.Parameter, expected types.Type, actual *ast.Parameter, actualType types.Type) string {
	if !propertyIndexTypesCompatible(expected, actualType) {
		return fmt.Sprintf(`Parameter %d - Type "%s" expected (instead of "%s")`, i, semanticTypeNameForDiagnostic(expected), semanticTypeNameForDiagnostic(actualType))
	}
	if mode := propertyParameterModeMismatch(param, actual.ByRef, actual.IsConst); mode != "" {
		return fmt.Sprintf("Parameter %d (%s) - %s-parameter expected", i, param.Name.Value, mode)
	}
	if actual.DefaultValue != nil {
		return fmt.Sprintf("Parameter %d (%s) - default value at implementation does not match declaration or forward", i, param.Name.Value)
	}
	return ""
}

// recordPropertyExpressionAccessor exposes the anonymous method signature to forwarding declarations.
func recordPropertyExpressionAccessor(prop *ast.RecordPropertyDecl, write bool) *ast.FunctionDecl {
	if (!write && prop.ReadExpr == nil) || (write && prop.WriteStmt == nil) {
		return nil
	}
	method := &ast.FunctionDecl{Name: &ast.Identifier{}, Parameters: append([]*ast.Parameter(nil), prop.IndexParams...), IsClassMethod: prop.IsClassProperty}
	if write {
		method.Parameters = append(method.Parameters, &ast.Parameter{Name: &ast.Identifier{Value: "Value"}, Type: prop.Type, IsConst: true})
	} else {
		method.ReturnType = prop.Type
	}
	return method
}

func (a *Analyzer) validateRecordPropertyField(record *types.RecordType, prop *ast.RecordPropertyDecl, info *types.RecordPropertyInfo, target *ast.RecordPropertyDecl) {
	key := ident.Normalize(target.ReadField)
	field := record.Fields[key]
	if field == nil {
		return
	}
	pos := recordPropertyAccessorPos(prop, false)
	message := "Function expected"
	if !recordPropertyResultCompatible(field, info.Type) {
		message = fmt.Sprintf(`Field/method "%s" has an incompatible type`, record.FieldNames[key])
	}
	a.addStructuredError(NewPropertyDeclarationTypeMismatchError(pos, message))
}

// recordPropertyResultCompatible mirrors SameType/IsOfType without numeric or
// class-to-interface assignment coercions. Setter Value still requires SameType.
func recordPropertyResultCompatible(actual, expected types.Type) bool {
	if types.OperatorTypesEqual(actual, expected) {
		return true
	}
	switch result := types.GetUnderlyingType(actual).(type) {
	case *types.ClassType:
		target, ok := types.GetUnderlyingType(expected).(*types.ClassType)
		return ok && types.IsSubclassOf(result, target)
	case *types.InterfaceType:
		target, ok := types.GetUnderlyingType(expected).(*types.InterfaceType)
		return ok && types.IsSubinterfaceOf(result, target)
	}
	return false
}
