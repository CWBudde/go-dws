package semantic

import (
	"fmt"
	"math"
	"strings"

	"github.com/cwbudde/go-dws/internal/builtins"
	"github.com/cwbudde/go-dws/internal/genericname"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
	"github.com/cwbudde/go-dws/pkg/token"
)

// ============================================================================
// Type Expression Helpers
// ============================================================================

// getTypeExpressionName extracts a type name string from a TypeExpression.
func getTypeExpressionName(typeExpr ast.TypeExpression) string {
	if typeExpr == nil {
		return ""
	}

	switch te := typeExpr.(type) {
	case *ast.InvalidTypeExpression:
		return ""
	case *ast.TypeAnnotation:
		if te == nil {
			return ""
		}
		if te.InlineType != nil {
			return getTypeExpressionName(te.InlineType)
		}
		return te.Name
	case *ast.ArrayTypeNode:
		return te.String()
	case *ast.FunctionPointerTypeNode:
		return te.String()
	default:
		return typeExpr.String()
	}
}

func isStrictTypeAnnotation(typeExpr ast.TypeExpression) bool {
	typeAnnotation, ok := typeExpr.(*ast.TypeAnnotation)
	return ok && typeAnnotation.Strict
}

// ============================================================================
// Analyzer
// ============================================================================

// HintsLevel mirrors DWScript's hint levels for compatibility.
type HintsLevel int

const (
	HintsLevelDisabled HintsLevel = iota
	HintsLevelNormal
	HintsLevelStrict
	HintsLevelPedantic
)

// LoopExitability represents whether a loop can exit normally
type LoopExitability int

const (
	LoopNotExitable LoopExitability = iota // Loop has no exit mechanism (infinite loop)
	LoopExitBreak                          // Loop can exit via Break
	LoopExitExit                           // Loop can exit via Exit (or has other exits)
)

// Analyzer performs semantic analysis on a DWScript program.
type Analyzer struct {
	hostFunctions         map[string]*types.FunctionType
	hostCalls             map[*ast.Identifier]*types.FunctionType
	reportedLazyTypes     map[ast.TypeExpression]bool
	dwscriptCompatibility bool
	filterScript          bool
	enumElements          map[*types.EnumType]map[string]*Symbol

	// mainStatement is the top-level main-program statement being analyzed, if any;
	// see reportUnconsumedPropertyValue.
	mainStatement ast.Statement
	// currentStatement distinguishes a discarded property from an assignment target.
	currentStatement    ast.Statement
	caseHintIdentifiers map[*ast.Identifier]bool
	currentSelfType     types.Type
	forwardMethodNames  map[string]string
	// operatorDeclarations retains source-local signatures even when a binding
	// fails validation. Only valid bindings enter the local registry.
	operatorDeclarations  map[*SymbolTable][]*types.OperatorSignature
	operatorBindings      map[*types.OperatorSignature]ast.OverloadBinding
	subranges             map[string]*types.SubrangeType
	functionPointers      map[string]*types.FunctionPointerType
	currentFunction       *ast.FunctionDecl
	currentClassMethod    *types.MethodInfo
	currentRecord         *types.RecordType
	helpers               map[string][]*types.HelperType
	helperOrder           []*types.HelperType
	helperImports         map[*types.HelperType]string
	currentHelperType     *types.HelperType
	symbols               *SymbolTable
	forwardMethodReported map[string]bool
	forwardMethodOrder    []forwardMethod
	forwardTypes          []types.Type
	conversionRegistry    *types.ConversionRegistry
	builtinRegistry       *builtins.Registry
	semanticInfo          *ast.SemanticInfo
	unitMethodScopes      map[*ast.BlockStatement]unitMethodScope
	unitDeclScopes        map[ast.Statement]unitMethodScope
	unitConstraints       map[string]map[ast.GenericConstraint]types.Type
	unitSymbols           map[string]*SymbolTable
	availableUnitSymbols  map[string]*SymbolTable
	interfaceUses         map[string]bool
	currentNestedTypes    map[string]string
	nestedTypeAliases     map[string]map[string]string
	forwardMethodPos      map[string]token.Position
	currentClass          *types.ClassType
	memberTypeWarnings    []memberTypeWarning
	typeRegistry          *TypeRegistry
	currentProperty       string
	sourceCode            string
	sourceFile            string
	pendingClassWarnings  []*types.ClassType

	// Overloads have independent declaration positions and usage, unlike name-keyed members.
	unusedPrivateOverloads map[*types.MethodInfo]*ast.Identifier
	// assignmentCallRecovery scopes bad-arity result recovery to the exact RHS call.
	assignmentCallRecovery *ast.CallExpression

	// stopped records that the analyzer raised a compiler stop (see
	// compile_stop.go). skipEndOfProgramChecks records a stop the analyzer does
	// not unwind for: a parser stop the front end reports, a truncated call, or
	// an unknown name. Upstream abandons the compile at a stop, unwinding past
	// TSymbolTable.Initialize, so the end-of-program checks such as
	// unimplemented forwards never run after either.
	stopped                  bool
	skipEndOfProgramChecks   bool
	propertyTermMark         *int
	propertyWriterSignatures map[*types.PropertyInfo]*types.FunctionType
	deferredIndexStops       []*ast.IndexExpression
	deferredIndexForwards    []*Symbol
	predeclaredClassTypes    map[string]bool
	deferredMethodBodies     []deferredMethodBody
	retainedScopes           []*SymbolTable
	deferredClassChecks      []deferredClassCheck
	pendingClassMemberDecls  map[string]int
	deferredConstructions    []deferredConstruction
	classCompletions         map[string]*diagnosticInsertion
	errors                   []string
	// Each unit has its own analyzer. Keep local class identities separate
	// from imported types, including those available through aliases.
	unitClasses map[*types.ClassType]bool
	// deferredBody bounds the diagnostics that precede, in source order, the
	// top-level routine body pass 2 is currently analyzing. Pass 2 runs the
	// bodies after every other top-level statement and only splices each one
	// back once it is finished, so the raw error list is not in source order
	// while the body is running; see errorsPrecedeCurrentStatement.
	deferredBody                       deferredBodyErrorBounds
	diagnosticInsertions               []*diagnosticInsertion
	reservedRoutineResult              bool
	loopPosStack                       []token.Position
	structuredErrors                   []*SemanticError
	recoverableRoutineErrors           int
	loopExitabilityStack               []LoopExitability
	loopDepth                          int
	hintsLevel                         HintsLevel
	disableSymbolDictionaryDiagnostics bool
	variablesAsVarOnly                 bool
	inUnitDecl                         bool
	deferClassMethodBodies             bool
	parseHadErrors                     bool
	inLoop                             bool
	inLambda                           bool
	inClassMethod                      bool
	// inStaticHelperMethod marks the body of a `static` helper class method,
	// which is invoked with neither an instance nor a class reference and so
	// has no Self at all.
	inStaticHelperMethod bool
	inPropertyExpr       bool
	// inIndexBase marks analysis of the expression an index list is applied to,
	// where a bare indexed-property name is complete rather than short of its
	// index arguments.
	inIndexBase bool
	// inArrayHelperCallback marks analysis of the callback argument of an
	// intrinsic array helper, which upstream reads through its own reader and so
	// never subjects to the implicit call.
	inArrayHelperCallback bool
	// inArrayAssignment retains an incompatible constructor's inferred type so
	// the assignment reports the array mismatch rather than per-element errors.
	inArrayAssignment  bool
	inFinallyBlock     bool
	inExceptionHandler bool

	// indexedWriteTargetMember names the member access currently being analyzed as
	// the target of a plain `:=` assignment to an indexed property. The read-side
	// metaclass gate is skipped for exactly that node: a write-only property, or one
	// whose getter needs an instance, is still legally writable. Compound assignments
	// leave it nil, since they do read the property.
	indexedWriteTargetMember ast.Expression
	// indexedAssignmentTarget bounds the target chain, so inherited read binding
	// cannot make an unsupported property writer appear to be an array write.
	indexedAssignmentTarget *ast.IndexExpression
	// inheritedIndexRecovery supplies the unreadable property's result to the
	// ordinary index path; upstream has not consumed its declared indices yet.
	inheritedIndexRecovery *inheritedIndexRecovery

	// reportedInlineRecordVisibility tracks the inline record type nodes whose
	// visibility sections have already been diagnosed, so a node resolved more
	// than once does not report the same diagnostic twice.
	reportedInlineRecordVisibility map[*ast.RecordTypeNode]bool

	// probedReceivers hands a receiver type analyzed by a speculative probe to
	// the fallback path that analyzes the same node, so its diagnostics are
	// reported once; see analyzeProbedReceiver.
	probedReceivers map[ast.Expression]types.Type
}

