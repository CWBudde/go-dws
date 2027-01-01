package js

import (
	"fmt"
	"strconv"

	"github.com/cwbudde/go-dws/internal/structure"
)

func (e *emitter) seq(body structure.Seq) error {
	if h := e.browser; h != nil && len(h.importNames) != 0 && len(h.Inline) != 0 {
		outer := h.links
		e.bindScopeImports(body)
		defer func() { h.links = outer }()
	}
	for _, s := range body {
		if err := e.statement(s); err != nil {
			return err
		}
	}
	return nil
}

func (e *emitter) block(header string, body structure.Seq) error {
	e.line(header + " {")
	e.depth++
	err := e.seq(body)
	e.depth--
	e.line("}")
	return err
}

func label(l structure.Label) string { return "$L" + strconv.Itoa(int(l)) }

func (e *emitter) statement(stmt structure.Stmt) error {
	switch s := stmt.(type) {
	case *structure.Exec:
		return e.instruction(s.Instr)
	case *structure.Copy:
		e.line(e.values[s.Dst] + " = " + e.values[s.Src] + ";")
	case *structure.If:
		if err := e.block("if ("+e.values[s.Cond]+")", s.Then); err != nil {
			return err
		}
		if len(s.Else) != 0 {
			return e.block("else", s.Else)
		}
	case *structure.Scope:
		return e.block(label(s.Label)+":", s.Body)
	case *structure.Loop:
		return e.block(label(s.Label)+": while (true)", s.Body)
	case *structure.Try:
		return e.protect(s)
	case *structure.Dispatch:
		return e.dispatch(s)
	default:
		return e.transfer(stmt)
	}
	return nil
}

func (e *emitter) transfer(stmt structure.Stmt) error {
	switch s := stmt.(type) {
	case *structure.Break:
		e.line("break " + label(s.Label) + ";")
	case *structure.Continue:
		e.line("continue " + label(s.Label) + ";")
	case *structure.Return:
		if s.Value == nil {
			e.line("return;")
		} else {
			v := e.values[s.Value]
			if e.inline(s.Value.Type) {
				v = "$clone(" + v + ")"
			}
			e.line("return " + v + ";")
		}
	case *structure.Throw:
		e.line("throw " + e.values[s.Value] + ";")
	case *structure.Next:
		e.line("$pc = " + strconv.Itoa(s.Case) + ";")
		e.line("continue $dispatch;")
	default:
		return fmt.Errorf("unknown structured statement %T", stmt)
	}
	return nil
}

// Normal cleanup and exceptional rethrows are explicit in the IR.
// Only hosts with JS bindings expose native JS errors to script handlers.
func (e *emitter) protect(s *structure.Try) error {
	if err := e.block("try", s.Body); err != nil {
		return err
	}
	e.line("catch ($error) {")
	e.depth++
	switch {
	case e.browser != nil && e.browser.Standalone:
		e.line("$error = $hostException($error);")
	case e.browser != nil:
		e.line("$error = $pageException($error);")
	default:
		e.line("if (!($error instanceof $ScriptError)) throw $error;")
	}
	e.line(e.values[s.Exception] + " = $error;")
	err := e.seq(s.Handler)
	e.depth--
	e.line("}")
	return err
}

func (e *emitter) dispatch(s *structure.Dispatch) error {
	e.line("let $pc = 0;")
	e.line("$dispatch: while (true) {")
	e.depth++
	e.line("switch ($pc) {")
	e.depth++
	for i, c := range s.Cases {
		if err := e.block("case "+strconv.Itoa(i)+":", c); err != nil {
			return err
		}
	}
	e.line("default: throw new Error(\"invalid program counter\");")
	e.depth--
	e.line("}")
	e.depth--
	e.line("}")
	return nil
}
