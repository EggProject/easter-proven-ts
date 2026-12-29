package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// nameUses is what the names of a file are used for, read in one walk. A
// question about one name that walks the code itself makes the analysis of a file
// with many names take the square of the time.
type nameUses struct {
	// places are where the code names a binding, in the order of the file.
	places map[*shimast.Symbol][]*shimast.Node
	// written are all identifiers outside of types by their text, also those that
	// declare a binding or name a member.
	written map[string][]*shimast.Node
	// escaping are the bindings named somewhere other than as the function that a
	// call calls.
	escaping map[*shimast.Symbol]bool
	// kept are the bindings named somewhere other than as a function whose
	// iterator is run to its end right there.
	kept map[*shimast.Symbol]bool
}

// usesIn are the uses of the names in a file.
func (analyzer *Analyzer) usesIn(file *shimast.SourceFile) *nameUses {
	if known, found := analyzer.nameUses[file]; found {
		return known
	}

	uses := &nameUses{
		places: map[*shimast.Symbol][]*shimast.Node{}, escaping: map[*shimast.Symbol]bool{},
		kept: map[*shimast.Symbol]bool{}, written: map[string][]*shimast.Node{},
	}
	analyzer.nameUses[file] = uses

	var read func(node *shimast.Node) bool

	read = func(node *shimast.Node) bool {
		if isTypeNode(node) {
			// A type runs nothing and holds no value.
			return false
		}

		if node.Kind == shimast.KindIdentifier {
			analyzer.addUse(uses, node)
		}

		node.ForEachChild(read)

		return false
	}
	file.AsNode().ForEachChild(read)

	return uses
}

func (analyzer *Analyzer) addUse(uses *nameUses, name *shimast.Node) {
	uses.written[name.Text()] = append(uses.written[name.Text()], name)

	if isDeclarationName(name) {
		return
	}

	symbol := analyzer.valueSymbol(name)
	if symbol == nil {
		return
	}

	uses.add(symbol, name)
}

func (uses *nameUses) add(symbol *shimast.Symbol, name *shimast.Node) {
	uses.places[symbol] = append(uses.places[symbol], name)

	if !isCallee(name) {
		uses.escaping[symbol] = true
	}

	if !isCallee(name) || !isIterated(outerParent(name).parent) {
		uses.kept[symbol] = true
	}
}

// namings are the places that can name a variable of the project, read in one walk through its
// files, in their order.
type namings struct {
	// written are the identifiers and the texts, also in types and declarations, by their text.
	written map[string][]naming
	// named are those of a text by what they name, once a question asked for the text.
	named map[string]map[*shimast.Symbol][]naming
}

// naming is one place and its number in the order of the project.
type naming struct {
	node  *shimast.Node
	order int
}

// placesNaming are all places in the files of the project that name a variable, a function or a
// class, under each of its names: also its declaration, imports, exports and types, in the order of
// the files. False means that they are not known, because code can reach it through the object of
// its module or namespace without naming it.
func (analyzer *Analyzer) placesNaming(symbol *shimast.Symbol) ([]*shimast.Node, bool) {
	symbol = analyzer.withoutAlias(symbol)

	names := analyzer.moduleNames()
	if names.given[symbol] {
		return nil, false
	}

	found := slices.Clone(analyzer.namingsUnder(symbol.Name())[symbol])
	for _, name := range names.others[symbol] {
		found = append(found, analyzer.namingsUnder(name)[symbol]...)
	}

	slices.SortFunc(found, func(first, second naming) int { return first.order - second.order })

	nodes := make([]*shimast.Node, settings.EmptyLength, len(found))
	for _, place := range found {
		nodes = append(nodes, place.node)
	}

	return nodes, true
}

// namingsUnder are the namings with a text, by what they name.
func (analyzer *Analyzer) namingsUnder(text string) map[*shimast.Symbol][]naming {
	if analyzer.namings == nil {
		analyzer.namings = analyzer.collectNamings(analyzer.isProjectFile)
	}

	known, found := analyzer.namings.named[text]
	if found {
		return known
	}

	known = map[*shimast.Symbol][]naming{}

	for _, place := range analyzer.namings.written[text] {
		if symbol := analyzer.valueSymbol(place.node); symbol != nil {
			known[symbol] = append(known[symbol], place)
		}
	}

	analyzer.namings.named[text] = known

	return known
}

// collectNamings reads the names in some of the files of the program.
func (analyzer *Analyzer) collectNamings(isRead func(file *shimast.SourceFile) bool) *namings {
	collected := &namings{written: map[string][]naming{}, named: map[string]map[*shimast.Symbol][]naming{}}
	order := settings.EmptyLength

	var read func(node *shimast.Node) bool

	read = func(node *shimast.Node) bool {
		if node.Kind == shimast.KindIdentifier || isWrittenText(node) {
			collected.written[node.Text()] = append(collected.written[node.Text()], naming{node: node, order: order})
			order++
		}

		node.ForEachChild(read)

		return false
	}

	for _, file := range analyzer.program.SourceFiles() {
		if isRead(file) {
			file.AsNode().ForEachChild(read)
		}
	}

	return collected
}

// objectName is a function, and a variable that it can name.
type objectName struct {
	function *shimast.Node
	symbol   *shimast.Symbol
}

// givesObject reports whether a function names a variable for an object, and
// not for a number, a text or another value that is none.
func (analyzer *Analyzer) givesObject(function *shimast.Node, symbol *shimast.Symbol) bool {
	asked := objectName{function: function, symbol: symbol}
	if known, found := analyzer.objectNames[asked]; found {
		return known
	}

	places := analyzer.usesIn(sourceFileOf(function)).places[symbol]
	analyzer.objectNames[asked] = slices.ContainsFunc(places, func(name *shimast.Node) bool {
		return inside(name, function) && analyzer.standsForObject(name)
	})

	return analyzer.objectNames[asked]
}

// standsForObject reports whether a name, with the members read from it, is an
// object.
func (analyzer *Analyzer) standsForObject(name *shimast.Node) bool {
	for isMemberAccess(name.Parent) && name.Parent.Expression() == name && !isCallee(name.Parent) {
		name = name.Parent
	}

	return analyzer.isReference(name)
}