// NewAnalyzer creates a new semantic analyzer
func NewAnalyzer() *Analyzer {
	a := &Analyzer{
		symbols:                 NewSymbolTable(),
		enumElements:            make(map[*types.EnumType]map[string]*Symbol),
		typeRegistry:            NewTypeRegistry(),
		unitSymbols:             make(map[string]*SymbolTable),
		availableUnitSymbols:    make(map[string]*SymbolTable),
		errors:                  make([]string, 0),
		structuredErrors:        make([]*SemanticError, 0),
		subranges:               make(map[string]*types.SubrangeType),
		functionPointers:        make(map[string]*types.FunctionPointerType),
		helpers:                 make(map[string][]*types.HelperType),
		conversionRegistry:      types.NewConversionRegistry(),
		builtinRegistry:         builtins.DefaultRegistry,
		semanticInfo:            ast.NewSemanticInfo(),
		nestedTypeAliases:       make(map[string]map[string]string),
		forwardMethodPos:        make(map[string]token.Position),
		forwardMethodNames:      make(map[string]string),
		forwardMethodReported:   make(map[string]bool),
		predeclaredClassTypes:   make(map[string]bool),
		pendingClassMemberDecls: make(map[string]int),
		hintsLevel:              HintsLevelNormal,
	}

	// Register built-in Exception base class
	a.registerBuiltinExceptionTypes()

	// Register built-in interfaces
	a.registerBuiltinInterfaces()

	// Register the EncodingLib encoder classes (Base64Encoder and friends)
	a.registerBuiltinEncoderTypes()

	// Register the DateTimeZone enumeration and the FormatSettings static class
	a.registerDateTimeFormatSettings()

	// Register built-in array helpers
	a.initArrayHelpers()

	// Register built-in helpers for primitive types
	a.initIntrinsicHelpers()

	// Register built-in enum helpers
	a.initEnumHelpers()

	// Register mathematical constants (builtin - no source position)
	a.symbols.DefineConst("Pi", types.FLOAT, math.Pi, token.Position{})
	a.symbols.DefineConst("NaN", types.FLOAT, math.NaN(), token.Position{})
	a.symbols.DefineConst("Infinity", types.FLOAT, math.Inf(1), token.Position{})

	// Register Variant special values (builtin - no source position)
	a.symbols.DefineConst("Null", types.VARIANT, nil, token.Position{})
	a.symbols.DefineConst("Unassigned", types.VARIANT, nil, token.Position{})

	// Register Variant type-code constants (varInteger, varString, ...)
	for _, c := range builtins.VarTypeConstants() {
		a.symbols.DefineConst(c.Name, types.INTEGER, c.Value, token.Position{})
	}

	// Register the debug introspection points. Their values depend on the call
	// stack at the point of use, so the evaluator computes them; the analyzer
	// only needs their names and types.
	a.registerBuiltinType(builtins.SourceCodeLocationTypeName, builtins.SourceCodeLocationType())
	locationType := builtins.SourceCodeLocationType()
	a.symbols.Define(builtins.CurrentSourceCodeLocationName, locationType, token.Position{})
	a.symbols.Define(builtins.CallerSourceCodeLocationName, locationType, token.Position{})
	a.symbols.Define(builtins.CurrentStackTraceName, types.STRING, token.Position{})

	// DWScript registers these three program unit symbols. Their members live
	// in parent tables, so builtin members never perturb source-local midpoints.
	builtinSymbols := a.symbols
	a.symbols = NewSymbolTable()
	a.symbols.outer = builtinSymbols
	for _, name := range implicitUnitNames {
		a.symbols.registerUnitEntry(name)
	}
	return a
}

