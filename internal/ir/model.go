// Package ir defines the target-independent, typed SSA graph consumed by
// DWScript compiler backends. Build a Module in declaration order and call
// Verify before passing it to a consumer. Except for enum members, names
// are debug labels only.
// References to declarations, blocks and SSA values use pointer identity.
package ir

import (
	"strconv"

	"github.com/cwbudde/go-dws/pkg/token"
)

// Module owns a type table, global storage declarations and resolved routines.
type Module struct {
	Types      []TypeDef
	Globals    []*Global
	Functions  []*Function
	Dispatch   []Method
	Interfaces []Implementation
}

// Method binds one signature and slot to a concrete target for Class.
// Inherited bindings are looked up through Class's parent chain.
type Method struct {
	Signature *Function
	Target    *Function
	Slot      int
	Class     Type
}

// Implementation records an interface implemented by a class and its descendants.
type Implementation struct {
	Class     Type
	Interface Type
	// Indirect records an ancestor of a declared interface. This supports
	// implicit interface upcasts without claiming a direct implementation.
	Indirect bool
}

// Type identifies a primitive or an entry in Module.Types at t - FirstUser.
type Type uint32

// Primitive types have the same IDs in every module. Void is only a return type.
const (
	Invalid Type = iota
	Void
	Bool
	Int
	Float
	String
	Variant
	Exception
	FirstUser
)

// TypeKind determines which fields of TypeDef describe a type.
type TypeKind uint8

// The zero kind is invalid.
const (
	AddressType TypeKind = iota + 1
	ArrayType
	RecordType
	ClassType
	InterfaceType
	EnumType
	SetType
	MapType
	FunctionType
	ClassRefType
)

// TypeDef declares a module-local type. Addresses, arrays, maps and sets have an
// Elem. Dynamic arrays use Low=0 and Len=-1. Static arrays use Len>=0.
// Maps are associative arrays with a Key type and reference semantics.
// Class references have a ClassType Elem limiting the referenced class to
// that class or a descendant. They do not refer to an instance.
// Enums can list named Members in declaration order.
// Records and classes list their own fields in layout order. A class may have
// a Parent (Invalid for roots). Access inherited fields via an explicit upcast.
// Destructor, when present, is the class's own single-receiver procedure.
// Function types describe a callable reference's explicit Params and Return
// (Void for procedures). Captures are private to the closure.
type TypeDef struct {
	Destructor *Function
	Name       string
	Fields     []Field
	Members    []EnumMember
	Params     []Type
	Low        int64
	Len        int64
	Elem       Type
	Key        Type
	Parent     Type
	Return     Type
	Kind       TypeKind
}

// EnumMember names an ordinal. Multiple names may denote the same ordinal.
type EnumMember struct {
	Name    string
	Ordinal int64
}

// Field describes a storage slot within a record or class.
type Field struct {
	Name string
	Type Type
}

// Global declares storage of Type. OpGlobal produces its address.
type Global struct {
	Name string
	Type Type
}

// Function declares a signature and, unless Builtin or Abstract, a body.
// Abstract methods supply a dispatch signature only. Blocks[0] is the sole
// entry and has no predecessors. Params are defined at function entry.
type Function struct {
	Name         string
	Unit         string // lexical declaring unit, empty for the main module
	Params       []*Value
	Blocks       []*Block
	Regions      []*Region
	Return       Type
	Builtin      bool
	Abstract     bool
	RecordMethod bool // the receiver's name is omitted from a runtime fault
}

// Value is a single definition by a parameter, phi or instruction.
type Value struct {
	Name string
	Type Type
}

// Block executes its phis simultaneously, its instructions in order and then
// exactly one terminator. Region is its innermost protected scope, if any.
type Block struct {
	Term   *Term
	Region *Region
	Name   string
	Phis   []*Phi
	Instrs []*Instr
}

// Phi merges one input of the result type from each predecessor block.
type Phi struct {
	Result *Value
	Inputs []Input
}

// Input selects the value available at the end of From.
type Input struct {
	From  *Block
	Value *Value
}

