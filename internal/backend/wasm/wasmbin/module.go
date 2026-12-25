package wasmbin

import "fmt"

// Module builds one WebAssembly module. Its zero value is ready for use.
// Declare imports first, then functions, which may be defined in any order.
type Module struct {
	err           error
	signatures    map[string]uint32
	types         []Code
	imports       []Code
	functions     []Code
	globals       []Code
	exports       []Code
	bodies        []Code
	importedFuncs uint32
}

// Struct declares a GC struct with mutable fields and returns its type index.
func (m *Module) Struct(fields ...Type) uint32 {
	c := Code{0x5f}
	c.U(uint32(len(fields)))
	for _, field := range fields {
		c = append(c, field...)
		c.Op(1) // mutable
	}
	m.types = append(m.types, c)
	return uint32(len(m.types) - 1)
}

// Signature returns the type index of a function signature, reusing an
// existing declaration when possible. An empty result means no return value.
func (m *Module) Signature(params []Type, result Type) uint32 {
	c := Code{0x60}
	c.U(uint32(len(params)))
	for _, p := range params {
		c = append(c, p...)
	}
	if result == "" {
		c.Op(0)
	} else {
		c.Op(1)
		c = append(c, result...)
	}
	if index, ok := m.signatures[string(c)]; ok {
		return index
	}
	if m.signatures == nil {
		m.signatures = make(map[string]uint32)
	}
	index := uint32(len(m.types))
	m.signatures[string(c)] = index
	m.types = append(m.types, c)
	return index
}

func (c *Code) name(s string) {
	c.U(uint32(len(s)))
	*c = append(*c, s...)
}

// Import declares a function from the host module and returns its function index.
func (m *Module) Import(name string, signature uint32) uint32 {
	var c Code
	c.name("host")
	c.name(name)
	c.Op(0) // function
	c.U(signature)
	m.addImport(c)
	index := m.importedFuncs
	m.importedFuncs++
	return index
}

// ImportTag declares the host exception tag. Its signature has one externref
// parameter and no result. Tags have their own index space starting at zero.
func (m *Module) ImportTag(name string, signature uint32) {
	var c Code
	c.name("host")
	c.name(name)
	c.Op(4, 0) // tag, exception attribute
	c.U(signature)
	m.addImport(c)
}

func (m *Module) addImport(c Code) {
	if len(m.functions) != 0 {
		m.err = fmt.Errorf("wasmbin: import after function declaration")
	}
	m.imports = append(m.imports, c)
}

// Global adds a mutable global initialized to zero or null and returns its index.
func (m *Module) Global(t Type) uint32 {
	c := append(Code(t), 1) // mutable
	switch t {
	case I32:
		c.Op(I32Const, 0)
	case I64:
		c.Op(I64Const, 0)
	case F64:
		c.Op(F64Const)
		c.F(0)
	case Extern:
		c.Op(RefNull, Extern[0])
	default:
		// In ref.null the immediate is just the heap type, without
		// the nullable reference type prefix.
		if len(t) < 2 || t[0] != 0x63 {
			m.err = fmt.Errorf("wasmbin: invalid global type %x", t)
			return 0
		}
		c.Op(RefNull)
		c = append(c, t[1:]...)
	}
	c.Op(End)
	m.globals = append(m.globals, c)
	return uint32(len(m.globals) - 1)
}

// Function reserves a function index so callers can refer to it before Define.
func (m *Module) Function(signature uint32) uint32 {
	var c Code
	c.U(signature)
	index := m.importedFuncs + uint32(len(m.functions))
	m.functions = append(m.functions, c)
	m.bodies = append(m.bodies, nil)
	return index
}

// Define supplies a declared function's locals (excluding parameters) and
// instructions. It adds the final end instruction.
func (m *Module) Define(index uint32, locals []Type, body Code) {
	i := index - m.importedFuncs
	if index < m.importedFuncs || i >= uint32(len(m.bodies)) || m.bodies[i] != nil {
		m.err = fmt.Errorf("wasmbin: invalid or duplicate definition of function %d", index)
		return
	}
	// Local declarations are a vector of runs of equal types.
	var runs Code
	var count uint32
	for len(locals) > 0 {
		n := 1
		for n < len(locals) && locals[n] == locals[0] {
			n++
		}
		runs.U(uint32(n))
		runs = append(runs, locals[0]...)
		count++
		locals = locals[n:]
	}
	var decls Code
	decls.U(count)
	decls.Op(runs...)
	var entry Code
	entry.U(uint32(len(decls) + len(body) + 1))
	entry.Op(decls...)
	entry.Op(body...)
	entry.Op(End)
	m.bodies[i] = entry
}

// Export exposes a function by name.
func (m *Module) Export(name string, index uint32) {
	var c Code
	c.name(name)
	c.Op(0) // function
	c.U(index)
	m.exports = append(m.exports, c)
}

// Bytes serializes the module in section order, reporting invalid declaration
// order and missing definitions. Instruction validation is left to the engine.
func (m *Module) Bytes() ([]byte, error) {
	if m.err != nil {
		return nil, m.err
	}
	for i, body := range m.bodies {
		if body == nil {
			return nil, fmt.Errorf("wasmbin: missing body for function %d", m.importedFuncs+uint32(i))
		}
	}
	out := Code("\x00asm\x01\x00\x00\x00")
	out.section(1, m.types)
	out.section(2, m.imports)
	out.section(3, m.functions)
	out.section(6, m.globals)
	out.section(7, m.exports)
	out.section(10, m.bodies)
	return out, nil
}

func (c *Code) section(id byte, entries []Code) {
	if len(entries) == 0 {
		return
	}
	var count Code
	count.U(uint32(len(entries)))
	size := len(count)
	for _, entry := range entries {
		size += len(entry)
	}
	c.Op(id)
	c.U(uint32(size))
	c.Op(count...)
	for _, entry := range entries {
		c.Op(entry...)
	}
}