// registerBuiltinExceptionTypes registers Exception and standard exception types
func (a *Analyzer) registerBuiltinExceptionTypes() {
	// TObject is the root base class for all classes
	objectClass := types.NewClassType("TObject", nil)

	objectClass.AddConstructorOverload("Create", &types.MethodInfo{
		Signature: &types.FunctionType{
			Name: "Create", IsConstructor: true,
			Parameters: []types.Type{},
			ReturnType: objectClass,
		},
		Visibility: int(ast.VisibilityPublic),
	})

	objectClass.AddMethodOverload("Destroy", &types.MethodInfo{
		Signature: &types.FunctionType{
			Name: "Destroy", IsDestructor: true,
			Parameters: []types.Type{},
			ReturnType: types.VOID,
		},
		IsVirtual:  true,
		Visibility: int(ast.VisibilityPublic),
	})

	objectClass.AddMethodOverload("Free", &types.MethodInfo{
		Signature: &types.FunctionType{
			Name:       "Free",
			Parameters: []types.Type{},
			ReturnType: types.VOID,
		},
		Visibility: int(ast.VisibilityPublic),
	})

	objectClass.VirtualMethods[ident.Normalize("Destroy")] = true
	objectClass.MethodVisibility[ident.Normalize("Destroy")] = int(ast.VisibilityPublic)
	objectClass.MethodVisibility[ident.Normalize("Free")] = int(ast.VisibilityPublic)

	// ClassName is registered as a real (synthesized) method overload so that
	// GetMethod - which reads MethodOverloads only - can see it. That is what
	// makes `inherited ClassName` resolve against TObject instead of reporting
	// a missing parent member. IsSynthesized keeps it distinguishable from a
	// user-declared ClassName method during member analysis.
	objectClass.AddMethodOverload("ClassName", &types.MethodInfo{
		Signature: &types.FunctionType{
			Parameters: []types.Type{},
			ReturnType: types.STRING,
		},
		IsSynthesized: true,
		Visibility:    int(ast.VisibilityPublic),
	})
	objectClass.MethodVisibility[ident.Normalize("ClassName")] = int(ast.VisibilityPublic)

	a.registerBuiltinType("TObject", objectClass)
	a.registerBuiltinType("TCustomAttribute", types.NewClassType("TCustomAttribute", objectClass))

	// TdwsJSONLanguageExtension.CreateSystemSymbols declares JSON as a
	// sealed static class. JSONVariant is the separate connector value type.
	jsonClass := types.NewClassType("JSON", objectClass)
	jsonClass.IsStatic = true
	jsonClass.IsSealed = true
	a.registerBuiltinType("JSON", jsonClass)

	// TClass is the built-in metaclass type
	tclassAlias := &types.TypeAlias{
		Name:        "TClass",
		AliasedType: types.NewClassOfType(objectClass),
	}
	a.registerBuiltinType("TClass", tclassAlias)
	// Like ClassName, inherited ClassType resolves through TObject.
	objectClass.AddMethodOverload("ClassType", &types.MethodInfo{
		Signature:     types.NewFunctionType(nil, tclassAlias),
		IsSynthesized: true,
		IsClassMethod: true,
		Visibility:    int(ast.VisibilityPublic),
	})
	objectClass.MethodVisibility[ident.Normalize("ClassType")] = int(ast.VisibilityPublic)

	exceptionClass := &types.ClassType{
		Name:                 "Exception",
		Parent:               objectClass,
		Fields:               make(map[string]types.Type),
		Methods:              make(map[string]*types.FunctionType),
		FieldVisibility:      make(map[string]int),
		MethodVisibility:     make(map[string]int),
		VirtualMethods:       make(map[string]bool),
		OverrideMethods:      make(map[string]bool),
		AbstractMethods:      make(map[string]bool),
		ReintroduceMethods:   make(map[string]bool),
		Constructors:         make(map[string]*types.FunctionType),
		ConstructorOverloads: make(map[string][]*types.MethodInfo),
		Interfaces:           make([]*types.InterfaceType, 0),
		Properties:           make(map[string]*types.PropertyInfo),
		ClassMethodFlags:     make(map[string]bool),
	}

	exceptionClass.Fields["Message"] = types.STRING
	// StackTrace is a read-only String describing the call stack at the raise
	// point; it is populated at catch time by the evaluator.
	exceptionClass.Fields["StackTrace"] = types.STRING

	exceptionClass.AddConstructorOverload("Create", &types.MethodInfo{
		Signature: &types.FunctionType{
			Parameters: []types.Type{types.STRING},
			ReturnType: exceptionClass,
		},
		Visibility: int(ast.VisibilityPublic),
	})

	a.registerBuiltinType("Exception", exceptionClass)
	delphi := NewDelphiExceptionType(exceptionClass)
	a.registerBuiltinType(delphi.Name, delphi)

	// EHost inherits Message and exposes the original Go error type.
	host := types.NewClassType("EHost", exceptionClass)
	host.Fields["ExceptionClass"] = types.STRING
	host.AddConstructorOverload("Create", &types.MethodInfo{
		Signature:  types.NewFunctionType([]types.Type{types.STRING, types.STRING}, host),
		Visibility: int(ast.VisibilityPublic),
	})
	a.registerBuiltinType(host.Name, host)

	// Standard exception types
	standardExceptions := []string{
		"EConvertError",
		"ERangeError",
		"EDivByZero",
		"EAssertionFailed",
		"EInvalidOp",
	}

	for _, excName := range standardExceptions {
		excClass := &types.ClassType{
			Name:                 excName,
			Parent:               exceptionClass,
			Fields:               make(map[string]types.Type),
			Methods:              make(map[string]*types.FunctionType),
			FieldVisibility:      make(map[string]int),
			MethodVisibility:     make(map[string]int),
			VirtualMethods:       make(map[string]bool),
			OverrideMethods:      make(map[string]bool),
			AbstractMethods:      make(map[string]bool),
			ReintroduceMethods:   make(map[string]bool),
			Constructors:         make(map[string]*types.FunctionType),
			ConstructorOverloads: make(map[string][]*types.MethodInfo),
			Interfaces:           make([]*types.InterfaceType, 0),
			Properties:           make(map[string]*types.PropertyInfo),
			ClassMethodFlags:     make(map[string]bool),
		}

		excClass.Fields["Message"] = types.STRING

		excClass.AddConstructorOverload("Create", &types.MethodInfo{
			Signature: &types.FunctionType{
				Parameters: []types.Type{types.STRING},
				ReturnType: excClass,
			},
			Visibility: int(ast.VisibilityPublic),
		})

		a.registerBuiltinType(excName, excClass)
	}
}

// registerBuiltinInterfaces registers IInterface, the root interface type.
func (a *Analyzer) registerBuiltinInterfaces() {
	// IInterface is a marker interface with no methods
	iinterface := &types.InterfaceType{
		Name:    "IInterface",
		Parent:  nil,
		Methods: make(map[string]*types.FunctionType),
	}

	a.registerBuiltinType("IInterface", iinterface)
}

// deferredProgramFunction retains a routine's source scope and diagnostic
// insertion point while its body waits for top-level signatures.
type deferredProgramFunction struct {
	returnType types.Type
	decl       *ast.FunctionDecl
	insertion  *diagnosticInsertion
	lookup     sourceScopeSnapshot
	paramTypes []types.Type
	analyze    bool
}

// Analyze performs semantic analysis on a program.
func (a *Analyzer) Analyze(program *ast.Program) (err error) {
	if program == nil {
		return fmt.Errorf("cannot analyze nil program")
	}
	defer a.recoverCompileStop(&err)

	a.diagnosticInsertions = nil
	defer func() { a.diagnosticInsertions = nil }()
	a.predeclareTopLevelClassTypes(program)

	// Two-pass analysis so top-level functions resolve regardless of source order
	// (DWScript treats top-level function declarations as mutually visible, so
	// mutual recursion works without an explicit `forward` declaration).
	//
	// Pass 1 walks the program in source order and analyzes every statement as
	// before, EXCEPT that a regular top-level function has only its signature
	// registered (its body is deferred). Because signatures are registered in
	// source order alongside types/consts/vars, existing ordering semantics for
	// declarations are preserved. Pass 2 then analyzes the deferred bodies, by
	// which point every top-level function signature is visible.
	//
	// Diagnostics are reported in emission order, and DWScript's single-pass
	// compiler emits a routine body's diagnostics where the routine is declared.
	// Deferring the body would otherwise report it after everything that follows
	// it in the file (FailureScripts/infinite_loop), so each deferred body
	// remembers how many diagnostics existed when it was deferred and pass 2
	// splices what the body produced back to that point.
	//
	// Inline methods use the same insertion points, while their bodies still
	// wait for all top-level class members to be registered.
	deferred := make(map[*ast.FunctionDecl]deferredProgramFunction)

	// Pass 1: register signatures, analyze non-function declarations and top-level statements.
	// Inline class method bodies are deferred until the last top-level class
	// declaration has been analyzed (phase 3 of class construction), so a body
	// can resolve later classes and methods. Its own instance fields retain
	// declaration order. See class_construction.go.
	a.deferClassMethodBodies = true
	lastClassDecl := lastTopLevelClassDeclIndex(program)
	var reach reachabilityState
	// A compiler stop abandons the rest of the program; the bodies deferred
	// before it still run below, as upstream compiled them before the stop.
	for i, stmt := range program.Statements {
		if a.stopped {
			break
		}
		reach.before(a, stmt, true)
		if fd, ok := stmt.(*ast.FunctionDecl); ok && fd.ClassName == nil && !fd.IsHelper {
			var paramTypes []types.Type
			var returnType types.Type
			var regOK bool
			if a.analyzeUntilStop(func() { paramTypes, returnType, regOK = a.registerRoutineHeader(fd, false) }) {
				break
			}
			deferred[fd] = deferredProgramFunction{
				decl:       fd,
				lookup:     a.captureSourceScope(a.symbols),
				paramTypes: paramTypes,
				returnType: returnType,
				analyze:    regOK && !fd.IsForward,
				insertion:  a.newDiagnosticInsertion(),
			}
			continue
		}
		a.mainStatement = stmt
		stopped := a.analyzeTopLevelStatement(stmt)
		a.mainStatement = nil
		if stopped {
			break
		}
		reach.after(stmt)
		if i == lastClassDecl {
			a.drainDeferredMethodBodies()
		}
	}
	a.drainDeferredMethodBodies()

	// Pass 2 restores routine diagnostics at their declaration insertion points.
	a.analyzeDeferredProgramFunctions(program, deferred)

	a.promoteUnresolvedIndexStops()
	a.checkDeferredConstructions()
	a.suppressSelfAssignmentAfterErrors()
	a.reportUnimplementedForwards(a.symbols)
	a.validateForwardDeclarations()

	// Private member hints precede missing implementations. A missing
	// method body must not suppress a hint already earned by its class.
	for _, classType := range a.pendingClassWarnings {
		a.errors = append(a.errors, a.collectUnusedPrivateClassMemberWarnings(classType)...)
	}
	a.pendingClassWarnings = nil

	hasActualErrors := a.hasActualErrors()
	if !hasActualErrors || a.canCheckMethodForwards() {
		a.validateForwardMethods()
	}
	if !hasActualErrors {
		a.validateForwardHelperMethods()
		hasActualErrors = a.hasActualErrors()
	}

	// Return errors if any (hints and warnings don't prevent success)
	if hasActualErrors {
		return &AnalysisError{Errors: a.errors}
	}

	return nil
}

