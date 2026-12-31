package analyze

import (
	"maps"
	"path"
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// pageLibrary begins the name of each file of the library of TypeScript that declares a page.
const pageLibrary = "lib.dom."

// changesPage reports whether a call runs a function that changes only what the platform keeps,
// such as add of the classes of an element. The type of the object is one that the checks see, so
// no Set of the program stands behind it.
func (analyzer *Analyzer) changesPage(call, object *shimast.Node) bool {
	name := analyzer.libraryCall(call)

	if analyzer.pageWriting == nil {
		analyzer.pageWriting = map[string]endingFunction{}
		for _, group := range pageWriters() {
			maps.Copy(analyzer.pageWriting, group.members())
		}
	}

	_, isWriter := analyzer.pageWriting[name]

	return isWriter && analyzer.belongsToPage(object) && analyzer.givenFlow().isChecked(object)
}

// writesPage reports whether a write gives a member of the page, such as textContent, a value that
// is no object. It changes no list, Set or Map of the program, apart from the parameters of a URL
// (https://url.spec.whatwg.org/#dom-url-search).
func (analyzer *Analyzer) writesPage(target *shimast.Node) bool {
	object, written := target.Expression(), withOuter(target).Parent
	symbol := analyzer.checker.GetTypeAtLocation(object).Symbol()

	return written.Kind == shimast.KindBinaryExpression && analyzer.isPrimitive(written.AsBinaryExpression().Right) &&
		(analyzer.belongsToPage(object) || analyzer.writesOwnElement(target)) &&
		(symbol == nil || symbol.Name() != addressName) && analyzer.givenFlow().isChecked(object)
}

// writesOwnElement reports whether a write gives a field that the page declares, of an object of a class
// of the program, such as this.id in a class that extends HTMLElement.
func (analyzer *Analyzer) writesOwnElement(target *shimast.Node) bool {
	name := accessedName(target)
	if name == nil {
		return false
	}

	symbol := analyzer.checker.GetSymbolAtLocation(name)

	return symbol != nil && isFieldOfPage(symbol, analyzer.checker.GetTypeAtLocation(target.Expression()))
}

// writesCode reports whether a member of the platform is written there, and code of the project can run.
func (analyzer *Analyzer) writesCode(target *shimast.Node) bool {
	return isWriteTarget(target) && (analyzer.writesMarkup(target) || analyzer.runsReaction(target))
}

// runsReaction reports whether a write to a member that the project does not declare, or its removal, runs
// code of the project, such as the one that an own element runs when an attribute changes.
func (analyzer *Analyzer) runsReaction(target *shimast.Node) bool {
	return isMemberAccess(target) && !analyzer.writesOwnMember(target) &&
		len(analyzer.graphRuns().runsAt(target)) > settings.EmptyLength
}

// writesMarkup reports whether a write can put new elements into the page, or run a script: the lists of
// the fields say so, and a field that is in none of them can.
func (analyzer *Analyzer) writesMarkup(target *shimast.Node) bool {
	name := accessedName(target)
	if name == nil {
		return false
	}

	symbol := analyzer.checker.GetSymbolAtLocation(name)
	if symbol == nil || !isFieldOfPage(symbol, analyzer.checker.GetTypeAtLocation(target.Expression())) ||
		isInertField(symbol) {
		return false
	}

	fields, isListed := analyzer.givenFlow().fields[symbol.Parent().Name()+memberSeparator+symbol.Name()]

	return !isListed || fields.raises == insertsNodes ||
		fields.raises == changesText && analyzer.givenFlow().events.makesScripts
}

// belongsToPage reports whether a page declares every type that an expression can have.
func (analyzer *Analyzer) belongsToPage(object *shimast.Node) bool {
	members := presentMembers(analyzer.checker.GetTypeAtLocation(object))

	return len(members) > settings.EmptyLength && !slices.ContainsFunc(members, func(member *shimchecker.Type) bool {
		symbol := member.Symbol()

		return symbol == nil || len(symbol.Declarations()) == settings.EmptyLength ||
			!all(symbol.Declarations(), isOfPage)
	})
}

// isOfPage reports whether the library of TypeScript for a page has a declaration.
func isOfPage(declaration *shimast.Node) bool {
	file := sourceFileOf(declaration)

	return isPlatformFile(file) && strings.HasPrefix(path.Base(string(file.FileName())), pageLibrary)
}
