package bytecode

import (
	"fmt"
	"math"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/pkg/token"
)

// The same ceilings apply to source compilation and to the wire format.
// A table entry is one declaration, argument, register, instruction, phi,
// block, region or edge. The aggregate cap also covers all nested vectors.
const (
	maxTableEntries = 1 << 18
	maxDeclarations = 1 << 14
	maxBlocks       = 1 << 14
	maxFrameSlots   = 1 << 16
	maxOperands     = 4096
	maxNesting      = 256
	maxLabelBytes   = 4096
)

type methodSlot struct {
	signature *ir.Function
	index     int
}

func validLabel(s string) bool {
	return len(s) <= maxLabelBytes && utf8.ValidString(s) && strings.IndexFunc(s, unicode.IsControl) < 0
}

func validPosition(p token.Position) bool {
	return p.Line == 0 && p.Column == 0 || p.Line > 0 && p.Column > 0 && p.Line <= math.MaxInt32 && p.Column <= math.MaxInt32
}

// checkLimits follows ir.Verify. Graph references, layout dependencies and
// region parents have already been checked for membership and cycles.
func checkLimits(m *ir.Module) error {
	if len(m.Functions) > maxDeclarations || len(m.Types) > maxDeclarations {
		return fmt.Errorf("too many declarations")
	}
	entries := len(m.Functions) + len(m.Globals) + len(m.Types) + len(m.Interfaces) + len(m.Dispatch)
	depths := make([]int, len(m.Types))
	for i := range m.Types {
		t := &m.Types[i]
		if err := checkType(t); err != nil {
			return fmt.Errorf("type %d: %w", i, err)
		}
		if layoutDepth(m, depths, ir.Type(i)+ir.FirstUser, 1) > maxNesting {
			return fmt.Errorf("type %d exceeds nesting limit %d", i, maxNesting)
		}
		entries += len(t.Params) + len(t.Fields) + len(t.Members)
	}
	methods := make(map[methodSlot]bool, len(m.Dispatch))
	for _, method := range m.Dispatch {
		if method.Signature.Builtin || method.Target.Builtin || method.Slot > math.MaxInt32 {
			return fmt.Errorf("invalid script method binding")
		}
		methods[methodSlot{method.Signature, method.Slot}] = true
	}
	for i, f := range m.Functions {
		n, err := checkRoutine(f, methods)
		if err != nil {
			return fmt.Errorf("routine %d: %w", i+1, err)
		}
		entries += n
		if entries > maxTableEntries {
			return fmt.Errorf("program exceeds %d table entries", maxTableEntries)
		}
	}
	return nil
}

func checkType(t *ir.TypeDef) error {
	if !validLabel(t.Name) || len(t.Params) > maxOperands {
		return fmt.Errorf("invalid type name or arity")
	}
	if t.Destructor != nil && t.Destructor.Builtin {
		return fmt.Errorf("builtin cannot be a destructor")
	}
	for _, f := range t.Fields {
		if !validLabel(f.Name) {
			return fmt.Errorf("invalid field name")
		}
	}
	for _, e := range t.Members {
		if !validLabel(e.Name) {
			return fmt.Errorf("invalid enum name")
		}
	}
	return nil
}

// Dynamic arrays, maps and object fields are references. Counting them as
// inline children would incorrectly reject recursive reference types.
func layoutDepth(m *ir.Module, depths []int, id ir.Type, depth int) int {
	if id < ir.FirstUser {
		return 0
	}
	if depth > maxNesting {
		return depth
	}
	i := id - ir.FirstUser
	if depths[i] != 0 {
		return depths[i]
	}
	t := &m.Types[i]
	n := 1
	switch t.Kind {
	case ir.ClassType:
		n += layoutDepth(m, depths, t.Parent, depth+1)
	case ir.ArrayType:
		if t.Len >= 0 {
			n += layoutDepth(m, depths, t.Elem, depth+1)
		}
	case ir.RecordType:
		for _, field := range t.Fields {
			n = max(n, 1+layoutDepth(m, depths, field.Type, depth+1))
			if n > maxNesting {
				break
			}
		}
	}
	depths[i] = n
	return n
}

func checkSignatureAndRegions(f *ir.Function) error {
	if !validLabel(f.Name) || !validLabel(f.Unit) || f.Builtin && (f.Unit != "" || f.RecordMethod) {
		return fmt.Errorf("invalid name, unit or method flag")
	}
	if len(f.Params) > maxOperands || len(f.Blocks) > maxBlocks {
		return fmt.Errorf("too many parameters or blocks")
	}
	for _, r := range f.Regions {
		n := 0
		for parent := r; parent != nil; parent = parent.Parent {
			n++
			if n > maxNesting {
				return fmt.Errorf("too many nested exception handlers")
			}
		}
	}
	return nil
}

func checkRoutine(f *ir.Function, methods map[methodSlot]bool) (int, error) {
	if err := checkSignatureAndRegions(f); err != nil {
		return 0, err
	}
	entries := len(f.Blocks) + len(f.Regions)
	slots, scratch := len(f.Params), 0
	for _, b := range f.Blocks {
		if !validPosition(b.Term.RaisePos) || b.Term.Kind != ir.Throw && b.Term.RaisePos.IsValid() {
			return 0, fmt.Errorf("invalid raise site")
		}
		slots += len(b.Phis)
		scratch = max(scratch, len(b.Phis))
		entries += len(b.Phis) + len(b.Instrs) + len(b.Term.Targets)
		for _, target := range b.Term.Targets {
			entries += len(target.Phis)
		}
		for _, in := range b.Instrs {
			if err := checkOperation(in, methods); err != nil {
				return 0, err
			}
			if in.Result != nil {
				slots++
			}
			entries += len(in.Args)
		}
	}
	if slots+scratch >= maxFrameSlots {
		return 0, fmt.Errorf("register frame exceeds %d slots", maxFrameSlots)
	}
	return entries + slots, nil
}

func checkOperation(in *ir.Instr, methods map[methodSlot]bool) error {
	if len(in.Args) > maxOperands || !validPosition(in.Pos) || in.Index > math.MaxInt32 {
		return fmt.Errorf("invalid %s size, location or index", in.Op)
	}
	if in.Op == ir.OpInterfaceCall || in.Op == ir.OpVirtualCall {
		// Slot zero also represents abstract declarations for which this
		// program has no concrete subclass.
		if in.Callee.Builtin || in.Index != 0 && !methods[methodSlot{in.Callee, in.Index}] {
			return fmt.Errorf("invalid %s method or slot", in.Op)
		}
	}
	return nil
}
