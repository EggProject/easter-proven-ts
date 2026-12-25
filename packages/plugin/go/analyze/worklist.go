package analyze

import "github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"

// workList is what a search still has to look at, each entry once.
type workList[entry comparable] struct {
	seen map[entry]bool
	open []entry
}

func newWorkList[entry comparable](first ...entry) *workList[entry] {
	list := &workList[entry]{open: nil, seen: map[entry]bool{}}
	for _, one := range first {
		list.add(one)
	}

	return list
}

func (list *workList[entry]) add(one entry) {
	if !list.seen[one] {
		list.seen[one] = true
		list.open = append(list.open, one)
	}
}

// each visits every entry, also those that a visit adds.
func (list *workList[entry]) each(visit func(one entry)) {
	for len(list.open) > settings.EmptyLength {
		last := len(list.open) - singleArgument
		one := list.open[last]
		list.open = list.open[:last]

		visit(one)
	}
}
