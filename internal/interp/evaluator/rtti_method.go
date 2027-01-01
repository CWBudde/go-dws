package evaluator

import (
	"fmt"
	"slices"
	"strings"

	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

func publishedMethods(decl *ast.ClassDecl, owner runtime.IClassInfo) []runtime.ScriptMember {
	var members []runtime.ScriptMember
	for _, fn := range decl.Methods {
		if fn.IsConstructor || fn.IsDestructor || fn.IsExternal || !isPublished(decl, fn.Name, fn.Visibility) {
			continue
		}
		if method := declaredClassMethod(owner.GetMetadata(), fn); method != nil {
			members = append(members, runtime.ScriptMember{Owner: owner, Name: fn.Name.Value, Method: method, Flags: rttiMethodFlags(fn)})
		}
	}
	return members
}

// DWScript's TRTTIMethodInfoFlags, also declared as class constants in System.RTTI.
func rttiMethodFlags(fn *ast.FunctionDecl) int64 {
	const (
		infoOverlap int64 = 1 << iota
		infoOverride
		infoStatic
		infoClass
		infoOverload
		infoAbstract
		infoFinal
	)
	var flags int64
	if !fn.IsOverride && !fn.IsOverload {
		flags |= infoOverlap
	}
	if fn.IsOverride {
		flags |= infoOverride
	}
	if fn.IsStatic {
		flags |= infoStatic
	}
	if fn.IsClassMethod {
		flags |= infoClass
	}
	if fn.IsOverload {
		flags |= infoOverload
	}
	if fn.IsAbstract {
		flags |= infoAbstract
	}
	if fn.IsFinal {
		flags |= infoFinal
	}
	return flags
}

// DWScript numbers virtual methods in member-name order after the inherited
// slots. Include unpublished methods (including TObject.Destroy), and keep
// declaration order among overloads. A reintroduction starts a new slot.
func (e *Evaluator) rttiMethodTable(class runtime.IClassInfo, tables map[runtime.IClassInfo][]*runtime.MethodMetadata, ctx *ExecutionContext) []*runtime.MethodMetadata {
	if class == nil {
		return nil
	}
	if table, ok := tables[class]; ok {
		return table
	}
	table := slices.Clone(e.rttiMethodTable(class.GetParent(), tables, ctx))
	for _, method := range declaredVirtuals(class) {
		index := -1
		if method.IsOverride {
			// Search newest first so a reintroduced family hides the older one.
			for i := len(table) - 1; i >= 0; i-- {
				if ident.Equal(table[i].Name, method.Name) && e.sameOverrideSignature(method, table[i], ctx) {
					index = i
					break
				}
			}
		}
		if index >= 0 {
			table[index] = method
		} else {
			table = append(table, method)
		}
	}
	tables[class] = table
	return table
}

func declaredVirtuals(class runtime.IClassInfo) []*runtime.MethodMetadata {
	var methods []*runtime.MethodMetadata
	metadata := class.GetMetadata()
	for _, groups := range []map[string][]*runtime.MethodMetadata{metadata.MethodOverloads, metadata.ClassMethodOverloads} {
		for _, group := range groups {
			for _, m := range group {
				if m.Owner == class && (m.IsVirtual || m.IsOverride || m.IsAbstract) {
					methods = append(methods, m)
				}
			}
		}
	}
	if d := metadata.Destructor; d != nil && d.Owner == class && (d.IsVirtual || d.IsOverride) {
		methods = append(methods, d)
	}
	slices.SortStableFunc(methods, func(a, b *runtime.MethodMetadata) int {
		return strings.Compare(ident.Normalize(a.Name), ident.Normalize(b.Name))
	})
	return methods
}

func (e *Evaluator) invokeRTTIMethod(member runtime.ScriptMember, instance, arguments Value, site ast.Node, ctx *ExecutionContext) Value {
	declared := member.Method
	class := member.Owner
	var self *runtime.ObjectInstance
	var meta *runtime.ClassValue
	if !declared.IsStatic {
		class = e.rttiClass(instance, ctx)
		if !derivesFromClass(class, member.Owner) {
			return e.raiseNativeMethodError(fmt.Errorf("invalid receiver for %s.%s", member.Owner.GetName(), member.Name), site, ctx)
		}
	}
	if declared.IsClassMethod {
		concrete, ok := class.(*runtime.ClassInfo)
		if !ok {
			return e.newError(site, "missing class for %q", member.Name)
		}
		meta = &runtime.ClassValue{ClassInfo: concrete}
	} else {
		obj := rttiReceiver(instance, member.Owner)
		if obj == nil {
			return e.raiseNativeMethodError(fmt.Errorf("instance required for %q", member.Name), site, ctx)
		}
		self = obj
	}
	method := declared
	if member.Slot >= 0 {
		method = e.virtualMethodSlot(class, declared, ctx)
	}
	if method == nil || method.IsAbstract {
		return e.raiseNativeMethodError(fmt.Errorf("cannot call abstract method %s.%s", member.Owner.GetName(), member.Name), site, ctx)
	}
	args, failure := e.rttiMethodArguments(declared, arguments, site, ctx)
	if failure != nil {
		return failure
	}
	var result Value
	if method.IsClassMethod {
		result = e.executeClassMethodDirect(meta, method, args, site, ctx)
	} else {
		result = e.executeMethodWithClassInfo(self, class, method, args, ctx)
	}
	if statementFailed(result, ctx) {
		return result
	}
	if method.IsProcedure() {
		return runtime.BoxVariant(nil)
	}
	return runtime.BoxVariant(result)
}

// Arguments are values from an array of const. Bind them to this exact
// declaration before entering the selected body, without re-ranking overloads.
func (e *Evaluator) rttiMethodArguments(declared *runtime.MethodMetadata, value Value, site ast.Node, ctx *ExecutionContext) ([]Value, Value) {
	array, ok := value.(*runtime.ArrayValue)
	if !ok {
		return nil, e.newError(site, "RTTI call requires an argument array")
	}
	args, err := e.evaluateDefaultsInEnv(ctx.UnitEnv(declared.Declaration.Body), declared.Declaration, slices.Clone(array.Elements), ctx)
	if err != nil {
		return nil, e.raiseNativeMethodError(err, site, ctx)
	}
	signature := e.callableFunctionType(declared, ctx)
	if signature == nil || len(signature.Parameters) != len(args) {
		return nil, e.newError(site, "missing signature of %q", declared.Name)
	}
	for i, typ := range signature.Parameters {
		if declared.Parameters[i].ByRef {
			return nil, e.raiseNativeMethodError(fmt.Errorf("RTTI cannot supply var parameter %q", declared.Parameters[i].Name), site, ctx)
		}
		if typ == types.CONST {
			continue
		}
		args[i] = e.rttiArgument(args[i], typ, site, ctx)
		if statementFailed(args[i], ctx) {
			return nil, args[i]
		}
	}
	return args, nil
}
