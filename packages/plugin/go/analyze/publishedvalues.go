package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// publishedValues are the entities that code outside of the program can have: what a
// module exports, what the program hands to other code, throws or writes into an object of
// the library or of a package, as in globalThis.Math = item, and everything that can be
// reached from one of these over a member, a call or a new.
type publishedValues struct {
	tree *valueTree
	// isEverything says that the exports of a file are not known.
	isEverything bool
	// skipsResults leaves out what the functions of a module and the methods of its classes give
	// back: a call that still runs has not given its own values back.
	skipsResults bool
}

// canPublish reports whether code outside of the program can have an entity.
func (analyzer *Analyzer) canPublish(held *entity) bool {
	if analyzer.published == nil {
		analyzer.published = analyzer.findPublished(false)
	}

	return analyzer.published.has(held)
}

func (found *publishedValues) has(held *entity) bool {
	return found.isEverything || found.tree.holds[held]
}

func (analyzer *Analyzer) findPublished(skipsResults bool) *publishedValues {
	flow := analyzer.givenFlow()
	found := &publishedValues{
		tree: &valueTree{holds: map[*entity]bool{}, inOrder: nil}, isEverything: false, skipsResults: skipsResults,
	}
	found.tree.add(flow.given.kept)
	found.tree.add(flow.thrown)
	found.addReached(flow, flow.anyLibrary)

	if flow.global != nil {
		found.addReached(flow, flow.global)
	}

	for _, shared := range flow.library {
		found.addReached(flow, shared)
	}

	for _, file := range analyzer.followedFiles() {
		found.addFile(flow, file)
	}

	for index := settings.FirstElement; !found.isEverything && index < len(found.tree.inOrder); index++ {
		found.addReached(flow, found.tree.inOrder[index])
	}

	return found
}

// addFile adds what a file exports. Every name of a script is one of the whole page.
func (found *publishedValues) addFile(flow *programFlow, file *shimast.SourceFile) {
	module := file.AsNode().Symbol()
	if module == nil || isJavaScriptFile(file) {
		found.isEverything = true

		return
	}

	checker := flow.graph.analyzer.checker

	exported := shimchecker.Checker_getExportsOfModule(checker, module)
	if whole := module.Exports().Get(exportEquals); whole != nil {
		exported = append(slices.Clone(exported), whole)
	}

	for _, symbol := range exported {
		found.addSymbol(flow, checker.SkipAlias(symbol))
	}
}

// addSymbol adds what an exported name stands for.
func (found *publishedValues) addSymbol(flow *programFlow, symbol *shimast.Symbol) {
	found.tree.add(flow.variable(symbol))

	for _, declaration := range symbol.Declarations() {
		switch {
		case isCode(declaration):
			found.tree.add(flow.only(flow.function(declaration).held))
		case isClass(declaration):
			found.tree.add(flow.only(flow.class(declaration).held))
		case declaration.Kind == shimast.KindModuleDeclaration:
			found.isEverything = found.isEverything || !flow.isForeign(declaration)
		default:
		}
	}
}

// addReached adds what code that has an entity can get from it.
func (found *publishedValues) addReached(flow *programFlow, held *entity) {
	flow.eachOwner(held, map[*entity]bool{}, func(owner *entity) {
		found.tree.add(flow.only(owner))
		found.tree.add(owner.every)
		found.tree.add(owner.getters)
	})

	switch {
	case held.node == nil:
	case held.kind == functionEntity:
		made := flow.function(held.node)
		if !found.skipsResults || outerFunction(held.node) != nil {
			found.tree.add(made.result)
		}

		found.tree.add(made.yields)
		found.tree.add(flow.only(made.iterator))
	case held.kind == classEntity:
		found.tree.add(flow.only(flow.class(held.node).instance))
	default:
	}
}
