package analyze

import (
	"iter"
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
)

// capturedName is a name through which a nested function reaches a value of the
// function walked. at is the name itself, or the name of the local function that
// reaches it for the nested one.
type capturedName struct {
	name *shimast.Node
	at   *shimast.Node
}

// captures returns the names in a nested function that stand for bindings of
// the function walked, also those the local functions it names capture: calling
// such a function uses them. A name counts by its declaration, which can stand
// behind the nested function.
func (walker *ownershipWalker) captures(node *shimast.Node) []capturedName {
	if known, found := walker.capturedNames[node]; found {
		return known
	}

	var found []capturedName

	walker.reached(node, nil, map[*shimast.Node]bool{node: true}, func(function, through *shimast.Node) bool {
		if !walker.namesObjects(function) {
			return false
		}

		found = append(found, walker.namesFromAround(function, node, through)...)

		return true
	})
	walker.capturedNames[node] = found

	return found
}

// namesFromAround are the names in a function that stand for something declared
// around a nested function. through is the name by which the nested one reaches
// the function, or nil.
func (walker *ownershipWalker) namesFromAround(function, nested, through *shimast.Node) []capturedName {
	var found []capturedName

	for _, name := range walker.namesIn(function).bindings {
		if isThisOrSuper(name) || walker.isDeclaredAround(walker.symbolOf(name), nested) {
			found = append(found, capturedName{name: name, at: eitherNode(through, name)})
		}
	}

	return found
}

// functionNames are the names in the code of a nested function that stand for
// something around it.
type functionNames struct {
	// bindings are the variables and the parameters, and this.
	bindings []*shimast.Node
	// functions are the local functions and classes, each by its first name there.
	functions []localName
}

// localName is a name that stands for a local function or a class.
type localName struct {
	name     *shimast.Node
	function *shimast.Node
}

// addFunction adds a local function that a name stands for, once.
func (names *functionNames) addFunction(name, function *shimast.Node) {
	isKnown := slices.ContainsFunc(names.functions, func(local localName) bool { return local.function == function })
	if function != nil && !isKnown {
		names.functions = append(names.functions, localName{name: name, function: function})
	}
}

// namesIn reads the names in the code of a nested function once: many functions
// can reach it.
func (walker *ownershipWalker) namesIn(function *shimast.Node) *functionNames {
	if known, found := walker.functionNames[function]; found {
		return known
	}

	names := &functionNames{bindings: nil, functions: nil}
	walker.functionNames[function] = names

	var read func(node *shimast.Node) bool

	read = func(node *shimast.Node) bool {
		// The computed name of a method is read where the method is made.
		if isTypeNode(node) || node == function.Name() {
			return false
		}

		if name := walker.capturedIdentifier(node, function); name != nil {
			names.bindings = append(names.bindings, name)
		}

		names.addFunction(node, walker.localFunctionAt(node))

		node.ForEachChild(read)

		return false
	}
	function.ForEachChild(read)

	return names
}

// reached visits a nested function and the local functions it names, itself or
// through others. through is the name by which the first one reaches the code
// visited, or nil in its own code. visit reports whether to go on to the local
// functions that the code names.
func (walker *ownershipWalker) reached(
	function, through *shimast.Node, seen map[*shimast.Node]bool,
	visit func(function, through *shimast.Node) bool,
) {
	if !visit(function, through) {
		return
	}

	for _, local := range walker.namesIn(function).functions {
		if !seen[local.function] {
			seen[local.function] = true
			walker.reached(local.function, eitherNode(through, local.name), seen, visit)
		}
	}
}

// namesObjects reports whether a nested function, or a local function it names,
// also through others, names something that can be an object. The rules say
// nothing about numbers and texts, and many functions that name one another
// need not be walked for each of them to find that. A summary counts every name:
// it records what happens to each argument.
func (walker *ownershipWalker) namesObjects(function *shimast.Node) bool {
	if walker.summary != nil {
		return true
	}

	if known, found := walker.namingObjects[function]; found {
		return known
	}

	searchComponents(function, walker.functionsNamedIn,
		func(current *shimast.Node) bool {
			_, found := walker.namingObjects[current]

			return found
		},
		func(component []*shimast.Node) {
			names := slices.ContainsFunc(component, func(member *shimast.Node) bool {
				others := walker.namesIn(member).functions

				return slices.ContainsFunc(walker.namesIn(member).bindings, walker.canBeObject) ||
					slices.ContainsFunc(others, func(other localName) bool {
						return walker.namingObjects[other.function]
					})
			})
			for _, member := range component {
				walker.namingObjects[member] = names
			}
		})

	return walker.namingObjects[function]
}

