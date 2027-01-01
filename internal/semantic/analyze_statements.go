package semantic

import (
	"fmt"
	"unicode/utf16"

	"github.com/cwbudde/go-dws/internal/errors"
	"github.com/cwbudde/go-dws/internal/lexer"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// ============================================================================
// Statement Analysis
// ============================================================================

// analyzeStatement analyzes a statement node
func (a *Analyzer) analyzeStatement(stmt ast.Statement) {
	if stmt == nil {
		return
	}
	previous := a.currentStatement
	a.currentStatement = stmt
	defer func() { a.currentStatement = previous }()
	a.markStatementLeadingNameWritten(statementTarget(stmt))
	if scope, ok := a.unitDeclScopes[stmt]; ok {
		defer a.enterUnitDeclScope(scope, stmt)()
	}

	switch s := stmt.(type) {
	case *ast.JavaScriptStatement:
		for _, binding := range s.Bindings {
			a.analyzeExpression(binding)
		}
	case *ast.VarDeclStatement:
		a.analyzeVarDecl(s)
	case *ast.ConstDecl:
		a.analyzeConstDecl(s)
	case *ast.AssignmentStatement:
		a.analyzeAssignment(s)
	case *ast.ExpressionStatement:
		if invalid, ok := s.Expression.(*ast.InvalidExpression); ok && invalid.MemberReceiver != nil {
			// Resolve the prefix before accepting the parser's missing-name stop.
			a.analyzeExpression(invalid.MemberReceiver)
			return
		}
		if debugBreak, ok := s.Expression.(*ast.DebugBreakExpression); ok {
			a.analyzeDebugBreak(debugBreak, true)
			return
		}
		mark := len(a.errors)
		exprType := a.analyzeExpression(s.Expression)
		if !a.errorsSince(mark) {
			a.readBareStoredCallback(s.Expression, exprType)
		}
		if _, indexed := s.Expression.(*ast.IndexExpression); indexed && exprType == nil {
			a.addStructuredError(NewInvalidInstructionError(s.Expression.Pos()))
		}
		a.checkImplicitCallArity(s.Expression)
		// A rejected overload has no constant result to discard.
		if !a.errorsSince(mark) {
			a.hintConstantInstruction(s.Expression)
		}
	case *ast.EmptyStatement:
		if s.GenericCheck != nil {
			a.captureUnitScopes(s.GenericCheck)
		}
		a.checkGeneric(s.Pos(), s.GenericCheck)
		return
	case *ast.BlockStatement:
		a.analyzeBlock(s)
	case *ast.IfStatement:
		a.analyzeIf(s)
	case *ast.WhileStatement:
		a.analyzeWhile(s)
	case *ast.WithStatement:
		a.analyzeWith(s)
	case *ast.RepeatStatement:
		a.analyzeRepeat(s)
	case *ast.ForStatement:
		a.analyzeFor(s)
	case *ast.ForInStatement:
		a.analyzeForIn(s)
	case *ast.CaseStatement:
		a.analyzeCase(s)
	case *ast.BreakStatement:
		a.analyzeBreakStatement(s)
	case *ast.ContinueStatement:
		a.analyzeContinueStatement(s)
	case *ast.ExitStatement:
		a.analyzeExitStatement(s)
	case *ast.FunctionDecl:
		a.analyzeFunctionDecl(s)
	case *ast.ReturnStatement:
		a.analyzeReturn(s)
	case *ast.ClassDecl:
		a.analyzeAttributes(s.Name)
		a.analyzeClassDecl(s)
	case *ast.InterfaceDecl:
		a.analyzeAttributes(s.Name)
		a.analyzeInterfaceDecl(s)
	case *ast.OperatorDecl:
		a.analyzeOperatorDecl(s)
	case *ast.EnumDecl:
		a.analyzeAttributes(s.Name)
		a.analyzeEnumDecl(s)
	case *ast.RecordDecl:
		a.analyzeAttributes(s.Name)
		a.analyzeRecordDecl(s)
	case *ast.HelperDecl:
		a.analyzeAttributes(s.Name)
		a.analyzeHelperDecl(s)
	case *ast.SetDecl:
		a.analyzeAttributes(s.Name)
		a.analyzeSetDecl(s)
	case *ast.ArrayDecl:
		a.analyzeAttributes(s.Name)
		a.analyzeArrayDecl(s)
	case *ast.TypeDeclaration:
		a.analyzeAttributes(s.Name)
		a.analyzeTypeDeclaration(s)
	case *ast.RaiseStatement:
		a.analyzeRaiseStatement(s)
	case *ast.TryStatement:
		a.analyzeTryStatement(s)
	case *ast.UsesClause:
		// Frontend loading provides metadata; source uses activates visibility.
		seen := make(map[string]bool)
		for _, unit := range s.Units {
			a.hintRepeatedUse(unit, seen)
			a.activateSourceUnit(unit)
		}
		return
	case *ast.UnitDeclaration:
		a.analyzeUnitDeclaration(s)
	default:
		// Unknown statement type - this shouldn't happen
		a.addError("unknown statement type: %T", stmt)
	}
}

// checkVariableName mirrors CheckName before defining a local or inline
// loop variable. Parameters stay local through nested blocks. Other outer
// declarations can only cause ambiguity within the same routine.
func (a *Analyzer) checkVariableName(variable *ast.Identifier) {
	name, pos := variable.Value, variable.Pos()
	duplicate, ambiguous := false, false
	for scope := a.symbols; scope != nil; scope = scope.outer {
		// Type and unit lookup entries do not occupy variable storage.
		if sym, ok := scope.declarations.find(name); ok && !sym.lookupOnly {
			if scope == a.symbols {
				duplicate = true
			} else {
				ambiguous = true
			}
		}
		if scope.routineBoundary {
			_, param := scope.parameters.find(name)
			_, internal := scope.internalParameters.find(name)
			duplicate = duplicate || param || internal
			break
		}
	}
	if duplicate {
		a.addStructuredError(NewGenericError(pos, fmt.Sprintf(`Name "%s" already exists`, name)))
	}
	if ambiguous {
		a.addHintAt(pos, `Name "%s" could be ambiguous in its scope context [line: %d, column: %d]`, name, pos.Line, pos.Column)
	}
}

// analyzeVarDecl analyzes a variable declaration
func (a *Analyzer) analyzeVarDecl(stmt *ast.VarDeclStatement) {
	for _, name := range stmt.Names {
		a.checkSpecialName(name.Value, name.Pos())
		if a.rejectResultDeclaration(name) {
			return
		}
	}

	firstName := ""
	if len(stmt.Names) > 0 {
		firstName = stmt.Names[0].Value
	}

	// Determine the type of the variable
	var varType types.Type
	var err error

	if stmt.Type != nil {
		// Explicit type annotation - resolve the type expression directly
		a.checkOpenArrayStorage(stmt.Type)
		varType, err = a.resolveTypeExpression(stmt.Type)
		if err == nil && varType == nil {
			return
		}
		if err != nil {
			// Get type name for error message
			typeName := getTypeExpressionName(stmt.Type)
			if _, ok := err.(notATypeError); ok {
				a.addStructuredError(NewGenericError(stmt.Type.Pos(), err.Error()))
				varType = types.VARIANT
			} else {
				a.addError("unknown type '%s' at %s", typeName, stmt.Type.Pos().String())
				return
			}
		}
	}

	// If there's an initializer, check its type
	// Note: Parser already validates that multi-name declarations cannot have initializers
	specialMetaValueInit := false
	if stmt.Value != nil && a.isBareTypeValue(stmt.Value) {
		// A bare *class* name is a valid metaclass value (`var r := TSubClass`
		// infers `class of TSubClass`); only non-class type identifiers
		// (Integer/String/enum/record/…) used as a value are the "(" expected
		// error case handled here, whether or not the variable is typed.
		pos := stmt.Value.End()
		a.addError("Syntax Error: \"(\" expected [line: %d, column: %d]", pos.Line, pos.Column)
		if varType == nil {
			varType = types.VARIANT
		}
		specialMetaValueInit = true
	}

	if stmt.Value != nil && !specialMetaValueInit {
		errorCountBefore := len(a.errors)
		structuredCountBefore := len(a.structuredErrors)
		var initType types.Type
		if types.IsPointerType(varType) {
			initType = a.analyzeAssignmentExpression(stmt.Value, varType, false)
		} else {
			initType = a.analyzeCallableValue(stmt.Value, varType, true)
		}
		if varType == nil && !a.semanticInfo.IsImplicitCall(stmt.Value) {
			if implicitType := a.getImplicitCallType(stmt.Value); implicitType != nil {
				initType = implicitType
			} else if implicitType := implicitCallReturnTypeFromType(initType); implicitType != nil {
				initType = implicitType
			}
		}
		if initType == nil {
			if containsParserRecovery(stmt.Value) {
				return
			}
			if len(a.errors) > errorCountBefore || len(a.structuredErrors) > structuredCountBefore {
				switch stmt.Value.(type) {
				case *ast.ArrayLiteralExpression, *ast.RecordLiteralExpression, *ast.SetLiteral:
				default:
					return
				}
			}
			if len(a.structuredErrors) > structuredCountBefore {
				return
			}
			if stmt.Type == nil {
				a.addError("cannot infer type for variable '%s' from initializer at %s",
					firstName, stmt.Token.Pos.String())
			}
			// Error already reported
			return
		}

		if types.GetUnderlyingType(initType).TypeKind() == "VOID" {
			pos := stmt.Names[0].Pos()
			if stmt.Type == nil {
				pos = identifierLookaheadPos(stmt.Names[0])
			}
			a.reportValuelessAssignment(pos)
			// Keep the declaration available to later statements after rejecting
			// its valueless initializer. Inferred declarations recover as Variant.
			initType = varType
			if initType == nil {
				initType = types.VARIANT
			}
		}

		if varType == nil {
			a.checkInferredType(initType, identifierLookaheadPos(stmt.Names[0]))
			varType = initType
		} else {
			// Check that initializer type is compatible with declared type
			if !a.canAssign(initType, varType) {
				if a.reportPointerAssignmentMismatch(stmt.Value, varType, initType) {
					return
				}
				a.addStructuredError(NewTypeMismatch(
					stmt.Token.Pos,
					firstName, // Variable name
					varType,   // Expected type
					initType,  // Got type
				))
				return
			}
		}
	}

	// If we still don't have a type, that's an error
	if varType == nil {
		if stmt.Type == nil && stmt.Value == nil {
			// `var s;` / `var i, j = ;` never parse: the parser has already
			// reported DWScript's `Colon ":" expected`, and upstream says nothing more.
			return
		}
		// Use first name for error message
		a.addError("variable '%s' must have either a type annotation or an initializer at %s",
			stmt.Names[0].Value, stmt.Token.Pos.String())
		return
	}

	for _, name := range stmt.Names {
		if classType, ok := types.GetUnderlyingType(varType).(*types.ClassType); ok && classType.IsStatic {
			pos := name.Token.Pos
			pos.Column += len(name.Value) + 1
			a.addStructuredError(NewStaticClassNoInstancesError(pos, classType.Name))
		}
		// CreateDataSymbol checks each name after the initializer, then
		// registers it even after a collision so later lookups can recover.
		a.checkVariableName(name)
		a.symbols.Define(name.Value, varType, name.Token.Pos)
		// CreateNamedVarDeclExpr records the initializer as a reference,
		// so an initialized delegate is used even before its first call.
		if stmt.Value != nil && types.IsPointerType(varType) {
			if _, lambda := stmt.Value.(*ast.LambdaExpression); a.dwscriptCompatibility && lambda && stmt.Type == nil {
				if sym, ok := a.symbols.findLocal(name.Value); ok {
					sym.localLambda = true
				}
			}
			a.recordSymbolUsage(name.Value, name.Token.Pos)
		}
	}
}

// checkInferredType keeps the nil type for recovery so later references
// resolve without an additional unknown-name diagnostic.
func (a *Analyzer) checkInferredType(typ types.Type, pos lexer.Position) {
	if _, isNil := types.GetUnderlyingType(typ).(*types.NilType); isNil {
		diagnostic := NewGenericError(pos, "Type could not be inferenced")
		diagnostic.AfterChildren = true
		a.addStructuredError(diagnostic)
	}
}

func (a *Analyzer) checkInferredFieldType(field *ast.FieldDecl, typ types.Type) {
	pos := field.InitCheckPos
	if !pos.IsValid() {
		pos = field.InitValue.End()
	}
	a.checkInferredType(typ, pos)
}

// checkConstantType follows ReadConstSymbol for typed constants and
// property defaults. Folded scalar expressions have no position upstream,
// so their conversion error belongs to the preceding "=" or "default".
func (a *Analyzer) checkConstantType(expr ast.Expression, separator lexer.Position, expected, actual types.Type) bool {
	if a.canAssign(actual, expected) {
		return true
	}
	pos := expr.Pos()
	if separator.IsValid() && a.isConstantScalar(expr) {
		pos = separator
	}
	a.addStructuredError(NewIncompatibleTypesPairError(pos,
		semanticTypeNameForDiagnostic(expected), semanticTypeNameForDiagnostic(actual)))
	return false
}

// analyzeConstDecl analyzes a const declaration statement
func (a *Analyzer) analyzeConstDecl(stmt *ast.ConstDecl) {
	// An interrupted initializer retained by the parser is only a syntax
	// carrier. It must not take part in declaration checks or registration.
	if stmt.Value == nil && stmt.ValueStartPos.IsValid() {
		if stmt.Type != nil {
			declared, err := a.resolveTypeExpression(stmt.Type)
			if err != nil {
				return
			}
			if _, record := types.GetUnderlyingType(declared).(*types.RecordType); record && !stmt.ValueStartsWithParen {
				a.addPunctuationStop(stmt.ValueStartPos, `"(" expected`)
			}
		}
		return
	}
	// Check if constant is already declared in current scope
	if a.symbols.IsDeclaredInCurrentScope(stmt.Name.Value) {
		a.addError("%s", errors.FormatNameAlreadyExists(stmt.Name.Value, stmt.Token.Pos.Line, stmt.Token.Pos.Column))
		return
	}
	if stmt.Value == nil {
		a.addError("constant '%s' must have a value at %s", stmt.Name.Value, stmt.Token.Pos.String())
		return
	}

	// Determine the type of the constant
	var constType types.Type
	var err error

	if stmt.Type != nil {
		// Explicit type annotation
		constType, err = a.resolveTypeExpression(stmt.Type)
		if err != nil {
			typeDesc := getTypeExpressionName(stmt.Type)
			a.addError("unknown type '%s' at %s", typeDesc, stmt.Token.Pos.String())
			return
		}
		if types.IsPointerType(constType) {
			a.addCompilerStop(NewGenericError(stmt.Type.Pos(), `Invalid const type "`+semanticTypeNameForDiagnostic(constType)+`"`))
		}
	}
	if stmt.ValueStartPos.IsValid() && !stmt.ValueStartsWithParen {
		if _, record := types.GetUnderlyingType(constType).(*types.RecordType); record {
			a.addPunctuationStop(stmt.ValueStartPos, `"(" expected`)
			return
		}
	}
	if lit, ok := stmt.Value.(*ast.RecordLiteralExpression); ok && !stmt.IsResourceString {
		if record, ok := types.GetUnderlyingType(constType).(*types.RecordType); ok && lit.TypeName == nil {
			value := a.analyzeRecordConstant(lit, record)
			if !lit.Truncated {
				a.defineConstant(stmt, constType, value)
			}
			return
		}
		if lit.Truncated {
			return
		}
	}
	// Analyze the value expression
	var valueType = a.analyzeExpressionWithExpectedType(stmt.Value, constType)
	if valueType == nil {
		// Error already reported
		return
	}

	// ReadResourceStringDecl checks the value after reading the whole expression.
	checkPos := stmt.Value.Pos()
	if stmt.IsResourceString && stmt.ResourceStringCheckPos.IsValid() {
		checkPos = stmt.ResourceStringCheckPos
	}
	if stmt.IsResourceString && !valueType.Equals(types.STRING) {
		a.addError("String expected at %s", checkPos.String())
		return
	}

	if constType == nil {
		// Type inference: use value's type
		constType = valueType
		if isEmptyBracketLiteral(stmt.Value) {
			// A constant constructor has a fixed cardinality, including zero.
			constType = types.NewStaticArrayType(types.VARIANT, 0, -1)
			a.semanticInfo.SetResolvedType(stmt.Value, constType)
		}
	} else if !a.checkConstantType(stmt.Value, stmt.ValueSeparatorPos, constType, valueType) {
		return
	}

	// ReadConstSymbol converts a nonempty static constructor to a dynamic
	// array at runtime. Only the empty constructor is directly compatible.
	// Keep the declared symbol for subsequent constants during recovery.
	if stmt.Type != nil && isDynamicArrayType(constType) && isBracketLiteral(stmt.Value) && !isEmptyBracketLiteral(stmt.Value) {
		a.addError("Constant expression expected at %s", checkPos.String())
		a.defineConstant(stmt, constType, nil)
		return
	}

	constValue, err := a.evaluateConstant(stmt.Value)
	if err != nil {
		// GetConstByRefParamExpr has no source position, so ReadConstSymbol
		// keeps the '=' position for an open array parameter.
		if id, ok := stmt.Value.(*ast.Identifier); ok && stmt.ValueSeparatorPos.IsValid() {
			if sym, ok := a.symbols.Resolve(id.Value); ok && sym.openArrayParameter {
				checkPos = stmt.ValueSeparatorPos
			}
		}
		a.addError("Constant expression expected at %s", checkPos.String())
		return
	}

	a.defineConstant(stmt, constType, constValue)
}

func (a *Analyzer) defineConstant(stmt *ast.ConstDecl, constType types.Type, constValue any) {
	var shape ast.Expression
	switch constValue.(type) {
	case []any, map[string]any:
		shape = a.defaultShape(stmt.Value)
	}
	constant := a.symbols.DefineConst(stmt.Name.Value, constType, constValue, stmt.Name.Token.Pos)
	constant.constantShape = shape
	constant.isResourceString = stmt.IsResourceString
	if stmt.IsDeprecated {
		a.symbols.MarkDeprecated(stmt.Name.Value, stmt.DeprecatedMessage)
	}
}

func (a *Analyzer) isConstantScalar(expr ast.Expression) bool {
	switch e := expr.(type) {
	case *ast.IntegerLiteral, *ast.FloatLiteral, *ast.StringLiteral, *ast.BooleanLiteral, *ast.CharLiteral, *ast.NilLiteral:
		return true
	case *ast.Identifier:
		sym, ok := a.symbols.Resolve(e.Value)
		return ok && sym.IsConst
	case *ast.GroupedExpression:
		return a.isConstantScalar(e.Expression)
	case *ast.UnaryExpression:
		// Upstream folds constant operator trees into a position-less TConstExpr.
		return a.isConstantScalar(e.Right)
	case *ast.BinaryExpression:
		return a.isConstantScalar(e.Left) && a.isConstantScalar(e.Right)
	case *ast.CallExpression:
		if id, ok := e.Function.(*ast.Identifier); ok {
			_, folded := a.semanticInfo.FoldedInteger(id)
			return folded
		}
		return false
	default:
		return false
	}
}

func isCompoundAssignment(stmt *ast.AssignmentStatement) bool {
	return stmt.Operator != lexer.ASSIGN && stmt.Operator != lexer.TokenType(0)
}

// checkPropertyAssignmentOperator returns whether the write still needs a read.
// ReadPropertyWriteExpr reports a combined operator and recovers as a plain
// write, so a write-only property needs no getter in compatibility mode.
func (a *Analyzer) checkPropertyAssignmentOperator(stmt *ast.AssignmentStatement) bool {
	if !isCompoundAssignment(stmt) {
		return false
	}
	if a.dwscriptCompatibility {
		a.addStructuredError(NewGenericError(stmt.Token.Pos, "Cannot use combined assignment on property"))
		return false
	}
	return true
}

// checkVariableAssignment checks both bare and unit-qualified storage with
// the declared slot type. The RHS still belongs to the caller's lexical scope.
func (a *Analyzer) checkVariableAssignment(stmt *ast.AssignmentStatement, target types.Type, compound bool) {
	if a.rejectBareTypeValue(stmt, compound) {
		return
	}
	value := a.variableAssignmentValue(stmt, target, compound)
	if value == nil || a.reportAssignmentValueRecovery(stmt, target, value) {
		return
	}
	if compound {
		valid, usesOperator := a.isCompoundOperatorValid(stmt, target, value)
		// Class operators and array append use their own operand signature.
		if !valid || usesOperator {
			return
		}
	}
	if !a.canAssign(value, target) && !a.reportPointerAssignmentMismatch(stmt.Value, target, value) {
		pos := a.arrayAssignmentMismatchPos(stmt.Value, stmt.Token.Pos, target, value)
		a.reportAssignmentTypeMismatch(pos, stmt.Token.Pos, value, target)
	}
}

func (a *Analyzer) variableAssignmentValue(stmt *ast.AssignmentStatement, target types.Type, compound bool) types.Type {
	if !compound {
		return a.analyzeAssignmentValue(stmt, target)
	}
	// Empty arrays need context. A bracket literal appended to a dynamic
	// array takes its element type from the destination rather than a set.
	if array, ok := stmt.Value.(*ast.ArrayLiteralExpression); ok && len(array.Elements) == 0 {
		return a.analyzeAssignmentValue(stmt, types.ARRAY_OF_CONST)
	}
	if isBracketLiteral(stmt.Value) && isDynamicArrayType(target) {
		return a.analyzeAssignmentValue(stmt, target)
	}
	// Otherwise the operator signature determines the accepted operand type.
	return a.analyzeCompoundAssignmentExpression(stmt.Value, target)
}

// analyzeAssignment analyzes an assignment statement
func (a *Analyzer) analyzeAssignment(stmt *ast.AssignmentStatement) {
	a.checkSelfAssignment(stmt)

	// Determine if this is a compound assignment
	isCompound := isCompoundAssignment(stmt)

	// Handle different target types
	switch target := stmt.Target.(type) {
	case *ast.Identifier:
		// Simple variable assignment: x := value or x += value

		// Special case: In DWScript, you can assign to the function name to set the return value
		// Check if we're inside a function and the target matches the function name
		if a.currentFunction != nil && ident.Equal(target.Value, a.currentFunction.Name.Value) {
			// Assigning to function name - treat it as assigning to Result
			if a.currentFunction.ReturnType == nil {
				a.addError("cannot assign to procedure name '%s' (procedures have no return value) at %s",
					target.Value, stmt.Token.Pos.String())
				return
			}
			a.recordSymbolUsage("Result", target.Token.Pos)

			// Get the return type
			returnType, err := a.resolveType(getTypeExpressionName(a.currentFunction.ReturnType))
			if err != nil || returnType == nil {
				a.addError("cannot resolve return type '%s' at %s",
					getTypeExpressionName(a.currentFunction.ReturnType), stmt.Token.Pos.String())
				return
			}

			// Analyze the value being assigned
			valueType := a.analyzeAssignmentValue(stmt, returnType)
			if valueType == nil {
				return
			}

			usesClassOperator := false
			if isCompound {
				proceed, classOp := a.isCompoundOperatorValid(stmt, returnType, valueType)
				if !proceed {
					return
				}
				usesClassOperator = classOp
			}

			// Class operators and array append use their operand signature.
			if !usesClassOperator && !a.canAssign(valueType, returnType) {
				pos := a.assignmentTargetMismatchPos(stmt.Value, stmt.Token.Pos, stmt.Token.Pos, returnType, valueType)
				a.reportAssignmentTypeMismatch(pos, stmt.Token.Pos, valueType, returnType)
			}
			return
		}

		sym, ok := a.symbols.Resolve(target.Value)
		if ok && sym.storageUnit != "" {
			a.semanticInfo.SetUnitStorage(target, sym.storageUnit)
		}

		if !ok && a.currentClass != nil {
			// Check if it's a field of the current class (case-insensitive)
			if fieldType, exists := a.currentClass.GetField(target.Value); exists {
				if a.inClassMethod {
					a.addStructuredError(NewObjectReferenceNeededError(target.Token.Pos))
					return
				}
				fieldOwner := a.getFieldOwner(a.currentClass, target.Value)
				if fieldOwner != nil {
					if !a.checkClassFieldReference(fieldOwner, target) {
						return
					}
					if a.rejectReadOnlyFieldWrite(fieldOwner, target.Value, stmt) {
						return
					}
				}

				valueType := a.analyzeAssignmentValue(stmt, fieldType)
				if valueType == nil {
					return
				}
				if isCompound {
					valid, _ := a.isCompoundOperatorValid(stmt, fieldType, valueType)
					if !valid {
						return
					}
				}
				if !a.canAssign(valueType, fieldType) {
					pos := a.arrayAssignmentMismatchPos(stmt.Value, stmt.Token.Pos, fieldType, valueType)
					a.reportAssignmentTypeMismatch(pos, stmt.Token.Pos, valueType, fieldType)
				}
				return
			}

			if propInfo := a.visibleClassProperty(a.currentClass, target.Value); propInfo != nil {
				if propInfo.IsIndexed && a.analyzePropertyTarget(stmt) {
					return
				}
				a.checkPropertyVisibility(a.currentClass, propInfo, target)
				if a.inClassMethod && !propInfo.ClassWriter {
					a.reportImplicitPropertyReceiverError(target)
					return
				}
				isCompound = a.checkPropertyAssignmentOperator(stmt)
				if isCompound && propInfo.ReadKind == types.PropAccessNone {
					a.addStructuredError(NewWriteOnlyPropertyError(target.Token.Pos, target.Value))
					return
				}
				// Check if property is writable
				if propInfo.WriteKind == types.PropAccessNone {
					a.reportReadOnlyWrite(target.Token.Pos, target.Value)
					return
				}
				valueType := a.analyzeAssignmentValue(stmt, propInfo.Type)
				if valueType == nil {
					return
				}
				if isCompound {
					valid, _ := a.isCompoundOperatorValid(stmt, propInfo.Type, valueType)
					if !valid {
						return
					}
				}
				if !a.canAssign(valueType, propInfo.Type) {
					a.reportPropertyAssignmentMismatch(stmt.Value, propInfo, valueType, target.Token.Pos, stmt.Token.Pos)
				}
				a.bindScalarProperty(target, a.currentClass, propInfo, stmt)
				return
			}
		}

		if !ok {
			if !a.specialFunctionHasShadow(target.Value) && a.stopBareSpecialFunction(target) {
				return
			}
			// ReadName stops on the unknown target before reading the assignment.
			a.addCompilerStop(NewUnknownNameError(target.Pos(), target.Value))
		}

		a.addIdentifierCaseHint(target, sym.Name)
		if sym.recordProperty != nil {
			isCompound = a.checkPropertyAssignmentOperator(stmt)
		}
		if prop := sym.recordProperty; prop != nil && !isCompound {
			if prop.WriteKind == types.PropAccessNone {
				a.reportReadOnlyWrite(target.Pos(), target.Value)
				return
			}
			a.semanticInfo.SetImplicitRecordWriter(target, prop)
		}
		a.recordResolvedSymbolFieldUsage(sym)
		if a.rejectReadOnlyFieldWrite(sym.ClassFieldOwner, target.Value, stmt) {
			return
		}

		if sym.IsLoopVariable {
			a.warnForLoopVariableAssignment(target.Token.Pos)
		}

		if ident.Equal(target.Value, "Result") {
			a.recordSymbolUsage("Result", target.Token.Pos)
		}

		// Record the target's declared type on the identifier node so runtime
		// behaviour that depends on the declared (not current) type — e.g.
		// auto-boxing a scalar into a JSONVariant — can consult it.
		if sym.Type != nil {
			a.semanticInfo.SetType(target, &ast.TypeAnnotation{Token: target.Token, Name: sym.Type.String()})
		}

		// A procedure declaration has no writable storage. Read the RHS
		// independently after the diagnostic, as ReadInstruction does.
		if routine, ok := sym.Type.(*types.FunctionType); ok && routine.IsProcedure() {
			a.addStructuredError(NewGenericError(stmt.Token.Pos, "Cannot assign a value to the left-side argument"))
			a.analyzeExpression(stmt.Value)
			return
		}

		// Resource strings and lazy parameters are expressions. ReadInstruction
		// reports their name and reads the RHS independently. Ordinary read-only
		// data uses the assignment token.
		if sym.isResourceString || sym.lazyParameter {
			a.addStructuredError(NewGenericError(target.Pos(), "Cannot assign a value to the left-side argument"))
			a.analyzeExpression(stmt.Value)
			return
		}
		if sym.ReadOnly {
			a.addError("Cannot assign a value to the left-side argument at %s", stmt.Token.Pos.String())
			return
		}

		a.checkVariableAssignment(stmt, sym.Type, isCompound)

	case *ast.MemberAccessExpression:
		// A unit name is a namespace, so resolve it before reading an object.
		if name, unit := a.unitReceiver(target.Object); unit != nil {
			sym := a.resolveUnitMember(name, unit, target.Member)
			if !isWritableUnitMember(sym) {
				a.addStructuredError(NewGenericError(stmt.Token.Pos, "Cannot assign a value to the left-side argument"))
				return
			}
			a.addIdentifierCaseHint(target.Member, sym.Name)
			a.semanticInfo.SetResolvedType(target, sym.Type)
			a.semanticInfo.SetType(target.Member, &ast.TypeAnnotation{Token: target.Member.Token, Name: sym.Type.String()})
			a.checkVariableAssignment(stmt, sym.Type, isCompound)
			return
		}

		// Check if this is an assignment to a class constant (which is not allowed)
		objectType := a.analyzeExpression(target.Object)
		if objectType != nil {
			// Bare callable receivers have the same member-write rules as an
			// explicit call. Resolve their result type before inspecting properties,
			// so a plain assignment does not fall back to validating a property read.
			objectType = a.applyImplicitCallType(target.Object, objectType)
			if implicitType := implicitValueContextType(objectType); implicitType != nil {
				objectType = implicitType
			}
			memberName := ident.Normalize(target.Member.Value)
			objectTypeResolved := types.GetUnderlyingType(objectType)
			// ReadConnectorSym only consumes := as a connector write. A
			// compound operator sees a read expression without writable storage.
			if isCompound && types.IsJSONVariant(objectTypeResolved) {
				a.addStructuredError(NewGenericError(stmt.Token.Pos, "Cannot assign a value to the left-side argument"))
				a.analyzeExpression(stmt.Value)
				return
			}
			isMetaclass := false

			// Handle metaclass type
			if metaclassType, ok := objectTypeResolved.(*types.ClassOfType); ok {
				isMetaclass = true
				objectTypeResolved = metaclassType.ClassType
			}

			if record, meta := recordReceiverType(objectTypeResolved); record != nil {
				if prop := record.GetProperty(memberName); prop != nil && (!meta || recordPropertyIsStatic(record, prop)) {
					isCompound = a.checkPropertyAssignmentOperator(stmt)
				} else if (!meta && record.HasMethod(memberName)) || record.HasClassMethod(memberName) {
					// A parameterless method may be read like a field, but its
					// result does not provide storage for an assignment.
					a.addStructuredError(NewGenericError(stmt.Token.Pos, "Cannot assign a value to the left-side argument"))
					a.analyzeExpression(stmt.Value)
					return
				}
			}
			if iface, ok := objectTypeResolved.(*types.InterfaceType); ok {
				if prop := iface.GetProperty(memberName); prop != nil {
					isCompound = a.checkPropertyAssignmentOperator(stmt)
					if !a.checkInterfacePropertyAccess(prop, target.Member, true, isCompound) {
						return
					}
					valueType := a.analyzeAssignmentValue(stmt, prop.Type)
					if valueType != nil {
						usesClassOperator := false
						if isCompound {
							valid, classOp := a.isCompoundOperatorValid(stmt, prop.Type, valueType)
							if !valid {
								return
							}
							usesClassOperator = classOp
						}
						if !usesClassOperator && !a.canAssign(valueType, prop.Type) {
							a.addStructuredError(NewPropertyValueTypeMismatchError(target.Pos(), prop.Type.String(), valueType.String()))
						}
					}
					return
				}
			}
			// Check if it's a class constant
			if classType, ok := objectTypeResolved.(*types.ClassType); ok {
				if constType := a.findClassConstantWithVisibility(classType, memberName); constType != nil {
					a.addError("Cannot assign a value to the left-side argument at %s", stmt.Token.Pos.String())
					return
				}
				if propInfo, helper := a.classPropertyMember(objectType, memberName); propInfo != nil {
					if helper != nil || propInfo.IsIndexed {
						a.resolvePropertyWrite(propertyRequest{
							root: target, read: target, class: classType, prop: propInfo, helper: helper,
							metaclass: isMetaclass, mode: ast.PropertyReadExplicit, afterName: target.Member.NextTokenPos,
						}, stmt)
						return
					}
					a.checkPropertyVisibility(classType, propInfo, target.Member)
					a.addIdentifierCaseHint(target.Member, propInfo.Name)
					a.warnDeprecatedPropertyUsage(propInfo, target.Member.Token.Pos)
					isCompound = a.checkPropertyAssignmentOperator(stmt)
					if isCompound && propInfo.ReadKind == types.PropAccessNone {
						a.addStructuredError(NewWriteOnlyPropertyError(target.Member.Token.Pos, target.Member.Value))
						return
					}
					if propInfo.WriteKind == types.PropAccessNone {
						a.reportReadOnlyWrite(target.Member.Token.Pos, target.Member.Value)
						return
					}
					sharedField := propInfo.ClassWriter && propInfo.WriteKind == types.PropAccessField
					if isMetaclass && !propInfo.IsClassProperty && !sharedField {
						switch propInfo.WriteKind {
						case types.PropAccessField:
							// ReadProperty has consumed the assignment operator at this check.
							a.addStructuredError(NewObjectReferenceNeededError(stmt.Token.Pos))
							return
						case types.PropAccessExpression, types.PropAccessBuiltin:
							a.addStructuredError(NewObjectReferenceNeededError(target.Member.Token.Pos))
							return
						case types.PropAccessMethod:
							if propInfo.ClassWriter {
								if a.rejectBareTypeValue(stmt, isCompound) {
									return
								}
								valueType := a.analyzeAssignmentValue(stmt, propInfo.Type)
								if valueType == nil {
									return
								}
								if !a.canAssign(valueType, propInfo.Type) {
									a.addStructuredError(NewPropertyValueTypeMismatchError(target.Member.Token.Pos, propInfo.Type.String(), valueType.String()))
								}
								return
							}
							if propInfo.WriteSpec != "" {
								a.addStructuredError(NewPropertyWriteShouldBeStaticMethodError(target.Member.Token.Pos))
								a.addStructuredError(NewClassMethodOrConstructorExpectedError(target.Member.Token.Pos))
								return
							}
							a.addStructuredError(NewClassMethodOrConstructorExpectedError(target.Member.Token.Pos))
							return
						default:
							a.addStructuredError(NewObjectReferenceNeededError(target.Member.Token.Pos))
							return
						}
					}

					if a.rejectBareTypeValue(stmt, isCompound) {
						return
					}
					valueType := a.analyzeAssignmentValue(stmt, propInfo.Type)
					if valueType == nil {
						return
					}

					usesClassOperator := false
					if isCompound {
						valid, classOp := a.isCompoundOperatorValid(stmt, propInfo.Type, valueType)
						if !valid {
							return
						}
						usesClassOperator = classOp
					}

					if !usesClassOperator && !a.canAssign(valueType, propInfo.Type) {
						a.reportPropertyAssignmentMismatch(stmt.Value, propInfo, valueType, target.Member.Token.Pos, stmt.Token.Pos)
					}
					a.bindScalarProperty(target, classType, propInfo, stmt)
					return
				}
			}
		}

		// Analyze the target to ensure it's valid
		targetType := a.analyzeExpression(target)
		if targetType == nil {
			return
		}
		if class, ok := types.GetUnderlyingType(objectType).(*types.ClassType); ok {
			if a.rejectReadOnlyFieldWrite(a.getFieldOwner(class, target.Member.Value), target.Member.Value, stmt) {
				return
			}
		}

		if a.rejectBareTypeValue(stmt, isCompound) {
			return
		}
		valueType := a.analyzeAssignmentValue(stmt, targetType)
		if valueType == nil {
			return
		}

		// For compound assignments, validate operator compatibility
		usesClassOperator := false
		if isCompound {
			valid, classOp := a.isCompoundOperatorValid(stmt, targetType, valueType)
			if !valid {
				return
			}
			usesClassOperator = classOp
		}

		// Check type compatibility (skip for class operators - they're method calls)
		if !usesClassOperator && !a.canAssign(valueType, targetType) {
			pos := a.assignmentTargetMismatchPos(stmt.Value, stmt.Token.Pos, stmt.Value.Pos(), targetType, valueType)
			a.reportAssignmentTypeMismatch(pos, stmt.Token.Pos, valueType, targetType)
		}

	case *ast.IndexExpression:
		if a.analyzePropertyTarget(stmt) {
			return
		}
		previousTarget := a.indexedAssignmentTarget
		a.indexedAssignmentTarget = target
		defer func() { a.indexedAssignmentTarget = previousTarget }()
		if targetType, handled := a.analyzeInterfaceIndexedProperty(target, true, isCompound, stmt); handled {
			if targetType == nil {
				return
			}
			valueType := a.analyzeAssignmentValue(stmt, targetType)
			if valueType != nil {
				usesClassOperator := false
				if isCompound {
					valid, classOp := a.isCompoundOperatorValid(stmt, targetType, valueType)
					if !valid {
						return
					}
					usesClassOperator = classOp
				}
				if !usesClassOperator && !a.canAssign(valueType, targetType) {
					a.addStructuredError(NewPropertyValueTypeMismatchError(target.Pos(), targetType.String(), valueType.String()))
				}
			}
			return
		}
		if binding := a.recordIndexBinding(target); binding != nil {
			a.analyzeRecordIndex(target, binding, stmt)
			return
		}
		if r, ok := a.classIndexRequest(target); ok {
			if r.class != nil {
				a.resolvePropertyWrite(r, stmt)
			}
			return
		}
		// Array index assignment: arr[i] := value or arr[i] += value
		// Analyze the target to ensure it's valid. An indexed property is the one
		// base that must not be analyzed on its own: `TC.Prop` without its index
		// arguments is not a readable expression, and analyzing it would reject the
		// whole assignment for needing an object reference.
		var baseType types.Type
		if propInfo := a.indexedPropertyOfMemberAccess(target.Left); propInfo != nil {
			if !a.checkIndexedPropertyWriteTarget(target.Left, propInfo) {
				return
			}
			// A plain assignment only writes, so the target's read accessor is
			// irrelevant: mark it so the read-side metaclass gate below is skipped.
			// A compound assignment does read, and keeps the gate.
			if !isCompound {
				prevWriteTarget := a.indexedWriteTargetMember
				a.indexedWriteTargetMember = target.Left
				defer func() { a.indexedWriteTargetMember = prevWriteTarget }()
			}
		}
		targetType := a.analyzeExpression(target)
		if targetType == nil {
			return
		}
		if isCompound && a.dwscriptCompatibility && a.semanticInfo.IsResolvedIndexedProperty(target) {
			isCompound = a.checkPropertyAssignmentOperator(stmt)
		}
		if a.indexedPropertyOfMemberAccess(target.Left) == nil {
			// The target walk already analyzed its base. Reuse that result so
			// nested indices cannot emit the same diagnostics twice.
			baseType = a.semanticInfo.GetResolvedType(target.Left)
			if isArrayOfConstType(baseType) {
				a.addError("Cannot assign a value to the left-side argument at %s", stmt.Token.Pos.String())
				return
			}
			if a.isReadOnlyArrayIndexTarget(target, baseType) {
				a.addError("Cannot assign a value to the left-side argument at %s", stmt.Token.Pos.String())
			}
		}
		if arrayType, ok := types.GetUnderlyingType(baseType).(*types.ArrayType); ok && arrayType.IsStatic() {
			if idx, ok := a.constantArrayIndex(target.Index); ok {
				low := int64(*arrayType.LowBound)
				high := int64(*arrayType.HighBound)
				switch {
				case idx < low:
					a.addStructuredError(NewArrayBoundsError(previousColumn(target.End()), "Lower bound exceeded! Index "+fmt.Sprint(idx)))
					return
				case idx > high:
					a.addStructuredError(NewArrayBoundsError(previousColumn(target.End()), "Upper bound exceeded! Index "+fmt.Sprint(idx)))
					return
				}
			}
		}

		if a.rejectBareTypeValue(stmt, isCompound) {
			return
		}
		valueType := a.analyzeAssignmentValue(stmt, targetType)
		if valueType == nil {
			return
		}

		if !isCompound && types.GetUnderlyingType(baseType) == types.STRING {
			if text, ok := a.constantStringValue(stmt.Value); ok {
				// DWScript string indexing addresses a single UTF-16 code unit.
				size := 0
				for _, r := range text {
					size += utf16.RuneLen(r)
				}
				if size != 1 {
					a.addStructuredError(NewGenericError(target.Token.Pos, fmt.Sprintf("Input data of invalid size: %d instead of 1", size)))
				}
			}
			if !a.isWritableVarArgument(target.Left, baseType) {
				a.addStructuredError(NewGenericError(target.Token.Pos, "Cannot assign a value to the left-side argument"))
			}
		}

		// For compound assignments, validate operator compatibility
		usesClassOperator := false
		if isCompound {
			valid, classOp := a.isCompoundOperatorValid(stmt, targetType, valueType)
			if !valid {
				return
			}
			usesClassOperator = classOp
		}

		// Check type compatibility (skip for class operators - they're method calls)
		if !usesClassOperator && !a.canAssign(valueType, targetType) {
			// Indexed slots keep constructor mismatches at ":=" (array_item_mismatch1).
			pos := allocationMismatchPos(stmt.Value, stmt.Token.Pos)
			a.reportAssignmentTypeMismatch(pos, stmt.Token.Pos, valueType, targetType)
		}

	case *ast.MethodCallExpression, *ast.CallExpression, *ast.InheritedExpression:
		if !a.analyzePropertyTarget(stmt) {
			a.addStructuredError(NewGenericError(stmt.Token.Pos, "invalid assignment target"))
		}
	case *ast.SelfExpression:
		a.addStructuredError(NewGenericError(stmt.Token.Pos, "Cannot assign a value to the left-side argument"))
	default:
		a.addError("invalid assignment target at %s", stmt.Token.Pos.String())
	}
}

// isBracketLiteral reports whether the expression is a bracket literal
// ([...]) parsed as either a set or an array literal.
func isBracketLiteral(expr ast.Expression) bool {
	switch expr.(type) {
	case *ast.ArrayLiteralExpression, *ast.SetLiteral:
		return true
	}
	return false
}

// isDynamicArrayType reports whether the type is (an alias of) a dynamic array.
func isDynamicArrayType(t types.Type) bool {
	arrType, ok := types.GetUnderlyingType(t).(*types.ArrayType)
	return ok && arrType.IsDynamic()
}

// isCompoundOperatorValid validates both operands. Its first result permits
// continued assignment checking, including recovery after an unsupported built-in
// pair; its second result skips that check for class operators and array append.
func (a *Analyzer) isCompoundOperatorValid(stmt *ast.AssignmentStatement, targetType, valueType types.Type) (bool, bool) {
	op, pos := stmt.Operator, stmt.Token.Pos
	opSymbol := compoundOperatorToSymbol(op)
	if opSymbol == "" {
		a.addError("unsupported compound operator %v at %s", op, pos.String())
		return false, false
	}

	if sig, ok := a.resolveBinaryOperator(opSymbol, targetType, valueType); ok {
		// Some writable targets (notably bare identifiers) are checked as
		// slots without analyzing a read expression. Keep their static
		// receiver type for operator lookup, even on a derived instance.
		if _, class := types.GetUnderlyingType(targetType).(*types.ClassType); class {
			a.semanticInfo.SetResolvedType(stmt.Target, targetType)
		}
		a.bindOperatorUse(stmt, sig)
		return true, true
	}
	if types.GetUnderlyingType(targetType) == types.BigInteger && op != lexer.DIVIDE_ASSIGN {
		if rhs := types.GetUnderlyingType(valueType); rhs == types.INTEGER || rhs == types.BigInteger {
			// A mixed compound operation returns BigInteger without requiring
			// a general implicit conversion on assignment.
			return true, true
		}
	}
	if builtinCompoundOperandsCompatible(op, targetType, valueType) {
		return true, false
	}

	// Preserve dynamic array += append and its element compatibility checks.
	if op == lexer.PLUS_ASSIGN {
		if arrType, ok := types.GetUnderlyingType(targetType).(*types.ArrayType); ok && arrType.IsDynamic() {
			valid := a.checkArrayAppend(arrType, valueType, pos)
			return valid, valid
		}
	}

	// Missing class operators stop upstream. Other unsupported pairs fall back
	// to ordinary assignment, which may report a second RHS type mismatch.
	err := NewIncompatibleOperandsError(pos)
	_, classTarget := types.GetUnderlyingType(targetType).(*types.ClassType)
	if classTarget {
		a.addCompilerStop(err)
	}
	a.addStructuredError(err)
	return !classTarget, false
}

// builtinCompoundOperandsCompatible mirrors the registered upstream operand
// pairs. Registered built-ins still require RHS-to-target assignment conversion.
func builtinCompoundOperandsCompatible(op lexer.TokenType, left, right types.Type) bool {
	left = types.GetUnderlyingType(left)
	right = types.GetUnderlyingType(right)
	if left == nil || right == nil {
		return false
	}
	leftNumeric := types.IsNumericType(left) || left.Equals(types.VARIANT)
	rightNumeric := types.IsNumericType(right) || right.Equals(types.VARIANT)
	if leftNumeric && rightNumeric {
		return true
	}
	return op == lexer.PLUS_ASSIGN &&
		((left.Equals(types.STRING) && (right.Equals(types.STRING) || right.Equals(types.VARIANT))) ||
			(left.Equals(types.VARIANT) && right.Equals(types.STRING)))
}

// A read-only write leaves its value unread. The surrounding statement
// list, including synthetic lists without a BEGIN token, owns that value.
func (a *Analyzer) withStatementClosers(closers string, analyze func()) {
	previous := a.statementClosers
	defer func() { a.statementClosers = previous }()
	a.statementClosers = closers
	analyze()
}

// analyzeBlock analyzes a block statement
func (a *Analyzer) analyzeBlock(stmt *ast.BlockStatement) {
	a.analyzeBlockWithReachability(stmt, false)
}

// analyzeRootBlock analyzes an outer routine body, whose unreachable-code
// warnings use the first token's start, like those of the program root.
func (a *Analyzer) analyzeRootBlock(stmt *ast.BlockStatement) {
	a.analyzeBlockWithReachability(stmt, true)
}

func (a *Analyzer) analyzeBlockWithReachability(stmt *ast.BlockStatement, root bool) {
	// A synthetic declaration group shares its surrounding statement list.
	if root || stmt.Token.Type == lexer.BEGIN {
		previous := a.statementClosers
		defer func() { a.statementClosers = previous }()
		a.statementClosers = `"end"`
		if root {
			a.statementClosers = `"ensure" or "end"`
		}
	}
	// Check if this block is a declaration section (types/const/var).
	// Declaration sections should not create a new scope - their symbols
	// must stay visible to subsequent statements in the enclosing scope.
	shareEnclosingScope := stmt.SharesEnclosingScope ||
		a.isTypeDeclarationBlock(stmt) || a.isConstOrVarDeclBlock(stmt)

	// Create a new scope for the block (unless it's a type declaration block)
	var oldSymbols *SymbolTable
	if !shareEnclosingScope {
		oldSymbols = a.symbols
		a.symbols = NewEnclosedSymbolTable(oldSymbols)
		defer func() { a.symbols = oldSymbols }()
		if !stmt.Truncated {
			// A block cut short by a compiler stop was never left upstream, so
			// its unused-variable hints were never made.
			defer a.emitUnusedWarningsOnCompletion()
		}
	}

	// Analyze each statement in the block
	var reach reachabilityState
	for _, s := range stmt.Statements {
		reach.before(a, s, root)
		a.analyzeStatement(s)
		reach.after(s)
	}
}

func (a *Analyzer) analyzeWith(stmt *ast.WithStatement) {
	if stmt == nil {
		return
	}

	oldSymbols := a.symbols
	a.symbols = NewEnclosedSymbolTable(oldSymbols)
	defer func() { a.symbols = oldSymbols }()
	defer a.emitUnusedWarningsOnCompletion()

	for _, decl := range stmt.Declarations {
		a.analyzeVarDecl(decl)
	}
	a.analyzeStatement(stmt.Body)
}

// isTypeDeclarationBlock checks if a block statement contains only type declarations
func (a *Analyzer) isTypeDeclarationBlock(stmt *ast.BlockStatement) bool {
	if len(stmt.Statements) == 0 {
		return false
	}

	for _, s := range stmt.Statements {
		switch s.(type) {
		case *ast.EnumDecl, *ast.ClassDecl, *ast.InterfaceDecl, *ast.RecordDecl,
			*ast.SetDecl, *ast.ArrayDecl, *ast.TypeDeclaration, *ast.HelperDecl:
			// These are type declarations
			continue
		default:
			// Found a non-type declaration, so this is not a type declaration block
			return false
		}
	}

	return true
}

// isConstOrVarDeclBlock checks if a block statement contains only const or var
// declarations (as produced by the parser when a single const/var keyword
// introduces multiple declarations). These blocks should share the enclosing
// scope so that declared symbols remain visible.
func (a *Analyzer) isConstOrVarDeclBlock(stmt *ast.BlockStatement) bool {
	if len(stmt.Statements) == 0 {
		return false
	}

	switch stmt.Token.Type {
	case lexer.CONST, lexer.RESOURCESTRING:
		for _, s := range stmt.Statements {
			if _, ok := s.(*ast.ConstDecl); !ok {
				return false
			}
		}
		return true
	case lexer.VAR:
		for _, s := range stmt.Statements {
			if _, ok := s.(*ast.VarDeclStatement); !ok {
				return false
			}
		}
		return true
	default:
		return false
	}
}

// analyzeIf analyzes an if statement
func (a *Analyzer) analyzeIf(stmt *ast.IfStatement) {
	if stmt == nil {
		return
	}
	// Check condition type
	condType := a.analyzeExpression(stmt.Condition)
	if condType != nil && !isBooleanCompatible(condType) {
		a.addBooleanExpected(stmt.Token.Pos)
	}

	// Check for empty then block (hint)
	_, thenIsEmpty := stmt.Consequence.(*ast.EmptyStatement)
	if thenIsEmpty {
		pos := stmt.Consequence.Pos()
		a.addHintAt(pos, "Empty THEN block [line: %d, column: %d]", pos.Line, pos.Column)
	}

	// Analyze consequence
	a.analyzeStatement(stmt.Consequence)

	// Analyze alternative if present
	if stmt.Alternative != nil {
		// Check for empty else block (hint). One hint per `if`: upstream reports
		// only `Empty THEN block` for `if True then else ;` (if_empty_terms),
		// and reaches `Empty ELSE block` only where the THEN branch has a body
		// of its own (empty_if_block).
		if _, isEmpty := stmt.Alternative.(*ast.EmptyStatement); isEmpty && !thenIsEmpty {
			pos := stmt.Alternative.Pos()
			a.addHintAt(pos, "Empty ELSE block [line: %d, column: %d]", pos.Line, pos.Column)
		}
		a.analyzeStatement(stmt.Alternative)
	}
}

// analyzeWhile analyzes a while statement
func (a *Analyzer) analyzeWhile(stmt *ast.WhileStatement) {
	if stmt == nil {
		return
	}
	// Check condition type
	condType := a.analyzeExpression(stmt.Condition)
	if condType != nil && !isBooleanCompatible(condType) {
		a.addBooleanExpected(stmt.Token.Pos)
	}

	// Enter loop for infinite loop detection
	a.enterLoop(stmt.Token.Pos)

	// Set loop context before analyzing body
	oldInLoop := a.inLoop
	a.inLoop = true
	a.loopDepth++
	defer func() {
		a.inLoop = oldInLoop
		a.loopDepth--
	}()
	defer a.leaveLoopOnCompletion() // Check for infinite loop on exit

	// Check if loop is potentially exitable based on condition
	// If condition is not constant, OR not boolean type, OR evaluates to false → mark as exitable
	// This matches DWScript's logic: while True is infinite, while False is not
	isExitable := false
	if condType == nil || !isBooleanCompatible(condType) {
		// Type error - mark as exitable to avoid cascading warnings
		isExitable = true
	} else if boolLit, ok := stmt.Condition.(*ast.BooleanLiteral); ok {
		// Constant boolean condition
		if !boolLit.Value {
			// while False - will never execute, mark as exitable
			isExitable = true
		}
		// while True - infinite loop unless body has break/exit
	} else {
		// Non-constant condition - can exit when condition becomes false
		isExitable = true
	}

	if isExitable || isTruncatedBlock(stmt.Body) {
		// A body cut short by a compiler stop was never read to its end
		// upstream, so the loop was never judged infinite.
		a.markLoopExitable(LoopExitBreak)
	}

	// A while loop with an empty body draws no hint. `Empty FOR loop` is the FOR
	// loops' own, and upstream emits nothing here: loop_nonbool, loop_infinite
	// and infinite_loop all have an empty while body and none expects a hint.
	a.analyzeStatement(stmt.Body)
}

// analyzeRepeat analyzes a repeat-until statement
func (a *Analyzer) analyzeRepeat(stmt *ast.RepeatStatement) {
	if stmt == nil {
		return
	}
	// ReadRepeat records the position of "until" before reading its condition.
	condPos := stmt.UntilPos
	if !condPos.IsValid() && stmt.Condition != nil {
		condPos = stmt.Condition.Pos()
	}
	a.enterLoop(condPos)

	// Set loop context before analyzing body
	oldInLoop := a.inLoop
	a.inLoop = true
	a.loopDepth++
	defer func() {
		a.inLoop = oldInLoop
		a.loopDepth--
	}()
	defer a.leaveLoopOnCompletion() // Check for infinite loop on exit

	// Analyze body. One cut short by a compiler stop was never read to its end
	// upstream, so the loop was never judged infinite.
	if isTruncatedBlock(stmt.Body) {
		a.markLoopExitable(LoopExitBreak)
	}
	a.withStatementClosers(`"until"`, func() { a.analyzeStatement(stmt.Body) })

	// Check condition type
	condType := a.analyzeExpression(stmt.Condition)
	if condType != nil && !isBooleanCompatible(condType) {
		// Anchored at `until`, which owns the condition, not at `repeat`
		// (repeat2, column 8).
		a.addBooleanExpected(condPos)
	}

	// Check if loop is potentially exitable based on condition
	// If condition is not constant, OR evaluates to true, OR has errors → mark as exitable
	// This matches DWScript's logic: repeat..until False is infinite, repeat..until True exits after first iteration
	isExitable := false
	if condType == nil || !isBooleanCompatible(condType) {
		// Type error - mark as exitable to avoid cascading warnings
		isExitable = true
	} else if boolLit, ok := stmt.Condition.(*ast.BooleanLiteral); ok {
		// Constant boolean condition
		if boolLit.Value {
			// repeat..until True - executes once then exits, mark as exitable
			isExitable = true
		}
		// repeat..until False - infinite loop unless body has break/exit
	} else {
		// Non-constant condition - can exit when condition becomes true
		isExitable = true
	}

	if isExitable {
		a.markLoopExitable(LoopExitBreak)
	}
}

// analyzeCase analyzes a case statement
func (a *Analyzer) analyzeCase(stmt *ast.CaseStatement) {
	if stmt == nil {
		return
	}
	a.checkRedundantCaseElseBegin(stmt)
	// Analyze the case expression
	caseType := a.analyzeExpression(stmt.Expression)
	if caseType == types.VOID || implicitValueContextType(caseType) == types.VOID {
		a.addStructuredError(NewGenericError(stmt.OfPos, "Expression expected"))
		// Still analyze the branches for independent errors.
		caseType = nil
	}

	// Analyze each case branch
	for _, branch := range stmt.Cases {
		for _, value := range branch.Values {
			a.analyzeCaseCondition(caseType, value, lexer.Position{})
		}
		// Analyze the branch statement
		a.analyzeStatement(branch.Statement)
	}

	// Analyze else branch if present
	if stmt.Else != nil {
		a.analyzeStatement(stmt.Else)
	}
}

// A loop entered inside finally is a valid target. A transfer across
// the finally boundary is illegal, even if an enclosing loop exists.
func (a *Analyzer) checkLoopTransfer(stmt ast.Statement, name string) bool {
	if a.inLoop {
		return true
	}
	message := `"` + name + `" outside of loop`
	if a.inFinallyBlock {
		message = `Direct "Break" or "Continue" not allowed in "Finally" block`
	}
	a.addStructuredError(NewGenericError(stmt.Pos(), message))
	return false
}

func (a *Analyzer) analyzeBreakStatement(stmt *ast.BreakStatement) {
	if a.checkLoopTransfer(stmt, "Break") {
		a.markLoopExitable(LoopExitBreak)
	}
}

func (a *Analyzer) analyzeContinueStatement(stmt *ast.ContinueStatement) {
	a.checkLoopTransfer(stmt, "Continue")
}

func (a *Analyzer) analyzeExitStatement(stmt *ast.ExitStatement) {
	// Even an invalid Exit suppresses cascading infinite-loop warnings.
	a.markLoopExitable(LoopExitExit)
	if a.inFinallyBlock {
		a.addStructuredError(NewGenericError(stmt.Pos(), `"Exit" not allowed in "Finally" block`))
		return
	}

	// If we're at the top level (not in a function), only allow exit without a value
	if a.currentFunction == nil {
		if stmt.ReturnValue != nil {
			a.addError("exit with value not allowed at program level at %s", stmt.Token.Pos.String())
		}
		// exit without value is allowed at program level (exits the program)
		return
	}

	// Determine expected return type for the current function/procedure
	var expectedType types.Type = types.VOID
	if a.currentFunction.ReturnType != nil {
		var err error
		expectedType, err = a.resolveType(getTypeExpressionName(a.currentFunction.ReturnType))
		if err != nil {
			a.addError("cannot resolve function return type: %v at %s", err, stmt.Token.Pos.String())
			return
		}
		if expectedType == nil {
			a.addError("function has unknown return type at %s", stmt.Token.Pos.String())
			return
		}
	}

	// If exit has a return value, analyze it
	if stmt.ReturnValue != nil {
		pos := stmt.ArgumentPos
		if pos.Line == 0 {
			pos = stmt.ReturnValue.Pos()
		}
		if expectedType == types.VOID {
			// ReadExit stops before reading an argument in a procedure.
			a.addCompilerStop(NewGenericError(pos, "No result required"))
		}

		// Exit(value) supplies the implicit function result without naming Result.
		a.recordSymbolUsage("Result", stmt.Token.Pos)
		valueType := a.analyzeExpression(stmt.ReturnValue)
		if valueType == types.VOID {
			a.addStructuredError(NewGenericError(pos, "Invalid Exit argument"))
		} else if valueType != nil && !a.canAssign(valueType, expectedType) {
			a.addError("exit value type %s incompatible with function return type %s at %s",
				valueType.String(), expectedType.String(), stmt.Token.Pos.String())
		}
	}
	// Exit without an explicit return value is allowed. Functions rely on the current
	// Result variable (or their default) in that case, matching DWScript semantics.
}

// analyzeUnitDeclaration analyzes a unit declaration
func (a *Analyzer) analyzeUnitDeclaration(unit *ast.UnitDeclaration) {
	a.warnUnitNameFileMismatch(unit)

	prevInUnit := a.inUnitDecl
	a.inUnitDecl = true
	defer func() { a.inUnitDecl = prevInUnit }()

	// Create a single shared scope for the entire unit that persists across all sections.
	// This allows initialization/finalization sections to access symbols defined in
	// interface/implementation sections, which is required by DWScript semantics.
	oldSymbols := a.symbols
	a.symbols = NewEnclosedSymbolTable(oldSymbols)
	defer func() { a.symbols = oldSymbols }()

	// Analyze interface section declarations (types, functions, etc.)
	if unit.InterfaceSection != nil {
		for _, stmt := range unit.InterfaceSection.Statements {
			a.analyzeStatement(stmt)
		}
	}

	// Analyze implementation section (function implementations, etc.)
	if unit.ImplementationSection != nil {
		previous := a.interfaceUses
		a.interfaceUses = explicitUnitUses(unit.InterfaceSection)
		defer func() { a.interfaceUses = previous }()
		for _, stmt := range unit.ImplementationSection.Statements {
			a.analyzeStatement(stmt)
		}
	}

	// Analyze initialization section
	if unit.InitSection != nil {
		for _, stmt := range unit.InitSection.Statements {
			a.analyzeStatement(stmt)
		}
	}

	// Analyze finalization section
	if unit.FinalSection != nil {
		for _, stmt := range unit.FinalSection.Statements {
			a.analyzeStatement(stmt)
		}
	}

	a.reportUnimplementedForwards(a.symbols)
}

// ============================================================================
// Helper Functions
// ============================================================================

// compoundOperatorToSymbol converts a compound assignment operator token to its string symbol
func compoundOperatorToSymbol(op lexer.TokenType) string {
	switch op {
	case lexer.PLUS_ASSIGN:
		return "+="
	case lexer.MINUS_ASSIGN:
		return "-="
	case lexer.TIMES_ASSIGN:
		return "*="
	case lexer.DIVIDE_ASSIGN:
		return "/="
	default:
		return ""
	}
}

// isTruncatedBlock reports whether stmt is a block the parser cut short at a
// compiler stop.
func isTruncatedBlock(stmt ast.Statement) bool {
	block, ok := stmt.(*ast.BlockStatement)
	return ok && block != nil && block.Truncated
}
