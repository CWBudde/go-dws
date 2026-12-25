package rt

// NewException constructs an exception at the call site. Builtin classes
// are named, while a script-defined class has a nominal runtime type.
func (r *Runtime) NewException(class any, message Text) *Exception {
	e := &Exception{Message: message.String(), units: message, Position: r.At, explicit: true, trace: r.trace(r.At)}
	switch x := class.(type) {
	case Text:
		e.Class = x.String()
	case ClassRef:
		if !r.kind(ID(x), Class) {
			r.Fail("ClassType is nil")
			return nil
		}
		e.Type = ID(x)
		e.Class = r.Types[e.Type].Name
	default:
		r.Fail("Invalid exception class")
		return nil
	}
	return e
}

// MessageText returns the original script code units even when a message
// ends with half of a surrogate pair. Host diagnostics begin as UTF-8.
func (e *Exception) MessageText() Text {
	if e.units != "" {
		return e.units
	}
	return TextOf(e.Message)
}

// ExceptionIs checks nominal class ancestry when executing a typed handler.
func (r *Runtime) ExceptionIs(e *Exception, t ID) bool {
	return e != nil && r.kind(t, Class) && r.Is(ClassRef(e.Type), t, false)
}
