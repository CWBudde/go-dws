package rt

import "github.com/cwbudde/go-dws/pkg/ident"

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
	case nil:
		r.Fail("ClassType is nil")
		return nil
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
	if e == nil || !r.kind(t, Class) {
		return false
	}
	// Script classes keep their nominal ID, including across units that
	// declare unrelated classes with the same spelling.
	if e.Type != 0 {
		return r.Is(ClassRef(e.Type), t, false)
	}
	if e.Class == "" {
		return false
	}
	// A program can omit the concrete class for a built-in fault while
	// still declaring a handler for the common Exception base.
	if ident.Equal(r.Types[t].Name, "Exception") {
		return true
	}
	// Each unit can contribute its own built-in declarations. Check every
	// matching hierarchy instead of relying on the first ID in the layout.
	for i := range r.Types {
		d := &r.Types[i]
		if d.Kind == Class && ident.Equal(d.Name, e.Class) && r.Is(ClassRef(i), t, false) {
			return true
		}
	}
	return false
}
