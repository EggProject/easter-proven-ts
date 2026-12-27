package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// A list, a Set, a Map and Object have methods that store what they get. An object of
// the library can stand behind a type of the project that asks for no more than such a
// method, and the type of its elements is then not shown: so a call of the method, and
// the method read as a value, can put an argument where a weaker type writes it.

// libraryStores are the methods of the standard library that store or write what they get,
// or give it to other code: next to the body of a generator, and resolve to whoever waits
// for the promise.
func libraryStores() []string {
	return slices.Concat(arrayWriters(), collectionStores(), memberWriters(), nextNames(),
		[]string{assignMethod, insertComputedMethod, resolveMethod})
}

// readsLibraryStore reports whether a node reads such a method as a value: kept.push,
// which bind makes a function of its own, or a name in a pattern.
func (analyzer *Analyzer) readsLibraryStore(node *shimast.Node) bool {
	if !isMemberAccess(node) {
		return analyzer.patternReadsStore(node)
	}

	name, known := analyzer.accessedName(node)
	if !known {
		name = anyName
	}

	return callOf(node) == nil && analyzer.givesLibraryStore(node.Expression(), name)
}

// patternReadsStore is readsLibraryStore for a part of a pattern.
func (analyzer *Analyzer) patternReadsStore(part *shimast.Node) bool {
	pattern := part.Parent

	switch part.Kind {
	case shimast.KindBindingElement:
		return pattern.Kind == shimast.KindObjectBindingPattern &&
			analyzer.givesLibraryStore(pattern, analyzer.nameOfElement(part))
	case shimast.KindShorthandPropertyAssignment, shimast.KindPropertyAssignment:
		// The type of such a pattern is that of its targets, not that of the object.
		return (isAssignedPattern(pattern) || inAssignmentPattern(pattern)) &&
			slices.Contains(append(libraryStores(), anyName), analyzer.nameOfTarget(part))
	default:
		return false
	}
}

// givesLibraryStore reports whether the member of an object with a name, or any member
// for anyName, can be such a method.
func (analyzer *Analyzer) givesLibraryStore(object *shimast.Node, name string) bool {
	current := analyzer.checker.GetTypeAtLocation(object)

	return slices.ContainsFunc(libraryStores(), func(store string) bool {
		if name != anyName && store != name || current == nil {
			return false
		}

		member := analyzer.checker.GetPropertyOfType(current, store)

		return member != nil && isStandardLibraryFile(sourceFileOf(member.ValueDeclaration())) ||
			analyzer.isLibraryStore(store, current)
	})
}

// isLibraryStore reports whether an object of the standard library can stand behind a
// type of the project, and stores what its method with a name gets.
func (analyzer *Analyzer) isLibraryStore(name string, receiver *shimchecker.Type) bool {
	if receiver == nil || !slices.Contains(libraryStores(), name) {
		return false
	}

	asked := foreignKey{receiver: receiver, name: name}

	known, found := analyzer.libraryStores[asked]
	if !found {
		known = analyzer.searchLibraryStore(name, receiver)
		analyzer.libraryStores[asked] = known
	}

	return known
}

func (analyzer *Analyzer) searchLibraryStore(name string, receiver *shimchecker.Type) bool {
	member := analyzer.checker.GetPropertyOfType(analyzer.checker.GetApparentType(receiver), name)
	if member == nil || member.ValueDeclaration() == nil ||
		isStandardLibraryFile(sourceFileOf(member.ValueDeclaration())) {
		return false
	}

	return slices.ContainsFunc(analyzer.memberIndex().foreign()[name], func(declaration *shimast.Node) bool {
		return isStandardLibraryFile(sourceFileOf(declaration)) &&
			slices.ContainsFunc(analyzer.objectTypes(declaration), func(owner *shimchecker.Type) bool {
				_, stands := analyzer.foreignMember(owner, receiver, name)

				return stands
			})
	})
}

// includeLibraryStore adds what such a method does: it keeps every argument under a type
// that the call does not show.
func (analyzer *Analyzer) includeLibraryStore(result *functionEffects, name string, receiver *shimchecker.Type) {
	if analyzer.isLibraryStore(name, receiver) {
		effects := anyEffects()
		effects.further.loosened = true
		result.include(effects)
	}
}

// dependsOnReceiver reports whether effects of a call depend on the type of its receiver: an
// object of another kind can stand behind it, or TypeScript refuses the object of a method
// with the name.
func (analyzer *Analyzer) dependsOnReceiver(
	key memberKey, receiver *shimchecker.Type, foreign []memberFunction,
) bool {
	return len(foreign) > settings.EmptyLength || analyzer.memberIndex().hasUnnamed(key.kind) ||
		slices.Contains(libraryStores(), key.name) || analyzer.isExported(key.name) ||
		slices.ContainsFunc(analyzer.named(key, receiver), func(member memberFunction) bool {
			return analyzer.isRefusedAs(member, receiver)
		})
}
