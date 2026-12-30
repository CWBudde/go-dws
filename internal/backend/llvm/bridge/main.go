//go:build cgo

// Package main builds the C archive used by a standalone DWScript program.
// Only declaration IDs, scalar bits, temporary handles and synchronous
// pointers to native buffers cross the ABI. One executable runs one program.
package main

/*
#cgo linux CFLAGS: -D_GNU_SOURCE
#include <stdint.h>
#if defined(__linux__) && defined(__x86_64__)
#include <pthread.h>
// The Linux/amd64 process enters the program on its main thread. The stack
// grows toward lower addresses. Require room for the first native call too.
static inline uintptr_t dws_stack_limit(uint64_t reserve) {
 pthread_attr_t attr;
 if (pthread_getattr_np(pthread_self(), &attr)) return 0;
 void *base;
 size_t size;
 int failed = pthread_attr_getstack(&attr, &base, &size);
 pthread_attr_destroy(&attr);
 if (failed || !base || reserve >= size) return 0;
 uintptr_t limit = (uintptr_t)base + reserve;
 return (uintptr_t)&attr > limit ? limit : 0;
}
#else
static inline uintptr_t dws_stack_limit(uint64_t reserve) { return 0; }
#endif
typedef uint64_t (*dws_callback)(uint32_t, uint64_t*);
static inline uint64_t dws_invoke(void *dispatch, uint32_t id, uint64_t *args) {
 return ((dws_callback)dispatch)(id, args);
}
*/
import "C"

import (
	"encoding/json"
	"fmt"
	"os"
	"unsafe"

	"github.com/cwbudde/go-dws/internal/backend/compiled/rt"
)

var program *rt.Stack
var stackLimit uintptr

func main() {}

// DWSInit loads a verified static layout and the module's callback table.
// The dispatch address points to code in this executable.
//
//export DWSInit
func DWSInit(data unsafe.Pointer, n uint64, dispatch unsafe.Pointer, reserve uint64) uint32 {
	if program != nil || dispatch == nil || n > 1<<30 || data == nil {
		return 1
	}
	stackLimit = uintptr(C.dws_stack_limit(C.uint64_t(reserve)))
	if stackLimit == 0 {
		fmt.Fprintln(os.Stderr, "invalid or insufficient native stack")
		return 1
	}
	var layout rt.Layout
	if err := json.Unmarshal(unsafe.Slice((*byte)(data), n), &layout); err != nil {
		fmt.Fprintln(os.Stderr, "invalid native layout:", err)
		return 1
	}
	stack, err := rt.Start(layout, func(id rt.ID, words []uint64) uint64 {
		// No Go pointers in words. The callback may only borrow the slice for
		// this invocation, and must copy any inputs before returning.
		ptr := (*C.uint64_t)(unsafe.Pointer(unsafe.SliceData(words)))
		return uint64(C.dws_invoke(dispatch, C.uint32_t(id), ptr))
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "invalid native layout:", err)
		return 1
	}
	program = stack
	return 0
}

// DWSFinish reports an unhandled script exception on the diagnostic stream.
//
//export DWSFinish
func DWSFinish() uint32 {
	e := program.Take()
	program = nil
	if e == nil {
		return 0
	}
	diagnostic := struct {
		Message string `json:"message"`
		Line    int    `json:"line"`
		Column  int    `json:"column"`
	}{e.DiagnosticMessage(), e.Position.Line, e.Position.Column}
	if err := json.NewEncoder(os.Stderr).Encode(diagnostic); err != nil {
		return 2
	}
	return 1
}

func flag(ok bool) uint32 {
	if ok {
		return 1
	}
	return 0
}

// DWSEnter returns zero on failure. Only successful calls require DWSLeave.
//
//export DWSEnter
func DWSEnter(fn, slots uint32, marker *uint64) uint32 {
	// The marker points into the current native frame. No C pointer is kept.
	if uintptr(unsafe.Pointer(marker)) <= stackLimit {
		program.Raise(&rt.Exception{Class: "EScriptStackOverflow", Message: "Native stack limit exceeded", Position: program.At})
		return 0
	}
	return flag(program.Enter(fn, slots))
}

// DWSLeave releases temporary roots and transfers a result to the caller.
//
//export DWSLeave
func DWSLeave(word uint64, dst uint32) uint64 { return program.Leave(word, dst) }

// DWSMove simultaneously binds a group of reference-valued phi results.
//
//export DWSMove
func DWSMove(first uint32, words *uint64, n uint32) {
	program.Move(first, unsafe.Slice(words, n))
}

// DWSSite records the location of the next potentially throwing operation.
//
//export DWSSite
func DWSSite(line, column uint32) {
	program.At.Line = int(line)
	program.At.Column = int(column)
}

// DWSPending tests the exceptional successor of a native operation.
//
//export DWSPending
func DWSPending() uint32 { return flag(program.Failed()) }

// DWSTake binds the current exception and clears the pending unwind.
//
//export DWSTake
func DWSTake(dst uint32) uint64 {
	if e := program.Take(); e != nil {
		return program.Pin(dst, e)
	}
	program.Fail("No active exception")
	return 0
}

// DWSRaise resumes unwinding with the original exception object.
//
//export DWSRaise
func DWSRaise(handle uint64) {
	if e := exception(handle); e != nil {
		program.Raise(e)
	}
}
