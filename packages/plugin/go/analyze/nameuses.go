package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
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
	// call calls, or as a callback of the standard library.
	escaping map[*shimast.Symbol]bool
	// callbacks are where a binding is named as a callback that a function of the
	// standard library runs before it returns.
	callbacks map[*shimast.Symbol][]*shimast.Node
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
		callbacks: map[*shimast.Symbol][]*shimast.Node{},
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

	if analyzer.isCallback(name) {
		uses.callbacks[symbol] = append(uses.callbacks[symbol], name)
	} else if !isCallee(name) {
		uses.escaping[symbol] = true
	}
}

func (uses *nameUses) add(symbol *shimast.Symbol, name *shimast.Node) {
	uses.places[symbol] = append(uses.places[symbol], name)

	if !isCallee(name) || !isIterated(outerParent(name).parent) {
		uses.kept[symbol] = true
	}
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
