package evaluator

import (
	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// This file contains visitor methods for indexing and record literal expression AST nodes.
// These handle array/string indexing, indexed property access, and record construction.

// VisitIndexExpression evaluates an index expression array[index].
// Handles array, string, property, and JSON indexing with bounds checking.
func (e *Evaluator) VisitIndexExpression(node *ast.IndexExpression, ctx *ExecutionContext) (result Value) {
	if e.SemanticInfo() != nil && e.SemanticInfo().IsImplicitCall(node) {
		defer func() { result = e.finishImplicitCallableRead(result, node, ctx, true) }()
	}
	if node == nil {
		return e.newError(node, "nil index expression")
	}

	if node.Left == nil {
		return e.newError(node, "index expression missing base")
	}

	if value, bound := e.evalBoundPropertyRead(node, ctx); bound {
		return value
	}
	if binding := e.recordIndexBinding(node, ctx); binding != nil {
		target, failure := e.prepareRecordIndex(node, binding, false, ctx)
		if failure != nil {
			return failure
		}
		return e.readRecordIndex(target, node, ctx)
	}

	if record, prop, indices, handled, err := e.resolveRecordMetaIndexedProperty(node, ctx); handled {
		if err != nil {
			return err
		}
		return e.recordMetaPropertyRead(record, prop, indices, node, ctx)
	}

	if obj, prop, indices, handled, err := e.resolveInterfaceIndexedProperty(node, ctx); handled {
		if err != nil {
			return err
		}
		return e.readInterfaceIndexedProperty(obj, prop, indices, node, ctx)
	}
	// Collect indices - flatten for property access, not for regular arrays
	base, indices := CollectIndices(node)

	// Check named properties before normal array/string indexing.
	if memberAccess, ok := base.(*ast.MemberAccessExpression); ok && !e.propertyResultIndex(node, ctx) {
		return e.readMemberRootedIndex(memberAccess, indices, node, ctx)
	}

	// Not a property access - this is regular array/string indexing
	// Process ONLY the outermost index, not all nested indices
	// This allows FData[x][y] to work as: (FData[x])[y]
	leftVal := e.Eval(node.Left, ctx)
	if isError(leftVal) {
		return leftVal
	}

	return e.indexResolvedValue(leftVal, node, ctx)
}

// readMemberRootedIndex retains the captured receiver if property lookup falls
// back to an ordinary member. Each original index node keeps its own call intent.
func (e *Evaluator) readMemberRootedIndex(member *ast.MemberAccessExpression, indices []ast.Expression, node *ast.IndexExpression, ctx *ExecutionContext) Value {
	// A selected scalar getter or helper method returns the container.
	// Looking for an indexer by name would rediscover a hidden class member.
	if info := e.SemanticInfo(); info != nil && (info.PropertyRead(member) != nil || info.HelperReceiver(member.Member) != nil) {
		return e.indexCapturedMemberValue(e.Eval(member, ctx), node, ctx)
	}
	if e.SemanticInfo() == nil && e.typeSystem != nil && member.Member != nil {
		if class := e.uncheckedPropertyClass(member.Object, ctx); class != nil {
			if _, _, found := e.uncheckedHelperMember(class, member.Member.Value, ctx); found {
				return e.indexCapturedMemberValue(e.Eval(member, ctx), node, ctx)
			}
		}
	}
	value, handled := e.captureMemberReceiver(member, ctx)
	if !handled {
		if result, indexed := e.readMemberIndexedProperty(value, member, indices, node, ctx); indexed {
			return result
		}
		value = e.readResolvedMember(member, value, ctx)
	}
	if e.SemanticInfo() != nil && e.SemanticInfo().IsImplicitCall(member) {
		value = e.finishImplicitCallableRead(value, member, ctx, true)
	}
	return e.indexCapturedMemberValue(value, node, ctx)
}

// indexCapturedMemberValue keeps bracket groups intact while advancing through
// the original index nodes, without evaluating the member receiver again.
func (e *Evaluator) indexCapturedMemberValue(value Value, node *ast.IndexExpression, ctx *ExecutionContext) Value {
	remaining := collectIndexNodes(node)
	for len(remaining) > 0 {
		if isError(value) || ctx.Exception() != nil {
			return value
		}
		var consumed int
		value, consumed = e.indexCapturedBracket(value, remaining, ctx)
		index := remaining[consumed-1]
		remaining = remaining[consumed:]
		// VisitIndexExpression finishes the outer node; inner nodes would
		// normally finish in their own visitor before the next index is read.
		if index != node && e.SemanticInfo() != nil && e.SemanticInfo().IsImplicitCall(index) {
			value = e.finishImplicitCallableRead(value, index, ctx, true)
		}
	}
	return value
}

// indexCapturedBracket gives a record default property its complete comma
// argument list. Other containers retain ordinary one-index-at-a-time reads.
func (e *Evaluator) indexCapturedBracket(value Value, nodes []*ast.IndexExpression, ctx *ExecutionContext) (Value, int) {
	record, ok := unwrapVariant(value).(*runtime.RecordTypeValue)
	if !ok {
		return e.indexResolvedValue(value, nodes[0], ctx), 1
	}
	prop := recordMetaProperty(record, "")
	if prop == nil || !prop.IsIndexed {
		return e.indexResolvedValue(value, nodes[0], ctx), 1
	}
	expressions := []ast.Expression{nodes[0].Index}
	for n := 1; n < len(nodes) && nodes[n].CommaPos.Line != 0; n++ {
		expressions = append(expressions, nodes[n].Index)
	}
	indices, err := e.recordMetaPropertyIndices(expressions, ctx)
	if err != nil {
		return err, len(expressions)
	}
	return e.recordMetaPropertyRead(record, prop, indices, nodes[len(expressions)-1], ctx), len(expressions)
}

// readMemberIndexedProperty preserves the receiver dispatch order of a named
// indexed property. An unhandled read falls back to ordinary member indexing.
func (e *Evaluator) readMemberIndexedProperty(obj Value, member *ast.MemberAccessExpression, indices []ast.Expression, node *ast.IndexExpression, ctx *ExecutionContext) (Value, bool) {
	if runtime.KindOf(obj) == runtime.KindNil {
		return e.readNilIndexedProperty(obj, member.Object, member.Member.Value, indices, member.Member, ctx)
	}
	if record, ok := obj.(*runtime.RecordTypeValue); ok {
		if prop := recordMetaProperty(record, member.Member.Value); prop != nil && prop.IsIndexed {
			values, err := e.recordMetaPropertyIndices(indices, ctx)
			if err != nil {
				return err, true
			}
			return e.recordMetaPropertyRead(record, prop, values, node, ctx), true
		}
	}
	ctx.HoldTemporary(obj)
	if instance, ok := obj.(InterfaceInstanceValue); ok {
		underlying, value, handled := e.readInterfaceMemberIndex(instance, member.Member.Value, indices, node, ctx)
		if handled {
			return value, true
		}
		obj = underlying
	}
	if runtime.KindOf(obj) == runtime.KindObject {
		if value, handled := e.readObjectMemberIndex(obj, member.Member.Value, indices, node, ctx); handled {
			return value, true
		}
	}
	if record, ok := obj.(RecordInstanceValue); ok {
		if value, handled := e.readRecordMemberIndex(record, member.Member.Value, indices, node, ctx); handled {
			return value, true
		}
	}
	// Ordinary properties with class accessors can also be read through a class.
	if classMeta, ok := obj.(ClassMetaValue); ok {
		return e.evalClassMetaIndexedProperty(obj, classMeta, member.Member.Value, indices, node, ctx)
	}
	return nil, false
}

// readInterfaceMemberIndex returns the unwrapped receiver when no interface
// indexed property matches, so subsequent object/record dispatch uses it.
func (e *Evaluator) readInterfaceMemberIndex(instance InterfaceInstanceValue, name string, indices []ast.Expression, node *ast.IndexExpression, ctx *ExecutionContext) (Value, Value, bool) {
	underlying := instance.GetUnderlyingObjectValue()
	if underlying == nil {
		return nil, e.newError(node, "interface is nil"), true
	}
	if accessor, ok := instance.(PropertyAccessor); ok {
		if prop := accessor.LookupProperty(name); prop != nil && prop.IsIndexed {
			indexVals := make([]Value, len(indices))
			for idx, expr := range indices {
				indexVals[idx] = e.Eval(expr, ctx)
				if isError(indexVals[idx]) {
					return nil, indexVals[idx], true
				}
			}
			if runtime.KindOf(underlying) == runtime.KindObject {
				if obj, ok := underlying.(ObjectValue); ok {
					value := obj.ReadIndexedProperty(prop.Impl, indexVals, func(pi any, idx []Value) Value {
						return e.executeIndexedPropertyRead(underlying, pi, idx, node, ctx)
					})
					return nil, value, true
				}
			}
			return nil, e.newError(node, "interface underlying object is not a class instance"), true
		}
	}
	return underlying, nil, false
}

// A nonvirtual getter receives nil Self. Resolve it statically before
// preparing the original index expressions, so fallback never repeats them.
func (e *Evaluator) readNilIndexedProperty(obj Value, receiver ast.Expression, name string, expressions []ast.Expression, node ast.Node, ctx *ExecutionContext) (Value, bool) {
	class := e.staticClassInfoForNilReceiver(obj, receiver)
	if class == nil {
		return nil, false
	}
	descriptor := indexedClassDescriptor(class, name)
	if descriptor == nil {
		return nil, false
	}
	prop, ok := unwrapPropertyInfo(descriptor)
	if !ok || !prop.IsIndexed {
		return nil, false
	}
	method := class.LookupMethod(prop.ReadSpec)
	if method == nil || !isNonVirtualInstanceMethod(class, method) {
		return e.newError(node, "%s", e.nilReceiverMessage(obj, receiver, ctx)), true
	}
	indices, err := e.preparePropertyIndices(prop, expressions, node, ctx)
	if err != nil || ctx.Exception() != nil {
		return err, true
	}
	return e.withResolvedPropertyContext(prop, node, ctx, func() Value {
		return e.executeInheritedPropertyGetter(obj, class, method, prop, node, indices, ctx)
	}), true
}

func (e *Evaluator) readObjectMemberIndex(obj Value, name string, indices []ast.Expression, node *ast.IndexExpression, ctx *ExecutionContext) (Value, bool) {
	if accessor, ok := obj.(PropertyAccessor); ok {
		if prop := accessor.LookupProperty(name); prop != nil && prop.IsIndexed {
			pInfo, valid := unwrapPropertyInfo(prop.Impl)
			if !valid {
				return e.newError(node, "invalid property info type"), true
			}
			indexVals, err := e.preparePropertyIndices(pInfo, indices, node, ctx)
			if err != nil {
				return err, true
			}
			if object, ok := obj.(ObjectValue); ok {
				return object.ReadIndexedProperty(prop.Impl, indexVals, func(pi any, idx []Value) Value {
					return e.executeIndexedPropertyRead(obj, pi, idx, node, ctx)
				}), true
			}
		}
	}
	return nil, false
}

func (e *Evaluator) readRecordMemberIndex(record RecordInstanceValue, name string, indices []ast.Expression, node *ast.IndexExpression, ctx *ExecutionContext) (Value, bool) {
	if accessor, ok := record.(PropertyAccessor); ok {
		if prop := accessor.LookupProperty(name); prop != nil {
			indexVals := make([]Value, len(indices))
			for idx, expr := range indices {
				indexVals[idx] = e.Eval(expr, ctx)
				if isError(indexVals[idx]) {
					return indexVals[idx], true
				}
			}
			return record.ReadIndexedProperty(prop.Impl, indexVals, func(pi any, idx []Value) Value {
				return e.executeRecordIndexedPropertyRead(record, pi, idx, node, ctx)
			}), true
		}
	}
	return nil, false
}

// indexResolvedValue applies one level of indexing to an already-evaluated
// container. It is the tail of VisitIndexExpression, split out so that lvalue
// resolution (which must resolve the container itself, vivifying missing
// associative-array slots along the way) can reuse the read semantics without
// re-evaluating the base expression.
func (e *Evaluator) indexResolvedValue(leftVal Value, node *ast.IndexExpression, ctx *ExecutionContext) Value {
	if node.Index == nil {
		return e.newError(node, "index expression missing index")
	}

	if runtime.KindOf(leftVal) == runtime.KindNil {
		if value, handled := e.readNilIndexedProperty(leftVal, node.Left, "", []ast.Expression{node.Index}, node, ctx); handled {
			return value
		}
	}
	// Default class properties need the original index expression to capture storage.
	if runtime.KindOf(leftVal) == runtime.KindObject {
		if accessor, ok := leftVal.(PropertyAccessor); ok {
			if prop := accessor.GetDefaultProperty(); prop != nil && prop.IsIndexed {
				if info, valid := unwrapPropertyInfo(prop.Impl); valid {
					ctx.HoldTemporary(leftVal)
					indices, err := e.preparePropertyIndices(info, []ast.Expression{node.Index}, node, ctx)
					if err != nil {
						return err
					}
					return e.executeIndexedPropertyRead(leftVal, info, indices, node, ctx)
				}
			}
		}
	}

	indexVal := e.evalIndexOperand(leftVal, node.Index, ctx)
	if isError(indexVal) {
		return indexVal
	}
	if ctx.Exception() != nil {
		return e.nilValue()
	}

	return e.readResolvedIndex(leftVal, indexVal, node, ctx)
}

// evalIndexOperand keeps the selected storage alive if the index or a later
// argument rebinds its source. Hold the receiver itself so in-place mutations
// to arrays and default-property receivers remain visible.
func (e *Evaluator) evalIndexOperand(container Value, expr ast.Expression, ctx *ExecutionContext) Value {
	ctx.HoldTemporary(unwrapVariant(container))
	return e.Eval(expr, ctx)
}

// readResolvedIndex reads from an already captured container and index.
func (e *Evaluator) readResolvedIndex(leftVal, indexVal Value, node *ast.IndexExpression, ctx *ExecutionContext) Value {
	// Unwrap variants for indexing
	leftVal = unwrapVariant(leftVal)

	if record, ok := leftVal.(*runtime.RecordTypeValue); ok {
		if prop := recordMetaProperty(record, ""); prop != nil {
			return e.recordMetaPropertyRead(record, prop, []Value{indexVal}, node, ctx)
		}
	}

	// Handle JSON indexing
	if runtime.KindOf(leftVal) == runtime.KindJSON {
		return e.indexJSON(leftVal, indexVal, node)
	}

	// Handle default property access on objects, interfaces and records. An
	// interface with no default property of its own is replaced by its
	// underlying object, so indexing continues against that.
	if result, handled := e.indexViaDefaultProperty(&leftVal, indexVal, node, ctx); handled {
		return result
	}

	// Associative array read: a[key]. The key is an arbitrary value (not an
	// ordinal index). A missing key returns the element's zero value without
	// inserting it.
	if assoc, ok := leftVal.(*runtime.AssociativeArrayValue); ok {
		key, errVal := e.coerceAssociativeKey(assoc, indexVal, ctx)
		if errVal != nil {
			return errVal
		}
		if stored, present := assoc.Get(key); present {
			// Return the live stored value (like regular array indexing); value
			// semantics for record/static-array elements are enforced at
			// assignment time (`var b := a[k]` clones).
			return stored
		}
		return e.getZeroValueForType(assoc.ElementType(), ctx)
	}

	// Index must be an integer or enum for arrays and strings.
	// Variant indexes are cast per DWScript rules (may raise).
	index, ok := e.ExtractIndexWithVariantCast(indexVal, indexAccessPos(leftVal, node), ctx)
	if !ok {
		if ctx.Exception() != nil {
			return e.nilValue()
		}
		return e.newError(node, "index must be an ordinal value, got %s", indexVal.Type())
	}

	// Check if left side is an array
	if arrayVal, ok := leftVal.(*runtime.ArrayValue); ok {
		return e.IndexArray(arrayVal, index, node, ctx)
	}

	// Check if left side is a string
	if strVal, ok := leftVal.(*runtime.StringValue); ok {
		return e.IndexString(strVal, index, node, ctx)
	}

	return e.newError(node, "cannot index type %s", leftVal.Type())
}

// indexViaDefaultProperty resolves `x[i]` where x is an object, interface or
// record carrying a default (indexed) property. It reports whether it handled
// the access. When the receiver is an interface without a default property of
// its own, *leftVal is replaced by the underlying object so the caller keeps
// indexing against that.
func (e *Evaluator) indexViaDefaultProperty(
	leftVal *Value,
	indexVal Value,
	node *ast.IndexExpression,
	ctx *ExecutionContext,
) (Value, bool) {
	switch runtime.KindOf(*leftVal) {
	case runtime.KindObject:
		return e.readObjectDefaultProperty(*leftVal, indexVal, node, ctx)

	case runtime.KindInterface:
		ifaceVal, ok := (*leftVal).(InterfaceInstanceValue)
		if !ok {
			return nil, false
		}
		underlying := ifaceVal.GetUnderlyingObjectValue()
		if underlying == nil {
			return e.newError(node, "interface is nil"), true
		}

		// A default property declared on the interface itself is executed
		// against the underlying instance.
		if accessor, ok := (*leftVal).(PropertyAccessor); ok {
			if defaultProp := accessor.GetDefaultProperty(); defaultProp != nil && defaultProp.IsIndexed {
				if runtime.KindOf(underlying) == runtime.KindObject {
					if objVal, ok := underlying.(ObjectValue); ok {
						return objVal.ReadIndexedProperty(defaultProp.Impl, []Value{indexVal}, func(pi any, idx []Value) Value {
							return e.executeIndexedPropertyRead(underlying, pi, idx, node, ctx)
						}), true
					}
				}
				return e.newError(node, "interface underlying object is not a class instance"), true
			}
		}

		// Otherwise fall through to the underlying object.
		*leftVal = underlying
		if runtime.KindOf(underlying) == runtime.KindObject {
			return e.readObjectDefaultProperty(underlying, indexVal, node, ctx)
		}
		return nil, false
	}

	// Records: no default property means ordinary indexing (which will error).
	if recVal, ok := (*leftVal).(RecordInstanceValue); ok {
		if accessor, ok := (*leftVal).(PropertyAccessor); ok {
			if defaultProp := accessor.GetDefaultProperty(); defaultProp != nil {
				obj := *leftVal
				return recVal.ReadIndexedProperty(defaultProp.Impl, []Value{indexVal}, func(pi any, idx []Value) Value {
					return e.executeRecordIndexedPropertyRead(obj, pi, idx, node, ctx)
				}), true
			}
		}
	}

	return nil, false
}

// readObjectDefaultProperty reads a class instance's default indexed property,
// reporting whether the instance has one.
func (e *Evaluator) readObjectDefaultProperty(
	obj Value,
	indexVal Value,
	node *ast.IndexExpression,
	ctx *ExecutionContext,
) (Value, bool) {
	accessor, ok := obj.(PropertyAccessor)
	if !ok {
		return nil, false
	}
	defaultProp := accessor.GetDefaultProperty()
	if defaultProp == nil {
		return nil, false
	}
	objVal, ok := obj.(ObjectValue)
	if !ok {
		return nil, false
	}
	return objVal.ReadIndexedProperty(defaultProp.Impl, []Value{indexVal}, func(pi any, idx []Value) Value {
		return e.executeIndexedPropertyRead(obj, pi, idx, node, ctx)
	}), true
}

// VisitRecordLiteralExpression evaluates record literal expressions like TMyRecord(Field1: 1, Field2: 'hello').
// Handles typed and anonymous literals with field initialization and default values.
func (e *Evaluator) VisitRecordLiteralExpression(node *ast.RecordLiteralExpression, ctx *ExecutionContext) Value {
	if node == nil {
		return e.newError(node, "nil record literal")
	}

	// Determine record type
	var recordTypeName string
	var recordType *types.RecordType
	var metadata *runtime.RecordMetadata
	var fieldDecls map[string]*ast.FieldDecl
	literal, isRecord := types.GetUnderlyingType(e.resolvedSemanticType(node)).(*types.RecordType)
	switch {
	case node.TypeName != nil:
		recordTypeName = node.TypeName.Value
		if resolved, err := e.resolveTypeReference(node, recordTypeName, ctx); err == nil {
			if resolvedRecord, ok := types.GetUnderlyingType(resolved).(*types.RecordType); ok {
				recordType = resolvedRecord
			}
		}
	case isRecord:
		// Use the checked argument type even when a stored callback has
		// no live parameter scope or the caller is building another record.
		// For maps this also supplies the names to actually initialize.
		recordType = literal
		recordTypeName = recordType.Name
		// Array literals in the fields have their own checked types, even
		// when this map is itself an element of an enclosing array.
		previous := ctx.ArrayTypeContext()
		ctx.SetArrayTypeContext(nil)
		defer ctx.SetArrayTypeContext(previous)
	case ctx.RecordTypeContext() != nil:
		recordType = ctx.RecordTypeContext()
		recordTypeName = recordType.Name
	default:
		// Anonymous literal requires type context (should have been set by caller)
		return e.newError(node, "record literal requires explicit type name or type context")
	}

	if recordType == nil {
		// Look up record type via TypeSystem
		recordTypeAny := e.typeSystem.LookupRecord(recordTypeName)
		if recordTypeAny == nil {
			return e.newError(node, "unknown record type '%s'", recordTypeName)
		}

		recordTypeAccessor := recordTypeAny

		recordType = recordTypeAccessor.GetRecordType()
		if recordType == nil {
			return e.newError(node, "failed to extract record type for '%s'", recordTypeName)
		}

		metadata = recordTypeAccessor.GetMetadata()

		fieldDecls = recordTypeAny.GetFieldDecls()
	}

	if registered := e.typeSystem.LookupRecord(recordType.Name); registered != nil {
		metadata = registered.GetMetadata()
		fieldDecls = registered.GetFieldDecls()
	}

	// Evaluate field values
	fieldValues := make(map[string]Value)
	for _, field := range node.Fields {
		// Skip positional fields (not yet implemented)
		if field.Name == nil {
			return e.newError(node, "positional record field initialization not yet supported")
		}

		fieldName := field.Name.Value

		// Validate that the field exists in the record type
		fieldNameNorm := ident.Normalize(fieldName)
		if !recordType.HasField(fieldNameNorm) {
			return e.newError(node, "field '%s' does not exist in record type '%s'", fieldName, recordTypeName)
		}

		expectedFieldType := recordType.Fields[fieldNameNorm]
		fieldValue := e.evalWithExpectedType(field.Value, expectedFieldType, ctx)
		if isError(fieldValue) {
			return fieldValue
		}

		fieldValue = e.coerceTypedStorageValue(fieldValue, expectedFieldType, ctx)
		if statementStopped(fieldValue, ctx) {
			return fieldValue
		}
		// Store the field value (case-insensitive)
		fieldValues[fieldName] = captureOperand(fieldValue, true, ctx)
	}

	// Create field initializer callback for runtime constructor
	initializer := func(fieldName string, fieldType types.Type) runtime.Value {
		// Check if field was provided in literal (case-insensitive lookup)
		for providedName, val := range fieldValues {
			if ident.Equal(providedName, fieldName) {
				return val
			}
		}

		// Field not in literal - need to initialize it
		fieldNameNorm := ident.Normalize(fieldName)

		// Check for field initializer expression in FieldDecls
		if fieldDecls != nil {
			if fieldDecl, hasDecl := fieldDecls[fieldNameNorm]; hasDecl && fieldDecl.InitValue != nil {
				// Evaluate the field initializer AST expression directly
				fieldValue := e.Eval(fieldDecl.InitValue, ctx)
				if statementStopped(fieldValue, ctx) {
					return fieldValue
				}
				return cloneIfCopyable(e.coerceTypedStorageValue(fieldValue, fieldType, ctx))
			}
		}

		// No initializer - generate zero value
		return e.getZeroValueForType(fieldType, ctx)
	}

	// Create record using runtime constructor with initializer callback
	recordValue := runtime.NewRecordValueWithInitializer(recordType, metadata, initializer)

	return recordValue
}

// evalClassMetaIndexedProperty reads an indexed property through a class name, e.g.
// `TConvert.Prop[i]`. It reports handled=false when the class declares no such
// indexed property, so the caller can fall through to ordinary member access and
// produce the usual not-found diagnostic.
//
// Only accessors that need no instance are reachable this way: a class method, or an
// expression accessor evaluated in class context. An indexed property backed by an
// instance method is a compile-time error (see analyzeIndexedPropertyAccess); the
// runtime check here is the backstop for anything that slips past it.
func (e *Evaluator) evalClassMetaIndexedProperty(
	obj Value,
	classMetaVal ClassMetaValue,
	memberName string,
	indices []ast.Expression,
	node ast.Node,
	ctx *ExecutionContext,
) (Value, bool) {
	classInfo := classMetaVal.GetClassInfo()
	if classInfo == nil {
		return nil, false
	}
	propDesc := classInfo.LookupProperty(memberName)
	if propDesc == nil || !propDesc.IsIndexed {
		return nil, false
	}
	pInfo, ok := unwrapPropertyInfo(propDesc.Impl)
	if !ok {
		return e.newError(node, "invalid property info type"), true
	}
	indexVals, err := e.preparePropertyIndices(pInfo, indices, node, ctx)
	if err != nil {
		return err, true
	}
	return e.evalClassMetaIndexedPropertyValues(obj, classMetaVal, memberName, indexVals, node, ctx)
}

// evalClassMetaIndexedPropertyValues reads a class indexed property after its
// index arguments have been captured by the caller.
func (e *Evaluator) evalClassMetaIndexedPropertyValues(
	obj Value,
	classMetaVal ClassMetaValue,
	memberName string,
	indexVals []Value,
	node ast.Node,
	ctx *ExecutionContext,
) (Value, bool) {
	classInfo := classMetaVal.GetClassInfo()
	if classInfo == nil {
		return nil, false
	}
	propDesc := classInfo.LookupProperty(memberName)
	if propDesc == nil || !propDesc.IsIndexed {
		return nil, false
	}
	pInfo, ok := unwrapPropertyInfo(propDesc.Impl)
	if !ok {
		return e.newError(node, "invalid property info type"), true
	}
	if errVal := e.checkIndexedPropertyArity(pInfo, len(indexVals), node); errVal != nil {
		return errVal, true
	}

	switch pInfo.ReadKind {
	case types.PropAccessField, types.PropAccessMethod:
		method := classInfo.LookupClassMethod(pInfo.ReadSpec)
		if method == nil {
			return e.newError(node, "indexed property '%s' getter '%s' is not a class method, so it cannot be read through class '%s'",
				pInfo.Name, pInfo.ReadSpec, classMetaVal.GetClassName()), true
		}
		indexVals, errVal := e.indexedAccessorArgs(pInfo, indexVals, node)
		if errVal != nil {
			return errVal, true
		}
		if errVal := e.checkIndexedAccessorArity(pInfo, method, pInfo.ReadSpec, len(indexVals), "getter", node); errVal != nil {
			return errVal, true
		}
		return e.executeIndexedPropertyClassMethod(obj, method, indexVals, pInfo, node, ctx), true

	case types.PropAccessExpression:
		return e.executeIndexedPropertyExpressionRead(obj, pInfo, indexVals, node, ctx), true

	default:
		return e.newError(node, "indexed property '%s' has no read access", pInfo.Name), true
	}
}