func (a *Analyzer) analyzeDeferredProgramFunctions(program *ast.Program, deferred map[*ast.FunctionDecl]deferredProgramFunction) {
	for _, stmt := range program.Statements {
		fd, ok := stmt.(*ast.FunctionDecl)
		if !ok {
			continue
		}
		df, tracked := deferred[fd]
		if !tracked || !df.analyze {
			continue
		}
		a.analyzeAtDiagnosticInsertion(df.insertion, func() {
			restore := df.lookup.activate()
			defer restore()
			a.analyzeFunctionBody(df.decl, df.paramTypes, df.returnType)
		})
	}
}

func (a *Analyzer) isPredeclaredClassType(className string) bool {
	return a.predeclaredClassTypes[ident.Normalize(className)]
}

func (a *Analyzer) clearPredeclaredClassType(className string) {
	delete(a.predeclaredClassTypes, ident.Normalize(className))
}

func (a *Analyzer) hasActualErrors() bool {
	return containsActualError(a.errors)
}

func isActualError(message string) bool {
	return !strings.HasPrefix(message, "Hint:") && !strings.HasPrefix(message, "Warning:")
}

func containsActualError(diagnostics []string) bool {
	for _, err := range diagnostics {
		if isActualError(err) {
			return true
		}
	}
	return false
}

// deferredBodyErrorBounds locates the diagnostics that precede a deferred
// top-level routine body in source order. Pass 2 splices each finished body
// back to its declaration, so while a body is being analyzed a.errors holds a
// source-ordered prefix — pass 1's diagnostics with every earlier body already
// woven in — followed by what this body has reported so far. beforeDecl is the
// routine's own declaration point inside that prefix; the pass-1 diagnostics
// after it were raised by statements written below the routine and must not
// count. bodyStart is where this body's own diagnostics begin, and they do.
type deferredBodyErrorBounds struct {
	beforeDecl int
	bodyStart  int
	active     bool
}

// errorsPrecedeCurrentStatement reports whether an actual error had already
// been raised at the point the statement under analysis occupies in source
// order. Diagnostics that a later statement will raise do not count, which the
// raw error list cannot tell apart once pass 2 has moved the routine bodies to
// the end.
func (a *Analyzer) errorsPrecedeCurrentStatement() bool {
	if !a.deferredBody.active {
		return a.hasActualErrors()
	}
	return containsActualError(a.errors[:a.deferredBody.beforeDecl]) ||
		containsActualError(a.errors[a.deferredBody.bodyStart:])
}

// reportUnimplementedForwards reports every routine of the scopes that was declared
// forward but never implemented. DWScript runs this check once a program or
// unit has been read completely, so it follows the other diagnostics.
// Forwards of several scopes (a unit's interface and implementation) are
// reported together in DWScript's order.
func (a *Analyzer) reportUnimplementedForwards(scopes ...*SymbolTable) {
	if a.compileStopped() {
		return
	}
	var forwards []*Symbol
	for _, scope := range scopes {
		forwards = append(forwards, scope.UnimplementedForwards()...)
	}
	sortForwards(forwards)
	if a.hasUnresolvedIndexStop() {
		// Imported units finish before the main file's index types resolve.
		// Keep typed symbols before export forward state is settled by the unit.
		a.deferredIndexForwards = append(a.deferredIndexForwards, forwards...)
		return
	}
	for _, sym := range forwards {
		a.addStructuredError(NewForwardNotImplementedError(sym.DeclPosition, sym.Name))
	}
}

// validateForwardDeclarations ensures all forward-declared types have implementations.
func (a *Analyzer) validateForwardDeclarations() {
	// An abandoned compile never reaches the end-of-program checks.
	if a.compileStopped() {
		return
	}
	// Only explicit forwards enter this list. The registry also contains
	// provisional class shells for later declarations, in no source order.
	for _, typ := range a.forwardTypes {
		switch t := typ.(type) {
		case *types.InterfaceType:
			if t.ForwardPos.IsValid() {
				err := NewInterfaceError(t.ForwardPos, fmt.Sprintf(`Interface "%s" isn't defined completely`, t.Name))
				err.Type = ErrorInterfaceForward
				a.addStructuredError(err)
			}
		case *types.ClassType:
			if t.ForwardPos.IsValid() {
				err := NewInheritanceError(t.ForwardPos, fmt.Sprintf(`Class "%s" isn't defined completely`, t.Name))
				err.Type = ErrorClassForward
				a.addStructuredError(err)
			}
		}
	}
}

// Argument count, overload and member collisions leave method declarations intact.
// Other errors can still mean incomplete class or implementation recovery.
// Each structured error also contributes one entry to the legacy list, so
// account for both lists to avoid overlooking an unstructured error.
func (a *Analyzer) canCheckMethodForwards() bool {
	count := a.recoverableRoutineErrors
	for _, diagnostic := range a.structuredErrors {
		switch diagnostic.Type {
		case ErrorArgumentCount, ErrorOverloadDeclaration, ErrorMemberCollision:
			count++
		}
	}
	for _, message := range a.errors {
		if isActualError(message) {
			count--
		}
	}
	return count == 0
}

// Each declaration keeps the exact class or record overload awaiting a body.
// A name or position alone cannot distinguish multiple pending overloads.
type forwardMethod struct {
	prototype *ast.FunctionDecl
	ownerName string
	class     *types.ClassType
	info      *types.MethodInfo
	name      string
	pos       token.Position
	reported  bool
}

func (a *Analyzer) validateForwardMethods() {
	if a.compileStopped() {
		return
	}
	for i := range a.forwardMethodOrder {
		a.reportForwardMethod(&a.forwardMethodOrder[i])
	}
}

// A property write can diagnose a missing setter before final validation.
func (a *Analyzer) addForwardMethodNotImplementedIfForwarded(classType *types.ClassType, methodName string) {
	for i := range a.forwardMethodOrder {
		method := &a.forwardMethodOrder[i]
		if method.class == classType && ident.Equal(method.name, methodName) {
			a.reportForwardMethod(method)
		}
	}
}

func (a *Analyzer) reportForwardMethod(method *forwardMethod) {
	if method.reported || method.info.IsAbstract || !method.info.IsForwarded {
		return
	}
	a.addStructuredError(NewMethodNotImplementedError(method.pos, method.name, method.ownerName))
	method.reported = true
}

// spliceBack moves list[from:] to position at (at <= from), keeping the moved
// elements in order and shifting list[at:from] behind them. It is used to
// report a deferred body's diagnostics where the body was declared.
func spliceBack[T any](list []T, from, at int) []T {
	if at >= from || from >= len(list) {
		return list
	}
	moved := append([]T(nil), list[from:]...)
	copy(list[at+len(moved):], list[at:from])
	copy(list[at:], moved)
	return list
}

