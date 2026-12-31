package semantic

import (
	"github.com/cwbudde/go-dws/internal/property"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
	"github.com/cwbudde/go-dws/pkg/token"
)

// recordReceiverType unwraps a record receiver for member ownership only.
// Assignment and overload compatibility must retain the metatype distinction.
func recordReceiverType(typ types.Type) (*types.RecordType, bool) {
	switch t := types.GetUnderlyingType(typ).(type) {
	case *types.RecordType:
		return t, false
	case *types.RecordMetaType:
		return t.RecordType, true
	default:
		return nil, false
	}
}

func recordTypeValueType(typ types.Type) types.Type {
	if meta := types.NewRecordMetaType(typ); meta != nil {
		return meta
	}
	return typ
}

func recordPropertyIsStatic(record *types.RecordType, prop *types.RecordPropertyInfo) bool {
	if prop.IsClassProperty {
		return true
	}
	for _, spec := range []string{prop.ReadField, prop.WriteField} {
		if spec == "" {
			continue
		}
		key := ident.Normalize(spec)
		if _, ok := record.ClassVars[key]; ok {
			continue
		}
		if _, ok := record.Constants[key]; ok {
			continue
		}
		if record.HasClassMethod(spec) {
			continue
		}
		return false
	}
	return prop.ReadField != "" || prop.WriteField != ""
}

// recordIndexBinding consumes only this bracket group. A named indexer
// belongs to its object, while a field or scalar property can itself return
// a record with a default indexer. Reuse the interface probe in both cases.
func (a *Analyzer) recordIndexBinding(expr *ast.IndexExpression) *ast.RecordIndexBinding {
	root, indices := propertyIndexGroup(expr)
	if id, ok := root.(*ast.Identifier); ok && a.currentRecord != nil {
		if binding := a.implicitRecordIndex(id, indices); binding != nil {
			return binding
		}
	}
	receiver, name := root, ""
	if member, ok := a.indexPropertyMember(root); ok {
		obj := a.indexReceiverPreview(member.Object)
		if record, _ := recordReceiverType(obj); record != nil {
			if p := record.GetProperty(member.Member.Value); p != nil && p.IsIndexed {
				receiver, name = member.Object, member.Member.Value
			}
		}
	}
	preview, _ := recordReceiverType(a.indexReceiverPreview(receiver))
	if preview == nil {
		return nil
	}
	prop := property.RecordMember(preview, name)
	if prop == nil || !prop.IsIndexed {
		return nil
	}
	typ := a.analyzeIndexBase(receiver)
	record, meta := recordReceiverType(a.interfacePropertyReceiverType(receiver, typ))
	if record == nil {
		return nil
	}
	prop = property.RecordMember(record, name)
	if prop == nil || !prop.IsIndexed || meta && !recordPropertyIsStatic(record, prop) {
		return nil
	}
	return property.RecordIndex(receiver, record, prop, indices)
}

// Only the synthesized member can consume the brackets. A parameter
// or a nearer local array with the same spelling still owns its indices.
func (a *Analyzer) implicitRecordIndex(id *ast.Identifier, indices []ast.Expression) *ast.RecordIndexBinding {
	sym, ok := a.symbols.Resolve(id.Value)
	if !ok || !sym.methodScopeMember {
		return nil
	}
	prop := a.currentRecord.GetProperty(id.Value)
	if prop == nil || !prop.IsIndexed {
		return nil
	}
	self := &ast.SelfExpression{BaseNode: id.BaseNode}
	binding := property.RecordIndex(self, a.currentRecord, prop, indices)
	if a.inClassMethod {
		binding.RecordTypeReceiver = true
		a.semanticInfo.SetResolvedType(self, types.NewRecordMetaType(a.currentRecord))
	} else {
		a.semanticInfo.SetResolvedType(self, a.currentRecord)
	}
	return binding
}

func (a *Analyzer) indexReceiverPreview(receiver ast.Expression) types.Type {
	typ, probed := a.probedReceivers[receiver]
	if !probed {
		typ = a.semanticInfo.GetResolvedType(receiver)
		if typ == nil {
			typ = a.inferMemberObjectType(receiver)
		}
	}
	return a.indexTypePreview(receiver, typ)
}

