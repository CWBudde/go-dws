package evaluator

import (
	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/internal/property"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// A binding contains only syntax and declaration data. Each execution captures
// the actual receiver and arguments, including live var locations, separately.
type recordIndex struct {
	receiver       Value
	reader, writer *types.RecordPropertyInfo
	indices        []Value
	writerByRef    bool
}

func (e *Evaluator) recordIndexBinding(node *ast.IndexExpression, ctx *ExecutionContext) *ast.RecordIndexBinding {
	if info := e.SemanticInfo(); info != nil {
		return info.RecordIndex(node)
	}
	// Classify from storage and declared result types alone. A speculative
	// evaluation here would repeat the receiver or change ordinary array
	// assignment order, particularly for rows[Next()].P[i].
	root, indices := propertyIndexGroup(node)
	bind := func(receiver ast.Expression, name string) *ast.RecordIndexBinding {
		var owner *types.RecordType
		switch typ := e.uncheckedReceiverType(receiver, ctx).(type) {
		case *types.RecordType:
			owner = typ
		case *types.RecordMetaType:
			owner = typ.RecordType
		}
		prop := property.RecordMember(owner, name)
		if prop == nil || !prop.IsIndexed {
			return nil
		}
		return property.RecordIndex(receiver, owner, prop, indices)
	}
	if member, ok := root.(*ast.MemberAccessExpression); ok && member.Member != nil {
		if binding := bind(member.Object, member.Member.Value); binding != nil {
			return binding
		}
	}
	if id, ok := root.(*ast.Identifier); ok {
		if binding := uncheckedRecordMember(id, indices, ctx); binding != nil {
			return binding
		}
	}
	return bind(root, "")
}

// Look only as far as the nearest receiver. A local hides the property,
// while a global outside the record's scope does not.
func uncheckedRecordMember(id *ast.Identifier, indices []ast.Expression, ctx *ExecutionContext) *ast.RecordIndexBinding {
	for scope := ctx.Env(); scope != nil; scope = scope.Outer() {
		if _, ok := scope.GetLocal(id.Value); ok {
			return nil
		}
		if _, ok := scope.GetLocal(localFunctionSetKey(id.Value)); ok {
			return nil
		}
		self, found := scope.GetLocal("Self")
		if !found {
			self, found = scope.GetLocal("__CurrentRecord__")
		}
		if !found {
			continue
		}
		record, ok := self.(interface{ GetRecordType() *types.RecordType })
		if !ok {
			return nil
		}
		owner := record.GetRecordType()
		prop := property.RecordMember(owner, id.Value)
		if prop == nil || !prop.IsIndexed {
			return nil
		}
		class, meta := self.(*runtime.RecordTypeValue)
		if meta && !prop.IsClassProperty && !class.HasStaticMethod(prop.ReadField) && !class.HasStaticMethod(prop.WriteField) {
			return nil
		}
		binding := property.RecordIndex(&ast.SelfExpression{BaseNode: id.BaseNode}, owner, prop, indices)
		binding.RecordTypeReceiver = meta
		return binding
	}
	return nil
}

func (e *Evaluator) validateRecordIndexBinding(node *ast.IndexExpression, b *ast.RecordIndexBinding, write bool, ctx *ExecutionContext) Value {
	if b.Property == nil || b.Receiver == nil || b.Owner == nil {
		return e.newError(node, "missing indexed record property metadata")
	}
	if e.SemanticInfo() == nil && b.Property.Visibility == int(ast.VisibilityPrivate) && !insideRecord(b.Owner, ctx) {
		return e.newError(node, `Member symbol "%s" is not visible from this scope`, b.Property.Name)
	}
	accessor := b.Reader
	if write {
		accessor = b.Writer
	}
	if accessor == nil {
		if e.SemanticInfo() == nil {
			return e.newError(node, "circular property reference detected: %s", b.Property.Name)
		}
		return e.newError(node, "missing indexed record property accessor")
	}
	if write && accessor.WriteKind == types.PropAccessNone {
		return e.newError(node, readOnlyPropertyWriteMessage)
	}
	if !write && accessor.ReadKind == types.PropAccessNone {
		return e.newError(node, "missing indexed record property reader")
	}
	return nil
}

func (e *Evaluator) prepareRecordIndex(node *ast.IndexExpression, binding *ast.RecordIndexBinding, write bool, ctx *ExecutionContext) (recordIndex, Value) {
	if failure := e.validateRecordIndexBinding(node, binding, write, ctx); failure != nil {
		return recordIndex{}, failure
	}
	prop := binding.Property
	var receiver Value
	if binding.RecordTypeReceiver {
		receiver, _ = ctx.Env().Get("__CurrentRecord__")
		if receiver == nil {
			return recordIndex{}, e.newError(node, "missing enclosing record type")
		}
	} else {
		receiver = e.Eval(binding.Receiver, ctx)
		receiver = e.normalizeMemberReceiver(receiver, binding.Receiver, node, ctx)
	}
	if isError(receiver) || ctx.Exception() != nil {
		return recordIndex{}, receiver
	}
	ctx.HoldTemporary(receiver)
	if prop.IsClassProperty {
		if owner := e.recordTypeValueOf(receiver, ctx); owner != nil {
			receiver = owner
		}
	}
	byRef := binding.WriterByRef
	if e.SemanticInfo() == nil {
		method, failure := e.checkRecordIndexAccessor(node, binding, receiver, write)
		if failure != nil {
			return recordIndex{}, failure
		}
		if write && method != nil {
			byRef = method.Parameters[len(method.Parameters)-1].ByRef
		}
	}
	indices, failure := e.preparePropertyIndices(prop.IndexSignature(), binding.Indices, node, ctx)
	if failure != nil {
		return recordIndex{}, failure
	}
	return recordIndex{receiver: receiver, reader: binding.Reader, writer: binding.Writer, indices: indices, writerByRef: byRef}, nil
}

func insideRecord(owner *types.RecordType, ctx *ExecutionContext) bool {
	self, found := ctx.Env().Get("Self")
	if !found {
		self, _ = ctx.Env().Get("__CurrentRecord__")
	}
	if record, ok := self.(interface{ GetRecordType() *types.RecordType }); ok {
		current := record.GetRecordType()
		return current == owner || current != nil && owner.Name != "" && ident.Equal(owner.Name, current.Name)
	}
	return false
}

// Check the callable shape before capturing indices or evaluating an RHS.
// In particular a value parameter cannot receive a live var argument just
// because the type checker was disabled.
func (e *Evaluator) checkRecordIndexAccessor(node ast.Node, binding *ast.RecordIndexBinding, receiver Value, write bool) (*ast.FunctionDecl, Value) {
	accessor, role := binding.Reader, "getter"
	count := len(binding.Property.IndexParamNames)
	if write {
		accessor, role = binding.Writer, "setter"
		count++
	}
	name, kind := accessor.ReadField, accessor.ReadKind
	if write {
		name, kind = accessor.WriteField, accessor.WriteKind
	}
	if kind == types.PropAccessExpression {
		return nil, nil
	}
	var method *ast.FunctionDecl
	switch record := receiver.(type) {
	case *runtime.RecordValue:
		method, _ = record.GetRecordMethod(name)
	case *runtime.RecordTypeValue:
		method = record.ClassMethods[ident.Normalize(name)]
	}
	if method == nil {
		return nil, e.newError(node, "indexed property '%s' %s method '%s' not found", binding.Property.Name, role, name)
	}
	if len(method.Parameters) != count || write != (method.ReturnType == nil) || write && method.Parameters[count-1] == nil {
		return nil, e.newError(node, "property %s '%s' has incompatible parameters", role, name)
	}
	modes := property.IndexModes(method.Parameters)
	for i := range binding.Property.IndexParamNames {
		if modes[i] != binding.Property.IndexMode(i) {
			return nil, e.newError(node, "property %s '%s' has incompatible parameters", role, name)
		}
	}
	return method, nil
}

func (e *Evaluator) readRecordIndex(target recordIndex, node ast.Node, ctx *ExecutionContext) Value {
	prop := target.reader
	if prop == nil || prop.ReadKind == types.PropAccessNone {
		return e.newError(node, "missing indexed record property reader")
	}
	if prop.ReadKind == types.PropAccessExpression {
		return e.evalRecordExpression(target.receiver, prop, target.indices, nil, node, ctx)
	}
	if meta, ok := target.receiver.(*runtime.RecordTypeValue); ok {
		return e.recordMetaPropertyRead(meta, prop, target.indices, node, ctx)
	}
	return e.executeRecordIndexedPropertyRead(target.receiver, prop, target.indices, node, ctx)
}

func (e *Evaluator) writeRecordIndex(target recordIndex, value Value, node ast.Node, ctx *ExecutionContext) Value {
	prop := target.writer
	if prop == nil || prop.WriteKind == types.PropAccessNone {
		return e.newError(node, readOnlyPropertyWriteMessage)
	}
	if !target.writerByRef {
		value = e.coerceTypedStorageValue(value, prop.Type, ctx)
		if isError(value) || ctx.Exception() != nil {
			return value
		}
	}
	if prop.WriteKind == types.PropAccessExpression {
		return e.evalRecordExpression(target.receiver, prop, target.indices, value, node, ctx)
	}
	if meta, ok := target.receiver.(*runtime.RecordTypeValue); ok {
		return e.recordMetaPropertyWrite(meta, prop, target.indices, value, node, ctx)
	}
	record, ok := target.receiver.(*runtime.RecordValue)
	if !ok {
		return e.newError(node, "indexed property '%s' requires a record", prop.Name)
	}
	if prop.WriteField == "" {
		return e.newError(node, readOnlyPropertyWriteMessage)
	}
	method, ok := record.GetRecordMethod(prop.WriteField)
	if !ok {
		return e.newError(node, "indexed property '%s' setter method '%s' not found", prop.Name, prop.WriteField)
	}
	return e.callRecordMethod(record, method, append(target.indices, value), node, ctx)
}

// evalRecordExpression enters the lexical scope of the accessor. The original
// parameter names shadow members, then the setter's Value shadows both. A nil
// Go value denotes a read. Script nil is a runtime value.
func (e *Evaluator) evalRecordExpression(receiver Value, prop *types.RecordPropertyInfo, indices []Value, value Value, node ast.Node, ctx *ExecutionContext) Value {
	var metadata *runtime.RecordMetadata
	switch record := receiver.(type) {
	case *runtime.RecordValue:
		metadata = record.Metadata
	case *runtime.RecordTypeValue:
		metadata = record.Metadata
	default:
		return e.newError(node, "property '%s' requires a record", prop.Name)
	}
	defer enterDeclarationEnv(recordDeclarationEnv(metadata), ctx)()
	ctx.PushEnv()
	defer ctx.PopEnv()
	release, failure := e.enterRecordPropertyExpr(prop, value != nil, node, ctx)
	if failure != nil {
		return failure
	}
	defer release()
	ctx.Env().Define("Self", receiver)
	switch record := receiver.(type) {
	case *runtime.RecordValue:
		e.bindRecordMethodFields(record, ctx)
		e.bindRecordMethodClassState(record, ctx)
	case *runtime.RecordTypeValue:
		e.bindRecordMetaMembers(record, ctx)
	}
	if err := e.bindIndexedPropertyParams(prop.IndexSignature(), indices, node, ctx); err != nil {
		return err
	}
	if value == nil {
		expr, ok := prop.ReadExpr.(ast.Expression)
		if !ok {
			return e.newError(node, "property '%s' has invalid read expression type", prop.Name)
		}
		return e.Eval(expr, ctx)
	}
	stmt, ok := prop.WriteExpr.(ast.Statement)
	if !ok {
		return e.newError(node, "property '%s' has invalid write statement type", prop.Name)
	}
	ctx.DefineVariable("Value", value)
	if result := e.Eval(stmt, ctx); isError(result) || ctx.Exception() != nil {
		return result
	}
	return value
}
