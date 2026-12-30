//go:build cgo

package main

import "C"

import (
	"cmp"
	"unsafe"

	"github.com/cwbudde/go-dws/internal/backend/compiled/rt"
)

// DWSFault signals a failed native guard.
//
//export DWSFault
func DWSFault(code uint32) {
	switch code {
	case 1:
		program.Fail("Division by zero")
	case 2:
		program.Fail("negative shift amount")
	default:
		program.Fail("Invalid function pointer")
	}
}

// DWSBuiltin invokes the implementation of a checked library signature.
//
//export DWSBuiltin
func DWSBuiltin(dst, fn uint32, words *uint64, n uint32) uint64 {
	return program.LibraryCall(dst, fn, unsafe.Slice(words, n))
}

// DWSBind captures the leading arguments of a concrete native function.
//
//export DWSBind
func DWSBind(dst, fn uint32, words *uint64, n uint32) uint64 {
	args := program.Arguments(program.Functions[fn].Params[:n], unsafe.Slice(words, n))
	return program.Pin(dst, program.BindClosure(fn, args))
}

// DWSInvoke enters a compiled closure with a checked function signature.
//
//export DWSInvoke
func DWSInvoke(dst uint32, handle uint64, sig uint32, words *uint64, n uint32) uint64 {
	t := &program.Types[sig]
	args := program.Arguments(t.Params, unsafe.Slice(words, n))
	result := program.Invoke(program.Get(handle), args)
	return program.Encode(t.Return, dst, result)
}

// DWSDefault creates default record or map storage.
//
//export DWSDefault
func DWSDefault(dst, t uint32) uint64 { return program.Pin(dst, program.Initial(t)) }

// DWSClassRef materializes a static class reference.
//
//export DWSClassRef
func DWSClassRef(dst, t uint32) uint64 { return program.Pin(dst, rt.ClassRef(t)) }

// DWSConstruct allocates an object through a class reference.
//
//export DWSConstruct
func DWSConstruct(dst uint32, ref uint64) uint64 {
	class, ok := program.Get(ref).(rt.ClassRef)
	if !ok {
		program.Fail("ClassType is nil")
		return 0
	}
	return program.Pin(dst, program.NewObject(rt.ID(class)))
}

// DWSMapIndex returns the address of an associative-array entry.
//
//export DWSMapIndex
func DWSMapIndex(dst uint32, handle uint64, t uint32, key uint64) uint64 {
	d := &program.Types[t]
	c := program.MapIndex(program.Get(handle), program.Decode(d.Key, key), d.Elem)
	return program.Pin(dst, c)
}

// DWSTextCompare returns the ordinal ordering of two UTF-16 strings.
//
//export DWSTextCompare
func DWSTextCompare(a, b uint64) int64 { return int64(cmp.Compare(text(a), text(b))) }

// DWSEqual tests identity or value equality for reference-valued operands.
//
//export DWSEqual
func DWSEqual(t uint32, a, b uint64) uint32 {
	return flag(program.Same(t, program.Get(a), program.Get(b)))
}

// DWSConvert performs the declared conversion and roots any managed result.
//
//export DWSConvert
func DWSConvert(dst, src, target uint32, value uint64) uint64 {
	return program.Encode(target, dst, program.Convert(src, target, program.Decode(src, value)))
}
