package rt

import "encoding/json"

type unsupportedGlobal string

func (s unsupportedGlobal) Error() string { return "Cannot store global of type " + string(s) }

// GlobalArgument removes evaluation markers before a value crosses into a
// host global store. Only scalar data may escape the execution. A nil result
// represents Unassigned, while an explicitly boxed nil is stored as Null.
func GlobalArgument(value any) (any, error) {
	v := unboxInline(variantPayload(value))
	switch x := v.(type) {
	case nil, Null, bool, int64, float64, Text:
		return v, nil
	case variantNil:
		return Null{}, nil
	case interfaceView:
		if x.object == nil {
			return Null{}, nil
		}
	case *jsonValue:
		// Global variables store decoded JSON strings and compact JSON for
		// all other nodes. Preserve integer precision and Go's key ordering.
		if text, ok := x.leaf.(Text); ok {
			return text, nil
		}
		data, err := json.Marshal(x.hostData())
		if err != nil {
			return nil, err
		}
		return TextOf(string(data)), nil
	}
	return nil, unsupportedGlobal(symbolName(v))
}

func symbolName(v any) string {
	switch v.(type) {
	case interfaceView:
		return "TInterfaceSymbol"
	case *Record:
		return "TRecordSymbol"
	case *Array:
		return "TDynamicArraySymbol"
	case *Map:
		return "TAssociativeArraySymbol"
	case *Set:
		return "TSetOfSymbol"
	case *Closure:
		return "TFuncSymbol"
	default:
		return "TClassSymbol"
	}
}

func (j *jsonValue) hostData() any {
	switch x := j.leaf.(type) {
	case Text:
		return x.String()
	case Null:
		return nil
	case nil:
		if j.array {
			items := make([]any, len(j.items))
			for i, item := range j.items {
				items[i] = item.hostData()
			}
			return items
		}
		fields := make(map[string]any, len(j.keys))
		for i, key := range j.keys {
			fields[key] = j.items[i].hostData()
		}
		return fields
	default:
		return x
	}
}