// Errors returns all accumulated semantic errors
func (a *Analyzer) Errors() []string {
	return a.errors
}

// GetSemanticInfo returns the semantic metadata table.
func (a *Analyzer) GetSemanticInfo() *ast.SemanticInfo {
	return a.semanticInfo
}

// GetHelpers returns all registered helper types.
func (a *Analyzer) GetHelpers() map[string][]*types.HelperType {
	return a.helpers
}

// StructuredErrors returns all accumulated structured semantic errors.
func (a *Analyzer) StructuredErrors() []*SemanticError {
	return a.structuredErrors
}

// SetSource sets the source code and filename for error display.
func (a *Analyzer) SetSource(source, filename string) {
	a.sourceCode = source
	a.sourceFile = filename
}

// SetParseHadErrors tells the analyzer the parser reported errors; some
// courtesy warnings (e.g. unit-name/file-name mismatch) are then suppressed,
// matching DWScript, which stops before them on syntax errors.
func (a *Analyzer) SetParseHadErrors(had bool) {
	a.parseHadErrors = had
}

// SetCompileStopped tells the analyzer the compilation was abandoned at a
// compiler stop, so the end-of-program checks must not run. The front end sets
// it for a parser stop, which upstream raises before the analyzer is reached.
func (a *Analyzer) SetCompileStopped(stopped bool) {
	a.skipEndOfProgramChecks = stopped
}

// SetDeferredIndexStops supplies provisional parser stops whose exact index
// nodes may instead resolve as recoverable indexed property argument lists.
func (a *Analyzer) SetDeferredIndexStops(indices []*ast.IndexExpression) {
	a.deferredIndexStops = indices
}

// promoteUnresolvedIndexStops runs after type resolution and before end checks.
// An ordinary empty index retains its parser stop even when recovery discarded
// the enclosing expression and the analyzer never visited the index node.
func (a *Analyzer) promoteUnresolvedIndexStops() {
	if a.hasUnresolvedIndexStop() {
		a.skipEndOfProgramChecks = true
	}
}

func (a *Analyzer) hasUnresolvedIndexStop() bool {
	for _, index := range a.deferredIndexStops {
		if a.semanticInfo.PropertyRead(index) == nil && !a.semanticInfo.IsResolvedIndexedProperty(index) {
			return true
		}
	}
	return false
}

// CompleteDeferredIndexForwardChecks settles only imported-unit forwards held
// while a main-source index stop was provisional. Unit body errors are unchanged.
func (a *Analyzer) CompleteDeferredIndexForwardChecks(mainStopped bool) {
	if !mainStopped && !a.compileStopped() && !a.hasUnresolvedIndexStop() {
		for _, sym := range a.deferredIndexForwards {
			a.addStructuredError(NewForwardNotImplementedError(sym.DeclPosition, sym.Name))
		}
	}
	a.deferredIndexForwards = nil
}

// SetHintsLevel configures which hints should be emitted.
func (a *Analyzer) SetHintsLevel(level HintsLevel) {
	a.hintsLevel = level
}

// SetSymbolDictionaryDiagnostics controls hints that upstream derives from its
// optional symbol dictionary. Enabled by default for compatibility with callers
// predating this option; independent source hints remain controlled by HintsLevel.
func (a *Analyzer) SetSymbolDictionaryDiagnostics(enabled bool) {
	a.disableSymbolDictionaryDiagnostics = !enabled
}

func (a *Analyzer) symbolDictionaryDiagnosticsEnabled() bool {
	return a != nil && !a.disableSymbolDictionaryDiagnostics
}

// hintsLevelAt resolves the source directive without depending on semantic traversal
// order. Positions retain their setting through parser lookahead, includes, and units.
func (a *Analyzer) hintsLevelAt(pos token.Position) HintsLevel {
	switch pos.Hints {
	case token.HintLevelDisabled:
		return HintsLevelDisabled
	case token.HintLevelNormal:
		return HintsLevelNormal
	case token.HintLevelStrict:
		return HintsLevelStrict
	case token.HintLevelPedantic:
		return HintsLevelPedantic
	default:
		return a.hintsLevel
	}
}

func (a *Analyzer) addError(format string, args ...any) {
	a.errors = append(a.errors, genericname.Display(fmt.Sprintf(format, args...)))
}

func (a *Analyzer) addHintAt(pos token.Position, format string, args ...any) {
	if a.hintsLevelAt(pos) == HintsLevelDisabled {
		return
	}
	a.errors = append(a.errors, genericname.Display(fmt.Sprintf("Hint: "+format, args...)))
}

func (a *Analyzer) addWarning(format string, args ...any) {
	a.errors = append(a.errors, genericname.Display(fmt.Sprintf("Warning: "+format, args...)))
}

func (a *Analyzer) warnDeprecatedClassUsage(classType *types.ClassType, pos token.Position) {
	if classType == nil || !classType.IsDeprecated {
		return
	}

	a.warnDeprecated(classType.Name, classType.DeprecatedMessage, pos)
}

// warnDeprecated emits DWScript's deprecation warning for a named entity.
// The wording is shared by every deprecated declaration kind — class, routine,
// method and property — because upstream emits one message for all of them:
// `"Name" has been deprecated`, with `: message` appended when the declaration
// carried one.
func (a *Analyzer) warnDeprecated(name, message string, pos token.Position) {
	text := fmt.Sprintf(`"%s" has been deprecated`, name)
	if message != "" {
		text += fmt.Sprintf(`: %s`, message)
	}
	a.addWarning("%s [line: %d, column: %d]", text, pos.Line, pos.Column)
}

// warnDeprecatedSymbolUsage warns when a resolved symbol names a deprecated
// routine. It is deliberately keyed on the symbol rather than the declaration:
// a forward declaration and its implementation share one symbol, so the
// directive is recorded once and every later reference finds it.
func (a *Analyzer) warnDeprecatedSymbolUsage(sym *Symbol, pos token.Position) {
	if sym == nil || !sym.IsDeprecated {
		return
	}
	a.warnDeprecated(sym.Name, sym.DeprecationMessage, pos)
}

// warnDeprecatedMethodUsage warns when a method reached on classType — or on any
// ancestor of it — carries a `deprecated` directive. The warning quotes the
// declaration's own casing, which is what upstream prints even when the call
// site spells the name differently.
func (a *Analyzer) warnDeprecatedMethodUsage(classType *types.ClassType, memberName string, pos token.Position) {
	normalized := ident.Normalize(memberName)
	for current := classType; current != nil; current = current.Parent {
		overloads := current.GetMethodOverloads(normalized)
		if len(overloads) == 0 {
			continue
		}
		// A deprecated directive belongs to the name, not to one signature, so
		// any overload carrying it is enough; the fixtures never deprecate a
		// single member of an overload set.
		for _, info := range overloads {
			if info == nil || !info.IsDeprecated {
				continue
			}
			name := a.declaredMethodName(classType, memberName)
			if name == "" {
				name = memberName
			}
			a.warnDeprecated(name, info.DeprecatedMessage, pos)
			return
		}
		return
	}
}

// warnDeprecatedPropertyUsage warns when a property carries a `deprecated`
// directive. Upstream warns once per access, on both the read and the write
// side, so callers hook every access path rather than the declaration.
func (a *Analyzer) warnDeprecatedPropertyUsage(propInfo *types.PropertyInfo, pos token.Position) {
	if propInfo == nil || !propInfo.IsDeprecated {
		return
	}
	a.warnDeprecated(propInfo.Name, propInfo.DeprecatedMessage, pos)
}

