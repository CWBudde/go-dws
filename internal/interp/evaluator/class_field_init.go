package evaluator

import (
	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
)

func (e *Evaluator) initializeObjectFields(classInfo runtime.IClassInfo, obj *runtime.ObjectInstance, node ast.Node, ctx *ExecutionContext) Value {
	if classInfo == nil || obj == nil {
		return nil
	}

	obj.SetFieldRefCountManager(ctx.RefCountManager())

	// Field initializers may reference class constants (e.g. FField := Value
	// where Value is a class const), so evaluate them in a scope with the
	// hierarchy's constants bound.
	ctx.PushEnv()
	defer ctx.PopEnv()
	e.bindClassConstantsForMethod(classInfo, ctx)

	for _, meta := range classMetadataHierarchy(classInfo.GetMetadata()) {
		for fieldName, fieldMeta := range meta.Fields {
			if fieldMeta == nil {
				continue
			}

			var fieldValue Value
			if fieldMeta.InitValue != nil {
				fieldType := types.GetUnderlyingType(fieldMeta.Type)
				prevRecordType := ctx.RecordTypeContext()
				if recordType, ok := fieldType.(*types.RecordType); ok {
					ctx.SetRecordTypeContext(recordType)
				}
				fieldValue = e.Eval(fieldMeta.InitValue, ctx)
				ctx.SetRecordTypeContext(prevRecordType)
				if _, ok := fieldType.(*types.InterfaceType); ok && !isError(fieldValue) && ctx.Exception() == nil {
					fieldValue, _ = e.TryImplicitConversion(fieldValue, fieldMeta.Type, ctx)
				}
				// Records and static arrays belong to this instance, even
				// when the initializer reads an existing variable.
				fieldValue = runtime.CopyValue(fieldValue)
			} else if fieldMeta.Type != nil {
				fieldValue = e.getZeroValueForType(fieldMeta.Type, ctx)
			} else {
				fieldValue = &runtime.NilValue{}
			}

			if isError(fieldValue) || ctx.Exception() != nil {
				obj.ReleaseFields()
				if isError(fieldValue) {
					return e.newError(node, "failed to initialize field '%s': %v", fieldName, fieldValue)
				}
				return e.nilValue()
			}

			// Initialize the slot owned by this declaring class so shadowed
			// fields (subclass redeclaring a parent field name) each get
			// their own storage.
			obj.SetFieldFromClass(fieldName, fieldValue, meta.Name)
		}
	}

	// Publish one temporary owner before entering user code. A constructor
	// can call methods on Self before the caller stores its result.
	ctx.HoldTemporary(obj)
	return nil
}

func classMetadataHierarchy(meta *runtime.ClassMetadata) []*runtime.ClassMetadata {
	if meta == nil {
		return nil
	}

	var chain []*runtime.ClassMetadata
	for current := meta; current != nil; current = current.Parent {
		chain = append(chain, current)
	}

	for left, right := 0, len(chain)-1; left < right; left, right = left+1, right-1 {
		chain[left], chain[right] = chain[right], chain[left]
	}

	return chain
}
