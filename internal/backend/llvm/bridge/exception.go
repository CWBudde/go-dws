//go:build cgo

package main

import "C"

import "github.com/cwbudde/go-dws/internal/backend/compiled/rt"

// DWSClassOf returns the nominal class reference of a live instance.
//
//export DWSClassOf
func DWSClassOf(dst uint32, handle uint64) uint64 {
	o, ok := program.Get(handle).(*rt.Object)
	if !ok {
		program.Fail("Object not instantiated")
		return 0
	}
	return program.Pin(dst, program.ClassOf(o))
}

// DWSException constructs a script exception from a name or class reference.
//
//export DWSException
func DWSException(dst uint32, class, message uint64) uint64 {
	return program.Pin(dst, program.NewException(program.Get(class), text(message)))
}

func exception(handle uint64) *rt.Exception {
	e, ok := program.Get(handle).(*rt.Exception)
	if !ok {
		program.Fail("Object not instantiated")
		return nil
	}
	return e
}

// DWSExceptionIs tests the caught object's nominal class ancestry.
//
//export DWSExceptionIs
func DWSExceptionIs(handle uint64, t uint32) uint32 {
	return flag(program.ExceptionIs(exception(handle), t))
}

// DWSExceptionClass returns a caught exception's class name.
//
//export DWSExceptionClass
func DWSExceptionClass(dst uint32, handle uint64) uint64 {
	e := exception(handle)
	if e == nil {
		return 0
	}
	return program.Pin(dst, rt.TextOf(e.Class))
}

// DWSExceptionMessage returns a caught exception's original message.
//
//export DWSExceptionMessage
func DWSExceptionMessage(dst uint32, handle uint64) uint64 {
	e := exception(handle)
	if e == nil {
		return 0
	}
	return program.Pin(dst, e.MessageText())
}
