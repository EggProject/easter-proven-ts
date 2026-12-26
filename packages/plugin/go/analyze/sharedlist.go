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
	length := len(list.elements)
	if list.taken == nil || *list.taken != length || cap(list.elements) == length {
		// Another copy went on in this array, or it is full.
		list.elements, list.taken = slices.Grow(slices.Clone(list.elements), length+singleArgument), new(int)
	}

	list.elements = append(list.elements, element)
	*list.taken = len(list.elements)

	return list
}

// listOf is a list of elements, each once.
func listOf[Element comparable](elements []Element) sharedList[Element] {
	list, _ := sharedList[Element]{elements: nil, taken: nil}.with(elements...)

	return list
}
