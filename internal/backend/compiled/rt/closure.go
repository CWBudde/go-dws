package rt

// Closure binds a compiled routine ID and its leading arguments. Local
// addresses remain shared. Inline captures are copied at the binding site.
type Closure struct {
	captured []any
	refs     int
	target   ID
}

// BindClosure creates a callable value without acquiring a language owner.
func (r *Runtime) BindClosure(target ID, args []any) *Closure {
	if !r.routine(target) || len(args) > len(r.Functions[target].Params) {
		r.Fail("Invalid function pointer")
		return nil
	}
	c := &Closure{target: target, captured: make([]any, len(args))}
	for i, v := range args {
		c.captured[i] = Clone(v)
	}
	return c
}

func (c *Closure) retain(r *Runtime) {
	if c == nil {
		return
	}
	c.refs++
	if c.refs == 1 {
		for _, v := range c.captured {
			r.Retain(v)
		}
	}
}

func (c *Closure) release(r *Runtime) {
	if c == nil || c.refs == 0 {
		return
	}
	c.refs--
	if c.refs == 0 {
		for _, v := range c.captured {
			r.Release(v)
		}
	}
}

// Invoke calls a compiled closure with its bound arguments prepended.
func (r *Runtime) Invoke(fn any, args []any) any {
	c, ok := fn.(*Closure)
	if !ok || c == nil {
		r.Fail("Function pointer is nil")
		return nil
	}
	all := make([]any, 0, len(c.captured)+len(args))
	all = append(all, c.captured...)
	return r.Call(c.target, append(all, args...))
}

func sameClosure(a, b *Closure) bool {
	if a == b {
		return true
	}
	if a == nil || b == nil || a.target != b.target || len(a.captured) != len(b.captured) {
		return false
	}
	if len(a.captured) == 0 {
		return true
	}
	if len(a.captured) == 1 {
		switch a.captured[0].(type) {
		case *Object, ClassRef:
			return a.captured[0] == b.captured[0]
		}
	}
	return false
}
