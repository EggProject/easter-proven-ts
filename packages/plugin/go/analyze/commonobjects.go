package analyze

import (
	"maps"
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// The type of a method can hide the fields that its function asks for: TypeScript compares
// the parameters of methods in both directions, so a method with a parameter of type First
// can stand for a function with a parameter of type Second, although First does not have
// the fields of Second. It gets there through a type that has the fields of both, or behind
// an assertion, and an object with all of them has to exist.

// haveCommonObject reports whether two object types, each with a field that the other one
// does not show, can be the types of one object: a type of the project has the fields of
// both.
func (analyzer *Analyzer) haveCommonObject(first, second *shape) bool {
	if !isPlainObject(first) || !isPlainObject(second) || fits(first, second) || fits(second, first) {
		return false
	}

	analyzer.fieldsMade()

	return firstCommon(analyzer.madeObjects.with(first), analyzer.madeObjects.with(second)) != nil ||
		analyzer.readsCommonObject(first, second)
}

// namedObjects are the names of the fields of objects, one entry for each object.
type namedObjects struct {
	// named are the places of the entries with a field, in ascending order.
	named map[string][]int
	// asked are the places of the entries that have every field a type asks for, among the
	// first ones: read is how many.
	asked   map[*shape]*askedObjects
	entries []map[string]bool
}

type askedObjects struct {
	places []int
	read   int
}

func newNamedObjects() *namedObjects {
	return &namedObjects{named: map[string][]int{}, asked: map[*shape]*askedObjects{}, entries: nil}
}

func (objects *namedObjects) add(names map[string]bool) {
	for name := range names {
		objects.named[name] = append(objects.named[name], len(objects.entries))
	}

	objects.entries = append(objects.entries, names)
}

// with are the places of the entries that have every field a type asks for, in ascending
// order. The type asks for at least one: haveCommonObject answers the others itself.
func (objects *namedObjects) with(asked *shape) []int {
	known, found := objects.asked[asked]
	if !found {
		known = &askedObjects{places: nil, read: settings.EmptyLength}
		objects.asked[asked] = known
	}

	if known.read < len(objects.entries) {
		fewest := objects.fewestWith(asked)
		first, _ := slices.BinarySearch(fewest, known.read)

		for _, place := range fewest[first:] {
			if hasRequiredNames(objects.entries[place], asked) {
				known.places = append(known.places, place)
			}
		}

		known.read = len(objects.entries)
	}

	return known.places
}

// fewestWith are the entries under the one of the required fields that the fewest have.
// Nearly every type has a name that few others have, so a type is not compared with every
// object of the project.
func (objects *namedObjects) fewestWith(asked *shape) []int {
	var fewest []int

	isFirst := true

	for _, current := range asked.fields {
		if with := objects.named[current.name]; !current.optional && (isFirst || len(with) < len(fewest)) {
			fewest, isFirst = with, false
		}
	}

	return fewest
}

// firstCommon is what two ascending lists have from the first number on that is in both of
// them, or nil when none is.
func firstCommon(first, second []int) []int {
	for len(first) > settings.EmptyLength && len(second) > settings.EmptyLength {
		if first[settings.FirstElement] == second[settings.FirstElement] {
			return first
		}

		if first[settings.FirstElement] < second[settings.FirstElement] {
			first = first[singleMember:]
		} else {
			second = second[singleMember:]
		}
	}

	return nil
}

func hasRequiredNames(names map[string]bool, asked *shape) bool {
	return all(asked.fields, func(current *field) bool { return current.optional || names[current.name] })
}

// fieldsMade finds the names of the fields of each object type that the project writes or
// names, of each object that a literal or a call gives, and of each type that comes from
// outside.
func (analyzer *Analyzer) fieldsMade() {
	if analyzer.madeObjects != nil {
		return
	}

	analyzer.madeObjects, analyzer.waitingObjects = newNamedObjects(), newNamedObjects()
	seen := map[*shimchecker.Type]bool{}

	for _, file := range slices.DeleteFunc(slices.Clone(analyzer.program.SourceFiles()), analyzer.isOutside) {
		visitAll(file.AsNode(), func(node *shimast.Node) { analyzer.addTypesMade(node, seen) })
	}

	for brought := range analyzer.memberIndex().searched {
		if !seen[brought] {
			analyzer.addFieldsMade(brought)
		}
	}
}

// addTypesMade adds the types of a node that were not seen before.
func (analyzer *Analyzer) addTypesMade(node *shimast.Node, seen map[*shimchecker.Type]bool) {
	for _, made := range analyzer.typesMade(node) {
		if !seen[made] && !analyzer.letWait(node, made) {
			analyzer.addFieldsMade(made)
		}

		seen[made] = true
	}
}

// typesMade are the types of the objects that a node writes or gives.
func (analyzer *Analyzer) typesMade(node *shimast.Node) []*shimchecker.Type {
	switch node.Kind {
	case shimast.KindInterfaceDeclaration, shimast.KindClassDeclaration, shimast.KindClassExpression,
		shimast.KindTypeLiteral, shimast.KindIntersectionType:
		return analyzer.objectTypes(node)
	case shimast.KindObjectLiteralExpression, shimast.KindCallExpression, shimast.KindNewExpression,
		shimast.KindAwaitExpression, shimast.KindTypeReference:
		made := analyzer.checker.GetTypeAtLocation(node)
		if made != nil && made.Flags()&shimchecker.TypeFlagsUnion != noFlags {
			return made.Types()
		}

		if made != nil {
			// An object of an intersection has the fields of all its members.
			return []*shimchecker.Type{made}
		}
	default:
	}

	return nil
}

// addFieldsMade adds the names of the fields of a type.
func (analyzer *Analyzer) addFieldsMade(made *shimchecker.Type) {
	if !analyzer.isReferenceType(made) || made.Symbol() != nil && made.Symbol().ValueDeclaration() != nil &&
		isStandardLibraryFile(sourceFileOf(made.Symbol().ValueDeclaration())) {
		return
	}

	members := shimchecker.Checker_getPropertiesOfType(analyzer.checker, made)
	if len(members) == settings.EmptyLength {
		return
	}

	names := make(map[string]bool, len(members))
	for _, member := range members {
		names[member.Name()] = true
	}

	// A union of a thousand types with the same fields is one entry.
	written := strings.Join(slices.Sorted(maps.Keys(names)), "\x00")
	if !analyzer.madeWritten[written] {
		analyzer.madeWritten[written] = true
		analyzer.madeObjects.add(names)
	}
}
