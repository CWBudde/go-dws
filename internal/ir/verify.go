package ir

import "fmt"

// Verify checks the entire module, including declaration ownership, types,
// control flow, exception regions and SSA dominance. It returns the first
// error in deterministic order, without modifying the module.
func Verify(m *Module) error {
	if err := checkModuleTypes(m); err != nil {
		return err
	}
	v := verifier{module: m, seen: make(map[any]bool)}
	for i, g := range m.Globals {
		if !v.claim(g) {
			return fmt.Errorf("duplicate global %d", i)
		}
	}
	for i, f := range m.Functions {
		if !v.claim(f) {
			return fmt.Errorf("duplicate function %d", i)
		}
	}
	if err := v.checkDispatch(); err != nil {
		return err
	}
	for i, f := range m.Functions {
		if err := v.checkFunction(f); err != nil {
			return fmt.Errorf("function %d %q: %w", i, f.Name, err)
		}
	}
	return nil
}

type verifier struct {
	module *Module
	seen   map[any]bool
}

// claim records the identity of an owned node. Its pointer must be unique
// even across function boundaries.
func (v *verifier) claim(node any) bool {
	if v.seen[node] {
		return false
	}
	v.seen[node] = true
	return true
}

type bodyVerifier struct {
	*verifier
	f        *Function
	blocks   map[*Block]bool
	regions  map[*Region]bool
	handlers map[*Block]bool
	defs     map[*Value]definition
	cfg      *CFG
}

type definition struct {
	block *Block // nil for a parameter
	pos   int    // instruction index, or -1 for a phi
}

func (v *verifier) checkFunction(f *Function) error {
	c := bodyVerifier{
		verifier: v,
		f:        f,
		blocks:   make(map[*Block]bool, len(f.Blocks)),
		defs:     make(map[*Value]definition),
		regions:  make(map[*Region]bool, len(f.Regions)),
		handlers: make(map[*Block]bool, len(f.Regions)),
	}
	for i, p := range f.Params {
		if err := c.define(p, nil, -1); err != nil {
			return fmt.Errorf("parameter %d: %w", i, err)
		}
	}
	if f.Abstract {
		return v.module.checkAbstract(f)
	}
	if f.Builtin {
		if len(f.Blocks) != 0 || len(f.Regions) != 0 {
			return fmt.Errorf("builtin with body or regions")
		}
		return nil
	}
	if err := c.checkStructure(); err != nil {
		return err
	}
	c.cfg = BuildCFG(f)
	for i, b := range f.Blocks {
		if !c.cfg.Dominates(f.Blocks[0], b) {
			return fmt.Errorf("unreachable block %d %q", i, b.Name)
		}
	}
	for i, b := range f.Blocks {
		if err := c.checkUses(b); err != nil {
			return fmt.Errorf("block %d %q: %w", i, b.Name, err)
		}
	}
	return nil
}

func (c *bodyVerifier) checkStructure() error {
	if len(c.f.Blocks) == 0 {
		return fmt.Errorf("missing entry block")
	}
	for i, b := range c.f.Blocks {
		if b == nil || !c.claim(b) {
			return fmt.Errorf("nil or duplicate block %d", i)
		}
		c.blocks[b] = true
	}
	if len(c.f.Blocks[0].Phis) != 0 {
		return fmt.Errorf("entry block has phis")
	}
	if err := c.checkRegions(); err != nil {
		return err
	}
	for i, b := range c.f.Blocks {
		if err := c.checkBlock(b); err != nil {
			return fmt.Errorf("block %d %q: %w", i, b.Name, err)
		}
	}
	return nil
}

func (c *bodyVerifier) checkRegions() error {
	for i, r := range c.f.Regions {
		if r == nil || !c.claim(r) {
			return fmt.Errorf("nil or duplicate region %d", i)
		}
		if r.Kind != Catch && r.Kind != Finally {
			return fmt.Errorf("unknown region %d kind %d", i, r.Kind)
		}
		c.regions[r] = true
	}
	for i, r := range c.f.Regions {
		if r.Parent != nil && !c.regions[r.Parent] {
			return fmt.Errorf("region %d has a foreign parent", i)
		}
		h := r.Handler
		if !c.blocks[h] || h == c.f.Blocks[0] || c.handlers[h] {
			return fmt.Errorf("region %d has an invalid or shared handler", i)
		}
		if h.Region != r.Parent {
			return fmt.Errorf("region %d handler must belong to its parent", i)
		}
		if len(h.Phis) != 0 {
			return fmt.Errorf("region %d handler has phis", i)
		}
		c.handlers[h] = true
	}
	return checkRegionCycles(c.f.Regions)
}

func checkRegionCycles(regions []*Region) error {
	// Mark paths by traversal number. A previous traversal is already known
	// to terminate, so each region needs to be visited only once.
	visited := make(map[*Region]int, len(regions))
	for i, r := range regions {
		for p := r; p != nil; p = p.Parent {
			if visited[p] == i+1 {
				return fmt.Errorf("parent cycle in region %d", i)
			}
			if visited[p] != 0 {
				break
			}
			visited[p] = i + 1
		}
	}
	return nil
}

func (c *bodyVerifier) checkBlock(b *Block) error {
	if b.Region != nil && !c.regions[b.Region] {
		return fmt.Errorf("unknown region")
	}
	if c.handlers[b] && len(b.Instrs) == 0 {
		return fmt.Errorf("missing exception instruction in handler")
	}
	if err := c.checkDefinitions(b); err != nil {
		return err
	}
	return c.checkTerm(b.Term)
}

