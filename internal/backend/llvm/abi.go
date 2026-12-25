package llvm

import (
	"github.com/llir/llvm/ir"
	"github.com/llir/llvm/ir/types"
)

// declareRuntime describes the public C archive symbols to LLVM. Keep the
// declarations in a fixed order so identical modules have identical text.
// TestNativeABI compares every signature against its Go export.
func declareRuntime(m *ir.Module) map[string]*ir.Func {
	api := make(map[string]*ir.Func)
	add := func(name string, ret types.Type, args ...types.Type) {
		params := make([]*ir.Param, len(args))
		for i, t := range args {
			params[i] = ir.NewParam("", t)
		}
		api[name] = m.NewFunc(name, ret, params...)
	}
	id, word, ptr, void := types.I32, types.I64, types.I8Ptr, types.Void
	add("DWSInit", id, ptr, word, ptr, word)
	add("DWSFinish", id)
	add("DWSFault", void, id)
	add("DWSBuiltin", word, id, id, types.I64Ptr, id)
	add("DWSBind", word, id, id, types.I64Ptr, id)
	add("DWSInvoke", word, id, word, id, types.I64Ptr, id)
	add("DWSDefault", word, id, id)
	add("DWSClassRef", word, id, id)
	add("DWSConstruct", word, id, word)
	add("DWSMapIndex", word, id, word, id, word)
	add("DWSTextCompare", word, word, word)
	add("DWSEqual", id, id, word, word)
	add("DWSConvert", word, id, id, id, word)
	add("DWSEnter", id, id, id, types.I64Ptr)
	add("DWSLeave", word, word, id)
	add("DWSMove", void, id, types.I64Ptr, id)
	add("DWSSite", void, id, id)
	add("DWSPending", id)
	add("DWSTake", word, id)
	add("DWSRaise", void, word)
	add("DWSClassOf", word, id, word)
	add("DWSException", word, id, word, word)
	add("DWSExceptionIs", id, word, id)
	add("DWSExceptionClass", word, id, word)
	add("DWSExceptionMessage", word, id, word)
	add("DWSText", word, id, ptr, word)
	add("DWSConcat", word, id, word, word)
	add("DWSWrite", void, word)
	add("DWSAlloc", word, id, id)
	add("DWSGlobal", word, id, id)
	add("DWSLoad", word, id, word, id)
	add("DWSStore", void, word, id, word)
	add("DWSField", word, id, word, id, id)
	add("DWSArray", word, id, id, word)
	add("DWSIndex", word, id, word, word)
	add("DWSLength", word, word)
	add("DWSResize", void, word, word)
	add("DWSObject", word, id, id)
	add("DWSCast", word, id, word, id, id)
	add("DWSResolve", id, word, id, id, id)
	add("DWSRetain", void, word)
	add("DWSRelease", void, word)
	return api
}
