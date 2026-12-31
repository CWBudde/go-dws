package evaluator

import (
	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
)

// A binding contains only syntax and declaration data. Each execution captures
// the actual receiver and arguments, including live var locations, separately.
type recordIndex struct {
	receiver Value
	property *types.RecordPropertyInfo
	indices  []Value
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
	return recordIndex{receiver: receiver, property: prop, indices: indices}, nil
}

func (e *Evaluator) readRecordIndex(target recordIndex, node ast.Node, ctx *ExecutionContext) Value {
	if meta, ok := target.receiver.(*runtime.RecordTypeValue); ok {
		return e.recordMetaPropertyRead(meta, target.property, target.indices, node, ctx)
	}
	return e.executeRecordIndexedPropertyRead(target.receiver, target.property, target.indices, node, ctx)
}

func (e *Evaluator) writeRecordIndex(target recordIndex, value Value, node ast.Node, ctx *ExecutionContext) Value {
	prop := target.property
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
	value = e.coerceTypedStorageValue(value, prop.Type, ctx)
	if isError(value) || ctx.Exception() != nil {
		return value
	}
	return e.callRecordMethod(record, method, append(target.indices, value), node, ctx)
}