func (c *bodyVerifier) checkDefinitions(b *Block) error {
	for i, phi := range b.Phis {
		if phi == nil {
			return fmt.Errorf("nil phi %d", i)
		}
		if err := c.define(phi.Result, b, -1); err != nil {
			return fmt.Errorf("phi %d: %w", i, err)
		}
	}
	for i, in := range b.Instrs {
		if in == nil || !c.claim(in) {
			return fmt.Errorf("nil or duplicate instruction %d", i)
		}
		if (in.Op == OpException) != (c.handlers[b] && i == 0) {
			return fmt.Errorf("instruction %d: exception must occur exactly at handler entry", i)
		}
		if in.Result != nil {
			if err := c.define(in.Result, b, i); err != nil {
				return fmt.Errorf("instruction %d: %w", i, err)
			}
		}
	}
	return nil
}

func (c *bodyVerifier) define(value *Value, block *Block, pos int) error {
	if value == nil {
		return fmt.Errorf("nil definition")
	}
	if !validValueType(c.module, value.Type) {
		return fmt.Errorf("invalid value type %d", value.Type)
	}
	if !c.claim(value) {
		return fmt.Errorf("duplicate definition of %q", value.Name)
	}
	c.defs[value] = definition{block: block, pos: pos}
	return nil
}

func (c *bodyVerifier) checkTerm(t *Term) error {
	if t == nil || !c.claim(t) {
		return fmt.Errorf("nil or duplicate terminator")
	}
	if err := checkTermShape(t, c.f.Return); err != nil {
		return err
	}
	for i, dst := range t.Targets {
		switch {
		case !c.blocks[dst]:
			return fmt.Errorf("invalid target %d", i)
		case dst == c.f.Blocks[0]:
			return fmt.Errorf("target %d is the entry block", i)
		case c.handlers[dst]:
			return fmt.Errorf("target %d is an exception handler", i)
		}
	}
	return nil
}

func checkTermShape(t *Term, result Type) error {
	switch t.Kind {
	case Jump:
		if len(t.Targets) != 1 || t.Value != nil {
			return fmt.Errorf("jump requires one target and no value")
		}
	case Branch:
		if len(t.Targets) != 2 || !matchesTermValue(t.Value, Bool) {
			return fmt.Errorf("branch requires two targets and a boolean condition")
		}
	case Return:
		if len(t.Targets) != 0 || !matchesTermValue(t.Value, result) {
			return fmt.Errorf("return requires no targets and must match result type %d", result)
		}
	case Throw:
		if len(t.Targets) != 0 || !matchesTermValue(t.Value, Exception) {
			return fmt.Errorf("throw requires no targets and an exception")
		}
	default:
		return fmt.Errorf("unknown terminator kind %d", t.Kind)
	}
	return nil
}

func matchesTermValue(value *Value, result Type) bool {
	if result == Void {
		return value == nil
	}
	return value != nil && value.Type == result
}

func (c *bodyVerifier) checkUses(b *Block) error {
	for i, phi := range b.Phis {
		if err := c.checkPhi(b, phi); err != nil {
			return fmt.Errorf("phi %d: %w", i, err)
		}
	}
	for i, in := range b.Instrs {
		if err := c.checkInstruction(b, i, in); err != nil {
			return fmt.Errorf("instruction %d (%s): %w", i, in.Op, err)
		}
	}
	if b.Term.Value != nil {
		if err := c.use(b.Term.Value, b, len(b.Instrs)); err != nil {
			return fmt.Errorf("terminator: %w", err)
		}
	}
	return nil
}

func (c *bodyVerifier) checkInstruction(b *Block, pos int, in *Instr) error {
	if in.Callee != nil && !c.seen[in.Callee] {
		return fmt.Errorf("callee outside module")
	}
	if in.Global != nil && !c.seen[in.Global] {
		return fmt.Errorf("global outside module")
	}
	for i, arg := range in.Args {
		if err := c.use(arg, b, pos); err != nil {
			return fmt.Errorf("operand %d: %w", i, err)
		}
	}
	return checkInstr(c.module, in)
}

func (c *bodyVerifier) checkPhi(b *Block, phi *Phi) error {
	preds := c.cfg.Predecessors(b)
	if len(preds) != len(phi.Inputs) {
		return fmt.Errorf("%d inputs for %d predecessors", len(phi.Inputs), len(preds))
	}
	missing := make(map[*Block]bool, len(preds))
	for _, p := range preds {
		missing[p] = true
	}
	for i, input := range phi.Inputs {
		if !missing[input.From] {
			return fmt.Errorf("input %d has an invalid or duplicate predecessor", i)
		}
		delete(missing, input.From)
		// Phi inputs are read on the incoming edge, after the predecessor's
		// last instruction. This permits loop-carried definitions.
		if err := c.use(input.Value, input.From, len(input.From.Instrs)); err != nil {
			return fmt.Errorf("input %d: %w", i, err)
		}
		if input.Value.Type != phi.Result.Type {
			return fmt.Errorf("input %d type %d differs from result type %d", i, input.Value.Type, phi.Result.Type)
		}
	}
	return nil
}

func (c *bodyVerifier) use(value *Value, b *Block, pos int) error {
	if value == nil {
		return fmt.Errorf("nil operand")
	}
	d, ok := c.defs[value]
	if !ok {
		return fmt.Errorf("undefined value %q", value.Name)
	}
	if d.block == nil {
		return nil
	}
	if d.block == b {
		if d.pos < pos {
			return nil
		}
	} else {
		node := c.cfg.entry[d.block]
		if d.pos >= 0 {
			node++ // instruction, unavailable on the unwind edge
		}
		if c.cfg.dom[node].contains(c.cfg.dom[c.cfg.entry[b]]) {
			return nil
		}
	}
	return fmt.Errorf("definition of %q does not dominate use", value.Name)
}
