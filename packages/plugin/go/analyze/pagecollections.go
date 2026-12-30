package analyze

import (
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// A page has collections of its own: the children of an element, the result of a search, the
// classes, the files of an input, the fields of a form. The declarations of the library say which
// types these are, so no list of names stands here. Some of them are live: they get longer while a
// loop reads them (https://dom.spec.whatwg.org/#concept-collection-live), and other ones are static,
// such as the result of querySelectorAll (https://dom.spec.whatwg.org/#dom-parentnode-queryselectorall).
// A type does not say which kind it is, and any code of the page can add to a live one. So the
// emitted code counts what a loop reads, up to the size at its start, and stops a loop that reads
// more. Only a loop whose own rounds make the collection longer each time has a message at once.

// collectionOfPage is the kind of a type that a page declares: a collection of the page is
// everything that gives an iterator and is none itself.
func (analyzer *Analyzer) collectionOfPage(current *shimchecker.Type) collection {
	symbol := current.Symbol()
	if symbol == nil || len(symbol.Declarations()) == settings.EmptyLength ||
		!all(symbol.Declarations(), isBesideLanguage) ||
		!analyzer.givesIterator(current) || analyzer.checker.GetPropertyOfType(current, nextName) != nil {
		return noCollection
	}

	return pageCollection
}

// isBesideLanguage reports whether the platform has a declaration and ECMAScript does not: the types
// of Node.js declare some collections of a page too, such as Headers.
func isBesideLanguage(declaration *shimast.Node) bool {
	file := sourceFileOf(declaration)

	return isPlatformFile(file) && (isOfPage(declaration) || !isStandardLibraryFile(file))
}

// givesIterator reports whether a type has the member [Symbol.iterator].
func (analyzer *Analyzer) givesIterator(current *shimchecker.Type) bool {
	return analyzer.checker.GetPropertyOfType(
		current, shimchecker.Checker_getPropertyNameForKnownSymbolName(analyzer.checker, "iterator"),
	) != nil
}

// holdsPageCollection reports whether every value of a type is a collection of a page.
func (analyzer *Analyzer) holdsPageCollection(current *shimchecker.Type) bool {
	kinds := analyzer.collectionsOf(current)

	return len(kinds) > settings.EmptyLength &&
		!slices.ContainsFunc(kinds, func(kind collection) bool { return kind != pageCollection })
}

// hasPlaces reports whether every value of a type is a collection of a page with a length. Its
// methods forEach, keys, values and entries are those of an array
// (https://webidl.spec.whatwg.org/#js-iterable), so forEach asks for the length once.
func (analyzer *Analyzer) hasPlaces(current *shimchecker.Type) bool {
	return analyzer.holdsPageCollection(current) &&
		all(presentMembers(current), func(member *shimchecker.Type) bool {
			return analyzer.checker.GetPropertyOfType(member, lengthProperty) != nil
		})
}

// growthOfPage is growthOf for a collection of a page.
func (search *traversalSearch) growthOfPage(held *shimast.Node) string {
	if added := search.additionToPage(held); added != nil {
		name := nodeText(sourceFileOf(held), held)

		return nodeText(sourceFileOf(added), added) + " at " + search.analyzer.location(sourceFileOf(added), added) +
			" " + addsElement + name + " in every round, and every added element is read too"
	}

	return search.guardGrowth(held)
}

// additionToPage is the code with which every round of a loop makes the collection of a page longer
// that the loop reads, or nil.
func (search *traversalSearch) additionToPage(held *shimast.Node) *shimast.Node {
	if search.whole.Kind != shimast.KindForOfStatement {
		return nil
	}

	return search.analyzer.pageGrowthIn(search.whole, held)
}

// pageGrowthIn is the code with which every round of a loop, that another one follows, makes a
// collection of a page longer, or nil.
func (analyzer *Analyzer) pageGrowthIn(loop, held *shimast.Node) *shimast.Node {
	page := &pageGrowth{
		analyzer: analyzer, loop: loop, held: analyzer.behindConstant(skipOuter(held)), added: nil,
	}

	if !analyzer.inEveryRound(loop, page.adds) || page.added == nil || holdsNode(loop, page.takes) {
		return nil
	}

	return page.added
}

// behindConstant is the expression that a constant holds, or the expression itself.
func (analyzer *Analyzer) behindConstant(expression *shimast.Node) *shimast.Node {
	symbol := analyzer.namedVariable(expression)
	if symbol == nil || !isNamedConstant(symbol.ValueDeclaration()) || symbol.ValueDeclaration().Initializer() == nil {
		return expression
	}

	return skipOuter(symbol.ValueDeclaration().Initializer())
}

// holdsNode reports whether a node or one below it is accepted, also in a function.
func holdsNode(node *shimast.Node, accepts func(node *shimast.Node) bool) bool {
	return accepts(node) || node.ForEachChild(func(part *shimast.Node) bool { return holdsNode(part, accepts) })
}

// pageGrowth asks whether code makes a collection of a page longer.
type pageGrowth struct {
	analyzer *Analyzer
	loop     *shimast.Node
	// held is the expression of the collection.
	held *shimast.Node
	// added is the first code that makes it longer.
	added *shimast.Node
}

// adds reports whether a node makes the collection longer, whatever it holds.
func (page *pageGrowth) adds(node *shimast.Node) bool {
	isAdding := false

	switch node.Kind {
	case shimast.KindCallExpression:
		isAdding = page.addsByCall(node)
	case shimast.KindBinaryExpression:
		isAdding = page.addsByText(node)
	default:
	}

	if isAdding && page.added == nil {
		page.added = node
	}

	return isAdding
}

// takes reports whether a node can take something out of a page: then nothing says that the
// collection gets longer.
func (*pageGrowth) takes(node *shimast.Node) bool {
	name := accessedName(skipOuter(node))

	return name != nil && slices.Contains([]string{
		"clear",
		"deleteRow",
		deleteMethod,
		removeMethod,
		removingChild,
		"removeItem",
		"replaceChild",
		"replaceChildren",
		"replaceWith",
	}, name.Text())
}

// belongsToPlatform reports whether the platform declares every type that an expression can have.
func (analyzer *Analyzer) belongsToPlatform(object *shimast.Node) bool {
	members := presentMembers(analyzer.checker.GetTypeAtLocation(object))

	return len(members) > settings.EmptyLength && all(members, func(member *shimchecker.Type) bool {
		return member.Symbol() != nil && isPlatformSymbol(member.Symbol())
	})
}

// addsByCall is adds for a call.
func (page *pageGrowth) addsByCall(call *shimast.Node) bool {
	callee := skipOuter(call.Expression())
	name, arguments := accessedName(callee), call.Arguments()

	if name == nil || len(arguments) == settings.EmptyLength || !page.analyzer.belongsToPlatform(callee.Expression()) {
		return false
	}

	if page.isHeld(callee.Expression()) {
		return page.addsName(name.Text(), arguments)
	}

	return (page.insertsAt(name.Text(), callee.Expression()) ||
		isInsertion(name.Text()) && page.isBodyOfTagged(callee.Expression())) &&
		page.makesNode(arguments[settings.FirstArgument])
}

// insertsAt reports whether a function puts a node among the elements of the collection.
func (page *pageGrowth) insertsAt(name string, object *shimast.Node) bool {
	if name == "after" || name == "before" {
		return page.isElement(object)
	}

	return isInsertion(name) && page.isParent(object)
}

// addsName is addsByCall for a call that gives the collection itself a name that it does not have.
func (page *pageGrowth) addsName(name string, arguments []*shimast.Node) bool {
	switch name {
	case appendMethod:
		// A list of names and values keeps the ones that it has
		// (https://url.spec.whatwg.org/#dom-urlsearchparams-append).
		return page.keepsPairs()
	case addMethod:
		return page.isLongerName(arguments[len(arguments)-singleArgument])
	case "setItem":
		return page.isNewKey(arguments[settings.FirstArgument])
	default:
		return false
	}
}

// addsByText is adds for a text that gets longer and from which the page makes the collection.
func (page *pageGrowth) addsByText(assignment *shimast.Node) bool {
	expression := assignment.AsBinaryExpression()
	target := skipOuter(expression.Left)
	name := accessedName(target)

	if name == nil || !page.appends(target, expression) {
		return false
	}

	if page.isBodyOfTagged(target.Expression()) {
		return name.Text() == markupMember && page.beginsWithTagged(expression)
	}

	if !page.isParent(target.Expression()) {
		return false
	}

	return name.Text() == markupMember || name.Text() == "search"
}

// appends reports whether an assignment writes the old text of its target with another one behind it.
func (page *pageGrowth) appends(target *shimast.Node, assignment *shimast.BinaryExpression) bool {
	switch assignment.OperatorToken.Kind {
	case shimast.KindPlusEqualsToken:
		return true
	case shimast.KindEqualsToken:
		first := skipOuter(assignment.Right)
		for first.Kind == shimast.KindBinaryExpression &&
			first.AsBinaryExpression().OperatorToken.Kind == shimast.KindPlusToken {
			first = skipOuter(first.AsBinaryExpression().Left)
		}

		return page.analyzer.isSamePath(first, target)
	default:
		return false
	}
}

// isHeld reports whether an expression names the collection itself.
func (page *pageGrowth) isHeld(object *shimast.Node) bool {
	return page.analyzer.isSamePath(page.analyzer.behindConstant(skipOuter(object)), page.held)
}

// isParent reports whether an expression names the object whose member the collection is, such as
// node of node.children.
func (page *pageGrowth) isParent(object *shimast.Node) bool {
	return page.held.Kind == shimast.KindPropertyAccessExpression &&
		slices.Contains([]string{childNodesList, childrenList, "searchParams"}, page.held.Name().Text()) &&
		page.analyzer.isSamePath(skipOuter(object), skipOuter(page.held.Expression()))
}

// isElement reports whether an expression names the child that the loop reads.
func (page *pageGrowth) isElement(object *shimast.Node) bool {
	return page.held.Kind == shimast.KindPropertyAccessExpression &&
		slices.Contains([]string{childNodesList, childrenList}, page.held.Name().Text()) &&
		page.loop.Kind == shimast.KindForOfStatement && page.namesElement(object)
}

// namesElement reports whether an expression is the variable of the loop.
func (page *pageGrowth) namesElement(expression *shimast.Node) bool {
	symbol := page.analyzer.namedVariable(expression)

	return symbol != nil && symbol.ValueDeclaration() != nil &&
		page.loop.Kind == shimast.KindForOfStatement &&
		isInside(symbol.ValueDeclaration(), page.loop.AsForInOrOfStatement().Initializer)
}

// makesNode reports whether what a call inserts is a new node for certain: one that is in the page
// already only moves. A text is a node, but no element.
func (page *pageGrowth) makesNode(node *shimast.Node) bool {
	node = page.analyzer.behindConstant(skipOuter(node))
	tag := page.taggedName()
	isElement := tag != "" || page.held.Name().Text() == childrenList

	if page.analyzer.isPrimitive(node) {
		return !isElement
	}

	name := accessedName(skipOuter(calleeOrNode(node)))

	return node.Kind == shimast.KindCallExpression && isInside(node, page.loop) && name != nil && slices.Contains(
		[]string{"createElement", "createElementNS"}, name.Text(),
	) && (tag == "" || page.makesTagged(node))
}

// calleeOrNode is the function that a call names, or the node itself.
func calleeOrNode(node *shimast.Node) *shimast.Node {
	if node.Kind == shimast.KindCallExpression {
		return node.Expression()
	}

	return node
}

// keepsPairs reports whether the collection keeps every pair that it gets. Headers join those with
// one name (https://fetch.spec.whatwg.org/#concept-header-list-append).
func (page *pageGrowth) keepsPairs() bool {
	symbol := page.analyzer.checker.GetTypeAtLocation(page.held).Symbol()

	return symbol != nil && slices.Contains([]string{formDataName, searchParametersName}, symbol.Name())
}

// isLongerName reports whether a text is the one that the loop reads with another one behind it.
func (page *pageGrowth) isLongerName(text *shimast.Node) bool {
	text = skipOuter(text)
	if text.Kind != shimast.KindBinaryExpression ||
		text.AsBinaryExpression().OperatorToken.Kind != shimast.KindPlusToken {
		return false
	}

	return page.namesElement(text.AsBinaryExpression().Left) &&
		skipOuter(text.AsBinaryExpression().Right).Kind == shimast.KindStringLiteral
}

// isNewKey reports whether the key of an entry of a storage counts with the loop, and is none that
// the storage gave.
func (page *pageGrowth) isNewKey(key *shimast.Node) bool {
	return !holdsNode(key, func(node *shimast.Node) bool {
		name := accessedName(node)

		return name != nil && name.Text() == "key"
	}) && holdsNode(key, func(node *shimast.Node) bool {
		if node.Kind != shimast.KindIdentifier {
			return false
		}

		symbol := page.analyzer.namedVariable(node)

		return symbol != nil && symbol.ValueDeclaration() != nil && page.loop.Kind == shimast.KindForStatement &&
			page.loop.Initializer() != nil && isInside(symbol.ValueDeclaration(), page.loop.Initializer())
	})
}

// isPageLength reports whether an expression reads the length of a collection of a page or of a
// storage. The page can change it at any time, so only the check in the emitted code shows that it
// does not rise.
func (analyzer *Analyzer) isPageLength(expression *shimast.Node) bool {
	if expression.Kind != shimast.KindPropertyAccessExpression || expression.Name().Text() != lengthProperty {
		return false
	}

	object := expression.Expression()

	return analyzer.hasPlaces(analyzer.checker.GetTypeAtLocation(object)) || analyzer.namesStorage(object)
}

// isCertainPageLength is isPageLength for a length that is asked for now: the emitted code checks
// that the value has one.
func (analyzer *Analyzer) isCertainPageLength(read *shimast.Node) bool {
	if read.Kind != shimast.KindPropertyAccessExpression || !analyzer.isPageLength(read) {
		return false
	}

	analyzer.guardType(read.Expression(), isPageList)

	return true
}

// namesStorage reports whether an expression is a storage, such as localStorage
// (https://html.spec.whatwg.org/multipage/webstorage.html#dom-storage-length).
func (analyzer *Analyzer) namesStorage(object *shimast.Node) bool {
	symbol := analyzer.checker.GetTypeAtLocation(object).Symbol()

	return symbol != nil && symbol.Name() == storageName && isPlatformSymbol(symbol)
}

// hasNoSize reports whether a value is a collection of a page that has neither a length nor a size,
// such as Headers.
func (analyzer *Analyzer) hasNoSize(current *shimchecker.Type) bool {
	return analyzer.holdsPageCollection(current) &&
		slices.ContainsFunc(presentMembers(current), func(member *shimchecker.Type) bool {
			return analyzer.checker.GetPropertyOfType(member, lengthProperty) == nil &&
				analyzer.checker.GetPropertyOfType(member, sizeName) == nil
		})
}

// pageCollectionFunctions are the functions that read a collection of a page. WebIDL says for all of
// them alike what they do: the iterator asks for the pairs or for the length before each step, and
// forEach goes through the pairs that there are, or is the one of an array
// (https://webidl.spec.whatwg.org/#js-iterator, https://webidl.spec.whatwg.org/#js-iterable). The
// rules for traversals count the elements.
func pageCollectionFunctions() []endingGroup {
	const (
		reading = settings.InterfacesAddress + "#js-iterable"
		pairs   = "CSSNumericArray CSSTransformValue CSSUnparsedValue DOMTokenList FormData Headers " +
			"MediaKeyStatusMap NodeList NodeListOf StylePropertyMapReadOnly URLSearchParams"
		keyed = "AudioParamMap CustomStateSet EventCounts FontFaceSet GPUSupportedFeatures Highlight " +
			"HighlightRegistry MIDIInputMap MIDIOutputMap RTCStatsReport ViewTransitionTypeSet WGSLLanguageFeatures"
		listed = "CSSKeyframesRule CSSRuleList CSSStyleDeclaration DOMRectList DOMStringList DataTransferItemList " +
			"FileList FormDataIterator HTMLAllCollection HTMLCollectionBase HTMLCollectionOf HTMLFormElement " +
			"HTMLSelectElement HeadersIterator ImageTrackList MediaKeyStatusMapIterator MediaList MimeTypeArray " +
			"NamedNodeMap Plugin PluginArray SVGLengthList SVGNumberList SVGPointList SVGStringList " +
			"SVGTransformList SourceBufferList SpeechRecognitionResult SpeechRecognitionResultList " +
			"StylePropertyMapReadOnlyIterator StyleSheetList TextTrackCueList TextTrackList TouchList " +
			"URLSearchParamsIterator"
	)

	reads, runs := behaving(readsCallbacks), behaving(runsCallbacks)

	return []endingGroup{
		{"", reading, membersNamed(pairs, "entries keys values [Symbol.iterator]"), reads},
		{"", reading, membersNamed(listed, "[Symbol.iterator]"), reads},
		{"", reading, membersNamed(pairs+nameSeparator+keyed, forEachMethod), runs},
	}
}

// membersNamed are the names of members of several interfaces.
func membersNamed(owners, names string) string {
	members := make([]string, settings.EmptyLength, len(owners))
	for _, owner := range listedNames(owners) {
		members = append(members, ownedBy(owner, names))
	}

	return strings.Join(members, nameSeparator)
}