func (walker *ownershipWalker) functionsNamedIn(function *shimast.Node) iter.Seq[*shimast.Node] {
	return func(yield func(*shimast.Node) bool) {
		for _, local := range walker.namesIn(function).functions {
			if !yield(local.function) {
				return
			}
		}
	}
}

// canBeObject reports whether the variable that a name stands for can hold an
// object: its type says so, or the name was given holders although it does not.
func (walker *ownershipWalker) canBeObject(name *shimast.Node) bool {
	if isThisOrSuper(name) {
		return true
	}

	symbol := walker.symbolOf(name)

	return symbol == nil || walker.holdingNames[symbol] || walker.analyzer.isMisled(name) ||
		walker.analyzer.isReferenceType(walker.analyzer.checker.GetTypeOfSymbol(symbol))
}

// holdsObject records that a name was given the holders of an object. What was
// found out about the functions that name it can have relied on its type.
func (walker *ownershipWalker) holdsObject(symbol *shimast.Symbol) {
	if walker.holdingNames[symbol] ||
		walker.analyzer.isReferenceType(walker.analyzer.checker.GetTypeOfSymbol(symbol)) {
		return
	}

	walker.holdingNames[symbol] = true
	clear(walker.namingObjects)
	clear(walker.capturedNames)
}

func isThisOrSuper(node *shimast.Node) bool {
	return node.Kind == shimast.KindThisKeyword || node.Kind == shimast.KindSuperKeyword
}

// eitherNode is the first of two nodes that is there.
func eitherNode(first, second *shimast.Node) *shimast.Node {
	if first != nil {
		return first
	}

	return second
}

// localFunctionAt is the function or the class written in the function walked
// that a name always stands for, or nil.
func (walker *ownershipWalker) localFunctionAt(name *shimast.Node) *shimast.Node {
	if name.Kind != shimast.KindIdentifier || isDeclarationName(name) {
		return nil
	}

	symbol := walker.symbolOf(name)
	if symbol == nil || symbol.ValueDeclaration() == nil {
		return nil
	}

	function := walker.analyzer.functionOfSymbol(symbol)
	if isClass(symbol.ValueDeclaration()) {
		function = symbol.ValueDeclaration()
	}

	if function == nil || function == walker.function || !walker.hasInside(function) {
		return nil
	}

	return function
}

// hasInside reports whether a node stands in the code walked.
func (walker *ownershipWalker) hasInside(node *shimast.Node) bool {
	if walker.function == nil {
		return sourceFileOf(node) == walker.file
	}

	return inside(node, walker.function)
}

// capturedIdentifier is the name a node in a nested function reads a binding of
// the function walked through, or the this of the function walked, or nil.
func (walker *ownershipWalker) capturedIdentifier(node, function *shimast.Node) *shimast.Node {
	switch node.Kind {
	case shimast.KindThisKeyword, shimast.KindSuperKeyword:
		return walker.capturedThis(node)
	case shimast.KindIdentifier:
		if !isDeclarationName(node) && walker.isDeclaredAround(walker.symbolOf(node), function) {
			return node
		}
	default:
	}

	return nil
}

// isDeclaredAround reports whether a name is a variable or a parameter of the
// function walked that is declared outside a function nested in it.
func (walker *ownershipWalker) isDeclaredAround(symbol *shimast.Symbol, function *shimast.Node) bool {
	own := walker.holderOf(symbol)
	if own == nil || own.kind == holderOuter || walker.function == nil &&
		own.kind == holderUnknown {
		return false
	}

	return !inside(own.symbol.ValueDeclaration(), function)
}

// isCapturedName reports whether a name stands for a variable that the function
// walked captured from the function around it.
func (walker *ownershipWalker) isCapturedName(name *shimast.Node) bool {
	own := walker.holderOf(walker.symbolOf(name))

	return own != nil && own.isCaptured()
}

// capturedThis is a this keyword that names the this of the function walked,
// or nil.
func (walker *ownershipWalker) capturedThis(node *shimast.Node) *shimast.Node {
	if walker.function != nil && thisOwner(node) == walker.function {
		return node
	}

	return nil
}

// reaches reports whether a nested function calls or names another local
// function, itself or through others.
func (walker *ownershipWalker) reaches(function, other *shimast.Node) bool {
	if function == nil || other == nil {
		return false
	}

	seen := map[*shimast.Node]bool{}
	walker.reached(function, nil, seen, func(*shimast.Node, *shimast.Node) bool { return true })

	return seen[other]
}

