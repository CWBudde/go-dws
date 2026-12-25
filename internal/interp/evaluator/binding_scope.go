package evaluator

// scopedResult protects the successful return value before releasing the
// routine's slots. Failed calls leave the Result binding to ordinary cleanup.
func (e *Evaluator) scopedResult(value Value, caller *ExecutionContext) Value {
	caller.HoldTemporary(value)
	return value
}
