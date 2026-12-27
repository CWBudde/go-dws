package runtime

import (
	"github.com/cwbudde/go-dws/internal/errors"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// ControlFlowKind represents the type of control flow signal.
type ControlFlowKind int

const (
	// FlowNone indicates normal execution (no control flow signal).
	FlowNone ControlFlowKind = iota
	// FlowBreak indicates a break statement was executed.
	FlowBreak
	// FlowContinue indicates a continue statement was executed.
	FlowContinue
	// FlowExit indicates an exit statement was executed.
	FlowExit
	// FlowReturn indicates a return statement was executed.
	FlowReturn
)

// String returns a string representation of the control flow kind.
func (k ControlFlowKind) String() string {
	switch k {
	case FlowNone:
		return "none"
	case FlowBreak:
		return "break"
	case FlowContinue:
		return "continue"
	case FlowExit:
		return "exit"
	case FlowReturn:
		return "return"
	default:
		return "unknown"
	}
}

// ControlFlow manages control flow signals (break, continue, exit, return).
type ControlFlow struct {
	kind ControlFlowKind
}

// NewControlFlow creates a new ControlFlow with no signal (FlowNone).
func NewControlFlow() *ControlFlow {
	return &ControlFlow{kind: FlowNone}
}

// Kind returns the current control flow kind.
func (cf *ControlFlow) Kind() ControlFlowKind {
	return cf.kind
}

// IsActive returns true if there is an active control flow signal.
func (cf *ControlFlow) IsActive() bool {
	return cf.kind != FlowNone
}

// Clear resets the control flow to FlowNone (no signal).
func (cf *ControlFlow) Clear() {
	cf.kind = FlowNone
}

// Restore sets the control flow to a previously saved kind. It is used by
// try/finally handling, which must suspend a pending signal (e.g. Exit)
// while the finally block runs and re-arm it afterwards.
func (cf *ControlFlow) Restore(kind ControlFlowKind) {
	cf.kind = kind
}

// SetBreak signals that a break statement was executed.
func (cf *ControlFlow) SetBreak() {
	cf.kind = FlowBreak
}

// SetContinue signals that a continue statement was executed.
func (cf *ControlFlow) SetContinue() {
	cf.kind = FlowContinue
}

// SetExit signals that an exit statement was executed.
func (cf *ControlFlow) SetExit() {
	cf.kind = FlowExit
}

// SetReturn signals that a return statement was executed.
func (cf *ControlFlow) SetReturn() {
	cf.kind = FlowReturn
}

// IsBreak returns true if the signal is a break.
func (cf *ControlFlow) IsBreak() bool {
	return cf.kind == FlowBreak
}

// IsContinue returns true if the signal is a continue.
func (cf *ControlFlow) IsContinue() bool {
	return cf.kind == FlowContinue
}

// IsExit returns true if the signal is an exit.
func (cf *ControlFlow) IsExit() bool {
	return cf.kind == FlowExit
}

// IsReturn returns true if the signal is a return.
func (cf *ControlFlow) IsReturn() bool {
	return cf.kind == FlowReturn
}

// PropertyEvalContext tracks the state during property getter/setter evaluation.
// This prevents infinite recursion when evaluating properties.
type PropertyEvalContext struct {
	PropertyChain    []string
	InPropertyGetter bool
	InPropertySetter bool
}

// NewPropertyEvalContext creates a new PropertyEvalContext.
func NewPropertyEvalContext() *PropertyEvalContext {
	return &PropertyEvalContext{PropertyChain: make([]string, 0)}
}

// ExecutionContext holds all execution state for script evaluation.
//
//nolint:govet // Keep layout stable and readable; alignment optimization is not worth the churn here.
type ExecutionContext struct {
	currentUnit               string
	programEnv                *Environment
	programVariables          []string
	releaseBinding            func(Value)
	programImports            []string // Direct uses of the main module, shared read-only by call frames.
	handlerException          any
	exception                 any
	outputFailure             *OutputFailure
	currentNode               ast.Node
	currentStatement          ast.Node
	arrayTypeContext          *types.ArrayType
	callStack                 *CallStack
	controlFlow               *ControlFlow
	propContext               *PropertyEvalContext
	env                       *Environment
	publicUnitEnvs            map[string]*Environment
	unitEnvs                  map[*ast.BlockStatement]*Environment
	unitTypes                 map[*ast.TypeAnnotation]types.Type
	unitAncestors             map[*ast.Identifier]any
	recordTypeContext         *types.RecordType
	currentFunctionReturnType types.Type
	envStack                  []*Environment
	oldValuesStack            []map[string]any
	refCountManager           RefCountManager
}

// BeginProgramBindings records only variables declared by this program.
// Host bindings and call frames (including cloned contexts) are not owned.
func (ctx *ExecutionContext) BeginProgramBindings(release func(Value)) {
	ctx.releaseBinding = release
	ctx.programEnv = ctx.env
	ctx.programVariables = nil
}

// DefineVariable defines a script variable and remembers program slots in
// declaration order. A slot initially containing nil can later own an object.
func (ctx *ExecutionContext) DefineVariable(name string, value Value) {
	ctx.env.Define(name, value)
	if ctx.env == ctx.programEnv {
		ctx.programVariables = append(ctx.programVariables, name)
	}
}

// ReleaseProgramBindings drops program bindings after the last finalizer.
// Destructors can clear other variables, so read each slot at release time.
func (ctx *ExecutionContext) ReleaseProgramBindings() {
	env, names, release := ctx.programEnv, ctx.programVariables, ctx.releaseBinding
	ctx.programEnv, ctx.programVariables, ctx.releaseBinding = nil, nil, nil
	if env == nil || release == nil {
		return
	}
	pending := ctx.Exception()
	ctx.SetException(nil)
	defer ctx.SetException(pending)
	for i := len(names) - 1; i >= 0; i-- {
		if value, ok := env.GetLocal(names[i]); ok {
			release(value)
		}
	}
}

// NewExecutionContext creates a new execution context with the given environment.
// The call stack is created with the default maximum depth (1024).
func NewExecutionContext(env *Environment) *ExecutionContext {
	return &ExecutionContext{
		env:            env,
		outputFailure:  &OutputFailure{},
		envStack:       make([]*Environment, 0),
		callStack:      NewCallStack(0),
		controlFlow:    NewControlFlow(),
		propContext:    NewPropertyEvalContext(),
		oldValuesStack: make([]map[string]any, 0),
	}
}

// NewExecutionContextWithMaxDepth creates a new execution context with a custom max call stack depth.
func NewExecutionContextWithMaxDepth(env *Environment, maxDepth int) *ExecutionContext {
	return &ExecutionContext{
		env:            env,
		outputFailure:  &OutputFailure{},
		envStack:       make([]*Environment, 0),
		callStack:      NewCallStack(maxDepth),
		controlFlow:    NewControlFlow(),
		propContext:    NewPropertyEvalContext(),
		oldValuesStack: make([]map[string]any, 0),
	}
}

// CurrentUnit returns the lexical unit executing, or an empty string for the main module.
func (ctx *ExecutionContext) CurrentUnit() string { return ctx.currentUnit }

// SetCurrentUnit updates the lexical execution scope.
func (ctx *ExecutionContext) SetCurrentUnit(name string) { ctx.currentUnit = name }

// SetProgramImports records direct imports for helper lookup and restores
// uses-clause precedence after declarations ran in dependency order.
func (ctx *ExecutionContext) SetProgramImports(imports []*ast.Identifier) {
	ctx.programImports = nil
	for _, ref := range imports {
		ctx.programImports = append(ctx.programImports, ref.Value)
		ctx.env.ImportUnit(ctx.PublicUnitEnv(ref.Value))
	}
}

// ProgramImports returns the direct imports shared read-only by call frames.
func (ctx *ExecutionContext) ProgramImports() []string { return ctx.programImports }

// Env returns the current runtime environment.
func (ctx *ExecutionContext) Env() *Environment {
	return ctx.env
}

// SetEnv updates the runtime environment.
func (ctx *ExecutionContext) SetEnv(env *Environment) {
	ctx.env = env
}

// NewPublicUnitEnv creates storage for the exports of a unit in this run.
func (ctx *ExecutionContext) NewPublicUnitEnv(unit string) *Environment {
	if ctx.publicUnitEnvs == nil {
		ctx.publicUnitEnvs = make(map[string]*Environment)
	}
	env := NewEnclosedEnvironment(ctx.env)
	ctx.publicUnitEnvs[ident.Normalize(unit)] = env
	return env
}

// PublicUnitEnv returns the public declaration scope for unit, or nil if absent.
func (ctx *ExecutionContext) PublicUnitEnv(unit string) *Environment {
	return ctx.publicUnitEnvs[ident.Normalize(unit)]
}

// BindUnitEnv associates a routine body or lifecycle block with this run's storage.
// Method binding can copy the declaration while keeping the original body.
// Nested routines keep their enclosing call frame.
func (ctx *ExecutionContext) BindUnitEnv(node *ast.BlockStatement, env *Environment) {
	// Forward declarations have no body. A nested declaration can have
	// multiple live bindings, one for each activation of the outer routine.
	if node == nil || ctx.GetCallStack().Depth() != 0 {
		return
	}
	if ctx.unitEnvs == nil {
		ctx.unitEnvs = make(map[*ast.BlockStatement]*Environment)
	}
	ctx.unitEnvs[node] = env
}

// BindUnitType preserves the declaring unit's type for an unchecked specialization.
func (ctx *ExecutionContext) BindUnitType(ref *ast.TypeAnnotation, typ types.Type) {
	if ctx.unitTypes == nil {
		ctx.unitTypes = make(map[*ast.TypeAnnotation]types.Type)
	}
	ctx.unitTypes[ref] = typ
}

// UnitType returns a cloned annotation's type as bound in its declaring unit.
func (ctx *ExecutionContext) UnitType(ref *ast.TypeAnnotation) types.Type {
	return ctx.unitTypes[ref]
}

// BindUnitAncestor preserves the class or interface named as an ancestor by a
// unit template for its specializations in other units or the main program.
func (ctx *ExecutionContext) BindUnitAncestor(name *ast.Identifier, ancestor any) {
	if ctx.unitAncestors == nil {
		ctx.unitAncestors = make(map[*ast.Identifier]any)
	}
	ctx.unitAncestors[name] = ancestor
}

// UnitAncestor returns the binding made in the template's declaring unit, or nil.
func (ctx *ExecutionContext) UnitAncestor(name *ast.Identifier) any {
	return ctx.unitAncestors[name]
}

// UnitEnv returns the declaration environment for a program or unit routine
// or a unit lifecycle block. Nested routines supply their own enclosing frame.
func (ctx *ExecutionContext) UnitEnv(node *ast.BlockStatement) *Environment {
	return ctx.RoutineEnv(node, nil)
}

// RoutineEnv prefers a top-level declaration binding over the scope where a
// pointer was taken. Nested routines capture a particular activation instead.
func (ctx *ExecutionContext) RoutineEnv(node *ast.BlockStatement, captured *Environment) *Environment {
	if env := ctx.unitEnvs[node]; env != nil {
		return env
	}
	if captured != nil {
		return captured
	}
	return ctx.env
}

// PushEnv creates a new enclosed environment and pushes the current environment onto the stack.
// Used for entering a new scope (loops, blocks, try-except handlers).
func (ctx *ExecutionContext) PushEnv() *Environment {
	return ctx.PushEnvWithParent(ctx.env)
}

// PushEnvWithParent saves the caller and opens a scope over a lexical parent.
func (ctx *ExecutionContext) PushEnvWithParent(parent *Environment) *Environment {
	ctx.envStack = append(ctx.envStack, ctx.env)
	newEnv := NewEnclosedEnvironment(parent)
	ctx.env = newEnv
	return newEnv
}

// PopEnv restores the previous environment from the stack.
// Used for exiting a scope (loops, blocks, try-except handlers).
func (ctx *ExecutionContext) PopEnv() *Environment {
	if len(ctx.envStack) == 0 {
		return ctx.env
	}
	ctx.env = ctx.envStack[len(ctx.envStack)-1]
	ctx.envStack = ctx.envStack[:len(ctx.envStack)-1]
	return ctx.env
}

// GetCallStack returns the CallStack instance for direct access.
func (ctx *ExecutionContext) GetCallStack() *CallStack {
	return ctx.callStack
}

// CallStack returns a copy of the current call stack frames.
//
// Deprecated: Use GetCallStack() for full CallStack API access.
func (ctx *ExecutionContext) CallStack() errors.StackTrace {
	return ctx.callStack.Frames()
}

// PushCallStack adds a new frame to the call stack.
//
// Deprecated: Use GetCallStack().Push() for better error handling.
func (ctx *ExecutionContext) PushCallStack(frame errors.StackFrame) {
	_ = ctx.callStack.Push(frame.FunctionName, frame.FileName, frame.Position) //nolint:errcheck // Deprecated wrapper
}

// PopCallStack removes the most recent frame from the call stack.
//
// Deprecated: Use GetCallStack().Pop() instead.
func (ctx *ExecutionContext) PopCallStack() {
	ctx.callStack.Pop()
}

// CallStackDepth returns the current depth of the call stack.
//
// Deprecated: Use GetCallStack().Depth() instead.
func (ctx *ExecutionContext) CallStackDepth() int {
	return ctx.callStack.Depth()
}

// ControlFlow returns the control flow state.
func (ctx *ExecutionContext) ControlFlow() *ControlFlow {
	return ctx.controlFlow
}

// OutputFailure preserves the first failed write even if the script handles
// the corresponding exception. All call frames share this run's failure.
type OutputFailure struct {
	Cause       error
	ScriptError Value
	Handled     bool // The script caught the failure. The engine still reports it.
}

// OutputFailure returns the first output failure, or nil if no write failed.
func (ctx *ExecutionContext) OutputFailure() *OutputFailure {
	if ctx.outputFailure == nil || ctx.outputFailure.Cause == nil {
		return nil
	}
	return ctx.outputFailure
}

// RecordOutputFailure saves the writer's error and the located script diagnostic.
func (ctx *ExecutionContext) RecordOutputFailure(cause error, scriptError Value) {
	if ctx.outputFailure.Cause == nil {
		*ctx.outputFailure = OutputFailure{Cause: cause, ScriptError: scriptError}
	}
}

// Exception returns the current active exception.
func (ctx *ExecutionContext) Exception() any {
	return ctx.exception
}

// SetException sets the current active exception.
func (ctx *ExecutionContext) SetException(exc any) {
	ctx.exception = exc
}

// HandlerException returns the exception being handled in a try-except block.
func (ctx *ExecutionContext) HandlerException() any {
	return ctx.handlerException
}

// SetHandlerException sets the exception being handled.
func (ctx *ExecutionContext) SetHandlerException(exc any) {
	ctx.handlerException = exc
}

// CurrentNode returns the AST node currently being evaluated (for error reporting).
func (ctx *ExecutionContext) CurrentNode() ast.Node {
	return ctx.currentNode
}

// SetCurrentNode sets the AST node currently being evaluated (for error reporting).
func (ctx *ExecutionContext) SetCurrentNode(node ast.Node) {
	ctx.currentNode = node
}

// CurrentStatement returns the innermost statement currently being executed.
// DWScript reports runtime exceptions at statement granularity, so this is the
// position an exception raised deep inside an expression should carry.
func (ctx *ExecutionContext) CurrentStatement() ast.Node {
	return ctx.currentStatement
}

// SetCurrentStatement sets the innermost statement currently being executed.
func (ctx *ExecutionContext) SetCurrentStatement(node ast.Node) {
	ctx.currentStatement = node
}

// PropContext returns the property evaluation context.
func (ctx *ExecutionContext) PropContext() *PropertyEvalContext {
	return ctx.propContext
}

// SetPropContext updates the property evaluation context pointer.
func (ctx *ExecutionContext) SetPropContext(propCtx *PropertyEvalContext) {
	ctx.propContext = propCtx
}

// RecordTypeContext returns the expected type for a record literal, named or inline.
func (ctx *ExecutionContext) RecordTypeContext() *types.RecordType {
	return ctx.recordTypeContext
}

// SetRecordTypeContext sets the expected record type. Callers restore the previous
// pointer after evaluating nested literals so enclosing contexts remain intact.
func (ctx *ExecutionContext) SetRecordTypeContext(recordType *types.RecordType) {
	ctx.recordTypeContext = recordType
}

// ClearRecordTypeContext clears the expected record type.
func (ctx *ExecutionContext) ClearRecordTypeContext() {
	ctx.recordTypeContext = nil
}

// GetCurrentFunctionReturnType returns the expected return type for the current function.
func (ctx *ExecutionContext) GetCurrentFunctionReturnType() types.Type {
	return ctx.currentFunctionReturnType
}

// SetCurrentFunctionReturnType sets the expected return type for the current function.
func (ctx *ExecutionContext) SetCurrentFunctionReturnType(returnType types.Type) {
	ctx.currentFunctionReturnType = returnType
}

// ClearCurrentFunctionReturnType clears the expected return type.
func (ctx *ExecutionContext) ClearCurrentFunctionReturnType() {
	ctx.currentFunctionReturnType = nil
}

// ArrayTypeContext returns the current array type context for array literal evaluation.
func (ctx *ExecutionContext) ArrayTypeContext() *types.ArrayType {
	return ctx.arrayTypeContext
}

// SetArrayTypeContext sets the array type context for array literal evaluation.
func (ctx *ExecutionContext) SetArrayTypeContext(arrayType *types.ArrayType) {
	ctx.arrayTypeContext = arrayType
}

// ClearArrayTypeContext clears the array type context.
func (ctx *ExecutionContext) ClearArrayTypeContext() {
	ctx.arrayTypeContext = nil
}

// PushOldValues saves the current variable values before entering a new scope.
func (ctx *ExecutionContext) PushOldValues(oldValues map[string]any) {
	ctx.oldValuesStack = append(ctx.oldValuesStack, oldValues)
}

// PopOldValues restores the previous variable values when exiting a scope.
func (ctx *ExecutionContext) PopOldValues() map[string]any {
	if len(ctx.oldValuesStack) == 0 {
		return nil
	}
	top := ctx.oldValuesStack[len(ctx.oldValuesStack)-1]
	ctx.oldValuesStack = ctx.oldValuesStack[:len(ctx.oldValuesStack)-1]
	return top
}

// GetOldValue retrieves an old value by name from the current old values map.
func (ctx *ExecutionContext) GetOldValue(name string) (any, bool) {
	if len(ctx.oldValuesStack) == 0 {
		return nil, false
	}
	top := ctx.oldValuesStack[len(ctx.oldValuesStack)-1]
	val, ok := top[name]
	return val, ok
}

// Clone creates a shallow copy of the execution context for nested function scopes.
//
// SHARED REFERENCES (intentional for preserving execution state):
//   - callStack: Shared to track nested function calls across scopes
//   - controlFlow: Shared to propagate control flow signals (break, continue, exit, return)
//   - refCountManager: Shared for consistent reference counting
//   - env: Shared initially (caller must swap with SetEnv for function scope)
//   - unitEnvs, publicUnitEnvs: Shared declaration storage for this run
//   - outputFailure: Shared so failures in nested calls reach the engine
//   - propContext: Shared for property evaluation chain tracking
//   - arrayTypeContext, recordTypeContext: Shared for type context
//   - exception, handlerException: Shared exception state
//
// COPIED REFERENCES:
//   - envStack: Slice is copied to prevent corruption during push/pop
//   - oldValuesStack: Slice is copied to prevent postcondition stack corruption
//   - currentNode: Copied so the clone starts at the caller's node; updates in the
//     clone do not leak back to the parent context
//
// WARNING: This method assumes single-threaded execution. The shared mutable state
// (callStack, controlFlow, propContext) would cause race conditions if cloned contexts
// are used concurrently. Cloned contexts are designed to be short-lived within a
// single function call scope.
//
// Contract: The cloned context is used for nested function calls and should not be
// retained after the function returns. The caller is responsible for swapping the
// environment via SetEnv() to establish the function's lexical scope.
func (ctx *ExecutionContext) Clone() *ExecutionContext {
	envStackCopy := make([]*Environment, len(ctx.envStack))
	copy(envStackCopy, ctx.envStack)

	oldValuesStackCopy := make([]map[string]any, len(ctx.oldValuesStack))
	copy(oldValuesStackCopy, ctx.oldValuesStack)

	return &ExecutionContext{
		currentUnit:               ctx.currentUnit,
		programImports:            ctx.programImports,
		publicUnitEnvs:            ctx.publicUnitEnvs,
		unitEnvs:                  ctx.unitEnvs,
		unitTypes:                 ctx.unitTypes,
		unitAncestors:             ctx.unitAncestors,
		env:                       ctx.env,
		envStack:                  envStackCopy,
		callStack:                 ctx.callStack,
		controlFlow:               ctx.controlFlow,
		exception:                 ctx.exception,
		outputFailure:             ctx.outputFailure,
		handlerException:          ctx.handlerException,
		currentNode:               ctx.currentNode,
		currentStatement:          ctx.currentStatement,
		oldValuesStack:            oldValuesStackCopy,
		propContext:               ctx.propContext,
		recordTypeContext:         ctx.recordTypeContext,
		currentFunctionReturnType: ctx.currentFunctionReturnType,
		arrayTypeContext:          ctx.arrayTypeContext,
		refCountManager:           ctx.refCountManager,
	}
}

// Reset clears the execution context state for reuse.
func (ctx *ExecutionContext) Reset() {
	ctx.currentUnit = ""
	ctx.programImports = nil
	ctx.programEnv, ctx.programVariables, ctx.releaseBinding = nil, nil, nil
	ctx.publicUnitEnvs = nil
	if ctx.env != nil {
		ctx.env.imports = nil
	}
	ctx.unitEnvs = nil
	ctx.unitTypes = nil
	ctx.unitAncestors = nil
	ctx.envStack = make([]*Environment, 0)
	ctx.callStack.Clear()
	ctx.controlFlow.Clear()
	ctx.exception = nil
	ctx.outputFailure = &OutputFailure{}
	ctx.handlerException = nil
	ctx.oldValuesStack = make([]map[string]any, 0)
	ctx.propContext = NewPropertyEvalContext()
	ctx.recordTypeContext = nil
	ctx.currentFunctionReturnType = nil
	ctx.arrayTypeContext = nil
	ctx.currentNode = nil
	ctx.currentStatement = nil
}

// SetRefCountManager attaches a RefCountManager used by assignment helpers.
func (ctx *ExecutionContext) SetRefCountManager(mgr RefCountManager) {
	ctx.refCountManager = mgr
}

// RefCountManager returns the attached reference counting manager (if any).
func (ctx *ExecutionContext) RefCountManager() RefCountManager {
	return ctx.refCountManager
}