// namesLocal handles a name that stands for a local function: calling it, or
// giving it away, uses what it captures, so that must not have been moved. What
// the function itself holds is moved into it. A declared function that can run
// later holds its values from its first use as a value on: the declaration can
// stand behind it, also where no path goes on.
func (walker *ownershipWalker) namesLocal(name *shimast.Node) {
	function := walker.localFunctionAt(name)
	if function == nil {
		return
	}

	captured := walker.captures(function)

	for _, current := range captured {
		walker.usedThrough(name, current.name, function)
	}

	placed := outerParent(name)
	isCalled := placed.parent != nil && (placed.parent.Kind == shimast.KindCallExpression ||
		placed.parent.Kind == shimast.KindNewExpression) && placed.parent.Expression() == placed.child

	if !isCalled && walker.function != nil && function.Kind == shimast.KindFunctionDeclaration &&
		walker.holdsLater(function) {
		walker.capturedByLaterFunction(function, name, captured)

		return
	}

	walker.capturedInside(function, name)
}

// usedThrough checks a value that a local function uses when its name is used.
func (walker *ownershipWalker) usedThrough(name, captured, function *shimast.Node) {
	holders := walker.capturedHolders(captured)

	if walker.summary != nil {
		walker.usedAfterAwait(holders)

		return
	}

	if walker.reported[name] || !walker.analyzer.isReference(captured) {
		return
	}

	for _, current := range holders {
		record, moved := walker.state.moved.get(current)
		if moved && !walker.holdsAlready(function, record.by) && !holdsThrough(holders, record.element) {
			walker.reportUseAfterMove(name, nodeText(walker.file, captured)+", which "+
				nodeText(walker.file, name)+" uses,", &record)

			return
		}
	}
}

// holdsAlready reports whether the function that a value was moved into is the
// one that uses it now, a function that one calls, or one written in it: then
// there is no second holder.
func (walker *ownershipWalker) holdsAlready(function, by *shimast.Node) bool {
	return by != nil && (inside(by, function) || walker.reaches(function, by))
}

// releasedVariable is a variable that a function which can run later captured,
// and where the function was made or first given away.
type releasedVariable struct {
	place  *shimast.Node
	record moveRecord
}

// capturedAgain handles a variable that gets a value while a function holds the
// variable that can run later: the value moves into that function. A
// declaration makes a new variable, which a function captured only when it was
// written before the declaration, and not in an earlier iteration of a loop.
func (walker *ownershipWalker) capturedAgain(name *shimast.Node, symbol *shimast.Symbol) {
	variable, released := walker.state.released.get(symbol)
	if !released {
		return
	}

	if declaration := symbol.ValueDeclaration(); declaration.Name() == name && comesBefore(name, variable.place) {
		walker.state.released.remove(symbol)

		return
	}

	mutable := slices.DeleteFunc(walker.symbolHolders(symbol), func(current *holder) bool { return !current.mutable })
	walker.moveInto(name, mutable, &variable.record, "capture a new object with the same fields")
}

// capturedResults are the holders of what the result of a local function can
// be, hold or be a part of because the function captured it.
func (walker *ownershipWalker) capturedResults(function *shimast.Node) []*holder {
	if function == nil || function == walker.function || !walker.hasInside(function) {
		return nil
	}

	around := walker.analyzer.effectsOf(function).surrounding
	if !around.returned {
		return nil
	}

	holders := walker.capturedObjects(function)
	if around.enclosed {
		walker.encloses(holders)
	}

	return holders
}

// capturedObjects are the holders of the objects a function captures.
func (walker *ownershipWalker) capturedObjects(function *shimast.Node) []*holder {
	var holders []*holder

	for _, current := range walker.captures(function) {
		if walker.analyzer.isReference(current.name) {
			holders = unionOfHolders(holders, walker.capturedHolders(current.name))
		}
	}

	return holders
}

func (walker *ownershipWalker) encloses(holders []*holder) {
	for _, current := range holders {
		walker.enclosed[current.ofBinding()] = true
	}
}

// throwsCaptured records what a local function can throw that it captured.
func (walker *ownershipWalker) throwsCaptured(function *shimast.Node) {
	if function != nil && function != walker.function && walker.hasInside(function) &&
		walker.analyzer.effectsOf(function).surrounding.thrown {
		walker.throws(walker.capturedObjects(function))
	}
}

// isAsync reports whether a function is declared with async.
func isAsync(function *shimast.Node) bool {
	return shimast.IsFunctionLike(function) && function.ModifierFlags()&shimast.ModifierFlagsAsync != noFlags
}
