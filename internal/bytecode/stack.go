package bytecode

import (
	"github.com/cwbudde/go-dws/internal/backend/compiled/rt"
	"github.com/cwbudde/go-dws/internal/errors"
	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/pkg/token"
)

type callSite struct {
	saved rt.Position
	fn    uint32
}

// The main frame and a top-level unit section are outside the script's
// recursion budget. Only discount a section called directly from main.
func (m *machine) recursionExceeded() bool {
	n := len(m.frames)
	if n <= m.limit {
		return false
	}
	return n > m.limit+1 || m.prog.routines[m.frames[1].fn].phase == 0
}

func (m *machine) CurrentUnit() string {
	if len(m.frames) == 0 {
		return ""
	}
	return m.prog.routines[m.frames[len(m.frames)-1].fn].unit
}

// GetStackTrace labels call sites by callee. CurrentStackTrace labels each
// instruction by the routine containing it and includes the current instruction.
func (m *machine) callSites() errors.StackTrace {
	trace := make(errors.StackTrace, 0, len(m.frames))
	for i, site := range m.frames {
		if i == 0 || m.prog.routines[site.fn].phase != 0 {
			continue
		}
		name := m.prog.layout.Functions[site.fn].Name
		pos := token.Position{Line: site.saved.Line, Column: site.saved.Column}
		trace = append(trace, errors.NewStackFrame(name, "", &pos))
	}
	return trace
}
func (m *machine) GetCallStackString() string       { return m.callSites().String() }
func (m *machine) GetCallStackArray() runtime.Value { return runtime.StackRecords(m.callSites()) }
