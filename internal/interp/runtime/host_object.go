package runtime

import (
	"fmt"

	"github.com/cwbudde/go-dws/pkg/ident"
)

// HostObject is a borrowed, comparable object identity. Copies do not keep
// the script object alive. Use it synchronously in calls from its execution.
type HostObject struct{ ref *hostReference }

// hostObjects belongs to one run, including all its nested calls. Keep
// only live handles, in reverse creation order for exceptional teardown.
type hostObjects struct {
	first *hostReference
	err   error
}

type hostReference struct {
	value      any
	object     *ObjectInstance
	owner      *hostObjects
	prev, next *hostReference
	release    func()
	attached   bool
}

// IsNil reports whether a script nil was supplied. A released handle keeps
// its identity, so IsNil remains false after Free.
func (h HostObject) IsNil() bool { return h.ref == nil }

// ClassName returns the runtime class of this object.
func (h HostObject) ClassName() (string, error) {
	if err := h.check(); err != nil {
		return "", err
	}
	return h.ref.object.ClassName(), nil
}

// Attach associates Go state with this instance once. The optional release
// function runs exactly once after destruction, on failed construction or
// at the end of execution. A rejected attachment stays with the caller.
func (h HostObject) Attach(value any, release func()) error {
	if err := h.check(); err != nil {
		return err
	}
	if h.ref.attached {
		return fmt.Errorf("host state already attached")
	}
	h.ref.value, h.ref.release, h.ref.attached = value, release, true
	return nil
}

// State returns the value supplied to Attach while the object is live.
func (h HostObject) State() (any, error) {
	if err := h.check(); err != nil {
		return nil, err
	}
	if !h.ref.attached {
		return nil, fmt.Errorf("no host state attached")
	}
	return h.ref.value, nil
}

func (h HostObject) check() error {
	if h.ref == nil {
		return fmt.Errorf("nil host object")
	}
	if h.ref.object == nil || h.ref.object.Destroyed {
		return fmt.Errorf("host object already released")
	}
	return nil
}

func checkObjectClass(obj *ObjectInstance, class string) error {
	if ident.Equal(class, "TObject") {
		return nil
	}
	for c := obj.Class; c != nil; c = c.GetParent() {
		if ident.Equal(c.GetName(), class) {
			return nil
		}
	}
	return fmt.Errorf("expected %s, got %s", class, obj.ClassName())
}

// BorrowObject exposes the dynamic instance without retaining a script
// reference. Aliases, including explicit casts, receive the same handle.
func (ctx *ExecutionContext) BorrowObject(value Value, class string) (HostObject, error) {
	value = comparisonReference(value)
	if IsNullish(value) {
		return HostObject{}, nil
	}
	obj, ok := value.(*ObjectInstance)
	if !ok || obj == nil {
		return HostObject{}, fmt.Errorf("expected %s object, got %T", class, value)
	}
	if obj.Destroyed {
		return HostObject{}, fmt.Errorf("host object already released")
	}
	if err := checkObjectClass(obj, class); err != nil {
		return HostObject{}, err
	}
	if obj.host != nil {
		h := HostObject{obj.host}
		if _, err := ctx.ResolveObject(h, class); err != nil {
			return HostObject{}, err
		}
		return h, nil
	}
	s := ctx.hosts
	ref := &hostReference{owner: s, object: obj, next: s.first}
	if s.first != nil {
		s.first.prev = ref
	}
	s.first = ref
	obj.host = ref
	return HostObject{ref}, nil
}

// ResolveObject accepts nil or a live result belonging to this execution.
func (ctx *ExecutionContext) ResolveObject(h HostObject, class string) (Value, error) {
	if h.IsNil() {
		return &NilValue{ClassType: class}, nil
	}
	if h.ref.owner != ctx.hosts {
		return nil, fmt.Errorf("host object belongs to a different execution")
	}
	if err := h.check(); err != nil {
		return nil, err
	}
	obj := h.ref.object
	if err := checkObjectClass(obj, class); err != nil {
		return nil, err
	}
	return obj, nil
}

// Detach before invoking Go. A retained handle must not retain the script
// object, the receiver state, or other objects through its list links.
func (ref *hostReference) close() {
	if ref.object == nil {
		return
	}
	s := ref.owner
	if ref.prev != nil {
		ref.prev.next = ref.next
	} else {
		s.first = ref.next
	}
	if ref.next != nil {
		ref.next.prev = ref.prev
	}
	release := ref.release
	ref.prev, ref.next, ref.object, ref.value, ref.release = nil, nil, nil, nil, nil
	if release != nil {
		defer func() {
			if v := recover(); v != nil && s.err == nil {
				s.err = fmt.Errorf("host object cleanup: %v", v)
			}
		}()
		release()
	}
}

// CloseHostObjects revokes any remaining borrowed handles, including
// exceptional exits before the program could finalize its bindings.
func (ctx *ExecutionContext) CloseHostObjects() error {
	s := ctx.hosts
	if s == nil {
		return nil
	}
	for s.first != nil {
		s.first.close()
	}
	return s.err
}
