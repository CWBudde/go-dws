//go:build cgo

package main

import "C"

import (
	"fmt"
	"os"
	"unsafe"

	"github.com/cwbudde/go-dws/internal/backend/compiled/rt"
)

// DWSText imports a length-delimited UTF-8 constant, including embedded NUL.
//
//export DWSText
func DWSText(dst uint32, data unsafe.Pointer, n uint64) uint64 {
	return program.Pin(dst, rt.TextOf(unsafe.String((*byte)(data), n)))
}

func text(word uint64) rt.Text {
	t, ok := program.Get(word).(rt.Text)
	if !ok {
		program.Fail("Expected a string")
	}
	return t
}

// DWSConcat concatenates UTF-16 code units without transcoding.
//
//export DWSConcat
func DWSConcat(dst uint32, a, b uint64) uint64 {
	return program.Pin(dst, program.Concat(text(a), text(b)))
}

// DWSWrite emits a string to the script output stream.
//
//export DWSWrite
func DWSWrite(word uint64) {
	if _, err := fmt.Fprint(os.Stdout, text(word).String()); err != nil {
		program.Fail(err.Error())
	}
}

// DWSAlloc creates a local cell holding a fresh default value.
//
//export DWSAlloc
func DWSAlloc(dst, t uint32) uint64 {
	return program.Pin(dst, program.NewCell(t))
}

// DWSGlobal returns the address of a declared global.
//
//export DWSGlobal
func DWSGlobal(dst, index uint32) uint64 { return program.Pin(dst, &program.Globals[index]) }

func address(handle uint64) *rt.Cell {
	c, ok := program.Get(handle).(*rt.Cell)
	if !ok {
		return nil
	}
	return c
}

// DWSLoad reads an address and returns the declared scalar bits or handle.
//
//export DWSLoad
func DWSLoad(dst uint32, handle uint64, t uint32) uint64 {
	return program.Encode(t, dst, program.Load(address(handle)))
}

// DWSStore updates a cell. Projections manage their own language references.
//
//export DWSStore
func DWSStore(handle uint64, t uint32, value uint64) {
	program.Store(address(handle), program.Decode(t, value))
}

// DWSField projects a field relative to its declaring layout.
//
//export DWSField
func DWSField(dst uint32, handle uint64, t, index uint32) uint64 {
	return program.Pin(dst, program.Field(program.Get(handle), t, index))
}

// DWSArray allocates fresh inline or dynamic array storage.
//
//export DWSArray
func DWSArray(dst, t uint32, n int64) uint64 {
	return program.Pin(dst, program.NewArray(t, n))
}

// DWSIndex projects a live array element address.
//
//export DWSIndex
func DWSIndex(dst uint32, handle uint64, index int64) uint64 {
	return program.Pin(dst, program.Index(program.Get(handle), index))
}

// DWSLength returns a string's UTF-16 length or an array's element count.
//
//export DWSLength
func DWSLength(handle uint64) int64 {
	switch v := program.Get(handle).(type) {
	case rt.Text:
		return v.Len()
	case *rt.Map:
		return v.Len()
	case *rt.Array:
		if v != nil {
			return int64(len(v.Cells))
		}
	case nil:
	default:
		program.Fail("Expected an array or string")
	}
	return 0
}

// DWSResize changes the shared length of a dynamic array.
//
//export DWSResize
func DWSResize(handle uint64, n int64) {
	a, ok := program.Get(handle).(*rt.Array)
	if !ok {
		program.Fail("Expected a dynamic array")
		return
	}
	program.Resize(a, n)
}

// DWSObject constructs a fresh instance of the given class.
//
//export DWSObject
func DWSObject(dst, t uint32) uint64 { return program.Pin(dst, program.NewObject(t)) }

// DWSCast checks a class or interface conversion while preserving identity.
//
//export DWSCast
func DWSCast(dst uint32, handle uint64, t, fromInterface uint32) uint64 {
	return program.Pin(dst, program.Cast(program.Get(handle), t, fromInterface != 0))
}

// DWSResolve selects a method by signature, slot and runtime class.
//
//export DWSResolve
func DWSResolve(handle uint64, sig, slot, fromInterface uint32) uint32 {
	return program.Resolve(program.Get(handle), sig, slot, fromInterface != 0)
}

// DWSRetain adds a language owner.
//
//export DWSRetain
func DWSRetain(handle uint64) { program.Retain(program.Get(handle)) }

// DWSRelease drops a language owner, possibly invoking a native destructor.
//
//export DWSRelease
func DWSRelease(handle uint64) { program.Release(program.Get(handle)) }