func (a *Analyzer) analyzeRecordIndex(expr *ast.IndexExpression, binding *ast.RecordIndexBinding, stmt *ast.AssignmentStatement) types.Type {
	record, prop := binding.Owner, binding.Property
	root, _ := propertyIndexGroup(expr)
	pos := expr.Token.Pos
	if member, ok := root.(*ast.MemberAccessExpression); ok && member.Object == binding.Receiver {
		pos = member.Member.Pos()
		a.addIdentifierCaseHint(member.Member, prop.Name)
	} else if id, ok := root.(*ast.Identifier); ok && id != binding.Receiver {
		pos = id.Pos()
		a.addIdentifierCaseHint(id, prop.Name)
	}
	a.semanticInfo.MarkResolvedIndexedProperty(expr)
	if !a.isRecordMemberVisible(record, prop.Visibility) {
		a.addStructuredError(NewVisibilityScopeError(pos, prop.Name))
		return nil
	}
	a.warnDeprecatedRecordPropertyUsage(prop, pos)
	if prop.ReadKind == types.PropAccessNone && stmt == nil {
		a.addStructuredError(NewWriteOnlyPropertyError(pos, prop.Name))
		return nil
	}
	signature := prop.IndexSignature()
	args, stopped := a.readPropertyIndexArguments(signature, binding.Indices, expr)
	if stopped {
		return nil
	}
	if stmt != nil {
		a.semanticInfo.SetResolvedType(expr, prop.Type)
		a.checkRecordIndexWrite(stmt, binding, args, pos)
	} else {
		a.checkRecordIndexRead(binding, args, pos)
	}
	a.semanticInfo.SetRecordIndex(expr, binding)
	return prop.Type
}

func (a *Analyzer) checkRecordIndexRead(binding *ast.RecordIndexBinding, args []propertyIndexArgument, pos token.Position) {
	record, prop := binding.Owner, binding.Property
	if a.checkValueIndices(prop.IndexSignature(), args) {
		return
	}
	if binding.Reader == nil {
		return // Circular forwarding is reported at the declaration.
	}
	prop = binding.Reader
	reader := record.GetMethod(prop.ReadField)
	if reader == nil || prop.IsClassProperty {
		reader = record.GetClassMethod(prop.ReadField)
	}
	a.checkPropertyReadArguments(prop.IndexSignature(), args, reader, pos)
}

// Check the selected setter only after its operands have been read. A simple
// write never requires a getter, including recovery after a combined operator.
func (a *Analyzer) checkRecordIndexWrite(stmt *ast.AssignmentStatement, binding *ast.RecordIndexBinding, args []propertyIndexArgument, pos token.Position) {
	record, prop := binding.Owner, binding.Property
	compound := a.checkPropertyAssignmentOperator(stmt)
	if prop.WriteKind == types.PropAccessNone {
		a.addStructuredError(NewReadOnlyPropertyError(pos, prop.Name))
		return
	}
	if compound && prop.ReadKind == types.PropAccessNone {
		a.addStructuredError(NewWriteOnlyPropertyError(pos, prop.Name))
		return
	}
	value, stopped := a.readPropertyAssignmentValue(stmt, prop.Type)
	if stopped {
		return
	}
	if compound && value != nil {
		if valid, _ := a.isCompoundOperatorValid(stmt, prop.Type, value); !valid {
			return
		}
		value = prop.Type
	}
	if binding.Writer == nil {
		return
	}
	prop = binding.Writer
	writer := record.GetMethod(prop.WriteField)
	if writer == nil || prop.IsClassProperty {
		writer = record.GetClassMethod(prop.WriteField)
	}
	binding.WriterByRef = setterValueByRef(writer)
	a.checkPropertyWriteArguments(stmt, prop.IndexSignature(), args, value, writer, pos)
}

// recordMetaHelperOrder retains the existing reverse-search convention while
// matching runtime lookup: alias helpers first, descendants before ancestors,
// and declaration order for unrelated helpers of the same target.
func recordMetaHelperOrder(helpers []*types.HelperType, source types.Type) []*types.HelperType {
	var prioritized []*types.HelperType
	for _, exact := range []bool{true, false} {
		for _, helper := range helpers {
			if ident.Equal(helper.TargetType.String(), source.String()) == exact {
				prioritized = append(prioritized, helper)
			}
		}
	}
	var ordered []*types.HelperType
	for _, helper := range prioritized {
		at := len(ordered)
		for i, placed := range ordered {
			for parent := helper.ParentHelper; parent != nil; parent = parent.ParentHelper {
				if parent == placed && i < at {
					at = i
				}
			}
		}
		ordered = append(ordered, nil)
		copy(ordered[at+1:], ordered[at:])
		ordered[at] = helper
	}
	for i, j := 0, len(ordered)-1; i < j; i, j = i+1, j-1 {
		ordered[i], ordered[j] = ordered[j], ordered[i]
	}
	return ordered
}

// A class method on a structured target receives its metatype.
func helperBodySelfType(target types.Type, method *ast.FunctionDecl) types.Type {
	if method.IsClassMethod {
		return explicitHelperReceiverType(target, method)
	}
	return target
}
