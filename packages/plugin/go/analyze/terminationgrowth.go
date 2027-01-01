package analyze

import (
	"maps"
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// growth is what the code of a loop can make larger. The size of such a value is
// no limit for the loop, because the limit moves away with every element. Code
// that the search does not know can make everything larger, so a kind of syntax
// that is not named here counts as such code.
type growth struct {
	analyzer *Analyzer
	// loop is the loop whose code is searched.
	loop *shimast.Node
	// functions are the functions of the project that the loop calls, and hidden the
	// ones that run because a value has them (inHidden). isHidden says that the search
	// is there.
	functions map[*shimast.Node]bool
	hidden    map[*shimast.Node]bool
	// captured are the enlarged variables that hidden code names from outside: an
	// earlier call can have declared them.
	captured map[*shimast.Symbol]bool
	// places are the expressions that name an enlarged variable where its list gets an
	// element.
	places map[*shimast.Symbol][]*shimast.Node
	// enlarged are the variables whose value can get a further element.
	enlarged map[*shimast.Symbol]bool
	// fields are the fields of this whose list can get a further element, and that
	// never give it to anything else.
	fields map[*shimast.Symbol]bool
	// ownFields are the expressions that read these fields where the list gets an element.
	ownFields []*shimast.Node
	// placeText are the variables whose value can lose an element.
	placeText map[*shimast.Symbol]bool
	// lostBy are the expressions of all lists that can lose an element.
	lostBy []*shimast.Node
	// inBounds are the expressions of the lists that get an element at an index which the
	// condition of a loop keeps below the length.
	inBounds []*shimast.Node
	// atNumber are the writes to elements of a variable at a number that the code names.
	// They make a list at most as long as this number says, but put an element back into
	// one that lost it (keepsEmptied).
	atNumber map[*shimast.Symbol][]*shimast.Node
	// numbered are all writes to elements at a number that the code names, also those to a
	// list that no variable holds.
	numbered []*shimast.Node
	// written are the places that the loop gives another value (terminationwrites.go).
	written []writtenPlace
	// limits are the values that the emitted code checks in every round, because the
	// loop ends only when this code does not move them.
	limits map[*shimast.Node]limitGuard
	// initializers are the values of the fields of the classes that the loop makes
	// objects of.
	initializers []*shimast.Node
	// readers are the parts of the readers of a generator that run between two of its elements.
	readers []*shimast.Node
	// moved are the lists whose elements a method or a new length puts at other positions,
	// replaces or takes away: the element at one position can be another one after it.
	moved []*shimast.Node
	// unnamed are the lists that get an element and that no variable names, such as
	// groups.get(key) of a Map that the function makes.
	unnamed []*shimast.Node
	// reached are the lists that get an element and that another object holds, such as
	// basket.prices or groups[key].
	reached  []*shimast.Node
	isHidden bool
	// replaced says that a variable, a Set or a Map can get larger, so that a
	// result calculated from it can too.
	replaced bool
	// unknown says that code runs that the search does not know.
	unknown bool
	// skipsGiven says that the search leaves out what a function does that code outside of the program
	// gives, and what other code does while the loop waits. callsGiven says that it has left out such a
	// function, and waits that it has left out such a wait.
	skipsGiven bool
	callsGiven bool
	waits      bool
	// foreign says that code can run in the loop that the program does not show, such
	// as a setter of an object that another program gives.
	foreign bool
	// isShorteningPath says that a list which no variable holds can lose an element.
	isShorteningPath bool
}

// growthIn searches the code of a loop.
func (analyzer *Analyzer) growthIn(loop *shimast.Node) *growth {
	if known, found := analyzer.growths[loop]; found {
		return known
	}

	found := analyzer.searchGrowth(loop, false)
	analyzer.growths[loop] = found

	return found
}

// growthWithoutGiven is growthIn without what the functions do that code outside of the program
// gives, and without what other code does at an await of the loop.
func (analyzer *Analyzer) growthWithoutGiven(loop *shimast.Node) *growth {
	if known, found := analyzer.otherGrowths[loop]; found {
		return known
	}

	found := analyzer.searchGrowth(loop, true)
	analyzer.otherGrowths[loop] = found

	return found
}

// searchGrowth is growthIn for a loop that was not searched yet.
func (analyzer *Analyzer) searchGrowth(loop *shimast.Node, skipsGiven bool) *growth {
	found := &growth{
		analyzer:     analyzer,
		loop:         loop,
		functions:    map[*shimast.Node]bool{},
		hidden:       map[*shimast.Node]bool{},
		isHidden:     false,
		initializers: nil,
		readers:      nil,
		captured:     map[*shimast.Symbol]bool{},
		places:       map[*shimast.Symbol][]*shimast.Node{},
		moved:        nil,
		unnamed:      nil,
		reached:      nil,
		enlarged:     map[*shimast.Symbol]bool{},
		fields:       map[*shimast.Symbol]bool{},
		ownFields:    nil,
		placeText:    map[*shimast.Symbol]bool{},
		lostBy:       nil,
		inBounds:     nil,
		atNumber:     map[*shimast.Symbol][]*shimast.Node{},
		numbered:     nil,
		written:      nil,

		isShorteningPath: false,
		replaced:         false,
		unknown:          false,
		skipsGiven:       skipsGiven,
		callsGiven:       false,
		waits:            false,
		foreign:          !analyzer.runsNoOtherCode(loop),
		limits:           map[*shimast.Node]limitGuard{},
	}

	if loop.Kind == shimast.KindCallExpression {
		found.inFunction(skipOuter(loop.Arguments()[settings.FirstArgument]))
	} else {
		found.search(loop)
	}

	for _, list := range found.inBounds {
		if found.unknown || analyzer.isAssignedIn(analyzer.variableOf(list), loop) || found.canLoseElement(list) {
			found.enlarge(list)
		}
	}

	return found
}

// leavesOut reports whether the search has left out code that can make a list longer in every round.
func (found *growth) leavesOut() bool { return found.callsGiven || found.waits }

// isNone reports whether nothing at all gets larger in the loop.
func (found *growth) isNone() bool {
	return !found.unknown && !found.replaced &&
		len(found.enlarged) == settings.EmptyLength && len(found.fields) == settings.EmptyLength &&
		len(found.unnamed) == settings.EmptyLength && len(found.reached) == settings.EmptyLength &&
		len(found.written) == settings.EmptyLength
}

// search looks at a node and what runs with it. A function that is written there
// runs only when it is called.
func (found *growth) search(node *shimast.Node) {
	if isTypeNode(node) || shimast.IsFunctionLike(node) {
		return
	}

	found.inNode(node)

	if assigned := assignedExpression(node); assigned != nil && assigned.Kind != shimast.KindVariableDeclarationList {
		forEachTarget(assigned, found.inTarget)
	}

	node.ForEachChild(func(part *shimast.Node) bool {
		found.search(part)

		return false
	})
}

// inFunction searches the code of a function that runs, once.
func (found *growth) inFunction(function *shimast.Node) {
	if !found.enters(function) {
		return
	}

	// The steps of a generator run no other code than its body, whenever they run.
	if function.ModifierFlags()&shimast.ModifierFlagsAsync != noFlags || function.Body() == nil {
		found.unknown = true

		return
	}

	found.inBody(function)
}

// inCalled is inFunction for a function that a call names. One that is async runs until
// its first await in the call. What stands behind it runs only when the loop waits, and
// an await in the loop itself is code that the search does not know, so to search all
// of the function is more than enough. A generator runs its code step by step later.
func (found *growth) inCalled(function *shimast.Node) {
	if function.ModifierFlags()&shimast.ModifierFlagsAsync == noFlags || makesGenerator(function) ||
		function.Body() == nil {
		found.inFunction(function)

		return
	}

	if !found.enters(function) {
		return
	}

	// What the function gives back or waits for is asked for then at once.
	for _, name := range settledMembers() {
		found.inAccessors(name, readAccess)
	}

	found.inBody(function)
}

// settledMembers are the fields that await and the end of an async function read at
// once from a value, before other code runs
// (https://tc39.es/ecma262/multipage/control-abstraction-objects.html#sec-promise-resolve-functions).
func settledMembers() []string {
	return []string{constructorMember, thenMethod}
}

// enters reports whether the code of a function or a class still has to be searched,
// and records that it was.
func (found *growth) enters(function *shimast.Node) bool {
	searched := found.functions
	if found.isHidden {
		searched = found.hidden
	}

	if searched[function] {
		return false
	}

	searched[function] = true

	return true
}

// runs reports whether a node stands in code outside of the loop that runs with it.
func (found *growth) runs(node *shimast.Node) bool {
	return found.isSearched(outerFunction(node)) || found.isInInitializer(node) ||
		slices.ContainsFunc(found.readers, func(code *shimast.Node) bool { return isInside(node, code) })
}

func (found *growth) isInInitializer(node *shimast.Node) bool {
	return slices.ContainsFunc(found.initializers, func(initializer *shimast.Node) bool {
		return isInside(node, initializer)
	})
}

// isSearched reports whether the loop runs a function outside of it.
func (found *growth) isSearched(function *shimast.Node) bool {
	return found.functions[function] || found.hidden[function]
}

// inBody searches the code of a function, with the patterns and the default values of its
// parameters.
func (found *growth) inBody(function *shimast.Node) {
	for _, pattern := range parameterPatterns(function) {
		found.inNode(pattern)
	}

	for _, code := range append(parameterCode(function), function.Body()) {
		if code != nil {
			found.search(code)
		}
	}
}

// inNode records what a node does without its parts.
func (found *growth) inNode(node *shimast.Node) {
	switch node.Kind {
	case shimast.KindCallExpression:
		found.inCall(node)
	case shimast.KindNewExpression:
		found.inNew(node)
	case shimast.KindPropertyAccessExpression:
		found.inMember(node)
	case shimast.KindElementAccessExpression, shimast.KindSpreadAssignment:
		found.inMembers(node, node.Expression())
		found.inConversion(node)
	case shimast.KindObjectBindingPattern:
		found.inMembers(node, node)
	case shimast.KindObjectLiteralExpression:
		found.inLiteral(node)
	case shimast.KindDeleteExpression:
		found.inDeletion(node)
	default:
		if found.runsUnseenCode(node) {
			found.unknown = true
		} else {
			found.inConversion(node)
		}
	}
}

// inConversion searches what a node runs when it turns an object into a text or a number.
func (found *growth) inConversion(node *shimast.Node) {
	if found.analyzer.runsConversion(node) {
		found.inPlace(node)
	}
}

// inDeletion records that a field is gone, so that a value which the object inherits can
// stand there. The access searches a Proxy
// (https://tc39.es/ecma262/multipage/ecmascript-language-expressions.html#sec-delete-operator).
func (found *growth) inDeletion(node *shimast.Node) {
	found.writes(skipOuter(node.Expression()))
}

// inLiteral searches the getters that a pattern such as ({ price: last } = box) runs.
func (found *growth) inLiteral(literal *shimast.Node) {
	for _, name := range found.analyzer.namesReadBy(literal) {
		switch {
		case name.node.Kind == shimast.KindSpreadAssignment:
			found.inRest(assignedValue(literal))
		case name.symbol == nil || isDeclaredOutside(name.symbol) && !found.analyzer.isGlobalLibrary(name.node):
			found.unknown = true
		default:
			found.inAccessors(name.symbol.Name(), readAccess)
		}
	}
}

// inRest searches the getters that ...rest runs in a pattern that takes a value apart, which can
// be nil.
func (found *growth) inRest(object *shimast.Node) {
	if object == nil || saysNothing(found.analyzer.checker.GetTypeAtLocation(object)) {
		found.unknown = true

		return
	}

	found.inHidden(found.analyzer.accessorsCopied(object))
}

// runsUnseenCode reports whether a node, without its parts, runs code that the search
// does not know.
func (found *growth) runsUnseenCode(node *shimast.Node) bool {
	switch node.Kind {
	case shimast.KindSuperKeyword:
		return !callsBaseClass(node.Parent)
	case shimast.KindAwaitExpression:
		return !found.waitsLater(node) && !found.leavesOutWait(node)
	case shimast.KindYieldExpression:
		return !found.yieldsInside(node)
	case shimast.KindClassDeclaration, shimast.KindClassExpression:
		return !makesPlainClass(node)
	case shimast.KindDecorator, shimast.KindImportKeyword, shimast.KindWithStatement:
		return true
	default:
		return runsUnknownCode(node) || found.analyzer.runsForeignIterator(node) || found.analyzer.takesApart(node)
	}
}

// makesPlainClass reports whether the evaluation of a class only makes the class: it extends
// nothing, and nothing of it is static, decorated or has a calculated name. The code of its members
// runs where something is made from it or calls them
// (https://tc39.es/ecma262/multipage/ecmascript-language-functions-and-classes.html#sec-runtime-semantics-
// classdefinitionevaluation).
func makesPlainClass(class *shimast.Node) bool {
	const runsAtOnce = shimast.ModifierFlagsStatic | shimast.ModifierFlagsDecorator

	return extendedClass(class) == nil && class.ModifierFlags()&runsAtOnce == noFlags &&
		!slices.ContainsFunc(class.Members(), func(member *shimast.Node) bool {
			return member.Kind == shimast.KindClassStaticBlockDeclaration ||
				member.ModifierFlags()&runsAtOnce != noFlags ||
				member.Name() != nil && member.Name().Kind == shimast.KindComputedPropertyName
		})
}

// runsForeignIterator reports whether a node takes the elements of a value whose iterator
// is not known to be the one of the library.
func (analyzer *Analyzer) runsForeignIterator(node *shimast.Node) bool {
	if !analyzer.runsIterator(node) {
		return false
	}

	if node.Kind == shimast.KindArrayBindingPattern {
		return !analyzer.takesFirstPlainly(node)
	}

	if node.Kind != shimast.KindSpreadElement && node.Kind != shimast.KindForOfStatement {
		return true
	}

	// The search reads the code of a generator at its call.
	return !analyzer.stepsPlainly(node.Expression()) && !analyzer.givesListIterator(node.Expression()) &&
		analyzer.calledGenerator(skipOuter(node.Expression())) == nil
}

// yieldsInside reports whether a yield gives an element to code that the search knows: it
// stands in a generator that the loop calls, or in the one around the loop, when the program shows
// every reader of it. yield* reads another value, whose steps are not known here.
func (found *growth) yieldsInside(node *shimast.Node) bool {
	function := outerFunction(node)
	if function == outerFunction(found.loop) {
		return found.yieldsToReaders(node)
	}

	return node.AsYieldExpression().AsteriskToken == nil && found.isSearched(function) &&
		!isInside(found.loop, function) && !isInside(function, found.loop)
}

// waitsLater reports whether an await stands in an async function that the loop calls,
// and not in the loop or the function around it: then the rounds go on without it. What
// the function waits for has to be a value of a known type of the project or a Promise.
func (found *growth) waitsLater(wait *shimast.Node) bool {
	function := outerFunction(wait)

	return found.isSearched(function) && !isInside(found.loop, function) &&
		!isInside(function, found.loop) && found.analyzer.isKnownValue(wait.Expression())
}

// leavesOutWait reports whether the search leaves out what other code does at an await of the loop,
// and notes it. What the await reads from its value runs in the loop, so it is searched.
func (found *growth) leavesOutWait(wait *shimast.Node) bool {
	if !found.skipsGiven || !found.analyzer.isKnownValue(wait.Expression()) {
		return false
	}

	found.waits = true

	for _, name := range settledMembers() {
		found.inAccessors(name, readAccess)
	}

	return true
}

// saysNothing reports whether a type does not say what a value is.
func saysNothing(current *shimchecker.Type) bool {
	return current == nil || current.Flags()&(shimchecker.TypeFlagsAny|shimchecker.TypeFlagsUnknown) != noFlags
}

// isKnownValue reports whether a value is no object, or one whose type the project or
// the library declares.
func (analyzer *Analyzer) isKnownValue(expression *shimast.Node) bool {
	current := analyzer.checker.GetTypeAtLocation(expression)
	if saysNothing(current) {
		return false
	}

	return isPrimitiveType(current) || current.Symbol() != nil &&
		!slices.ContainsFunc(current.Symbol().Declarations(), func(declaration *shimast.Node) bool {
			return sourceFileOf(declaration).IsDeclarationFile && !isStandardLibraryFile(sourceFileOf(declaration))
		})
}

// inMember searches the getters and setters that reading or writing a field can
// run. An interface does not say whether the object has one, so every one of the
// program with this name counts. The code of a package is not known, and neither is
// what a field of the platform outside of a page does when it is written. An object of another program
// can have an accessor that makes a list longer: the emitted code checks the limits of
// the loop for that (checksLimit).
func (found *growth) inMember(access *shimast.Node) {
	analyzer := found.analyzer
	object, name := access.Expression(), access.Name()

	symbol := analyzer.checker.GetSymbolAtLocation(name)
	if symbol == nil {
		found.unknown = true

		return
	}

	switch {
	case analyzer.isPrimitive(object) || analyzer.namesMemberOfList(access):
	case !isDeclaredOutside(symbol):
		found.inHidden(analyzer.accessorsNamed(name.Text(), accessOf(access), object))
	case callOf(access) != nil:
	case analyzer.writesCode(access):
		found.inPlace(access)
	default:
		found.unknown = found.unknown || analyzer.runsUnknown(access)
	}
}

// runsUnknown reports whether reading or writing a member that the project does not declare can
// run code that nobody knows, or an accessor of the project with this name.
func (analyzer *Analyzer) runsUnknown(access *shimast.Node) bool {
	return isWriteTarget(access) && !analyzer.writesPage(access) || !analyzer.isGlobalLibrary(access.Name()) ||
		len(analyzer.accessorsNamed(access.Name().Text(), accessOf(access), access.Expression())) > settings.EmptyLength
}

// namesMemberOfList reports whether an access reads a member of a list, the size of a Set or a Map,
// or the length of what can be a list or a text: only what replacedOperationOf finds gives it another
// one.
func (analyzer *Analyzer) namesMemberOfList(access *shimast.Node) bool {
	object := access.Expression()

	return analyzer.isArrayLike(analyzer.checker.GetTypeAtLocation(object)) ||
		access.Name().Text() == lengthProperty && analyzer.hasLengthOfList(object) ||
		isSizeRead(access) && !isWriteTarget(access) && analyzer.isKeyedCollection(object) &&
			analyzer.replacedOperationOf(object) == ""
}

func (found *growth) inAccessors(name string, access memberAccess) {
	found.inHidden(found.analyzer.accessorsNamed(name, access, nil))
}

// inHidden searches functions that run because a value has them. An earlier call can
// have made this value: a variable that such code names from outside is then the one of
// the earlier call, and its list can be the one that is read now.
func (found *growth) inHidden(functions []*shimast.Node) {
	wasHidden := found.isHidden
	found.isHidden = true

	for _, function := range functions {
		found.inFunction(function)
	}

	found.isHidden = wasHidden
}

// inMembers does the same for the fields that a node reads or writes without naming
// one, such as box[name], { ...box } or a pattern.
func (found *growth) inMembers(node, object *shimast.Node) {
	accessors, isKnown := found.analyzer.accessorsOf(node, object)
	if !isKnown {
		found.unknown = true

		return
	}

	found.inHidden(accessors)

	current := found.analyzer.checker.GetTypeAtLocation(object)
	if !found.analyzer.isAlwaysList(current) && !found.analyzer.namesPlainElement(node) &&
		slices.ContainsFunc(found.analyzer.checker.GetPropertiesOfType(current), isDeclaredOutside) {
		found.unknown = true
	}
}

// namesPlainElement reports whether a node is bytes[index] with a number for a typed array
// of the library: such an element is no field, so no accessor runs, and a write never makes
// the array longer
// (https://tc39.es/ecma262/multipage/ordinary-and-exotic-objects-behaviours.html#sec-typedarray-get).
// The same holds for reading match[0] of a list behind an interface of the library: the
// fields that the library adds to such a list have names, and no getters. A letter of a text is
// no field with an accessor either
// (https://tc39.es/ecma262/multipage/ordinary-and-exotic-objects-behaviours.html#sec-stringgetownproperty).
func (analyzer *Analyzer) namesPlainElement(node *shimast.Node) bool {
	if node.Kind != shimast.KindElementAccessExpression {
		return false
	}

	current := analyzer.checker.GetTypeAtLocation(node.Expression())
	if hasTextType(current) && analyzer.isNumberType(node.AsElementAccessExpression().ArgumentExpression) {
		return true
	}

	symbol := current.Symbol()

	return analyzer.isNumberType(node.AsElementAccessExpression().ArgumentExpression) && symbol != nil &&
		isPlatformSymbol(symbol) && (slices.Contains(typedArrays(), symbol.Name()) ||
		!isWriteTarget(node) && collectionOfLibrary(symbol) == listCollection)
}

// isDeclaredOutside reports whether a member is one of the platform or of a package.
func isDeclaredOutside(member *shimast.Symbol) bool {
	return slices.ContainsFunc(member.Declarations(), func(declaration *shimast.Node) bool {
		return sourceFileOf(declaration).IsDeclarationFile
	})
}

// makesPlainObject reports whether new makes an object of the library without
// code of the project: an error, a date, or a list, a Set or a Map of a list.
func (analyzer *Analyzer) makesPlainObject(node *shimast.Node) bool {
	constructor := skipOuter(node.Expression())

	return constructor.Kind == shimast.KindIdentifier && analyzer.isGlobalLibrary(constructor) &&
		slices.Contains([]string{
			arrayTypeName,
			dateObject,
			errorTypeName,
			mapTypeName,
			rangeErrorTypeName,
			setTypeName,
			"SyntaxError",
			typeErrorTypeName,
		}, constructor.Text()) &&
		!slices.ContainsFunc(node.Arguments(), func(argument *shimast.Node) bool {
			return !analyzer.isPrimitive(argument) &&
				!analyzer.isArrayLike(analyzer.checker.GetTypeAtLocation(argument))
		})
}

// inTarget records a variable, a field or an element that is assigned.
func (found *growth) inTarget(target *shimast.Node) {
	switch target.Kind {
	case shimast.KindIdentifier:
		found.replaced = found.replaced || !hasFixedSize(found.analyzer.checker.GetTypeAtLocation(target))
	case shimast.KindPropertyAccessExpression:
		if target.Name().Text() == lengthProperty {
			found.inLength(target)
		}

		found.writes(target)
	case shimast.KindElementAccessExpression:
		found.writes(target)
		found.inElement(target)
	default:
		found.unknown = true
	}
}

// inLength records a length that is assigned. One that is made smaller adds no element.
func (found *growth) inLength(target *shimast.Node) {
	found.moved = append(found.moved, target.Expression())
	assignment := withOuter(target).Parent

	isLess := false

	switch assignment.Kind {
	case shimast.KindPrefixUnaryExpression:
		isLess = assignment.AsPrefixUnaryExpression().Operator == shimast.KindMinusMinusToken
	case shimast.KindPostfixUnaryExpression:
		isLess = assignment.AsPostfixUnaryExpression().Operator == shimast.KindMinusMinusToken
	case shimast.KindBinaryExpression:
		isLess = lessensLength(assignment, func(expression *shimast.Node) bool {
			return found.analyzer.isSamePath(expression, target)
		}) || found.cutsToLimit(assignment)
	default:
	}

	if isLess {
		found.shorten(target.Expression())
	} else {
		found.changes(target.Expression())
	}
}

// hasFixedSize reports whether every value of a type has the same size: a number,
// a boolean, null and undefined, but no text, no bigint and no object.
func hasFixedSize(current *shimchecker.Type) bool {
	const fixed = shimchecker.TypeFlagsNumberLike | shimchecker.TypeFlagsBooleanLike | shimchecker.TypeFlagsNull |
		shimchecker.TypeFlagsUndefined | shimchecker.TypeFlagsVoid

	switch {
	case current == nil:
		return false
	case current.Flags()&shimchecker.TypeFlagsUnion != noFlags:
		return !slices.ContainsFunc(
			current.Types(),
			func(member *shimchecker.Type) bool { return !hasFixedSize(member) },
		)
	default:
		return current.Flags()&fixed != noFlags
	}
}

// inElement records an element that is assigned: at a literal index it makes the
// list at most as long as the literal says, and below the length not longer at
// all. An index that is not proven to be a number can be the length itself.
func (found *growth) inElement(target *shimast.Node) {
	index := skipOuter(target.AsElementAccessExpression().ArgumentExpression)
	list := found.analyzer.variableOf(target.Expression())

	switch {
	case found.analyzer.isCheckedView(target.Expression()) && found.analyzer.givesNumber(index):
	case index.Kind == shimast.KindNumericLiteral:
		found.numbered = append(found.numbered, target)

		if list != nil {
			found.atNumber[list] = append(found.atNumber[list], target)
		}
	case !found.analyzer.givesNumber(index):
		found.changes(target.Expression())
	case list != nil && !found.isHidden && found.staysInBounds(target, index, list):
		found.inBounds = append(found.inBounds, target.Expression())
	default:
		found.enlarge(target.Expression())
	}
}

// isCheckedView reports whether an expression is a typed array, whose type the emitted code has
// checked. A write behind its end does nothing
// (https://tc39.es/ecma262/multipage/ordinary-and-exotic-objects-behaviours.html#sec-typedarraysetelement).
func (analyzer *Analyzer) isCheckedView(expression *shimast.Node) bool {
	trust := analyzer.trustOf(expression)

	return trust.checked && !trust.absent && analyzer.fixedKind(expression) == isView
}

// guardOf is the condition that a for or while statement evaluates in front of
// each round, or nil.
func guardOf(statement *shimast.Node) *shimast.Node {
	switch statement.Kind {
	case shimast.KindForStatement:
		return statement.AsForStatement().Condition
	case shimast.KindWhileStatement:
		return statement.AsWhileStatement().Expression
	default:
		return nil
	}
}

// conjunctsOf are the parts of a condition joined by &&.
func conjunctsOf(condition *shimast.Node) []*shimast.Node {
	condition = skipOuter(condition)
	if condition.Kind != shimast.KindBinaryExpression ||
		condition.AsBinaryExpression().OperatorToken.Kind != shimast.KindAmpersandAmpersandToken {
		return []*shimast.Node{condition}
	}

	return slices.Concat(conjunctsOf(condition.AsBinaryExpression().Left),
		conjunctsOf(condition.AsBinaryExpression().Right))
}

// orderedSides are the two sides of a comparison that puts them in an order. Both are
// nil for any other expression.
type orderedSides struct {
	smaller *shimast.Node
	larger  *shimast.Node
	// canBeEqual says that the comparison is true for equal sides too.
	canBeEqual bool
}

// lessThan are the sides of a comparison with <, <=, > or >=.
func lessThan(comparison *shimast.Node) orderedSides {
	unordered := orderedSides{smaller: nil, larger: nil, canBeEqual: false}

	comparison = skipOuter(comparison)
	if comparison.Kind != shimast.KindBinaryExpression {
		return unordered
	}

	expression := comparison.AsBinaryExpression()
	left, right := skipOuter(expression.Left), skipOuter(expression.Right)

	switch expression.OperatorToken.Kind {
	case shimast.KindLessThanToken:
		return orderedSides{smaller: left, larger: right, canBeEqual: false}
	case shimast.KindLessThanEqualsToken:
		return orderedSides{smaller: left, larger: right, canBeEqual: true}
	case shimast.KindGreaterThanToken:
		return orderedSides{smaller: right, larger: left, canBeEqual: false}
	case shimast.KindGreaterThanEqualsToken:
		return orderedSides{smaller: right, larger: left, canBeEqual: true}
	default:
		return unordered
	}
}

// lengthOwner is the variable whose length an expression reads, or nil.
func (analyzer *Analyzer) lengthOwner(expression *shimast.Node) *shimast.Symbol {
	expression = skipOuter(expression)
	if !isLengthRead(expression) {
		return nil
	}

	return analyzer.variableOf(expression.Expression())
}

// variableOf is the variable an expression names, or nil.
func (analyzer *Analyzer) variableOf(expression *shimast.Node) *shimast.Symbol {
	expression = skipOuter(expression)
	if expression.Kind != shimast.KindIdentifier {
		return nil
	}

	symbol := analyzer.checker.GetSymbolAtLocation(expression)
	if symbol == nil {
		return nil
	}

	return analyzer.checker.SkipAlias(symbol)
}

// enlarge records that the value of an expression gets an element.
func (found *growth) enlarge(list *shimast.Node) {
	if symbol := found.analyzer.variableOf(list); symbol != nil {
		found.enlarged[symbol] = true
		found.places[symbol] = append(found.places[symbol], list)
		found.captured[symbol] = found.captured[symbol] || found.isHidden && symbol.ValueDeclaration() != nil &&
			!found.analyzer.runsWith(skipOuter(list), symbol.ValueDeclaration())
	} else if field := found.analyzer.ownListField(list); field != nil {
		found.fields[field] = true
		found.ownFields = append(found.ownFields, list)
	} else if function := outerFunction(list); function != nil && found.analyzer.isMadeIn(list, function) {
		found.unnamed = append(found.unnamed, list)
	} else {
		found.reached = append(found.reached, list)
	}
}

func (found *growth) shorten(list *shimast.Node) {
	found.lostBy = append(found.lostBy, list)

	if symbol := found.analyzer.variableOf(list); symbol != nil {
		found.placeText[symbol] = true
	} else {
		found.isShorteningPath = true
	}
}

// inCall follows a call into a function of the project, and knows the functions
// of the standard library that run no other code.
func (found *growth) inCall(call *shimast.Node) {
	analyzer := found.analyzer
	callee := skipOuter(call.Expression())

	if callsBaseClass(call) {
		found.inBaseClass(classAround(call), call)

		return
	}

	if function := analyzer.codeCalled(call, callee); function != nil {
		found.inCalled(function)

		return
	}

	callee = analyzer.heldMethod(callee)

	switch name := accessedName(callee); {
	case analyzer.runsNoCode(call), analyzer.bindsForCall(call):
	case !analyzer.callsPlatform(call):
		found.inOtherCall(call, callee)
	case !found.knowsArguments(call):
		found.inUnknownCall(call, callee)
	case name != nil && analyzer.callsStandardLibrary(call) && analyzer.hasOperations(callee.Expression()):
		found.inMethod(call, callee.Expression(), name.Text())
	default:
		found.inLibrary(call, callee)
	}
}

// inOtherCall searches what a call runs whose function no name of the project always stands
// for, such as the method of a class: every function that the call graph shows there.
func (found *growth) inOtherCall(call, callee *shimast.Node) {
	runs, isKnown := found.analyzer.runsAtPlace(call)
	if !isKnown && found.skipsGiven && found.analyzer.callsGivenFunction(call) {
		found.callsGiven = true
		isKnown = true
	}

	if !isKnown || found.analyzer.declarationOfCall(call) == nil || !found.analyzer.readsOnly(runs, "") {
		found.inUnknownCall(call, callee)
	} else {
		found.inRuns(call, runs)
	}
}

// inLibrary judges a function of the library that is no operation of a list, a Set, a Map
// or a text: it makes nothing larger when it only reads, and the call graph shows the code
// of the project that it runs.
func (found *growth) inLibrary(call, callee *shimast.Node) {
	name := found.analyzer.libraryCall(call)
	runs, isKnown := found.analyzer.runsAtPlace(call)

	allowed := ""

	switch {
	case makesNewTarget(name, call):
		allowed = name
	case changesBytes(name):
		// A typed array never gets longer, but its numbers are others then.
		allowed = name

		found.moved = append(found.moved, callee.Expression())
	default:
	}

	isGiven := found.leavesOutGiven(call)

	if name == "" || !isKnown && !isGiven || !found.analyzer.readsOnly(runs, allowed) ||
		!found.analyzer.takesKnownArguments(call) && !isGiven {
		found.inUnknownCall(call, callee)
	} else {
		found.inRuns(call, runs)
	}
}

// inRuns searches the code of the project that a place runs. An earlier call can have made
// it, as in inHidden. A class counts only where new or super runs it, or where no class of the
// library gets the arguments.
func (found *growth) inRuns(site *shimast.Node, place placeRun) {
	if slices.ContainsFunc(place.library, movesLastIndex) {
		found.written = append(found.written, writtenPlace{
			access: nil, object: nil,
			key:      writtenKey{name: lastIndexField, isElement: false, isUnknown: false},
			isNumber: false,
		})
	}

	wasHidden := found.isHidden
	found.isHidden = true

	for _, run := range place.runs {
		switch {
		case isWrittenIn(site, run.code):
			// knowsArguments has searched it as code of this call.
		case isClass(run.code) &&
			(site.Kind == shimast.KindNewExpression || found.analyzer.takesOwnArguments(run.code)):
			found.inClass(run.code, site)
		case isCode(run.code):
			found.inCalled(run.code)
		default:
			found.unknown = true
		}
	}

	found.isHidden = wasHidden
}

// inPlace searches the code that a node runs without a call.
func (found *growth) inPlace(node *shimast.Node) {
	runs, isKnown := found.analyzer.runsAtPlace(node)
	if isKnown && found.analyzer.readsOnly(runs, "") {
		found.inRuns(node, runs)
	} else {
		found.unknown = true
	}
}

// inNew searches what new runs for a class of the project or of the library.
func (found *growth) inNew(node *shimast.Node) {
	analyzer := found.analyzer
	constructor := skipOuter(node.Expression())

	switch {
	case analyzer.choosesLibraryClass(node):
	case analyzer.endingClassNamed(constructor) != nil:
		found.inConstruction(node)
	case !analyzer.callsPlatform(node):
		found.inOtherCall(node, constructor)
	case found.knowsArguments(node):
		found.inLibrary(node, constructor)
	default:
		found.unknown = true
	}
}

// hasOperations reports whether an expression is a list, a Set, a Map or a text: inMethod
// knows what the methods of these do.
func (analyzer *Analyzer) hasOperations(object *shimast.Node) bool {
	return analyzer.replacedOperationOf(object) != "" || analyzer.isArrayLike(analyzer.presentType(object)) ||
		analyzer.isPrimitive(object) || analyzer.isKeyedCollection(object)
}

// calledCode is the function of the project that a call runs, or nil.
func (analyzer *Analyzer) calledCode(call, callee *shimast.Node) *shimast.Node {
	if function := analyzer.calledFunction(call, callee); function != nil {
		return function
	}

	return analyzer.ownMethod(callee)
}

// inMethod records what a method of the standard library does.
func (found *growth) inMethod(call, object *shimast.Node, method string) {
	analyzer := found.analyzer

	switch {
	case analyzer.givesMethod(object, method):
		found.unknown = true
		found.changes(object)

		return
	case analyzer.isArrayLike(analyzer.presentType(object)):
		if slices.Contains(movingMethods(), method) {
			found.moved = append(found.moved, object)
		}

		found.inListMethod(call, object, method)
	case !analyzer.isPrimitive(object):
		found.replaced = true
	default:
	}

	// Such as a function with a name, or an object whose toString runs.
	if !analyzer.arePrimitive(call.Arguments()) {
		found.inOperation(call)
	}
}

// inOperation searches the code of the project that a method of a list, a Set or a Map runs
// by itself, such as toString of an element.
func (found *growth) inOperation(call *shimast.Node) {
	runs, isKnown := found.analyzer.runsAtPlace(call)
	if name := found.analyzer.libraryCall(call); name != "" && (isKnown || found.leavesOutGiven(call)) &&
		found.analyzer.readsOnly(runs, name) {
		found.inRuns(call, runs)
	} else {
		found.unknown = true
	}
}

// presentType is the type of an expression whose method is called, without undefined
// and null: a call of a method of these runs nothing or is an error.
func (analyzer *Analyzer) presentType(expression *shimast.Node) *shimchecker.Type {
	const onlyMember = 1

	current := analyzer.checker.GetTypeAtLocation(expression)
	if current == nil || current.Flags()&shimchecker.TypeFlagsUnion == noFlags {
		return current
	}

	present := slices.DeleteFunc(slices.Clone(current.Types()), func(member *shimchecker.Type) bool {
		return member.Flags()&shimchecker.TypeFlagsNullable != noFlags
	})
	if len(present) != onlyMember {
		return current
	}

	return present[settings.FirstElement]
}

// isReplaced reports whether the program gives a member of the platform with this name
// another value.
func (analyzer *Analyzer) isReplaced(name string) bool {
	return slices.ContainsFunc(analyzer.accessorsByName()[name], func(code memberCode) bool {
		return code.runs&readAccess != noAccess
	})
}

// runsNoCode reports whether a call is one of a function of the platform, such as
// console.log of Node.js, that is in the list of the functions that end and gets
// only numbers and texts: it runs only code of what it gets, and these have none.
func (analyzer *Analyzer) runsNoCode(call *shimast.Node) bool {
	if functions := choicesOf(skipOuter(call.Expression())); functions != nil {
		return analyzer.arePrimitive(call.Arguments()) && all(functions, analyzer.isListedFunction)
	}

	return analyzer.runsListed(call)
}

// runsListed is runsNoCode for a call whose function is written there without a choice.
func (analyzer *Analyzer) runsListed(call *shimast.Node) bool {
	object := skipOuter(call.Expression())

	if name := accessedName(object); name != nil {
		if analyzer.isReplaced(name.Text()) {
			return false
		}

		object = skipOuter(object.Expression())
	}

	if object.Kind == shimast.KindIdentifier && analyzer.isReplaced(object.Text()) {
		return false
	}

	symbol := analyzer.variableOf(object)
	signature := analyzer.checker.GetResolvedSignature(call)

	if symbol == nil || signature == nil || signature.Declaration() == nil ||
		!analyzer.arePrimitive(call.Arguments()) || !isPlatformSymbol(symbol) {
		return false
	}

	return analyzer.isListedDeclaration(signature.Declaration())
}

// isPlatformSymbol reports whether only the platform declares a name.
func isPlatformSymbol(symbol *shimast.Symbol) bool {
	return !slices.ContainsFunc(symbol.Declarations(), func(declaration *shimast.Node) bool {
		return !isPlatformFile(sourceFileOf(declaration))
	})
}

// knowsArguments searches the functions among the arguments of a call, and reports whether
// the code of each argument is known.
func (found *growth) knowsArguments(call *shimast.Node) bool {
	for _, argument := range call.Arguments() {
		if inner := skipOuter(argument); isFunctionExpression(inner) {
			found.inCalled(inner)
		}
	}

	return found.analyzer.takesKnownArguments(call) || found.leavesOutGiven(call)
}

// leavesOutGiven reports whether the search leaves out what a call of the library runs that the
// program does not show: the functions that code outside of the program gives it.
func (found *growth) leavesOutGiven(call *shimast.Node) bool {
	if !found.skipsGiven || !found.analyzer.takesGivenFunctions(call) {
		return false
	}

	found.callsGiven = true

	return true
}

// arePrimitive reports whether every argument is a number, a text or another
// value that is no object.
func (analyzer *Analyzer) arePrimitive(arguments []*shimast.Node) bool {
	return !slices.ContainsFunc(arguments, func(argument *shimast.Node) bool {
		return argument.Kind == shimast.KindSpreadElement || !analyzer.isPrimitive(argument) ||
			analyzer.canBeObject(argument)
	})
}

// movingMethods are the methods of a list after which another element can stand at a
// position. A push puts one where none was.
func movingMethods() []string {
	return []string{
		pushMethod, unshiftMethod, spliceMethod, popMethod, shiftMethod, sortMethod, reverseMethod, fillMethod,
		copyWithinMethod,
	}
}

// inListMethod records what a method of a list changes. A method that turns
// elements into texts can run their code.
func (found *growth) inListMethod(call, list *shimast.Node, method string) {
	analyzer := found.analyzer

	switch method {
	case pushMethod, unshiftMethod:
		if len(call.Arguments()) > settings.EmptyLength {
			found.enlarge(list)
		}
	case spliceMethod:
		found.shorten(list)

		if !takesOnly(call) {
			found.enlarge(list)
		}
	case popMethod, shiftMethod:
		found.shorten(list)
	case joinMethod, toStringMember, toLocaleStringMember, sortMethod, toSortedMethod:
		if !analyzer.holdsPrimitives(list) {
			found.inOperation(call)
		}
	case "at",
		concatMethod,
		copyWithinMethod,
		entriesMethod,
		everyMethod,
		fillMethod,
		filterMethod,
		findMethod,
		findIndexMethod,
		findLastMethod,
		findLastIndexMethod,
		flatMethod,
		flatMapMethod,
		forEachMethod,
		includesMethod,
		indexOfMethod,
		keysMethod,
		lastIndexOfMethod,
		mapMethod,
		reduceMethod,
		reduceRightMethod,
		reverseMethod,
		sliceMethod,
		someMethod,
		toReversedMethod,
		toSplicedMethod,
		valuesMethod,
		withMethod:
		// These make no list longer that was there before.
	default:
		found.unknown = true
		found.changes(list)
	}
}

// holdsPrimitives reports whether no element of a list is an object.
func (analyzer *Analyzer) holdsPrimitives(list *shimast.Node) bool {
	return !analyzer.holdsReferences(list)
}

// isKeyedCollection reports whether an expression is a Set or a Map of the
// standard library.
func (analyzer *Analyzer) isKeyedCollection(expression *shimast.Node) bool {
	current := analyzer.presentType(expression)
	if current == nil || current.Symbol() == nil {
		return false
	}

	symbol := current.Symbol()

	return slices.Contains(
		[]string{setTypeName, mapTypeName, readonlySetTypeName, readonlyMapTypeName, weakSetTypeName, weakMapTypeName},
		symbol.Name(),
	) &&
		!slices.ContainsFunc(symbol.Declarations(), func(declaration *shimast.Node) bool {
			return !isStandardLibraryFile(sourceFileOf(declaration))
		})
}

// canRunAccessor reports whether a use of a field can run a getter or a setter. An
// interface does not say whether the object has one, so the name is enough.
func (analyzer *Analyzer) canRunAccessor(name *shimast.Node, access memberAccess) bool {
	symbol := analyzer.checker.GetSymbolAtLocation(name)
	if symbol != nil && symbol.ValueDeclaration() != nil &&
		isStandardLibraryFile(sourceFileOf(symbol.ValueDeclaration())) {
		return false
	}

	return symbol == nil ||
		len(analyzer.accessorsNamed(name.Text(), access, name.Parent.Expression())) > settings.EmptyLength
}

// holdsAccessor reports whether box[name] can run a getter.
func (analyzer *Analyzer) holdsAccessor(access *shimast.Node) bool {
	accessors, isKnown := analyzer.accessorsOf(access, access.Expression())

	return !isKnown || len(accessors) > settings.EmptyLength
}

// accessorsOf are the places of the program that give a member code which a node runs
// that names no member, such as box[name], { ...box } or a pattern, and whether the
// type of the object says enough to find them. A copy takes every field that the
// object itself has, also one that its type does not name, so each getter in a literal
// counts there. A type such as Record<string, number> says no name at all.
func (analyzer *Analyzer) accessorsOf(node, object *shimast.Node) ([]*shimast.Node, bool) {
	current := analyzer.checker.GetTypeAtLocation(object)
	if saysNothing(current) {
		return nil, false
	}

	access := accessOf(node)
	if analyzer.isAlwaysList(current) || node.Kind == shimast.KindSpreadAssignment && access != readAccess {
		return nil, true
	}

	if node.Kind == shimast.KindElementAccessExpression && analyzer.hasEveryName(current) {
		return analyzer.accessorsOfAnyName(access, object), true
	}

	return analyzer.accessorsOfFields(node, object, analyzer.checker.GetPropertiesOfType(current))
}

// accessorsOfAnyName are the places of the program that give the object a member code.
func (analyzer *Analyzer) accessorsOfAnyName(access memberAccess, object *shimast.Node) []*shimast.Node {
	return analyzer.accessorsWhere(func(_ string, code memberCode) bool {
		return code.runs&access != noAccess && analyzer.canServe(code, object)
	})
}

// hasEveryName reports whether a type such as Record<string, number> has fields that it
// does not name.
func (analyzer *Analyzer) hasEveryName(current *shimchecker.Type) bool {
	return len(shimchecker.Checker_getIndexInfosOfType(analyzer.checker, current)) > settings.EmptyLength
}

// accessorsOfFields is accessorsOf for a node that uses the fields which the type of
// the object names.
func (analyzer *Analyzer) accessorsOfFields(
	node, object *shimast.Node, fields []*shimast.Symbol,
) ([]*shimast.Node, bool) {
	access := accessOf(node)
	accessors := []*shimast.Node{}

	for _, property := range fields {
		if runsOutside(property, access) {
			return nil, false
		}

		if isOnlyCopied(node, property.Name()) {
			continue
		}

		accessors = append(accessors, analyzer.accessorsNamed(property.Name(), access, object)...)
	}

	if copiesFields(node) {
		accessors = append(accessors, analyzer.accessorsCopied(object)...)
	}

	return accessors, true
}

// accessorsCopied are the getters that a copy of every field of an object runs: those that the
// object itself can have, and not those of its class
// (https://tc39.es/ecma262/multipage/abstract-operations.html#sec-copydataproperties).
func (analyzer *Analyzer) accessorsCopied(object *shimast.Node) []*shimast.Node {
	return analyzer.accessorsWhere(func(name string, code memberCode) bool {
		return code.isCopied(name) && analyzer.canServe(code, object)
	})
}

// isOnlyCopied reports whether a node reads a field only when the object itself has it: { ...box }
// does, and ...rest in a pattern that does not name the field.
func isOnlyCopied(node *shimast.Node, field string) bool {
	if !copiesFields(node) {
		return false
	}

	return node.Kind == shimast.KindSpreadAssignment ||
		!slices.ContainsFunc(node.AsBindingPattern().Elements.Nodes, func(element *shimast.Node) bool {
			name := element.PropertyName()
			if name == nil {
				name = element.Name()
			}

			return name.Kind != shimast.KindIdentifier && name.Kind != shimast.KindStringLiteral || name.Text() == field
		})
}

// runsOutside reports whether a use of a field runs a getter or a setter of the
// platform or of a package.
func runsOutside(field *shimast.Symbol, access memberAccess) bool {
	return isDeclaredOutside(field) &&
		(access&readAccess != noAccess && field.Flags()&shimast.SymbolFlagsGetAccessor != noFlags ||
			access&writeAccess != noAccess && field.Flags()&shimast.SymbolFlagsSetAccessor != noFlags)
}

// copiesFields reports whether a node reads every field that an object itself has:
// { ...box } does, and a pattern with ...rest.
func copiesFields(node *shimast.Node) bool {
	return node.Kind == shimast.KindSpreadAssignment ||
		node.Kind == shimast.KindObjectBindingPattern &&
			slices.ContainsFunc(node.AsBindingPattern().Elements.Nodes, func(element *shimast.Node) bool {
				return element.AsBindingElement().DotDotDotToken != nil
			})
}

// accessorsWhere are the places that give a member code for which a condition holds, in
// a fixed order.
func (analyzer *Analyzer) accessorsWhere(accepts func(name string, code memberCode) bool) []*shimast.Node {
	accessors := analyzer.accessorsByName()

	var found []*shimast.Node

	for _, name := range slices.Sorted(maps.Keys(accessors)) {
		for _, code := range accessors[name] {
			if accepts(name, code) {
				found = append(found, code.node)
			}
		}
	}

	return found
}

// readName is a field that a pattern takes from an object, or a part of the pattern
// that has no name of its own, with a nil symbol.
type readName struct {
	node   *shimast.Node
	symbol *shimast.Symbol
}

// namesReadBy are the fields that a pattern such as ({ price: last } = box) reads, or
// none when a literal makes an object. The type of the object stands nowhere in the
// pattern, so ...rest and a calculated name have no symbol.
func (analyzer *Analyzer) namesReadBy(literal *shimast.Node) []readName {
	if !isAssignmentTarget(literal) {
		return nil
	}

	properties := literal.AsObjectLiteralExpression().Properties.Nodes
	names := make([]readName, settings.EmptyLength, len(properties))

	for _, property := range properties {
		read := readName{node: property, symbol: nil}
		if name := property.Name(); name != nil && name.Kind != shimast.KindComputedPropertyName {
			read.node = name
			read.symbol = analyzer.checker.GetSymbolAtLocation(name)
		}

		names = append(names, read)
	}

	return names
}

// calculatedName stands for the name of a member that is calculated: it can be
// every name.
const calculatedName = ""

// accessorsNamed are the places of the program that give a member with a name code
// which a use of it runs. The object is the expression or the pattern whose member is
// used, or nil when none names it: code that gives another object a member runs in no use
// of this one.
func (analyzer *Analyzer) accessorsNamed(
	name string, access memberAccess, object *shimast.Node,
) []*shimast.Node {
	accessors := analyzer.accessorsByName()

	var found []*shimast.Node

	for _, code := range slices.Concat(accessors[name], accessors[calculatedName]) {
		if code.runs&access != noAccess && analyzer.canServe(code, object) {
			found = append(found, code.node)
		}
	}

	return found
}

// canServe reports whether a use of a member of an object can run a code. A Proxy runs it
// for its own members only
// (https://tc39.es/ecma262/#sec-proxy-object-internal-methods-and-internal-slots), and a
// decorator gets nothing but its own class
// (https://github.com/tc39/proposal-decorators#detailed-design).
func (analyzer *Analyzer) canServe(code memberCode, object *shimast.Node) bool {
	switch {
	case object == nil:
		return true
	case code.made != nil:
		// The call also gives what the library could have taken from its arguments, which is
		// no Proxy, so only the object that it makes counts.
		return analyzer.canBeOneOf([]*entity{analyzer.givenFlow().madeBy(code.made)}, object)
	case code.class != nil:
		class := analyzer.givenFlow().class(code.class)

		return analyzer.canBeOneOf([]*entity{class.held, class.instance}, object)
	default:
		return code.changed == nil || analyzer.canGiveMembers(code.changed, object)
	}
}

// memberAccess says what a use of a member does with it, or which uses run the code
// of one. To read a field runs only its getter, and to write one only its setter
// (https://tc39.es/ecma262/multipage/ordinary-and-exotic-objects-behaviours.html#sec-ordinaryget,
// https://tc39.es/ecma262/multipage/ordinary-and-exotic-objects-behaviours.html#sec-ordinarysetwithowndescriptor).
type memberAccess int

const (
	noAccess    memberAccess = 0
	readAccess  memberAccess = 1
	writeAccess memberAccess = 2
)

// memberCode is a place of the program that gives a member code of its own, and the
// uses that run this code.
type memberCode struct {
	node *shimast.Node
	// changed is the expression of the object that gets the member, or nil when the place
	// does not name it.
	changed *shimast.Node
	// made is the expression that makes the Proxy whose members run the code, and class the
	// class that a decorator changes. Both are nil when the place shows neither.
	made  *shimast.Node
	class *shimast.Node
	runs  memberAccess
}

// isCopied reports whether a copy of an object can run a code that the type does not name.
func (code memberCode) isCopied(name string) bool {
	return name == calculatedName || code.changed != nil || code.node.Kind == shimast.KindGetAccessor &&
		code.node.Parent.Kind == shimast.KindObjectLiteralExpression
}

// accessOf is what the place of a member does with it. Only = and the target of a
// pattern or of a for...of write without a read; +=, ??= and ++ read the member first
// (https://tc39.es/ecma262/#sec-assignment-operators-runtime-semantics-evaluation).
func accessOf(member *shimast.Node) memberAccess {
	if !isWriteTarget(member) {
		return readAccess
	}

	switch parent := withOuter(member).Parent; parent.Kind {
	case shimast.KindBinaryExpression:
		if parent.AsBinaryExpression().OperatorToken.Kind == shimast.KindEqualsToken {
			return writeAccess
		}

		return readAccess | writeAccess
	case shimast.KindPrefixUnaryExpression, shimast.KindPostfixUnaryExpression, shimast.KindDeleteExpression:
		return readAccess | writeAccess
	default:
		return writeAccess
	}
}

// givenMember is the name of a member that a node can give code which reading, writing
// or calling it runs, and which of these uses do: a getter, a setter, or another value
// for a member of the platform. A Proxy, a decorator and a function that defines
// members can do so for every name.
func (analyzer *Analyzer) givenMember(node *shimast.Node) (string, memberAccess) {
	const everyAccess = readAccess | writeAccess

	switch node.Kind {
	case shimast.KindGetAccessor, shimast.KindSetAccessor:
		return givenAccessor(node)
	case shimast.KindDecorator:
		return calculatedName, everyAccess
	case shimast.KindIdentifier, shimast.KindStringLiteral, shimast.KindNoSubstitutionTemplateLiteral:
		if name := definedName(node); name != nil {
			return name.Text(), everyAccess
		}

		if definesEveryMember(node) {
			return calculatedName, everyAccess
		}
	case shimast.KindPropertyAccessExpression, shimast.KindElementAccessExpression:
		if name := analyzer.replacedMember(node); name != nil {
			return name.Text(), everyAccess
		}
	default:
	}

	return calculatedName, noAccess
}

// givenAccessor is givenMember for a getter or a setter.
func givenAccessor(accessor *shimast.Node) (string, memberAccess) {
	switch {
	case statesMemberOnly(accessor):
		return calculatedName, noAccess
	case accessor.Kind == shimast.KindGetAccessor:
		return nameOfAccessor(accessor), readAccess
	default:
		return nameOfAccessor(accessor), writeAccess
	}
}

// statesMemberOnly reports whether a getter or a setter only says that an object has a member, as in an
// interface, in the type of an object or behind abstract. It says no more about the code of the member than
// price: number does, because a class with a field fits it too
// (https://www.typescriptlang.org/docs/handbook/2/classes.html#abstract-classes-and-members). The code stands
// where the program makes the object, which is another place with this name, and an object of another program
// is counted while the loop runs. The accessor of a class behind declare has its code outside of the program,
// so it is no such statement.
func statesMemberOnly(accessor *shimast.Node) bool {
	switch accessor.Parent.Kind {
	case shimast.KindInterfaceDeclaration, shimast.KindTypeLiteral:
		return true
	default:
		return accessor.ModifierFlags()&shimast.ModifierFlagsAbstract != noFlags &&
			accessor.Flags&shimast.NodeFlagsAmbient == noFlags
	}
}

// changedObject is the expression of the object to which a place gives a member: the
// first argument of Object.defineProperty, or the object of a written access. It is nil
// for every other place.
func changedObject(node *shimast.Node) *shimast.Node {
	switch node.Kind {
	case shimast.KindPropertyAccessExpression, shimast.KindElementAccessExpression:
		return node.Expression()
	case shimast.KindIdentifier:
		return definedObject(node)
	default:
		return nil
	}
}

// madeProxy is the expression new Proxy(...) whose class a node names, or nil. Any other
// use of the name Proxy can make one anywhere.
func (analyzer *Analyzer) madeProxy(name *shimast.Node) *shimast.Node {
	if name.Kind != shimast.KindIdentifier || name.Text() != proxyClass || !analyzer.isGlobalLibrary(name) {
		return nil
	}

	if made := withOuter(name).Parent; made.Kind == shimast.KindNewExpression && skipOuter(made.Expression()) == name {
		return made
	}

	return nil
}

// decoratedClass is the class to which a decorator, or the member behind it, belongs, or
// nil.
func decoratedClass(decorator *shimast.Node) *shimast.Node {
	if decorator.Kind != shimast.KindDecorator {
		return nil
	}

	for parent := decorator.Parent; parent != nil; parent = parent.Parent {
		if isClass(parent) {
			return parent
		}
	}

	return nil
}

// definedName is the written name of the member that a call such as
// Object.defineProperty(box, "price", member) defines, or nil.
func definedName(name *shimast.Node) *shimast.Node {
	if name.Text() != definePropertyMethod || definedObject(name) == nil {
		return nil
	}

	arguments := listedCallOf(name.Parent).Arguments()
	if len(arguments) <= settings.SecondArgument || !isWrittenText(skipOuter(arguments[settings.SecondArgument])) {
		return nil
	}

	return skipOuter(arguments[settings.SecondArgument])
}

// definedObject is the object that a call such as Object.defineProperty(box, name, member)
// gives a member, when the name of the function stands in the call, or nil.
func definedObject(name *shimast.Node) *shimast.Node {
	if name.Text() != definePropertyMethod && name.Text() != definePropertiesMethod {
		return nil
	}

	call := listedCallOf(name.Parent)
	if call == nil || len(call.Arguments()) == settings.EmptyLength || hidesArguments(call) {
		return nil
	}

	return call.Arguments()[settings.FirstArgument]
}

// definesEveryMember reports whether a name can be that of a function or an object that
// gives members code whose names stand nowhere.
func definesEveryMember(name *shimast.Node) bool {
	return slices.Contains([]string{
		proxyClass, definePropertyMethod, definePropertiesMethod, getterOfLegacy, setterOfLegacy,
	}, name.Text()) || name.Text() == "create" && definesMembers(name)
}

// replacedMember is the name of the member of the platform or of a package, or of one
// that is not known, which an access gives another value, or nil.
func (analyzer *Analyzer) replacedMember(access *shimast.Node) *shimast.Node {
	name := accessedName(access)
	if name == nil || !isWriteTarget(access) {
		return nil
	}

	if symbol := analyzer.checker.GetSymbolAtLocation(name); symbol != nil && !isDeclaredOutside(symbol) ||
		analyzer.getsPlainValue(access) {
		return nil
	}

	return name
}

// getsPlainValue reports whether an assignment gives a member that is never an object, such as
// id, a value that is none either: no use of the member runs such a value. An asserted type
// can hide a function.
func (analyzer *Analyzer) getsPlainValue(access *shimast.Node) bool {
	written := withOuter(access).Parent
	if written.Kind != shimast.KindBinaryExpression {
		return false
	}

	right := written.AsBinaryExpression().Right

	return analyzer.isPrimitive(access) && analyzer.isPrimitive(right) && outerAssertion(right) == nil
}

// nameOfAccessor is the name of a getter or a setter, or calculatedName.
func nameOfAccessor(accessor *shimast.Node) string {
	if accessor.Name().Kind == shimast.KindComputedPropertyName {
		return calculatedName
	}

	return nameText(accessor.Name())
}

// definesMembers reports whether a name is that of Object.create with the members of
// the new object.
func definesMembers(name *shimast.Node) bool {
	call := listedCallOf(name.Parent)

	return call == nil || len(call.Arguments()) > settings.SecondArgument
}

// accessorsByName are the places of the program, by the names of the members, that
// give a member code of its own.
func (analyzer *Analyzer) accessorsByName() map[string][]memberCode {
	if analyzer.accessors != nil {
		return analyzer.accessors
	}

	analyzer.accessors = map[string][]memberCode{}

	var visit func(node *shimast.Node) bool

	visit = func(node *shimast.Node) bool {
		if name, access := analyzer.givenMember(node); access != noAccess {
			analyzer.accessors[name] = append(analyzer.accessors[name], memberCode{
				node: node, changed: changedObject(node), made: analyzer.madeProxy(node),
				class: decoratedClass(node), runs: access,
			})
		}

		node.ForEachChild(visit)

		return false
	}

	for _, file := range analyzer.program.SourceFiles() {
		if !file.IsDeclarationFile {
			file.AsNode().ForEachChild(visit)
		}
	}

	return analyzer.accessors
}

// keepsSize reports whether a list or a text that an expression gives gets no
// larger while the loop runs. Everything that can hold the list outside of the
// function can enlarge it when unknown code runs, also at an await.
func (found *growth) keepsSize(expression *shimast.Node) bool {
	if outerAssertion(expression) != nil {
		return false
	}

	expression = skipOuter(expression)

	if choices := choicesOf(expression); len(choices) > settings.EmptyLength {
		return found.keepsCondition(expression) && all(choices, found.keepsSize)
	}

	switch {
	case found.analyzer.isPrimitive(expression):
		return found.keepsValue(expression)
	case expression.Kind == shimast.KindArrayLiteralExpression:
		// Every round makes the same number of elements.
		return !slices.ContainsFunc(expression.AsArrayLiteralExpression().Elements.Nodes, isSpread)
	default:
	}

	return found.analyzer.replacedOperationOf(expression, lengthName) == "" && found.keepsValue(expression) &&
		found.keepsHeld(expression)
}

// keepsValue reports whether an expression gives the same value in every round.
func (found *growth) keepsValue(expression *shimast.Node) bool {
	switch expression.Kind {
	case shimast.KindStringLiteral, shimast.KindNoSubstitutionTemplateLiteral, shimast.KindNumericLiteral,
		shimast.KindTrueKeyword, shimast.KindFalseKeyword, shimast.KindNullKeyword:
		return true
	case shimast.KindIdentifier:
		return found.isFixed(found.analyzer.variableOf(expression))
	case shimast.KindPropertyAccessExpression, shimast.KindElementAccessExpression:
		return found.keepsPath(expression)
	default:
		return found.keepsResult(expression)
	}
}

// keepsHeld reports whether the list that a variable or a path holds gets no element.
func (found *growth) keepsHeld(expression *shimast.Node) bool {
	if expression.Kind == shimast.KindIdentifier {
		return found.keepsElements(found.analyzer.variableOf(expression)) || found.enlargesOtherLists(expression)
	}

	return found.keepsUnnamed() || found.enlargesOtherLists(expression)
}

// enlargesOtherLists reports whether the program shows for every place where the loop
// makes a list longer that this list is another one than that of an expression
// (canMeet), or that the call made it and keeps it (staysInside). A call of another
// program that gives one list twice is stopped by the check of checksLength.
func (found *growth) enlargesOtherLists(expression *shimast.Node) bool {
	if found.unknown {
		return false
	}

	places := slices.Concat(found.unnamed, found.reached, found.ownFields)

	for symbol := range found.enlarged {
		if len(found.places[symbol]) == settings.EmptyLength {
			return false
		}

		places = append(places, found.places[symbol]...)
	}

	return !slices.ContainsFunc(places, func(place *shimast.Node) bool {
		return found.analyzer.canMeet(place, expression) &&
			!found.analyzer.staysInside(place, expression, found.loop) &&
			!found.analyzer.areListsOfTwoObjects(place, expression)
	})
}

// isFixed reports whether a variable from before the loop holds the same value in
// every round.
func (found *growth) isFixed(symbol *shimast.Symbol) bool {
	return symbol != nil && symbol.ValueDeclaration() != nil && !isInside(symbol.ValueDeclaration(), found.loop) &&
		!found.isAssigned(symbol)
}

// isAssigned reports whether a variable is assigned while the loop runs. Code that
// the search does not know can call every function that assigns it.
func (found *growth) isAssigned(symbol *shimast.Symbol) bool {
	return slices.ContainsFunc(found.analyzer.usesOf(symbol), func(use *shimast.Node) bool {
		if !isWriteTarget(use) {
			return false
		}

		return isInside(use, found.loop) || found.runs(use) ||
			(found.unknown || found.foreign) && outerFunction(use) != outerFunction(found.loop)
	})
}

// keepsElements reports whether the list a variable holds gets no element.
func (found *growth) keepsElements(symbol *shimast.Symbol) bool {
	switch {
	case found.enlarged[symbol]:
		return false
	case found.analyzer.isOnlyHolder(symbol, found.loop):
		return true
	default:
		return found.keepsUnnamed() || found.enlargesOnlyOthers(symbol)
	}
}

// keepsUnnamed reports whether every list that the loop enlarges is held by one
// variable only, so that no other list gets larger.
func (found *growth) keepsUnnamed() bool {
	if found.unknown || len(found.fields) > settings.EmptyLength || len(found.unnamed) > settings.EmptyLength ||
		len(found.reached) > settings.EmptyLength {
		return false
	}

	for symbol := range found.enlarged {
		if !found.analyzer.isOnlyHolder(symbol, found.loop) {
			return false
		}
	}

	return true
}

// enlargesOnlyOthers reports whether every list that the loop enlarges is another
// one than that of a variable: it was made by the declaration of its own variable,
// behind the list of a parameter or beside another new list, every call in the program
// shows that another parameter or a constant of a module holds it, or only a hidden field of this does. Code can
// reach a field that is only private in TypeScript, so then every call has to show where
// the list of the parameter comes from. A call of another program can give one list
// twice, which the check of checksLimit stops.
func (found *growth) enlargesOnlyOthers(symbol *shimast.Symbol) bool {
	if found.unknown || len(found.reached) > settings.EmptyLength || !found.isInNoField(symbol) ||
		slices.ContainsFunc(found.unnamed, func(list *shimast.Node) bool { return !found.isMadeAfter(list, symbol) }) {
		return false
	}

	for other := range found.enlarged {
		if !found.holdsAnother(other, symbol) {
			return false
		}
	}

	return true
}

// isInNoField reports whether no field that the loop enlarges holds the list of a
// variable.
func (found *growth) isInNoField(symbol *shimast.Symbol) bool {
	for field := range found.fields {
		if !found.analyzer.holdsNewValue(symbol) && !found.analyzer.isHiddenMember(field.ValueDeclaration()) &&
			!found.analyzer.getsOwnLists(symbol) {
			return false
		}
	}

	return true
}

// holdsAnother reports whether an enlarged variable holds another list than a variable
// that the loop reads.
func (found *growth) holdsAnother(enlarged, read *shimast.Symbol) bool {
	if found.holdsMadeAfter(enlarged, read) ||
		found.analyzer.isNeverGiven(enlarged, read) || found.analyzer.isNeverGiven(read, enlarged) {
		return true
	}

	areNew := found.analyzer.holdsNewValue(read) && found.analyzer.holdsNewValue(enlarged)
	if found.captured[enlarged] && !areNew {
		return false
	}

	return areNew || found.isOlderThan(read, enlarged) || found.analyzer.areTwoLists(read, enlarged)
}

// isMadeAfter reports whether a list that the loop enlarges was made after the
// function had got the one of its parameter: the same call has made it.
func (found *growth) isMadeAfter(list *shimast.Node, parameter *shimast.Symbol) bool {
	declaration := parameter.ValueDeclaration()

	return declaration.Kind == shimast.KindParameter &&
		!found.analyzer.isAssignedIn(parameter, declaration.Parent) &&
		found.analyzer.isMadeIn(list, declaration.Parent)
}

// holdsMadeAfter reports the same for a variable, at every place where a list that it
// holds gets an element.
func (found *growth) holdsMadeAfter(variable, parameter *shimast.Symbol) bool {
	return len(found.places[variable]) > settings.EmptyLength &&
		!slices.ContainsFunc(found.places[variable], func(place *shimast.Node) bool {
			return !found.isMadeAfter(place, parameter)
		})
}

// keepsPath reports whether a path such as order.lines or rows[index] gives the
// same value in every round.
func (found *growth) keepsPath(path *shimast.Node) bool {
	path = skipOuter(path)
	for isMemberRead(path) {
		if found.changesStep(path) {
			return false
		}

		path = skipOuter(path.Expression())
	}

	return path.Kind == shimast.KindThisKeyword ||
		path.Kind == shimast.KindIdentifier && found.isFixed(found.analyzer.variableOf(path))
}

// changesStep reports whether one access of a path can give another value in the next
// round.
func (found *growth) changesStep(access *shimast.Node) bool {
	if access.Kind == shimast.KindPropertyAccessExpression {
		return found.changesMember(access)
	}

	return found.changesElement(access)
}

// changesMember reports whether a field can have another value in the next round.
func (found *growth) changesMember(access *shimast.Node) bool {
	return found.unknown || found.isWritten(access) ||
		found.analyzer.canRunAccessor(access.Name(), readAccess)
}

// changesElement reports whether an access of an element can give another value in the
// next round.
func (found *growth) changesElement(access *shimast.Node) bool {
	return found.unknown || found.isWritten(access) || found.analyzer.holdsAccessor(access) ||
		!found.keepsIndex(access) || found.movesElementsOf(access.Expression())
}

// movesElementsOf reports whether one of the moved lists can be the list of an expression.
func (found *growth) movesElementsOf(list *shimast.Node) bool {
	return slices.ContainsFunc(found.moved, func(moved *shimast.Node) bool {
		return found.analyzer.canMeet(moved, list) && !found.analyzer.staysInside(moved, list, found.loop)
	})
}

// keepsIndex reports whether an access reads the same element in every round.
func (found *growth) keepsIndex(access *shimast.Node) bool {
	index := skipOuter(access.AsElementAccessExpression().ArgumentExpression)

	return found.analyzer.isPrimitive(index) && found.keepsValue(index)
}
