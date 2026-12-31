package types

import (
	"fmt"
	"slices"
)

// SignaturesEqual compares parameter types, modifiers and variadic status
// for overload detection. A return type alone cannot distinguish overloads.
func SignaturesEqual(sig1, sig2 *FunctionType) bool {
	// Check parameter count
	if len(sig1.Parameters) != len(sig2.Parameters) {
		return false
	}

	// Check variadic status
	if sig1.IsVariadic != sig2.IsVariadic {
		return false
	}

	// Check variadic element type if both are variadic
	if sig1.IsVariadic {
		if sig1.VariadicType == nil || sig2.VariadicType == nil {
			if sig1.VariadicType != sig2.VariadicType {
				return false
			}
		} else if !sig1.VariadicType.Equals(sig2.VariadicType) {
			return false
		}
	}

	// Check each parameter type and modifiers
	for i := 0; i < len(sig1.Parameters); i++ {
		// Check parameter type
		if !sig1.Parameters[i].Equals(sig2.Parameters[i]) {
			return false
		}

		// Check parameter modifiers (var/const/lazy)
		// NOTE: This is the fix for the limitation documented in overload_test.go:440-475
		if i < len(sig1.VarParams) && i < len(sig2.VarParams) {
			if sig1.VarParams[i] != sig2.VarParams[i] {
				return false
			}
		}
		if i < len(sig1.ConstParams) && i < len(sig2.ConstParams) {
			if sig1.ConstParams[i] != sig2.ConstParams[i] {
				return false
			}
		}
		if i < len(sig1.LazyParams) && i < len(sig2.LazyParams) {
			if sig1.LazyParams[i] != sig2.LazyParams[i] {
				return false
			}
		}
	}

	return true
}

// SignatureDistance calculates the "distance" between argument types and parameter
// Lower distance means better match. Returns -1 if incompatible.
//
// Distance levels:
//
//	 0 = Exact match (same type)
//	 1 = Implicit conversion (Integer -> Float, derived class -> base class)
//	 1 = Variant to a compatible non-Integer type
//	 128 = Scalar boxing into Variant
//	 256 = Variant to Integer, or class/interface boxing into Variant
//	-1 = Incompatible (no conversion possible)
//
// This is used to rank overload candidates when multiple overloads could match
// the provided arguments.
func SignatureDistance(argTypes []Type, signature *FunctionType) int {
	return signatureDistance(argTypes, argTypes, signature)
}

// signatureDistance checks var parameters against storageTypes and all other
// parameters against argTypes. Both slices describe the same arguments. A nil
// storage type marks an argument that gets a fresh slot, such as @Routine.
func signatureDistance(argTypes, storageTypes []Type, signature *FunctionType) int {
	if len(argTypes) < minArgumentCount(signature) {
		return -1 // Too few arguments
	}
	if !signature.IsVariadic && len(argTypes) > len(signature.Parameters) {
		return -1 // Too many arguments
	}

	totalDistance := 0
	for i, argType := range argTypes {
		paramType := parameterTypeAt(signature, i, len(argTypes))
		dist := argumentDistance(argType, storageTypes[i], paramType, signature, i)
		if dist < 0 {
			return -1 // Incompatible
		}
		totalDistance += dist
	}

	return totalDistance
}

// minArgumentCount returns how many arguments a call must supply at least.
func minArgumentCount(signature *FunctionType) int {
	if signature.IsVariadic {
		return len(signature.Parameters) - 1
	}
	if len(signature.DefaultValues) != len(signature.Parameters) {
		return len(signature.Parameters)
	}
	// Parameters with default values are optional: only count required ones.
	required := 0
	for _, def := range signature.DefaultValues {
		if def == nil {
			required++
		}
	}
	return required
}

// parameterTypeAt returns the type that argument i of a call with argCount
// arguments must match. The argument count must already fit the signature.
func parameterTypeAt(signature *FunctionType, i, argCount int) Type {
	// If the caller supplies exactly as many arguments as declared parameters,
	// treat the variadic parameter as a regular parameter (e.g., passing an
	// array literal to an open array). Otherwise the arguments from the last
	// parameter on use the variadic element type.
	last := len(signature.Parameters) - 1
	if signature.IsVariadic && argCount != len(signature.Parameters) && i >= last {
		return signature.VariadicType
	}
	return signature.Parameters[i]
}