// warnDeprecatedRecordPropertyUsage is the record counterpart of
// warnDeprecatedPropertyUsage. Records keep their own property metadata type,
// so the two cannot share a signature.
func (a *Analyzer) warnDeprecatedRecordPropertyUsage(propInfo *types.RecordPropertyInfo, pos token.Position) {
	if propInfo == nil || !propInfo.IsDeprecated {
		return
	}
	a.warnDeprecated(propInfo.Name, propInfo.DeprecatedMessage, pos)
}

func (a *Analyzer) addCaseMismatchHint(actual, declared string, pos token.Position) {
	if actual == declared || declared == "" || !ident.Equal(actual, declared) {
		return
	}
	if a.hintsLevelAt(pos) < HintsLevelPedantic {
		return
	}
	a.addHintAt(pos, "\"%s\" does not match case of declaration (\"%s\") [line: %d, column: %d]",
		actual, declared, pos.Line, pos.Column)
}

func (a *Analyzer) addStructuredError(err *SemanticError) {
	err.Message = genericname.Display(err.Message)
	a.structuredErrors = append(a.structuredErrors, err)
	a.errors = append(a.errors, err.Error())
}

// canAssign checks assignment compatibility, accounting for implicit conversions.
func (a *Analyzer) canAssign(from, to types.Type) bool {
	if from == nil || to == nil {
		return false
	}
	if types.IsCompatible(from, to) {
		return true
	}
	// A map receives every record field. Its unknown keys put no constraint
	// on the names, but all statically known values must fit the Go element.
	if dst, ok := types.GetUnderlyingType(to).(*types.RecordType); ok && dst.MapElement != nil {
		if src, ok := types.GetUnderlyingType(from).(*types.RecordType); ok {
			if src.MapElement != nil {
				return a.canAssign(src.MapElement, dst.MapElement)
			}
			for _, field := range src.Fields {
				if !a.canAssign(field, dst.MapElement) {
					return false
				}
			}
			return true
		}
	}
	if a.canAssignNil(from, to) {
		return true
	}
	if a.canAssignMetaclass(from, to) {
		return true
	}
	if a.canAssignClass(from, to) {
		return true
	}
	if a.canAssignInterface(from, to) {
		return true
	}
	if a.canAssignSubrange(from, to) {
		return true
	}
	if a.canAssignVariant(from, to) {
		return true
	}
	if a.canAssignJSONVariant(from, to) {
		return true
	}
	if a.canAssignEnumToInteger(from, to) {
		return true
	}
	if a.canAssignPointer(from, to) {
		return true
	}
	if sig, ok := a.conversionRegistry.FindImplicit(from, to); ok && sig != nil {
		return true
	}
	return false
}

// canAssignNil checks if nil can be assigned to/from the target type.
func (a *Analyzer) canAssignNil(from, to types.Type) bool {
	fromKind := from.TypeKind()
	toKind := to.TypeKind()

	if fromKind == "NIL" {
		if toKind == "CLASS" || toKind == "INTERFACE" || toKind == "CLASSOF" {
			return true
		}
		// nil can be assigned to a dynamic array (clears it)
		if arrType, ok := types.GetUnderlyingType(to).(*types.ArrayType); ok && arrType.IsDynamic() {
			return true
		}
		// nil can be assigned to an associative array (clears it)
		if _, ok := types.GetUnderlyingType(to).(*types.AssociativeArrayType); ok {
			return true
		}
		// nil can be assigned to a function or method pointer (clears it)
		if types.IsPointerType(to) {
			return true
		}
		return false
	}
	if toKind == "NIL" {
		if types.IsPointerType(from) {
			return true
		}
		return fromKind == "CLASS" || fromKind == "INTERFACE" || fromKind == "CLASSOF"
	}
	return false
}

// canAssignMetaclass checks metaclass-to-metaclass assignment compatibility.
func (a *Analyzer) canAssignMetaclass(from, to types.Type) bool {
	fromResolved := types.GetUnderlyingType(from)
	toResolved := types.GetUnderlyingType(to)

	fromMetaclass, fromOk := fromResolved.(*types.ClassOfType)
	toMetaclass, toOk := toResolved.(*types.ClassOfType)

	if !fromOk || !toOk {
		return false
	}

	fromClass := fromMetaclass.ClassType
	toClass := toMetaclass.ClassType
	return fromClass.Equals(toClass) || a.isDescendantOf(fromClass, toClass)
}

// canAssignClass checks class type assignment compatibility.
func (a *Analyzer) canAssignClass(from, to types.Type) bool {
	fromClass, ok := types.GetUnderlyingType(from).(*types.ClassType)
	if !ok {
		return false
	}
	to = types.GetUnderlyingType(to)

	if toMetaclass, ok := to.(*types.ClassOfType); ok {
		return fromClass.Equals(toMetaclass.ClassType) || a.isDescendantOf(fromClass, toMetaclass.ClassType)
	}
	if toClass, ok := to.(*types.ClassType); ok {
		return fromClass.Equals(toClass) || a.isDescendantOf(fromClass, toClass)
	}
	if toInterface, ok := to.(*types.InterfaceType); ok {
		return fromClass.ImplementsInterface(toInterface)
	}
	return false
}

// canAssignInterface checks interface assignment compatibility.
func (a *Analyzer) canAssignInterface(from, to types.Type) bool {
	fromInterface, fromOk := types.GetUnderlyingType(from).(*types.InterfaceType)
	toInterface, toOk := types.GetUnderlyingType(to).(*types.InterfaceType)

	if !fromOk || !toOk {
		return false
	}
	// Every interface reference can be stored in the built-in root interface,
	// even when its declaration has no explicit parent.
	if ident.Equal(toInterface.Name, "IInterface") {
		return true
	}
	return fromInterface.Equals(toInterface) || fromInterface.InheritsFrom(toInterface)
}

// canAssignSubrange checks subrange type assignment compatibility.
func (a *Analyzer) canAssignSubrange(from, to types.Type) bool {
	if fromSubrange, ok := from.(*types.SubrangeType); ok {
		if fromSubrange.BaseType.Equals(to) {
			return true
		}
	}
	if toSubrange, ok := to.(*types.SubrangeType); ok {
		if toSubrange.BaseType.Equals(from) {
			return true
		}
	}
	return false
}

// canAssignVariant checks Variant type assignment rules.
func (a *Analyzer) canAssignVariant(from, to types.Type) bool {
	toUnderlying := types.GetUnderlyingType(to)
	fromUnderlying := types.GetUnderlyingType(from)

	// Anything can be assigned to Variant
	if toUnderlying.TypeKind() == "VARIANT" {
		return true
	}
	// Variant can be assigned to anything
	if fromUnderlying.TypeKind() == "VARIANT" {
		return true
	}
	return false
}

// canAssignJSONVariant checks JSONVariant assignment rules. A base scalar (or a
// Variant) auto-boxes into a JSONVariant, and a JSONVariant implicitly converts to
// the base scalar types. Function pointers and metaclasses do not auto-box, which
// yields DWScript's "Cannot assign … to JSONVariant" diagnostic.
func (a *Analyzer) canAssignJSONVariant(from, to types.Type) bool {
	toUnderlying := types.GetUnderlyingType(to)
	fromUnderlying := types.GetUnderlyingType(from)

	isBaseScalar := func(k string) bool {
		switch k {
		case "INTEGER", "FLOAT", "STRING", "BOOLEAN":
			return true
		default:
			return false
		}
	}

	if toUnderlying.TypeKind() == "JSON_VARIANT" {
		fromKind := fromUnderlying.TypeKind()
		return fromKind == "JSON_VARIANT" || fromKind == "VARIANT" || fromKind == "NIL" || isBaseScalar(fromKind)
	}
	if fromUnderlying.TypeKind() == "JSON_VARIANT" {
		toKind := toUnderlying.TypeKind()
		return toKind == "VARIANT" || isBaseScalar(toKind)
	}
	return false
}

