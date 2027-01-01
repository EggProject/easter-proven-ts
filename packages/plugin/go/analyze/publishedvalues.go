package analyze

import (
	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// publishedValues are the entities that code outside of the program can have: what a
// module exports, what the program hands to other code, throws or writes into an object of
// the library or of a package, as in globalThis.Math = item, and everything that can be
// reached from one of these over a member, a call or a new.
type publishedValues struct {
	tree *valueTree
	// named are the exported names that were added.
	named map[*shimast.Symbol]bool
	// isEverything says that the exports of a file are not known.
	isEverything bool
	// skipsResults leaves out what the functions of a module and the methods of its classes give
	// back: a call that still runs has not given its own values back.
	skipsResults bool
	// isFollowed says that addHanded has judged each value that outside itself holds.
	isFollowed bool
}

// canPublish reports whether code outside of the program can have an entity.
func (analyzer *Analyzer) canPublish(held *entity) bool {
	if analyzer.published == nil {
		analyzer.published = analyzer.findPublished(false, nil)
	}

	return analyzer.published.has(held)
}

func (found *publishedValues) has(held *entity) bool {
	return found.isEverything || found.tree.holds[held]
}

// findPublished finds the values that code outside of the program can have. isFromOutside says of a
// value from outside, when it is given, whether another program can give it at all.
func (analyzer *Analyzer) findPublished(
	skipsResults bool, isFromOutside func(held *entity) bool,
) *publishedValues {
	flow := analyzer.givenFlow()
	found := &publishedValues{
		tree: &valueTree{holds: map[*entity]bool{}, inOrder: nil}, named: map[*shimast.Symbol]bool{},
		isEverything: false, skipsResults: skipsResults, isFollowed: false,
	}
	found.addHanded(flow, isFromOutside)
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

// addHanded adds what the program hands to other code, and what it writes to values that other code has.
func (found *publishedValues) addHanded(flow *programFlow, isFromOutside func(held *entity) bool) {
	if isFromOutside == nil || flow.isLost() {
		found.tree.add(flow.given.kept)

		return
	}

	found.isFollowed = true

	for _, handed := range flow.given.handings {
		found.tree.add(handed.values)
	}

	for _, written := range flow.given.writes {
		if isFromOutside(written.owner) {
			found.tree.add(written.values)
		}
	}

	for name := range flow.given.unowned {
		found.tree.add(flow.cellOfMember(flow.outside, name))
	}
}

// addFile adds what a file gives to other code.
func (found *publishedValues) addFile(flow *programFlow, file *shimast.SourceFile) {
	if isJavaScriptFile(file) {
		found.isEverything = true

		return
	}

	if module := file.AsNode().Symbol(); module != nil {
		found.addExports(flow, module)
	} else {
		found.addScript(flow, file)
	}
}

// addScript adds every name that a script declares: it is one of the whole page
// (https://tc39.es/ecma262/multipage/ecmascript-language-scripts-and-modules.html#sec-globaldeclarationinstantiation).
func (found *publishedValues) addScript(flow *programFlow, script *shimast.SourceFile) {
	for _, local := range script.AsNode().Locals().All() {
		for _, declaration := range local.Declarations() {
			if name := declaration.Name(); name != nil {
				found.addSymbol(flow, flow.graph.analyzer.valueSymbol(name))
			}
		}
	}
}

// addExports adds what a module or a namespace exports. What a namespace declares without an
// export stays in the function that the compiler makes of it.
func (found *publishedValues) addExports(flow *programFlow, module *shimast.Symbol) {
	for _, symbol := range exportsOf(flow.graph.analyzer.checker, module) {
		found.addSymbol(flow, flow.graph.analyzer.withoutAlias(symbol))
	}
}

// addSymbol adds what an exported name stands for.
func (found *publishedValues) addSymbol(flow *programFlow, symbol *shimast.Symbol) {
	if symbol == nil || found.named[symbol] {
		return
	}

	found.named[symbol] = true
	found.tree.add(flow.variable(symbol))

	for _, declaration := range symbol.Declarations() {
		switch {
		case isCode(declaration):
			found.tree.add(flow.only(flow.function(declaration).held))
		case isClass(declaration):
			found.tree.add(flow.only(flow.class(declaration).held))
		case declaration.Kind == shimast.KindModuleDeclaration && !flow.isForeign(declaration):
			found.addExports(flow, symbol)
		default:
		}
	}
}

// addReached adds what code that has an entity can get from it.
func (found *publishedValues) addReached(flow *programFlow, held *entity) {
	flow.eachOwner(held, map[*entity]bool{}, func(owner *entity) {
		found.tree.add(flow.only(owner))

		if owner != flow.outside || !found.isFollowed {
			found.tree.add(owner.every)
		}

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