// argumentDistance ranks argument i against its parameter, honoring the var and
// strict modifiers. It returns -1 if the parameter cannot take the argument.
func argumentDistance(argType, storageType, paramType Type, signature *FunctionType, i int) int {
	// A conversion cannot produce writable storage. Exclude such
	// candidates before ranking so a valid value overload can win.
	if i < len(signature.VarParams) && signature.VarParams[i] {
		// A fresh slot takes any routine reference the parameter type accepts.
		fresh := storageType == nil && IsPointerType(argType) && IsPointerType(paramType)
		if storageType != nil {
			argType = storageType
		}
		if !fresh && !SameStorageType(argType, paramType) {
			return -1
		}
	}
	if i < len(signature.StrictParams) && signature.StrictParams[i] {
		if !IsIdentical(argType, paramType) {
			return -1
		}
		return 0
	}
	return typeDistance(argType, paramType)
}

// TBaseVariantSymbol.DoIsCompatible admits scalar values and object
// references. A Variant cannot be implicitly read as a callback or array.
func variantOverloadType(kind string) bool {
	switch kind {
	case "INTEGER", "FLOAT", "STRING", "BOOLEAN", "DATETIME", "ENUM", "SUBRANGE",
		"NIL", "CLASS", "INTERFACE", "JSON_VARIANT":
		return true
	default:
		return false
	}
}

// The port can also carry a first-class metatype or a value-returning
// routine in a Variant. This is a one-way fallback for an existing value.
func canBoxOverloadValue(from Type) bool {
	switch value := from.(type) {
	case *RecordMetaType, *ClassOfType:
		return true
	case *FunctionType:
		return value.ReturnType != nil && !value.IsProcedure()
	case *FunctionPointerType:
		return !value.IsProcedure()
	case *MethodPointerType:
		return !value.IsProcedure()
	default:
		return variantOverloadType(from.TypeKind())
	}
}

// typeDistance calculates the conversion distance between two
// Returns -1 if no conversion is possible.
func typeDistance(from, to Type) int {
	if from == nil || to == nil {
		return -1
	}

	from = GetUnderlyingType(from)
	to = GetUnderlyingType(to)

	// Exact match
	if from.Equals(to) {
		return 0
	}

	// nil literal is assignable to any reference type (class, interface,
	// metaclass, function pointer, dynamic array) with a small penalty.
	// Class-like targets are preferred over arrays/function pointers
	// (DWScript resolves F(nil) to F(o: TObject) over F(a: TObjectArr)).
	if from.TypeKind() == "NIL" {
		switch to.TypeKind() {
		case "CLASS", "INTERFACE", "CLASSOF":
			return 1
		case "FUNCTION", "FUNCTION_POINTER", "METHOD_POINTER":
			return 2
		}
		if toArray, ok := to.(*ArrayType); ok && toArray.IsDynamic() {
			return 2
		}
	}

	// Function/method pointer arguments: an exact signature match was already
	// scored 0 above, so anything reaching here is at best a compatible-but-not
	// identical pointer (a method pointer passed to a plain function-pointer
	// parameter), which ranks just behind the exact match.
	if compatible, bothPointers := PointerCompatible(from, to); bothPointers {
		if compatible {
			return 1
		}
		return -1
	}

	// Array compatibility (static vs dynamic, element hierarchy)
	if fromArray, ok := from.(*ArrayType); ok {
		if toArray, ok := to.(*ArrayType); ok {
			return arrayDistance(fromArray, toArray)
		}
	}

	// Class inheritance: derived class -> base class
	if fromClass, ok := from.(*ClassType); ok {
		if toClass, ok := to.(*ClassType); ok {
			return classDistance(fromClass, toClass)
		}
	}

	// Metaclass compatibility: "class of TDerived" -> "class of TBase"
	if fromMeta, ok := from.(*ClassOfType); ok {
		if toMeta, ok := to.(*ClassOfType); ok {
			return classDistance(fromMeta.ClassType, toMeta.ClassType)
		}
	}

	fromKind := from.TypeKind()
	toKind := to.TypeKind()

	// Integer -> Float conversion (common implicit conversion)
	if fromKind == "INTEGER" && toKind == "FLOAT" {
		return 1
	}

	// DWScript ResolveOverload adds costs across all arguments. Scalar
	// boxing costs 128, structured references cost 256, and reading a
	// Variant as Integer costs more than reading it as Float.
	if toKind == "VARIANT" {
		if !canBoxOverloadValue(from) {
			return -1
		}
		if fromKind == "CLASS" || fromKind == "INTERFACE" {
			return 256
		}
		return 128
	}
	if fromKind == "VARIANT" {
		if !variantOverloadType(toKind) {
			return -1
		}
		if toKind == "INTEGER" {
			return 256
		}
		return 1
	}

	// String conversions (if needed)
	// DWScript allows implicit string concatenation and conversions in some contexts
	// For now, we require explicit conversions

	// No conversion available
	return -1
}

