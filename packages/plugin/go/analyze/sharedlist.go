package analyze

import "slices"

// sharedList is a list without an element twice whose copies share the elements
// they have in common. A copy that gets one more does not change the others, and
// does not copy what they have when it is the first to go on: a list that grows
// step by step costs what it holds in the end, and not the sum of all steps.
type sharedList[Element comparable] struct {
	// taken is how many places of the array behind the elements some copy uses.
	taken    *int
	elements []Element
}

// with is the list with the elements it lacks, and reports whether there were
// any.
func (list sharedList[Element]) with(added ...Element) (sharedList[Element], bool) {
	grown := false

	for _, element := range added {
		if !slices.Contains(list.elements, element) {
			list, grown = list.withNext(element), true
		}
	}

	return list, grown
}

func (list sharedList[Element]) withNext(element Element) sharedList[Element] {
	longer := appended(list.elements, list.taken, element)

	return sharedList[Element](longer)
}

// longerList is what appended gives.
type longerList[Element any] struct {
	taken    *int
	elements []Element
}

// appended is a list with more elements at its end. Copies of one list share its array: taken
// is how many places of the array some copy uses.
func appended[Element any](elements []Element, taken *int, added ...Element) longerList[Element] {
	length := len(elements)
	if taken == nil || *taken != length || cap(elements) < length+len(added) {
		// Another copy went on in this array, or it is full.
		elements, taken = slices.Grow(slices.Clone(elements), length+len(added)), new(int)
	}

	elements = append(elements, added...)
	*taken = len(elements)

	return longerList[Element]{elements: elements, taken: taken}
}

// listOf is a list of elements, each once.
func listOf[Element comparable](elements []Element) sharedList[Element] {
	list, _ := sharedList[Element]{elements: nil, taken: nil}.with(elements...)

	return list
}