// Instr describes one typed SSA operation. Effects have a nil Result.
// OpConst uses Literal (bool, int64, float64, string or nil). OpGlobal names
// storage. Direct calls and closures name a resolved Callee. Dispatch uses
// the receiver as its first argument. Index selects a field or dispatch slot.
// OpClosure binds Args to the leading parameters of Callee. OpInvoke takes
// a function value followed by the remaining arguments, in signature order.
type Instr struct {
	Result  *Value
	Callee  *Function
	Global  *Global
	Literal any
	Args    []*Value
	Pos     token.Position // source of a potential runtime diagnostic, zero for synthetic instructions
	Index   int
	Op      Op
}

// Op identifies an instruction. All type conversions are explicit.
type Op uint8

// Operations include observable lifetime effects. In particular OpRelease
// can invoke the destructor at its position in the instruction stream.
const (
	OpConst Op = iota + 1
	OpAdd
	OpSub
	OpMul
	OpDiv        // IEEE floating-point division
	OpCheckedDiv // floating-point /= raises on a zero divisor
	OpIntDiv
	OpMod
	OpNeg
	OpAnd
	OpOr
	OpXor
	OpNot
	OpShl
	OpShr
	OpEq
	OpNe
	OpLt
	OpLe
	OpGt
	OpGe
	OpConvert
	OpAlloc // address of fresh local storage
	OpGlobal
	OpLoad
	OpStore // address, value
	OpNew   // fresh class, record or map, optional class reference for dynamic allocation
	OpField // address of field Index
	OpArray // dynamic arrays take a length
	OpLen
	OpIndex // address of array element or map entry
	OpCall
	OpVirtualCall
	OpInterfaceCall
	OpRetain
	OpRelease
	OpException // active exception at the start of a handler
	OpClosure   // bind captured values to a concrete function
	OpInvoke    // invoke a function value
	OpClassRef  // reference to the result's Elem, or to an instance's runtime class
)

var opNames = [...]string{
	OpConst: "const", OpAdd: "add", OpSub: "sub", OpMul: "mul",
	OpDiv: "div", OpCheckedDiv: "checkeddiv", OpIntDiv: "intdiv", OpMod: "mod", OpNeg: "neg",
	OpAnd: "and", OpOr: "or", OpXor: "xor", OpNot: "not", OpShl: "shl", OpShr: "shr",
	OpEq: "eq", OpNe: "ne", OpLt: "lt", OpLe: "le", OpGt: "gt", OpGe: "ge",
	OpConvert: "convert", OpAlloc: "alloc", OpGlobal: "global", OpLoad: "load", OpStore: "store",
	OpNew: "new", OpField: "field", OpArray: "array", OpLen: "len", OpIndex: "index",
	OpCall: "call", OpVirtualCall: "virtualcall", OpInterfaceCall: "interfacecall",
	OpRetain: "retain", OpRelease: "release", OpException: "exception",
	OpClosure: "closure", OpInvoke: "invoke", OpClassRef: "classref",
}

// String returns the operation's dump mnemonic, or its ID for an unknown op.
func (op Op) String() string {
	if int(op) < len(opNames) && opNames[op] != "" {
		return opNames[op]
	}
	return "op(" + strconv.Itoa(int(op)) + ")"
}

// Term ends a block. Targets list normal successors in execution-choice order.
type Term struct {
	Value    *Value
	Targets  []*Block
	RaisePos token.Position // end of an explicit raise expression, zero for cleanup or bare raise
	Kind     TermKind
}

// TermKind specifies the control transfer and the role of Term.Value.
type TermKind uint8

// A throw transfers control through the current region, if one exists.
const (
	Jump   TermKind = iota + 1 // one target
	Branch                     // Bool, true target, false target
	Return                     // function result, nil for Void
	Throw                      // Exception, also used to rethrow
)

// Region groups protected blocks. Each has an implicit unwind edge immediately
// after its phis to Handler. Handler belongs to Parent, has no normal incoming
// edges or phis, and begins with OpException. Nil Parent means unprotected.
type Region struct {
	Handler *Block
	Parent  *Region
	Kind    RegionKind
}

// RegionKind distinguishes exception handling from cleanup on unwinding.
type RegionKind uint8

// Finally represents exceptional cleanup with an explicit rethrow. Normal
// cleanup must be emitted separately on the normal control-flow path.
const (
	Catch RegionKind = iota + 1
	Finally
)
