package js

import (
	"errors"
	"strconv"
	"strings"

	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/pkg/ident"
)

type browserHost struct{ resume string }

// ResumeName is the one page-level binding needed when a generator
// continues across script tags. The caller chooses a free numeric suffix.
func ResumeName(id uint) string {
	return "$dwsResume" + strconv.FormatUint(uint64(id), 10)
}

func (h *browserHost) prefix() string {
	if h.resume == "" {
		return ";"
	}
	return ";let " + h.resume + " = "
}

// EmitBrowser returns one fragment per pas2js section. A generator keeps
// locals, unit initialization and finalization in a single activation while
// the page runs its own JavaScript between calls. Single sections need no
// global binding. Script failures propagate to the browser.
func EmitBrowser(m *ir.Module, sections int, id uint) ([]string, error) {
	if sections < 1 {
		return nil, errors.New("browser program has no sections")
	}
	h := &browserHost{}
	if sections > 1 {
		h.resume = ResumeName(id)
	}
	code, err := emit(m, false, h)
	if err != nil {
		return nil, err
	}
	out := make([]string, sections)
	out[0] = string(code)
	if h.resume != "" {
		for i := range out {
			out[i] += ";" + h.resume + ".next();"
		}
		out[sections-1] += h.resume + " = undefined;"
	}
	return out, nil
}

func (e *emitter) browserCall(fn *ir.Function, args []string) string {
	switch name := ident.Normalize(fn.Name); name {
	case "browser.yield":
		if e.browser.resume != "" && signature(fn, ir.Void) {
			return "yield"
		}
	case "print", "println":
		if name == "println" {
			name = "PrintLn"
		} else {
			name = "Print"
		}
		for i, p := range fn.Params {
			if p.Type == ir.Int {
				args[i] = "Number(" + args[i] + ")"
			}
		}
		return name + "(" + strings.Join(args, ", ") + ")"
	}
	return ""
}