// classDistance returns how many inheritance steps are needed to convert from -> to.
// Returns 0 for exact match, positive for ancestor distance, or -1 if incompatible.
func classDistance(from, to *ClassType) int {
	if from == nil || to == nil {
		return -1
	}

	distance := 0
	for current := from; current != nil; current = current.Parent {
		if current.Equals(to) {
			return distance
		}
		distance++
	}

	return -1
}

// arrayDistance computes compatibility between two array types, accounting for
// element compatibility and static/dynamic shape differences.
func arrayDistance(from, to *ArrayType) int {
	if from == nil || to == nil {
		return -1
	}

	// [] has no elements to convert. Rank all dynamic destinations alike.
	if from.Size() == 0 && to.IsDynamic() {
		return 1
	}

	elemDist := typeDistance(from.ElementType, to.ElementType)
	if elemDist < 0 {
		return -1
	}
	// Only a nonempty static array constructor needs to box its
	// elements. Compatible dynamic arrays use the ordinary conversion.
	if elemDist > 0 && to.IsDynamic() && GetUnderlyingType(to.ElementType).TypeKind() == "VARIANT" {
		if from.IsStatic() {
			return 128
		}
		return 1
	}

	distance := elemDist

	// Penalize static/dynamic mismatches slightly but allow conversion
	if from.IsDynamic() != to.IsDynamic() {
		distance++
	} else if from.IsStatic() && to.IsStatic() {
		// Bounds must match for exact compatibility; otherwise add a small penalty
		if from.LowBound != nil && to.LowBound != nil && (*from.LowBound != *to.LowBound || *from.HighBound != *to.HighBound) {
			distance++
		}
	}

	return distance
}

// ResolveOverload selects the best-fit overload from a set of candidates.
//
// Parameters:
//   - candidates: Function types representing overloaded functions (non-function types are skipped)
//   - argTypes: Actual argument types from the call site
//
// Returns:
//   - The index of the best matching candidate, or -1 on error
//   - Error if no match found or ambiguous (multiple equally good matches)
//
// Algorithm:
//  1. Filter candidates by signature compatibility (SignatureDistance >= 0)
//  2. Find candidate(s) with minimum distance
//  3. If exactly one candidate has minimum distance, return it
//  4. Prefer a sole non-variadic candidate in a tie; otherwise report ambiguity
//  5. If no compatible candidates, return no match error
func ResolveOverload(candidates []Type, argTypes []Type) (int, error) {
	return ResolveOverloadWithStorage(candidates, argTypes, argTypes)
}