// canAssignEnumToInteger checks implicit enum-to-integer conversion.
func (a *Analyzer) canAssignEnumToInteger(from, to types.Type) bool {
	fromUnderlying := types.GetUnderlyingType(from)
	toUnderlying := types.GetUnderlyingType(to)

	return fromUnderlying.TypeKind() == "ENUM" && toUnderlying.Equals(types.INTEGER)
}

// canAssignPointer checks function and method pointer assignment compatibility.
func (a *Analyzer) canAssignPointer(from, to types.Type) bool {
	toUnderlying := types.GetUnderlyingType(to)
	fromUnderlying := types.GetUnderlyingType(from)

	toKind := toUnderlying.TypeKind()
	if toKind != "FUNCTION_POINTER" && toKind != "METHOD_POINTER" {
		return false
	}

	if fromMethodPtr, ok := fromUnderlying.(*types.MethodPointerType); ok {
		return fromMethodPtr.IsCompatibleWith(toUnderlying)
	}
	if toFuncPtr, ok := toUnderlying.(*types.FunctionPointerType); ok {
		if toFuncPtr.IsCompatibleWith(fromUnderlying) {
			return true
		}
		// For helper methods like Map that use Variant parameters,
		// allow function pointers with compatible concrete types.
		if fromFuncPtr, ok := fromUnderlying.(*types.FunctionPointerType); ok {
			return a.isFunctionPointerVariantCompatible(fromFuncPtr, toFuncPtr)
		}
		return false
	}
	if toMethodPtr, ok := toUnderlying.(*types.MethodPointerType); ok {
		return toMethodPtr.IsCompatibleWith(fromUnderlying)
	}
	return false
}

// isFunctionPointerVariantCompatible checks if a function pointer with concrete types
// can be assigned to a function pointer that uses Variant parameters/return type.
// This enables higher-order functions like Map, Filter, etc. to accept functions
// with specific types when the helper declares Variant-based signatures.
//
// Rules:
// - Parameter count must match
// - Target must have at least one Variant parameter OR Variant return type
// - Each target Variant parameter accepts any concrete type from source
// - Non-Variant parameters must match exactly (use Equals, not assignability)
// - Return types: Variant target accepts any source, otherwise must match exactly
func (a *Analyzer) isFunctionPointerVariantCompatible(from, to *types.FunctionPointerType) bool {
	// Parameter count must match
	if len(from.Parameters) != len(to.Parameters) {
		return false
	}

	// Track whether target has ANY Variant usage (parameter or return)
	// This function is specifically for Variant-based compatibility, not general assignability
	var hasVariantUsage bool

	// Check each parameter
	for i := range from.Parameters {
		toParam := to.Parameters[i]
		fromParam := from.Parameters[i]

		// If target expects Variant, any concrete type is acceptable
		if toParam.Equals(types.VARIANT) {
			if !hasVariantUsage {
				hasVariantUsage = true
			}
			continue
		}

		// Otherwise, types must match exactly (not just be assignable)
		// This prevents Integer→Float implicit conversion from making function pointers compatible
		if !fromParam.Equals(toParam) {
			return false
		}
	}

	// Check return type compatibility
	// If target returns Variant, any concrete return type is acceptable
	if to.ReturnType != nil && to.ReturnType.Equals(types.VARIANT) {
		return true
	}

	// Both have nil return type (procedures)
	if from.ReturnType == nil && to.ReturnType == nil {
		// Only allow if there was Variant usage in parameters
		return hasVariantUsage
	}

	// One has return type, the other doesn't
	if from.ReturnType == nil || to.ReturnType == nil {
		return false
	}

	// Both have return types - must match exactly (not just be assignable)
	if !from.ReturnType.Equals(to.ReturnType) {
		return false
	}

	// Only return true if there was Variant usage somewhere
	return hasVariantUsage
}

// ============================================================================
// Symbol Table Accessors
// ============================================================================

// GetSymbolTable returns the current symbol table.
func (a *Analyzer) GetSymbolTable() *SymbolTable {
	return a.symbols
}

// retainScope keeps an inner scope alive past analysis under the given name, so
// that its symbols (and those of the scopes nested inside it) remain
// inspectable. Only the outermost scope of a construct needs to be registered:
// nested scopes are reachable through SymbolTable.Children.
func (a *Analyzer) retainScope(st *SymbolTable, name string) {
	if st == nil {
		return
	}
	// A scope opened inside an already-retained one (a lambda in a function
	// body, say) was linked into its parent's children by
	// NewEnclosedSymbolTable and is therefore already reachable from a
	// top-level retained scope. Registering it a second time would make
	// callers that walk RetainedScopes and recurse into Children report its
	// symbols twice.
	alreadyReachable := st.linkedToRetainedParent()
	st.Retain(name)
	if alreadyReachable {
		return
	}
	a.retainedScopes = append(a.retainedScopes, st)
}

// RetainedScopes returns the inner scopes that were kept alive during analysis,
// in the order they were entered. Each returned scope is the outermost scope of
// a construct; scopes nested inside it are reachable via SymbolTable.Children
// or, flattened, via SymbolTable.NestedSymbolsWithScope.
func (a *Analyzer) RetainedScopes() []*SymbolTable {
	return a.retainedScopes
}

// GetClasses returns the analyzer's class type map.
func (a *Analyzer) GetClasses() map[string]*types.ClassType {
	result := make(map[string]*types.ClassType)
	classNames := a.typeRegistry.TypesByKind("CLASS")
	for _, name := range classNames {
		if classType := a.getClassType(name); classType != nil {
			result[strings.ToLower(name)] = classType
		}
	}
	return result
}

// GetInterfaces returns the analyzer's interface type map.
func (a *Analyzer) GetInterfaces() map[string]*types.InterfaceType {
	result := make(map[string]*types.InterfaceType)
	interfaceNames := a.typeRegistry.TypesByKind("INTERFACE")
	for _, name := range interfaceNames {
		if interfaceType := a.getInterfaceType(name); interfaceType != nil {
			result[strings.ToLower(name)] = interfaceType
		}
	}
	return result
}

// GetEnums returns the analyzer's enum type map.
func (a *Analyzer) GetEnums() map[string]*types.EnumType {
	result := make(map[string]*types.EnumType)
	enumNames := a.typeRegistry.TypesByKind("ENUM")
	for _, name := range enumNames {
		if enumType := a.getEnumType(name); enumType != nil {
			result[strings.ToLower(name)] = enumType
		}
	}
	return result
}

// GetRecords returns the analyzer's record type map.
func (a *Analyzer) GetRecords() map[string]*types.RecordType {
	result := make(map[string]*types.RecordType)
	recordNames := a.typeRegistry.TypesByKind("RECORD")
	for _, name := range recordNames {
		if recordType := a.getRecordType(name); recordType != nil {
			result[strings.ToLower(name)] = recordType
		}
	}
	return result
}

// GetArrayTypes returns the analyzer's array type map.
func (a *Analyzer) GetArrayTypes() map[string]*types.ArrayType {
	result := make(map[string]*types.ArrayType)
	arrayNames := a.typeRegistry.TypesByKind("ARRAY")
	for _, name := range arrayNames {
		if arrayType := a.getArrayType(name); arrayType != nil {
			result[strings.ToLower(name)] = arrayType
		}
	}
	return result
}

// GetTypeAliases returns the analyzer's type alias map.
func (a *Analyzer) GetTypeAliases() map[string]*types.TypeAlias {
	result := make(map[string]*types.TypeAlias)
	for name, typ := range a.typeRegistry.AllTypes() {
		if aliasType, ok := typ.(*types.TypeAlias); ok {
			result[strings.ToLower(name)] = aliasType
		}
	}
	return result
}

