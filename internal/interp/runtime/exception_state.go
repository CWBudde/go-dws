package runtime

// exceptionState belongs to the execution, not a particular lexical
// environment. A host callback or last-release destructor can raise on
// the engine context while a nested routine is running on its clone.
type exceptionState struct {
	pending      pendingException
	handler      any
	cleanupDepth int
	aborting     bool
}

type pendingException struct {
	value any
	owned *ObjectInstance
}

func (ctx *ExecutionContext) exceptionState() *exceptionState {
	if ctx.exceptions == nil {
		ctx.exceptions = &exceptionState{}
	}
	return ctx.exceptions
}

// Exception returns the active exception or the last uncaught diagnostic.
func (ctx *ExecutionContext) Exception() any { return ctx.exceptionState().pending.value }

// SetException gives an in-flight script exception a reference of its own.
// Retain before release so re-raising a caught object remains safe even when
// the handler's alias is its only other owner.
func (ctx *ExecutionContext) SetException(exc any) {
	state := ctx.exceptionState()
	next := pendingException{value: exc}
	if value, ok := exc.(*ExceptionValue); ok {
		switch {
		case value == nil:
			next.value = nil
		case state.pending.value == value:
			return
		case value.Instance != nil && ctx.refCountManager != nil:
			ctx.refCountManager.IncrementRef(value.Instance)
			next.owned = value.Instance
		}
	}
	prior := state.pending
	state.pending = next
	ctx.releaseException(&prior)
}

// HandlerException returns the exception exposed to a bare raise.
func (ctx *ExecutionContext) HandlerException() any { return ctx.exceptionState().handler }

// SetHandlerException updates the borrowed handler view.
func (ctx *ExecutionContext) SetHandlerException(exc any) { ctx.exceptionState().handler = exc }

func (state *exceptionState) take() pendingException {
	saved := state.pending
	state.pending = pendingException{}
	return saved
}

// SuspendException transfers the pending reference out of the way of a
// finally block or destructor. Resume only if cleanup completed normally.
func (ctx *ExecutionContext) SuspendException() func() {
	state := ctx.exceptionState()
	saved := state.take()
	return func() {
		if state.pending.value == nil {
			state.pending = saved
			return
		}
		ctx.releaseException(&saved)
	}
}

// HandleException keeps the caught object alive until this handler exits.
// A nested raise takes its own reference and can outlive this scope.
func (ctx *ExecutionContext) HandleException() func() {
	state := ctx.exceptionState()
	caught := state.take()
	previous := state.handler
	state.handler = caught.value
	return func() {
		state.handler = previous
		ctx.releaseException(&caught)
	}
}

// CleanupAborted reports whether a finalization limit was reached. Release
// the remaining references without entering any more user destructors.
func (ctx *ExecutionContext) CleanupAborted() bool { return ctx.exceptionState().aborting }

// ExceptionCleanupOverflow bounds chains of destructors that throw another
// exception while replacing one in flight. They run after the previous
// routine frame has popped, so the script stack alone cannot bound them.
func (ctx *ExecutionContext) ExceptionCleanupOverflow() bool {
	return ctx.exceptionState().cleanupDepth > ctx.callStack.MaxDepth()
}

// releaseException drops the script owner, leaving the diagnostic available to
// interpreter clients. Detach first because a destructor can raise again.
func (ctx *ExecutionContext) releaseException(p *pendingException) bool {
	if p.owned == nil {
		return false
	}
	owner := p.owned
	p.owned = nil
	state := ctx.exceptionState()
	state.cleanupDepth++
	defer func() { state.cleanupDepth-- }()
	ctx.refCountManager.ReleaseObject(owner)
	return true
}
