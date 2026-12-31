package evaluator

import (
	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
)

// A binding contains only syntax and declaration data. Each execution captures
// the actual receiver and arguments, including live var locations, separately.
type recordIndex struct {
	receiver       Value
	reader, writer *types.RecordPropertyInfo
	indices        []Value
}

func (e *Evaluator) recordIndexBinding(node *ast.IndexExpression) *ast.RecordIndexBinding {
	if info := e.SemanticInfo(); info != nil {
		return info.RecordIndex(node)
	}
	return nil
}

func (e *Evaluator) prepareRecordIndex(node *ast.IndexExpression, binding *ast.RecordIndexBinding, ctx *ExecutionContext) (recordIndex, Value) {
	prop := binding.Property
	if prop == nil || binding.Receiver == nil {
		return recordIndex{}, e.newError(node, "missing indexed record property metadata")
	}
	receiver := e.Eval(binding.Receiver, ctx)
	receiver = e.normalizeMemberReceiver(receiver, binding.Receiver, node, ctx)
	if isError(receiver) || ctx.Exception() != nil {
		return recordIndex{}, receiver
	}
	ctx.HoldTemporary(receiver)
	if prop.IsClassProperty {
		if owner := e.recordTypeValueOf(receiver, ctx); owner != nil {
			receiver = owner
		}
	}
	indices, failure := e.preparePropertyIndices(prop.IndexSignature(), binding.Indices, node, ctx)
	if failure != nil {
		return recordIndex{}, failure
	}
	return recordIndex{receiver: receiver, reader: binding.Reader, writer: binding.Writer, indices: indices}, nil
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
	value = e.coerceTypedStorageValue(value, prop.Type, ctx)
	if isError(value) || ctx.Exception() != nil {
		return value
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
	if len(prop.IndexParamNames) != len(indices) {
		return e.newError(node, "invalid index parameters for property '%s'", prop.Name)
	}
	if err := e.bindIndexedPropertyParams(prop.IndexParamNames, indices, ctx); err != nil {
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