// GetFunctionPointers returns the analyzer's function pointer type map.
func (a *Analyzer) GetFunctionPointers() map[string]*types.FunctionPointerType {
	return a.functionPointers
}

// areArrayTypesCompatibleForVarParam checks if an array type can be passed to a var parameter.
func (a *Analyzer) areArrayTypesCompatibleForVarParam(argType, paramType types.Type) bool {
	argArray, argIsArray := argType.(*types.ArrayType)
	paramArray, paramIsArray := paramType.(*types.ArrayType)

	if !argIsArray || !paramIsArray {
		return false
	}

	if !types.IsCompatible(argArray.ElementType, paramArray.ElementType) {
		return false
	}

	return true
}

// validateFieldInitializer validates field initializer type compatibility.
func (a *Analyzer) validateFieldInitializer(field *ast.FieldDecl, fieldName string, fieldType types.Type) {
	if field.InitValue != nil {
		initType := a.analyzeExpressionWithExpectedType(field.InitValue, fieldType)
		if initType != nil && fieldType != nil {
			if !types.IsAssignableFrom(fieldType, initType) && !a.canAssignNil(initType, fieldType) {
				a.addError("cannot initialize field '%s' of type '%s' with value of type '%s' at %s",
					fieldName, fieldType.String(), initType.String(), field.Token.Pos.String())
			}
		}
	}
}

// ============================================================================
// Type Registry Helper Methods
// ============================================================================

// registerType registers a user-defined type with the registry.
func (a *Analyzer) registerType(name string, typ types.Type) {
	pos := token.Position{Line: 0, Column: 0, Offset: 0}
	visibility := 0
	if err := a.typeRegistry.Register(name, typ, pos, visibility); err != nil {
		a.addError("failed to register type '%s': %v", name, err)
	}
}

// registerTypeWithPos registers a type with explicit position information.
func (a *Analyzer) registerTypeWithPos(name string, typ types.Type, pos token.Position) {
	a.symbols.registerTypeEntry(name, typ, pos)
	visibility := 0
	if err := a.typeRegistry.Register(name, typ, pos, visibility); err != nil {
		a.addError("failed to register type '%s' at %s: %v", name, pos, err)
	}
}

// registerBuiltinType registers a built-in type with public visibility.
func (a *Analyzer) registerBuiltinType(name string, typ types.Type) {
	if err := a.typeRegistry.RegisterBuiltIn(name, typ); err != nil {
		a.addError("failed to register built-in type '%s': %v", name, err)
	}
}

func (a *Analyzer) lookupType(name string) (types.Type, bool) {
	return a.typeRegistry.Resolve(name)
}

func (a *Analyzer) hasType(name string) bool {
	a.symbols.declarations.find(name)
	return a.typeRegistry.Has(name)
}

// getClassType looks up a class type by name.
func (a *Analyzer) getClassType(name string) *types.ClassType {
	if a.currentNestedTypes != nil {
		if qualified, ok := a.currentNestedTypes[ident.Normalize(name)]; ok {
			name = qualified
		}
	}

	typ, ok := a.typeRegistry.Resolve(name)
	if !ok {
		return nil
	}
	// An alias for a class names that class everywhere a class name is
	// accepted — as a parent (`class (TMyControl)`), as a metaclass operand,
	// and as a static receiver — so resolve through the alias.
	classType, ok := types.GetUnderlyingType(typ).(*types.ClassType)
	if !ok {
		return nil
	}
	return classType
}

func (a *Analyzer) getInterfaceType(name string) *types.InterfaceType {
	typ, ok := a.typeRegistry.Resolve(name)
	if !ok {
		return nil
	}
	interfaceType, ok := typ.(*types.InterfaceType)
	if !ok {
		// This should not happen if typ was correctly resolved as an interface type
		return nil
	}
	return interfaceType
}

func (a *Analyzer) getEnumType(name string) *types.EnumType {
	typ, ok := a.typeRegistry.Resolve(name)
	if !ok {
		return nil
	}
	// Unwrap type aliases for scoped access (e.g., TE2.Value when TE2 = TE1)
	if aliasType, ok := typ.(*types.TypeAlias); ok {
		typ = types.GetUnderlyingType(aliasType)
	}
	enumType, ok := typ.(*types.EnumType)
	if !ok {
		// This should not happen if typ was correctly resolved as an enum type
		return nil
	}
	return enumType
}

func (a *Analyzer) getRecordType(name string) *types.RecordType {
	typ, ok := a.typeRegistry.Resolve(name)
	if !ok {
		return nil
	}
	recordType, ok := typ.(*types.RecordType)
	if !ok {
		// This should not happen if typ was correctly resolved as a record type
		return nil
	}
	return recordType
}

func (a *Analyzer) getSetType(name string) *types.SetType {
	typ, ok := a.typeRegistry.Resolve(name)
	if !ok {
		return nil
	}
	setType, ok := typ.(*types.SetType)
	if !ok {
		// This should not happen if typ was correctly resolved as a set type
		return nil
	}
	return setType
}

func (a *Analyzer) getArrayType(name string) *types.ArrayType {
	typ, ok := a.typeRegistry.Resolve(name)
	if !ok {
		return nil
	}
	arrayType, ok := typ.(*types.ArrayType)
	if !ok {
		// This should not happen if typ was correctly resolved as an array type
		return nil
	}
	return arrayType
}

// ============================================================================
// Infinite Loop Detection
// ============================================================================

// enterLoop marks the start of a loop and pushes it onto the exitability stack
func (a *Analyzer) enterLoop(pos token.Position) {
	a.loopExitabilityStack = append(a.loopExitabilityStack, LoopNotExitable)
	a.loopPosStack = append(a.loopPosStack, pos)
}

// markLoopExitable marks the current loop(s) as exitable
func (a *Analyzer) markLoopExitable(level LoopExitability) {
	if len(a.loopExitabilityStack) == 0 {
		return
	}

	switch level {
	case LoopExitBreak:
		// Break only marks the current loop as exitable
		if a.loopExitabilityStack[len(a.loopExitabilityStack)-1] == LoopNotExitable {
			a.loopExitabilityStack[len(a.loopExitabilityStack)-1] = level
		}
	case LoopExitExit:
		// Exit marks all loops in the stack as exitable
		for i := range a.loopExitabilityStack {
			if a.loopExitabilityStack[i] != LoopExitExit {
				a.loopExitabilityStack[i] = level
			}
		}
	}
}

// leaveLoopOnCompletion must be deferred directly. A compiler stop abandons
// the loop before its end, so upstream never judges it infinite; rethrow the
// original panic and let the stop boundary restore the loop stacks.
func (a *Analyzer) leaveLoopOnCompletion() {
	if interrupted := recover(); interrupted != nil {
		panic(interrupted)
	}
	a.leaveLoop()
}

// leaveLoop pops the loop from the exitability stack and emits warning if infinite
func (a *Analyzer) leaveLoop() {
	if len(a.loopExitabilityStack) == 0 {
		return
	}

	// Check if the loop is still marked as not exitable
	idx := len(a.loopExitabilityStack) - 1
	if a.loopExitabilityStack[idx] == LoopNotExitable {
		// Emit infinite loop warning in DWScript format
		pos := a.loopPosStack[idx]
		a.addWarning("Infinite loop [line: %d, column: %d]", pos.Line, pos.Column)
	}

	// Pop from stacks
	a.loopExitabilityStack = a.loopExitabilityStack[:idx]
	a.loopPosStack = a.loopPosStack[:idx]
}
