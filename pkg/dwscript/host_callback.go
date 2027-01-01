package dwscript

import (
	"fmt"
	"reflect"
)

// LookupCallback binds a top-level routine from the checked main script
// to the requested Go function type. It selects a matching overload by
// signature. Like callback arguments, the result must be called synchronously
// before the current host call returns. Use a final error result to handle
// script exceptions and expired callbacks.
func LookupCallback[F any](call CallContext, name string) (F, error) {
	var zero F
	target := reflect.TypeFor[F]()
	if target.Kind() != reflect.Func {
		return zero, fmt.Errorf("expected callback function type, got %s", target)
	}
	sig, err := detectSignature(name, target, map[reflect.Type]bool{}, true)
	if err != nil {
		return zero, err
	}
	cb, err := call.frame.LookupCallback(name, target, sig)
	if err != nil {
		return zero, err
	}
	f, ok := cb.(F)
	if !ok {
		return zero, fmt.Errorf("callback %q: expected %s, got %T", name, target, cb)
	}
	return f, nil
}