// ResolveOverloadWithStorage is ResolveOverload for arguments whose current
// value has a narrower type than the slot holding it. Value parameters rank by
// argTypes, while var parameters must match the declared storageTypes. Equally
// good candidates are separated by how well they fit the declared types.
//
// A nil storage type marks an argument without a slot of its own. @Routine is
// one: the call supplies a fresh reference, so a var parameter accepts every
// compatible routine type instead of only the identical one.
func ResolveOverloadWithStorage(candidates, argTypes, storageTypes []Type) (int, error) {
	if len(argTypes) != len(storageTypes) {
		return -1, fmt.Errorf("got %d argument types but %d storage types", len(argTypes), len(storageTypes))
	}
	if len(candidates) == 0 {
		return -1, fmt.Errorf("no overload candidates provided")
	}

	// Single candidate - no resolution needed
	if len(candidates) == 1 {
		// Still need to verify compatibility
		funcType, ok := candidates[0].(*FunctionType)
		if !ok {
			return -1, fmt.Errorf("candidate is not a function type")
		}
		dist := signatureDistance(argTypes, storageTypes, funcType)
		if dist < 0 {
			return -1, fmt.Errorf("no matching overload for argument types")
		}
		return 0, nil
	}

	bestMatches, minDist := BestOverloadsWithStorage(candidates, argTypes, storageTypes)
	switch len(bestMatches) {
	case 0:
		return -1, fmt.Errorf("no matching overload for argument types: %s", formatArgTypes(argTypes))
	case 1:
		return bestMatches[0], nil
	}

	// Ambiguous: multiple equally good matches
	return -1, fmt.Errorf("ambiguous overload call: %d candidates with equal distance %d for argument types: %s",
		len(bestMatches), minDist, formatArgTypes(argTypes))
}

// BestOverloadsWithStorage returns the indexes of all equally good
// signatures in declaration order, and the conversion distance. No match
// has distance -1. Method selection can break a tie by declaring class
// without changing how arguments are ranked for ordinary routines.
func BestOverloadsWithStorage(candidates, argTypes, storageTypes []Type) ([]int, int) {
	if len(argTypes) != len(storageTypes) {
		return nil, -1
	}
	matches, distance := closestCandidates(candidates, argTypes, storageTypes)
	if len(matches) > 1 {
		matches = closestToStorage(candidates, matches, argTypes, storageTypes)
	}
	if len(matches) > 1 {
		// Prefer a sole fixed-arity signature to variadic alternatives.
		fixed := -1
		for _, index := range matches {
			if fn, ok := candidates[index].(*FunctionType); ok && !fn.IsVariadic {
				if fixed >= 0 {
					return matches, distance
				}
				fixed = index
			}
		}
		if fixed >= 0 {
			return []int{fixed}, distance
		}
	}
	return matches, distance
}

// closestCandidates returns the indexes of the compatible candidates with the
// smallest distance, and that distance. Non-function candidates are skipped.
func closestCandidates(candidates, argTypes, storageTypes []Type) (closest []int, minDist int) {
	minDist = -1
	for index, candidate := range candidates {
		signature, ok := candidate.(*FunctionType)
		if !ok {
			continue
		}
		dist := signatureDistance(argTypes, storageTypes, signature)
		if dist < 0 || (minDist >= 0 && dist > minDist) {
			continue
		}
		if dist != minDist {
			minDist, closest = dist, nil
		}
		closest = append(closest, index)
	}
	return closest, minDist
}

// closestToStorage keeps the matches that fit the declared argument types best.
// It returns all matches when none of them accepts the declared types.
func closestToStorage(candidates []Type, matches []int, argTypes, storageTypes []Type) []int {
	declaredTypes := slices.Clone(storageTypes)
	for i, declared := range declaredTypes {
		if declared == nil {
			declaredTypes[i] = argTypes[i]
		}
	}
	var closest []int
	minDist := -1
	for _, match := range matches {
		signature, ok := candidates[match].(*FunctionType)
		if !ok {
			continue
		}
		dist := signatureDistance(declaredTypes, storageTypes, signature)
		if dist < 0 || (minDist >= 0 && dist > minDist) {
			continue
		}
		if dist != minDist {
			minDist, closest = dist, nil
		}
		closest = append(closest, match)
	}
	if len(closest) == 0 {
		return matches
	}
	return closest
}

// formatArgTypes formats argument types for error messages
func formatArgTypes(argTypes []Type) string {
	if len(argTypes) == 0 {
		return "()"
	}

	result := "("
	for i, t := range argTypes {
		if i > 0 {
			result += ", "
		}
		result += t.String()
	}
	result += ")"
	return result
}
