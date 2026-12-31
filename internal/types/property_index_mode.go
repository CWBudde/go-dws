package types

// PropertyIndexMode is the declared passing mode of a property index.
type PropertyIndexMode uint8

const (
	// PropertyIndexValue passes a copy and is the zero-value legacy mode.
	PropertyIndexValue PropertyIndexMode = iota
	// PropertyIndexConst passes a read-only value.
	PropertyIndexConst
	// PropertyIndexVar passes live caller storage.
	PropertyIndexVar
)

// IndexMode returns the declared mode, defaulting legacy metadata to value mode.
func (p *PropertyInfo) IndexMode(index int) PropertyIndexMode {
	if index < len(p.IndexParamModes) {
		return p.IndexParamModes[index]
	}
	return PropertyIndexValue
}

// IndexMode returns the declared record index mode, defaulting legacy metadata to value.
func (p *RecordPropertyInfo) IndexMode(index int) PropertyIndexMode {
	if index >= 0 && index < len(p.IndexParamModes) {
		return p.IndexParamModes[index]
	}
	return PropertyIndexValue
}

// IndexSignature presents a record's declared indices to the same argument
// checker and storage preparation used by class and interface accessors.
// The slices are immutable. The record still owns accessor lookup.
func (p *RecordPropertyInfo) IndexSignature() *PropertyInfo {
	return &PropertyInfo{
		Name: p.Name, Type: p.Type, IsIndexed: p.IsIndexed,
		IndexParamNames: p.IndexParamNames, IndexParamTypes: p.IndexParamTypes,
		IndexParamModes: p.IndexParamModes,
	}
}

// IndexAccessor follows one side of an indexed property to the declaration
// that supplies its body. A reader and writer may lead to different properties.
// A chain longer than the owner's property table must contain a cycle.
func (rt *RecordType) IndexAccessor(p *RecordPropertyInfo, write bool) *RecordPropertyInfo {
	if rt == nil || p == nil {
		return nil
	}
	for range len(rt.Properties) + 1 {
		name := p.ReadField
		if write {
			name = p.WriteField
		}
		if name == "" || rt.HasMethod(name) || rt.HasClassMethod(name) {
			return p
		}
		next := rt.GetProperty(name)
		if next == nil {
			return p
		}
		p = next
	}
	return nil
}
