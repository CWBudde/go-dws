package ast

import (
	"sync"

	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// ============================================================================
// Semantic Metadata Architecture
// ============================================================================
//
// This file implements a separate metadata table for storing semantic analysis
// results. This design separates parsing from semantic analysis, making the AST
// immutable after parsing and enabling multiple concurrent semantic analyses.
//
// **Design Rationale**:
//
// Previously, every expression node carried a `Type *TypeAnnotation` field that
// was nil during parsing and populated during semantic analysis. This approach
// had several drawbacks:
//
// 1. **Memory overhead**: Every expression node allocated ~16 bytes for the Type
//    field, even though it was nil during parsing.
// 2. **Coupling**: The AST was tightly coupled to the semantic analyzer.
// 3. **Mutability**: The AST was modified during analysis, preventing reuse.
// 4. **Concurrency**: Multiple concurrent analyses on the same AST were not safe.
//
// **New Architecture**:
//
// The new design uses a separate SemanticInfo table that maps AST nodes to their
// semantic information (types, folded compile-time values, etc.). This provides:
//
// 1. **Separation of concerns**: Parsing produces immutable AST; analysis produces
//    separate metadata.
// 2. **Memory efficiency**: Type information only allocated for nodes that need it.
// 3. **Reusability**: Same AST can be analyzed multiple times with different contexts.
// 4. **Concurrency**: Multiple read-only analyses safe; separate SemanticInfo per
//    analysis ensures isolation.
//
// **Architecture Components**:
//
// - SemanticInfo: Main metadata table, thread-safe, maps nodes to semantic results
// - Expression → *TypeAnnotation: Maps expression nodes to their inferred types
// - *Identifier → bool: Caches compile-time predicate results per call site
//
// **Thread Safety**:
//
// SemanticInfo uses sync.RWMutex for concurrent access:
// - Multiple readers can query types simultaneously (GetType)
// - Single writer during analysis (SetType)
// - Each analysis gets its own SemanticInfo instance
//
// **Migration Path**:
//
// 1. Create SemanticInfo and API (this file)
// 2. Remove Type field from AST nodes
// 3. Update semantic analyzer to use SemanticInfo
// 4. Update interpreter to use SemanticInfo
// 5. Update bytecode compiler to use SemanticInfo
// 6. Update public API to return SemanticInfo
//
// ============================================================================

// EnumElementBinding is an immutable compile-time enum constant identity.
// EnumType is canonical and read-only after analysis; no runtime value is shared.
type EnumElementBinding struct {
	EnumType           *types.EnumType
	Name               string
	DeprecationMessage string
	Ordinal            int64
	IsDeprecated       bool
}

// SemanticInfo holds semantic analysis results for an AST.
// It maps AST nodes to their inferred types, folded compile-time predicate
// results, and other semantic information. This separation allows the AST to
// remain immutable after parsing while still supporting multiple semantic
// analyses.
//
// Thread Safety: SemanticInfo is safe for concurrent reads but not concurrent
// writes. Typical usage is single-threaded analysis (writes) followed by
// concurrent interpretation/compilation (reads).
type SemanticInfo struct {
	overloads                 map[Node]OverloadBinding
	overloadDeclarations      map[*types.FunctionType]*overloadDeclaration
	enumElements              map[Expression]EnumElementBinding
	helperReceivers           map[*Identifier]types.Type
	resolvedTypes             map[Node]types.Type
	types                     map[Expression]*TypeAnnotation
	conditionalDefines        map[string]struct{}
	foldedPredicates          map[*Identifier]bool
	foldedIntegers            map[*Identifier]int64
	propertyReads             map[Expression]*PropertyReadBinding
	propertyWrites            map[Expression]*PropertyBinding
	recordIndices             map[*IndexExpression]*RecordIndexBinding
	implicitRecordWriters     map[*Identifier]*types.RecordPropertyInfo
	resolvedIndexedProperties map[*IndexExpression]bool
	callableReads             map[Expression]callableRead
	parameterDefaults         map[Expression]Expression
	callbacks                 map[Node]CallbackBinding
	builtinNamespace          map[Expression]string
	jsonNamespace             map[Expression]bool
	jsonQueryFields           map[Expression]*Identifier
	unitReceivers             map[Expression]string
	unitRoutines              map[*Identifier]*FunctionDecl
	unitStorage               map[*Identifier]string
	mu                        sync.RWMutex
}

// NewSemanticInfo creates a new empty semantic metadata table.
// Each semantic analysis should create its own SemanticInfo instance.
func NewSemanticInfo() *SemanticInfo {
	return &SemanticInfo{
		resolvedTypes:             make(map[Node]types.Type),
		enumElements:              make(map[Expression]EnumElementBinding),
		types:                     make(map[Expression]*TypeAnnotation),
		foldedPredicates:          make(map[*Identifier]bool),
		propertyReads:             make(map[Expression]*PropertyReadBinding),
		propertyWrites:            make(map[Expression]*PropertyBinding),
		resolvedIndexedProperties: make(map[*IndexExpression]bool),
		callableReads:             make(map[Expression]callableRead),
	}
}

// ============================================================================
// Type Information API
// ============================================================================

// GetType returns the inferred type annotation for an expression node.
// Returns nil if no type has been set for this node.
//
// Thread-safe for concurrent reads.
func (si *SemanticInfo) GetType(expr Expression) *TypeAnnotation {
	si.mu.RLock()
	defer si.mu.RUnlock()
	return si.types[expr]
}

// SetType associates a type annotation with an expression node.
// This is called by the semantic analyzer during type inference.
//
// Not safe for concurrent writes. Should only be called during analysis.
func (si *SemanticInfo) SetType(expr Expression, typ *TypeAnnotation) {
	si.mu.Lock()
	defer si.mu.Unlock()
	delete(si.resolvedTypes, expr)
	si.types[expr] = typ
}

// HasType returns true if a type has been set for the given expression.
//
// Thread-safe for concurrent reads.
func (si *SemanticInfo) HasType(expr Expression) bool {
	si.mu.RLock()
	defer si.mu.RUnlock()
	_, ok := si.types[expr]
	return ok
}

// ClearType removes type information for an expression.
// Useful for error recovery or incremental re-analysis. Resolved annotations
// remain independent node bindings until Clear, since other expressions may
// share them.
//
// Not safe for concurrent writes.
func (si *SemanticInfo) ClearType(expr Expression) {
	si.mu.Lock()
	defer si.mu.Unlock()
	delete(si.resolvedTypes, expr)
	delete(si.types, expr)
}

// ============================================================================
// Compile-Time Constants
// ============================================================================

// FoldedInteger returns an intrinsic's compile-time integer result. A recorded
// zero (for example the size of an empty record) is a valid result.
func (si *SemanticInfo) FoldedInteger(callee *Identifier) (int64, bool) {
	si.mu.RLock()
	defer si.mu.RUnlock()
	value, ok := si.foldedIntegers[callee]
	return value, ok
}

// SetFoldedInteger binds a constant to the callee at one checked call site.
func (si *SemanticInfo) SetFoldedInteger(callee *Identifier, value int64) {
	si.mu.Lock()
	defer si.mu.Unlock()
	if si.foldedIntegers == nil {
		si.foldedIntegers = make(map[*Identifier]int64)
	}
	si.foldedIntegers[callee] = value
}

// FoldedPredicate returns the compile-time value the semantic analyzer folded
// for a predicate call site, keyed by the callee identifier. The second result
// reports whether a value was recorded at all.
//
// Thread-safe for concurrent reads.
func (si *SemanticInfo) FoldedPredicate(ident *Identifier) (bool, bool) {
	si.mu.RLock()
	defer si.mu.RUnlock()
	value, ok := si.foldedPredicates[ident]
	return value, ok
}

// SetConditionalDefines installs the final conditional symbols for the program.
func (si *SemanticInfo) SetConditionalDefines(names []string) {
	si.mu.Lock()
	defer si.mu.Unlock()
	si.conditionalDefines = make(map[string]struct{}, len(names))
	for _, name := range names {
		si.conditionalDefines[ident.Normalize(name)] = struct{}{}
	}
}

// ConditionalDefined looks up a symbol in the program's final define set.
func (si *SemanticInfo) ConditionalDefined(name string) bool {
	si.mu.RLock()
	defer si.mu.RUnlock()
	_, found := si.conditionalDefines[ident.Normalize(name)]
	return found
}

// SetFoldedPredicate records the compile-time result of a predicate intrinsic
// such as Declared or ConditionalDefined. The value is keyed by the callee
// identifier, which is unique per call site.
//
// Not safe for concurrent writes. Should only be called during analysis.
func (si *SemanticInfo) SetFoldedPredicate(ident *Identifier, value bool) {
	si.mu.Lock()
	defer si.mu.Unlock()
	si.foldedPredicates[ident] = value
}

// HasFoldedPredicate returns true if a compile-time predicate value has been
// recorded for the given identifier.
//
// Thread-safe for concurrent reads.
func (si *SemanticInfo) HasFoldedPredicate(ident *Identifier) bool {
	si.mu.RLock()
	defer si.mu.RUnlock()
	_, ok := si.foldedPredicates[ident]
	return ok
}

// ============================================================================
// Statistics and Debugging
// ============================================================================

// TypeCount returns the number of expressions with type information.
// Useful for statistics and testing.
//
// Thread-safe for concurrent reads.
func (si *SemanticInfo) TypeCount() int {
	si.mu.RLock()
	defer si.mu.RUnlock()
	return len(si.types)
}

// FoldedPredicateCount returns the number of call sites with a folded
// compile-time predicate value. Useful for statistics and testing.
//
// Thread-safe for concurrent reads.
func (si *SemanticInfo) FoldedPredicateCount() int {
	si.mu.RLock()
	defer si.mu.RUnlock()
	return len(si.foldedPredicates)
}

// Clear removes all semantic information.
// Useful for resetting the metadata table or memory management.
//
// Not safe for concurrent access.
func (si *SemanticInfo) Clear() {
	si.mu.Lock()
	defer si.mu.Unlock()
	si.resolvedTypes = make(map[Node]types.Type)
	si.enumElements = make(map[Expression]EnumElementBinding)
	si.types = make(map[Expression]*TypeAnnotation)
	si.conditionalDefines = nil
	si.foldedPredicates = make(map[*Identifier]bool)
	si.foldedIntegers = nil
	si.propertyReads = make(map[Expression]*PropertyReadBinding)
	si.propertyWrites = make(map[Expression]*PropertyBinding)
	si.recordIndices = nil
	si.resolvedIndexedProperties = make(map[*IndexExpression]bool)
	si.callableReads = make(map[Expression]callableRead)
	si.parameterDefaults = nil
	si.callbacks = nil
	si.builtinNamespace = nil
	si.jsonNamespace = nil
	si.jsonQueryFields = nil
	si.implicitRecordWriters = nil
	si.helperReceivers = nil
	si.unitReceivers = nil
	si.unitRoutines = nil
	si.unitStorage = nil
	si.overloads = nil
	si.overloadDeclarations = nil
}

// GetResolvedType returns the analyzer's type object for an expression or type
// annotation. Consumers must treat it as read-only after analysis. Unlike
// GetType, this preserves bounds, signatures, and nominal identity.
func (si *SemanticInfo) GetResolvedType(node Node) types.Type {
	si.mu.RLock()
	defer si.mu.RUnlock()
	return si.resolvedTypes[node]
}

// SetResolvedType records a resolved type without converting it to source text.
// If node has a compatibility annotation, that annotation shares the type so
// existing annotation consumers can migrate without reconstructing it.
func (si *SemanticInfo) SetResolvedType(node Node, typ types.Type) {
	if node == nil || typ == nil {
		return
	}
	si.mu.Lock()
	defer si.mu.Unlock()
	if si.resolvedTypes == nil {
		si.resolvedTypes = make(map[Node]types.Type)
	}
	si.resolvedTypes[node] = typ
	if expr, ok := node.(Expression); ok {
		if annot := si.types[expr]; annot != nil {
			si.resolvedTypes[annot] = typ
		}
	}
}

type callableRead uint8

const (
	implicitCall callableRead = 1 << iota
	methodReference
	methodMember
	storedMember
)

// SetParameterDefault associates a checked default with the constant
// captured in the declaration's scope. The source AST stays unchanged.
func (si *SemanticInfo) SetParameterDefault(source, value Expression) {
	si.mu.Lock()
	defer si.mu.Unlock()
	if si.parameterDefaults == nil {
		si.parameterDefaults = make(map[Expression]Expression)
	}
	si.parameterDefaults[source] = value
}

// ParameterDefault returns the declaration's constant, or the original
// expression when no detached value is available.
func (si *SemanticInfo) ParameterDefault(source Expression) Expression {
	si.mu.RLock()
	defer si.mu.RUnlock()
	if value := si.parameterDefaults[source]; value != nil {
		return value
	}
	return source
}

// CallbackDefault is an omitted argument typed by the declared callback,
// independently of which implementation the variable currently holds.
type CallbackDefault struct {
	Value Expression
	Type  types.Type
}

// CallbackBinding preserves the declared passing modes and omitted arguments
// at one invocation. A lazy parameter and a parameterless function can have
// identical lowered types but require different treatment of their arguments.
type CallbackBinding struct {
	Signature *types.FunctionPointerType
	Defaults  []CallbackDefault
}

// SetCallbackBinding records the checked signature at a callback invocation.
func (si *SemanticInfo) SetCallbackBinding(site Node, binding CallbackBinding) {
	si.mu.Lock()
	defer si.mu.Unlock()
	if si.callbacks == nil {
		si.callbacks = make(map[Node]CallbackBinding)
	}
	si.callbacks[site] = binding
}

// CallbackBinding returns the read-only call binding, or its zero value.
func (si *SemanticInfo) CallbackBinding(site Node) CallbackBinding {
	si.mu.RLock()
	defer si.mu.RUnlock()
	return si.callbacks[site]
}

// SetStoredMember marks a read, call or address of a callback held in a
// field or property. A bare member can also have an implicit invocation.
func (si *SemanticInfo) SetStoredMember(site Expression) {
	si.mu.Lock()
	defer si.mu.Unlock()
	if si.callableReads == nil {
		si.callableReads = make(map[Expression]callableRead)
	}
	si.callableReads[site] |= storedMember
}

// IsStoredMember distinguishes a stored callback from a method, local
// routine or builtin at the same spelling.
func (si *SemanticInfo) IsStoredMember(site Expression) bool {
	si.mu.RLock()
	defer si.mu.RUnlock()
	return si.callableReads[site]&storedMember != 0
}

// SetMethodMember records that a member read selected a method, without
// committing a bare name to a specific overload.
func (si *SemanticInfo) SetMethodMember(id *Identifier) {
	si.mu.Lock()
	defer si.mu.Unlock()
	if si.callableReads == nil {
		si.callableReads = make(map[Expression]callableRead)
	}
	si.callableReads[id] = methodMember
}

// IsMethodMember reports whether the static receiver selected a method.
func (si *SemanticInfo) IsMethodMember(id *Identifier) bool {
	si.mu.RLock()
	defer si.mu.RUnlock()
	return si.callableReads[id] == methodMember
}

// SetMethodReference records a method whose receiver must be bound now
// and whose invocation is deferred until the resulting delegate is called.
func (si *SemanticInfo) SetMethodReference(id *Identifier) {
	si.mu.Lock()
	defer si.mu.Unlock()
	si.callableReads[id] = methodReference
}

// IsMethodReference distinguishes a bound method from a factory returning one.
func (si *SemanticInfo) IsMethodReference(id *Identifier) bool {
	si.mu.RLock()
	defer si.mu.RUnlock()
	return si.callableReads[id] == methodReference
}

// SetImplicitCall records a deliberate zero-argument call reading for a bare
// expression. The evaluator must invoke the original callable once and preserve
// its result, even when the result is itself callable. Set only during analysis.
func (si *SemanticInfo) SetImplicitCall(expr Expression) {
	si.mu.Lock()
	defer si.mu.Unlock()
	si.callableReads[expr] = si.callableReads[expr]&storedMember | implicitCall
}

// IsImplicitCall reports an analyzed call reading, independently of result type.
// It is safe for concurrent reads after analysis.
func (si *SemanticInfo) IsImplicitCall(expr Expression) bool {
	si.mu.RLock()
	defer si.mu.RUnlock()
	return si.callableReads[expr]&implicitCall != 0
}

// SetUnitStorage records the declaring unit of an imported variable or
// constant. A namespace may expose a name declared in another unit.
func (si *SemanticInfo) SetUnitStorage(id *Identifier, unit string) {
	si.mu.Lock()
	defer si.mu.Unlock()
	if si.unitStorage == nil {
		si.unitStorage = make(map[*Identifier]string)
	}
	si.unitStorage[id] = unit
}

// UnitStorage returns the declaring unit for an imported storage access,
// or an empty string when no such binding was recorded.
func (si *SemanticInfo) UnitStorage(id *Identifier) string {
	si.mu.RLock()
	defer si.mu.RUnlock()
	return si.unitStorage[id]
}

// SetUnitRoutine binds a call in unit scope or links a unit interface
// declaration to its implementation. A nil body selects a builtin.
func (si *SemanticInfo) SetUnitRoutine(name *Identifier, body *FunctionDecl) {
	si.mu.Lock()
	defer si.mu.Unlock()
	if si.unitRoutines == nil {
		si.unitRoutines = make(map[*Identifier]*FunctionDecl)
	}
	si.unitRoutines[name] = body
}

// UnitRoutine returns a lexical routine binding and whether one was recorded.
func (si *SemanticInfo) UnitRoutine(name *Identifier) (*FunctionDecl, bool) {
	si.mu.RLock()
	defer si.mu.RUnlock()
	body, ok := si.unitRoutines[name]
	return si.unitImplementation(body), ok
}

// unitImplementation follows a forward selected before a peer unit's
// implementation was checked. The caller holds si.mu for reading.
func (si *SemanticInfo) unitImplementation(decl *FunctionDecl) *FunctionDecl {
	if decl != nil && decl.Body == nil {
		if body := si.unitRoutines[decl.Name]; body != nil {
			return body
		}
	}
	return decl
}

// SetUnitReceiver records a qualified unit name selected by lexical lookup.
func (si *SemanticInfo) SetUnitReceiver(receiver Expression, name string) {
	si.mu.Lock()
	defer si.mu.Unlock()
	if si.unitReceivers == nil {
		si.unitReceivers = make(map[Expression]string)
	}
	si.unitReceivers[receiver] = name
}

// UnitReceiver returns the unit bound to a receiver, or "" for a value expression.
func (si *SemanticInfo) UnitReceiver(receiver Expression) string {
	si.mu.RLock()
	defer si.mu.RUnlock()
	return si.unitReceivers[receiver]
}

// SetBuiltinNamespace binds an implicit unit separately from a source unit
// with the same spelling. Callers' locals cannot change the lexical choice.
func (si *SemanticInfo) SetBuiltinNamespace(expr Expression, unit string) {
	si.mu.Lock()
	defer si.mu.Unlock()
	if si.builtinNamespace == nil {
		si.builtinNamespace = make(map[Expression]string)
	}
	si.builtinNamespace[expr] = unit
}

// BuiltinNamespace returns the canonical name of a bound implicit unit.
func (si *SemanticInfo) BuiltinNamespace(expr Expression) string {
	si.mu.RLock()
	defer si.mu.RUnlock()
	return si.builtinNamespace[expr]
}

// SetDefaultNamespace records a receiver bound to the standard result unit.
func (si *SemanticInfo) SetDefaultNamespace(expr Expression) {
	si.SetBuiltinNamespace(expr, "Default")
}

// IsDefaultNamespace reports a compile-time result-unit receiver binding.
func (si *SemanticInfo) IsDefaultNamespace(expr Expression) bool {
	return si.BuiltinNamespace(expr) == "Default"
}

// SetJSONNamespace records a receiver bound to the built-in JSON static class.
func (si *SemanticInfo) SetJSONNamespace(expr Expression) {
	si.mu.Lock()
	defer si.mu.Unlock()
	if si.jsonNamespace == nil {
		si.jsonNamespace = make(map[Expression]bool)
	}
	si.jsonNamespace[expr] = true
}

// IsJSONNamespace distinguishes the built-in class from user and imported JSON symbols.
func (si *SemanticInfo) IsJSONNamespace(expr Expression) bool {
	si.mu.RLock()
	defer si.mu.RUnlock()
	return si.jsonNamespace[expr]
}

// SetJSONQueryField resolves a predicate operand to a field on the current row.
// The binding is local to this occurrence, including any surrounding parentheses.
func (si *SemanticInfo) SetJSONQueryField(expr Expression, field *Identifier) {
	si.mu.Lock()
	defer si.mu.Unlock()
	if si.jsonQueryFields == nil {
		si.jsonQueryFields = make(map[Expression]*Identifier)
	}
	si.jsonQueryFields[expr] = field
}

// JSONQueryField returns the bound field, or nil for an ordinary script operand.
func (si *SemanticInfo) JSONQueryField(expr Expression) *Identifier {
	si.mu.RLock()
	defer si.mu.RUnlock()
	return si.jsonQueryFields[expr]
}

// SetEnumElementBinding records a constant selected during source lookup.
func (si *SemanticInfo) SetEnumElementBinding(expr Expression, binding EnumElementBinding) {
	si.mu.Lock()
	defer si.mu.Unlock()
	if si.enumElements == nil {
		si.enumElements = make(map[Expression]EnumElementBinding)
	}
	si.enumElements[expr] = binding
}

// EnumElementBinding returns the selected constant, independently of value type.
func (si *SemanticInfo) EnumElementBinding(expr Expression) (EnumElementBinding, bool) {
	si.mu.RLock()
	defer si.mu.RUnlock()
	binding, ok := si.enumElements[expr]
	return binding, ok
}

// SetHelperReceiver records the static type used to resolve a helper member.
// Keep the original alias so strict helpers can distinguish it at execution.
func (si *SemanticInfo) SetHelperReceiver(member *Identifier, receiver types.Type) {
	if member == nil || receiver == nil {
		return
	}
	si.mu.Lock()
	defer si.mu.Unlock()
	if si.helperReceivers == nil {
		si.helperReceivers = make(map[*Identifier]types.Type)
	}
	si.helperReceivers[member] = receiver
}

// HelperReceiver returns the read-only static helper receiver, or nil when
// the member has no such binding.
func (si *SemanticInfo) HelperReceiver(member *Identifier) types.Type {
	si.mu.RLock()
	defer si.mu.RUnlock()
	return si.helperReceivers[member]
}

// PropertyReadMode identifies how a checked property read selected its receiver.
type PropertyReadMode uint8

const (
	// PropertyReadExplicit uses an explicitly supplied receiver.
	PropertyReadExplicit PropertyReadMode = iota
	// PropertyReadImplicit uses Self in the lexical method scope.
	PropertyReadImplicit
	// PropertyReadInherited selects a parent member while retaining dynamic Self.
	PropertyReadInherited
)

// PropertyMethodBinding captures the selected accessor and its complete
// argument list in call order. Constants and defaults are folded in the
// declaration scope. A writer includes the RHS, even when passed by reference.
type PropertyMethodBinding struct {
	Owner     *types.ClassType
	Name      string
	Arguments []Expression
	// Supplied counts arguments before trailing defaults. A compound
	// setter reuses the getter's supplied arguments and adds its result.
	Supplied int
}

// PropertyBinding keeps the original receiver and member positions in Read.
// DeclaringClass is the lexical declaration used by lowering. Owner is its
// runtime name, while Property.ReadOwner declares the selected accessor.
// Helper identifies a selected extension instead of a class declaration.
// Indices contains only the arguments of the property's own bracket group.
type PropertyBinding struct {
	Helper *types.HelperType
	Method *PropertyMethodBinding
	// Getter is the read side of a compound write. Its defaults can
	// differ from the writer's defaults when indices are omitted.
	Getter         *PropertyMethodBinding
	Read           *MemberAccessExpression
	Property       *types.PropertyInfo
	Owner          string
	DeclaringClass *types.ClassType
	Indices        []Expression
	Mode           PropertyReadMode
}

// PropertyReadBinding is the read-side name of a checked property binding.
type PropertyReadBinding = PropertyBinding

// SetPropertyWrite associates a checked assignment target with its accessor.
func (si *SemanticInfo) SetPropertyWrite(target Expression, binding *PropertyBinding) {
	si.mu.Lock()
	defer si.mu.Unlock()
	if si.propertyWrites == nil {
		si.propertyWrites = make(map[Expression]*PropertyBinding)
	}
	si.propertyWrites[target] = binding
}

// PropertyWrite returns the checked write for target, if any.
func (si *SemanticInfo) PropertyWrite(target Expression) *PropertyBinding {
	si.mu.RLock()
	defer si.mu.RUnlock()
	return si.propertyWrites[target]
}

// SetPropertyRead associates a checked read with its original expression.
// The binding and its expressions are immutable after analysis.
func (si *SemanticInfo) SetPropertyRead(expr Expression, binding *PropertyReadBinding) {
	si.mu.Lock()
	defer si.mu.Unlock()
	if si.propertyReads == nil {
		si.propertyReads = make(map[Expression]*PropertyReadBinding)
	}
	si.propertyReads[expr] = binding
}

// PropertyRead returns the checked read for expr, or nil for an unbound expression.
func (si *SemanticInfo) PropertyRead(expr Expression) *PropertyReadBinding {
	si.mu.RLock()
	defer si.mu.RUnlock()
	return si.propertyReads[expr]
}

// RecordIndexBinding identifies a single property bracket group. Receiver
// includes earlier groups, if any. Property owns the public signature.
// Reader and Writer own the parameter names in the selected accessor bodies.
type RecordIndexBinding struct {
	Receiver Expression
	Owner    *types.RecordType
	Property *types.RecordPropertyInfo
	Reader   *types.RecordPropertyInfo
	Writer   *types.RecordPropertyInfo
	Indices  []Expression
	// WriterByRef means the final setter parameter takes the address of
	// the assigned expression, independently of any var index parameters.
	WriterByRef bool
	// RecordTypeReceiver selects the enclosing class method's record
	// type for a bare property. Such methods have no instance Self.
	RecordTypeReceiver bool
}

// SetRecordIndex binds a named or default property to its complete index list.
func (si *SemanticInfo) SetRecordIndex(expr *IndexExpression, binding *RecordIndexBinding) {
	si.mu.Lock()
	defer si.mu.Unlock()
	if si.recordIndices == nil {
		si.recordIndices = make(map[*IndexExpression]*RecordIndexBinding)
	}
	si.recordIndices[expr] = binding
}

// RecordIndex returns the immutable record binding, or nil for another index.
func (si *SemanticInfo) RecordIndex(expr *IndexExpression) *RecordIndexBinding {
	si.mu.RLock()
	defer si.mu.RUnlock()
	return si.recordIndices[expr]
}

// SetImplicitRecordWriter binds a bare assignment target to its record property.
func (si *SemanticInfo) SetImplicitRecordWriter(target *Identifier, prop *types.RecordPropertyInfo) {
	si.mu.Lock()
	defer si.mu.Unlock()
	if si.implicitRecordWriters == nil {
		si.implicitRecordWriters = make(map[*Identifier]*types.RecordPropertyInfo)
	}
	si.implicitRecordWriters[target] = prop
}

// ImplicitRecordWriter returns the checked property for an implicit Self write.
func (si *SemanticInfo) ImplicitRecordWriter(target *Identifier) *types.RecordPropertyInfo {
	si.mu.RLock()
	defer si.mu.RUnlock()
	return si.implicitRecordWriters[target]
}

// MarkResolvedIndexedProperty records that analysis actually selected an indexed
// property for this exact bracket group. The marker holds no execution state and
// is immutable after analysis; it settles provisional parser index diagnostics.
func (si *SemanticInfo) MarkResolvedIndexedProperty(expr *IndexExpression) {
	si.mu.Lock()
	defer si.mu.Unlock()
	if si.resolvedIndexedProperties == nil {
		si.resolvedIndexedProperties = make(map[*IndexExpression]bool)
	}
	si.resolvedIndexedProperties[expr] = true
}

// IsResolvedIndexedProperty reports a group marked by actual property selection.
// Concurrent reads are safe.
func (si *SemanticInfo) IsResolvedIndexedProperty(expr *IndexExpression) bool {
	si.mu.RLock()
	defer si.mu.RUnlock()
	return si.resolvedIndexedProperties[expr]
}
