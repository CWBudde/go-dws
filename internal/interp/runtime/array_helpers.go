package runtime

import "sort"

// ArrayHelperCopy creates a deep copy of an array's elements.
func ArrayHelperCopy(arr *ArrayValue) Value {
	newArray := &ArrayValue{
		ArrayType: arr.ArrayType,
		Elements:  make([]Value, len(arr.Elements)),
	}
	for idx, elem := range arr.Elements {
		newArray.Elements[idx] = CopyValue(elem)
	}
	return newArray
}

// LowBound returns the first declared array index.
func (arr *ArrayValue) LowBound() int {
	if arr.ArrayType != nil && arr.ArrayType.LowBound != nil {
		return *arr.ArrayType.LowBound
	}
	return 0
}

// ArrayHelperIndexOf searches from a declared index and returns -1 on a miss.
func ArrayHelperIndexOf(arr *ArrayValue, value Value, startIndex int) Value {
	low := arr.LowBound()
	for idx := max(startIndex, low); idx < low+len(arr.Elements); idx++ {
		element := arr.Elements[idx-low]
		// Object display names are shared by all instances of a class.
		if obj, ok := element.(*ObjectInstance); ok {
			if obj != value {
				continue
			}
		} else if !ValuesEqual(element, value) {
			continue
		}
		return &IntegerValue{Value: int64(idx)}
	}
	return &IntegerValue{Value: -1}
}

// ArrayHelperReverse reverses an array in place.
func ArrayHelperReverse(arr *ArrayValue) Value {
	elements := arr.Elements
	n := len(elements)
	for left := 0; left < n/2; left++ {
		right := n - 1 - left
		elements[left], elements[right] = elements[right], elements[left]
	}
	return &NilValue{}
}

// ArrayHelperSort sorts an array in place.
func ArrayHelperSort(arr *ArrayValue) Value {
	elements := arr.Elements
	if len(elements) <= 1 {
		return &NilValue{}
	}

	switch elements[0].(type) {
	case *IntegerValue:
		sort.Slice(elements, func(i, j int) bool {
			li, lok := elements[i].(*IntegerValue)
			rj, rok := elements[j].(*IntegerValue)
			if !lok || !rok {
				return false
			}
			return li.Value < rj.Value
		})
	case *FloatValue:
		sort.Slice(elements, func(i, j int) bool {
			li, lok := elements[i].(*FloatValue)
			rj, rok := elements[j].(*FloatValue)
			if !lok || !rok {
				return false
			}
			return li.Value < rj.Value
		})
	case *StringValue:
		sort.Slice(elements, func(i, j int) bool {
			li, lok := elements[i].(*StringValue)
			rj, rok := elements[j].(*StringValue)
			if !lok || !rok {
				return false
			}
			return li.Value < rj.Value
		})
	case *BooleanValue:
		sort.Slice(elements, func(i, j int) bool {
			li, lok := elements[i].(*BooleanValue)
			rj, rok := elements[j].(*BooleanValue)
			if !lok || !rok {
				return false
			}
			return !li.Value && rj.Value
		})
	default:
		return &NilValue{}
	}

	return &NilValue{}
}

// ArrayHelperSlice extracts a slice from an array.
// Indices are adjusted relative to the array's low bound.
func ArrayHelperSlice(arr *ArrayValue, startIdx, endIdx int64) Value {
	lowBound := int64(0)
	if arr.ArrayType != nil && arr.ArrayType.LowBound != nil {
		lowBound = int64(*arr.ArrayType.LowBound)
	}

	start := int(startIdx - lowBound)
	end := int(endIdx - lowBound)

	if start < 0 {
		start = 0
	}
	if end < 0 {
		end = 0
	}
	if end > len(arr.Elements) {
		end = len(arr.Elements)
	}
	if start > end {
		start = end
	}

	resultElements := make([]Value, end-start)
	for idx, elem := range arr.Elements[start:end] {
		resultElements[idx] = CopyValue(elem)
	}

	return &ArrayValue{Elements: resultElements, ArrayType: arr.ArrayType}
}
