package rt

import (
	"fmt"
	"strings"
)

var exceptionCalls = exceptionLibrary()

func (l *Layout) bindException(f *Function) Builtin { return exceptionCalls.bind(l, f) }

func exceptionLibrary() serviceTable {
	s := make(serviceTable)
	for _, k := range []Kind{ClassRefKind, String} {
		s.add("exception.create", func(r *Runtime, a []any) any {
			message := as[Text](a[1])
			return r.NewException(a[0], message)
		}, ExceptionKind, k, String)
	}
	s.add("exception.is", func(r *Runtime, a []any) any {
		ref := as[ClassRef](a[0])
		e := as[*Exception](a[1])
		return r.ExceptionIs(e, ID(ref))
	}, Boolean, ClassRefKind, ExceptionKind)
	s.add("exception.is", func(r *Runtime, a []any) any {
		e := as[*Exception](a[0])
		name := as[Text](a[1])
		return r.matchesException(e, name.String())
	}, Boolean, ExceptionKind, String)
	s.add("exception.raised", func(r *Runtime, a []any) any {
		if e := as[*Exception](a[0]); e != nil {
			return e
		}
		return &Exception{Class: "EScriptError", Message: "Object not instantiated", Position: r.At, trace: r.trace(r.At)}
	}, ExceptionKind, ExceptionKind)
	for _, k := range []string{"message", "classname", "stacktrace"} {
		s.add("exception."+k, exceptionText(k), String, ExceptionKind)
	}
	return s
}

func (r *Runtime) matchesException(e *Exception, name string) bool {
	if e == nil {
		return false
	}
	if sameIdentifier(name, "Exception") || sameIdentifier(name, e.Class) {
		return true
	}
	// Named and class-reference handlers must see the same ancestors,
	// including when a named built-in has no nominal ID of its own.
	for i := range r.Types {
		d := &r.Types[i]
		if d.Kind == Class && sameIdentifier(d.Name, name) && r.ExceptionIs(e, ID(i)) {
			return true
		}
	}
	return false
}

func exceptionText(field string) Builtin {
	return func(r *Runtime, a []any) any {
		e := as[*Exception](a[0])
		if e == nil {
			if field == "stacktrace" {
				return Text("")
			}
			r.Fail("Object not instantiated")
			return nil
		}
		switch field {
		case "classname":
			if e.Class == "" || e.Class == "EScriptError" && !e.explicit {
				return TextOf("Exception")
			}
			return TextOf(e.Class)
		case "stacktrace":
			return TextOf(e.trace)
		default:
			return e.displayMessage()
		}
	}
}

// Script code sees the position of a runtime fault as part of its message.
// A stack overflow keeps the bare message, as in the evaluator.
func (e *Exception) displayMessage() Text {
	if e.explicit || e.Position.Line == 0 || e.Class == "EScriptStackOverflow" {
		return e.MessageText()
	}
	return TextOf(e.DiagnosticMessage() + e.Position.location())
}

// DiagnosticMessage includes a faulting routine name but leaves the source
// position to the separate line and column fields on the diagnostic stream.
func (e *Exception) DiagnosticMessage() string {
	if !e.explicit && !e.Position.RecordMethod && e.Position.Routine != "" && e.Position.Line > 0 && (e.Class == "EScriptError" || e.Class == "EDelphi") {
		return e.Message + " in " + e.Position.Routine
	}
	return e.Message
}

// UnhandledMessage formats the message for an uncaught exception. The
// initial location is embedded only when both raise sites must be displayed.
func (e *Exception) UnhandledMessage() string {
	msg := e.DiagnosticMessage()
	if e.userRaised {
		msg = "User defined exception: " + msg
	}
	if e.reRaise.Line > 0 {
		if e.Position.Line > 0 && !strings.Contains(msg, "[line:") {
			msg += e.Position.location()
		}
		msg += e.reRaise.location()
	}
	return msg
}

func (p Position) location() string { return fmt.Sprintf(" [line: %d, column: %d]", p.Line, p.Column) }

// Callers returns the snapshot above the fault's own position. It survives
// rethrows and cleanup calls after the original frames have been popped.
func (e *Exception) Callers() string {
	_, tail, _ := strings.Cut(e.trace, "\n")
	return tail
}

// ScriptStackTrace keeps the constructor frame for user exceptions. A
// runtime fault already reports its actual instruction in the message.
func (e *Exception) ScriptStackTrace() Text {
	if e == nil {
		return ""
	}
	if e.explicit {
		return TextOf(e.trace)
	}
	return TextOf(e.Callers())
}

// SetStackTrace supplies a snapshot of the active backend's script frames.
func (r *Runtime) SetStackTrace(fn func(Position) string) { r.snapshot = fn }

func (r *Runtime) trace(p Position) string {
	if r.snapshot != nil {
		return r.snapshot(p)
	}
	if p.Line == 0 {
		return ""
	}
	return p.Routine + p.location()
}

// Record positions while all callers are live. Catching or rethrowing the
// exception later must preserve that original chain.
func (s *Stack) stackTrace(p Position) string {
	return FormatTrace(p, len(s.frames)-1, func(i int) Position { return s.frames[i+1].saved })
}

// FormatTrace renders the current instruction and its callers. Frame zero
// is the program entry, which has no caller.
func FormatTrace(p Position, depth int, caller func(int) Position) string {
	var b strings.Builder
	for i := depth - 1; i >= 0; i-- {
		if p.Line > 0 {
			if b.Len() != 0 {
				b.WriteByte('\n')
			}
			b.WriteString(p.Routine)
			b.WriteString(p.location())
		}
		if i > 0 {
			p = caller(i)
		}
	}
	return b.String()
}
