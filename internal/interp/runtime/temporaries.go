package runtime

// A caller and all its nested execution contexts share one stack. A call
// can return through a cloned context, but its result belongs to the
// statement evaluating the call. Nested statements release only their suffix.
type temporaryStack struct {
	values []Value
}

// TemporaryMark identifies the caller's live temporaries.
func (ctx *ExecutionContext) TemporaryMark() int {
	if ctx.temporaries == nil {
		return 0
	}
	return len(ctx.temporaries.values)
}

// RetainTemporary keeps a borrowed operand or receiver alive until its
// matching release. No reference survives the enclosing statement. Any
// store or host export takes its own reference through IncrementRef.
func (ctx *ExecutionContext) RetainTemporary(value Value) Value {
	if m, ok := ctx.refCountManager.(*defaultRefCountManager); ok {
		return m.retain(value)
	}
	if ctx.refCountManager != nil {
		return ctx.refCountManager.IncrementRef(value)
	}
	return value
}

// HoldTemporary protects a borrowed value across the evaluation of a
// sibling expression that could release its last owner.
func (ctx *ExecutionContext) HoldTemporary(value Value) {
	if ctx.refCountManager != nil && HasManagedStorage(value) {
		ctx.AdoptTemporary(ctx.RetainTemporary(value))
	}
}

// AdoptTemporary takes over one existing reference, for example the Result
// slot of a returning function. A subsequent store retains its own reference.
func (ctx *ExecutionContext) AdoptTemporary(value Value) {
	if value == nil || ctx.refCountManager == nil {
		return
	}
	if ctx.temporaries == nil {
		ctx.temporaries = &temporaryStack{}
	}
	ctx.temporaries.values = append(ctx.temporaries.values, value)
}

// ReleaseTemporaries releases references acquired since mark in reverse order.
// Pop each slot before running the destructor, which can evaluate more code.
func (ctx *ExecutionContext) ReleaseTemporaries(mark int) {
	stack := ctx.temporaries
	if stack == nil {
		return
	}
	for len(stack.values) > mark {
		i := len(stack.values) - 1
		value := stack.values[i]
		stack.values[i] = nil
		stack.values = stack.values[:i]
		ctx.refCountManager.DecrementRef(value)
	}
}

// FinishStatement releases the temporaries of a completed statement and
// reclaims abandoned closures.
func (ctx *ExecutionContext) FinishStatement(mark int) {
	ctx.ReleaseTemporaries(mark)
	if m, ok := ctx.refCountManager.(*defaultRefCountManager); ok {
		m.collectClosures()
	}
}
