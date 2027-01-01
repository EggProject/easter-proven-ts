package analyze

import (
	"regexp"
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// Some functions of a web page run listeners before they return: dispatchEvent, click, focus and
// abort raise an event, and an element that comes into the page can load or run something at
// once. Such a function ends by itself, and the listeners that it can run are edges of the call
// graph: it is part of a recursion without an end only when a listener comes back to it.

// raisedEvents are the listeners that a function of the page runs before it returns.
type raisedEvents uint8

const (
	// raisesNothing is every other function.
	raisesNothing raisedEvents = iota
	// raisesGiven is dispatchEvent: the event is its argument
	// (https://dom.spec.whatwg.org/#dom-eventtarget-dispatchevent).
	raisesGiven
	// raisesAll is click: what a click does raises further events, such as submit and change
	// (https://html.spec.whatwg.org/multipage/interaction.html#dom-click).
	raisesAll
	// raisesFocus is focus and blur
	// (https://html.spec.whatwg.org/multipage/interaction.html#focus-update-steps).
	raisesFocus
	// raisesAbort is the end of a signal, which has one event
	// (https://dom.spec.whatwg.org/#abortsignal-signal-abort).
	raisesAbort
	// raisesNamed is every function whose standard names the events that it raises.
	raisesNamed
	// changesText gives a node another text. The text of a script runs at once
	// (https://html.spec.whatwg.org/multipage/scripting.html#script-processing-model).
	changesText
	// insertsNodes puts elements into the page. An iframe with an empty page is loaded at once
	// (https://html.spec.whatwg.org/multipage/iframe-embed-object.html#process-the-iframe-attributes),
	// and the text of a script runs at once.
	insertsNodes
)

const (
	clickEvent = "click"
	loadEvent  = "load"
	// handlerPrefix begins the name of a member or an attribute that holds a listener.
	handlerPrefix = "on"
	// anyEvent stands for a listener whose event is not known.
	anyEvent = ""
	// unseenListener is the reason at a call whose listener only a text holds.
	unseenListener = "a text of the program can hold a listener"
)

// pageEvents are the listeners of the program, by the events that call them.
type pageEvents struct {
	// heard are the listeners of each event, under anyEvent those whose event is not known.
	heard map[string]*valueCell
	// objects says for each entity whether it is an object of a page.
	objects map[*entity]bool
	// every holds all listeners, and inserted those that an insertion can run.
	every, inserted *valueCell
	// scripts holds all listeners when the program can make a script, whose text can raise each event.
	scripts *valueCell
	// passed holds what other code got from the program: it can listen to every event.
	passed *valueCell
	// own are the elements that the program defines.
	own *ownElements
	// inserts are the calls that put nodes into a page, nodes is all that they put there, and
	// holders are the entities to which nodes was given.
	inserts map[*shimast.Node]bool
	nodes   *valueCell
	holders map[*entity]bool
	// texts are the listeners of every event that only a text holds, and loadTexts those of load
	// that an insertion can run.
	texts, loadTexts *listenerTexts
	// waiting are the values for passed as long as nothing raises an event.
	waiting []*valueCell
	// isRaised says that a call raises an event.
	isRaised bool
	// makesScripts says that the program can make a script.
	makesScripts bool
}

// listenerTexts are the texts of a program that can be attributes with a listener of some events.
type listenerTexts struct {
	// handlers finds the texts of the program that have such an attribute.
	handlers *handlerTexts
	// sites are the places that raise one of the events.
	sites []*shimast.Node
	// isRead says that the texts of the program were searched, and isFound that there is one.
	isRead, isFound bool
}

func newPageEvents() *pageEvents {
	return &pageEvents{
		heard: map[string]*valueCell{}, every: newCell(), inserted: newCell(), scripts: newCell(), makesScripts: false,
		passed: newCell(), waiting: nil, isRaised: false, own: newOwnElements(),
		texts:     &listenerTexts{handlers: listenersInTexts(), sites: nil, isRead: false, isFound: false},
		loadTexts: &listenerTexts{handlers: loadListenersInTexts(), sites: nil, isRead: false, isFound: false},
		inserts:   map[*shimast.Node]bool{}, nodes: newCell(), holders: map[*entity]bool{}, objects: map[*entity]bool{},
	}
}

// listenersOf are the listeners of one event.
func (events *pageEvents) listenersOf(name string) *valueCell {
	if events.heard[name] == nil {
		events.heard[name] = newCell()
	}

	return events.heard[name]
}

// hear notes a listener.
func (flow *programFlow) hear(name string, listener *valueCell) {
	flow.move(listener, flow.events.listenersOf(name))
	flow.move(listener, flow.events.every)

	if name == slotEvent || name == anyEvent {
		flow.countTurns(listener)
	}
}

// hearInserted notes a listener that an object which can be a frame has: to insert the frame
// loads it.
func (flow *programFlow) hearInserted(name string, listener *valueCell) {
	if name == loadEvent || name == anyEvent {
		flow.move(listener, flow.events.inserted)
	}
}

// passOn notes a value that other code gets: that code can give it to an event.
func (flow *programFlow) passOn(value *valueCell) {
	if flow.events.isRaised {
		flow.move(value, flow.events.passed)
	} else {
		flow.events.waiting = append(flow.events.waiting, value)
	}
}

// listen notes the listener that a call of addEventListener registers.
func (flow *programFlow) listen(call *callFlow) {
	listener := call.argument(settings.SecondArgument)

	name := flow.nameGiven(call, call.argument(settings.FirstArgument))
	if name == anyMember {
		name = anyEvent
	}

	flow.hear(name, listener)

	if flow.canHearFrame(call.site) {
		flow.hearInserted(name, listener)
	}
}

// canHearFrame reports whether a call of addEventListener can listen to an iframe: load does not
// come to the elements around one, unless a listener captures it.
func (flow *programFlow) canHearFrame(call *shimast.Node) bool {
	if call.Kind != shimast.KindCallExpression {
		return true
	}

	if options := call.Arguments(); len(options) > thirdArgument &&
		!flow.leavesCapture(skipOuter(options[thirdArgument])) {
		return true
	}

	callee := skipOuter(call.Expression())

	return callee.Kind != shimast.KindIdentifier &&
		(!isMemberAccess(callee) || flow.canBeFrame(callee.Expression()))
}

// leavesCapture reports whether the options of a listener are written and do not capture.
func (flow *programFlow) leavesCapture(options *shimast.Node) bool {
	return options.Kind == shimast.KindFalseKeyword ||
		options.Kind == shimast.KindObjectLiteralExpression &&
			all(options.AsObjectLiteralExpression().Properties.Nodes, func(property *shimast.Node) bool {
				if property.Kind != shimast.KindPropertyAssignment {
					return false
				}

				name, isKnown := flow.memberName(property.Name())

				return isKnown && name != "capture"
			})
}

// canBeFrame reports whether an object can be an iframe, by its type.
func (flow *programFlow) canBeFrame(object *shimast.Node) bool {
	const elementSuffix = "Element"

	others := strings.Fields("Document FileReader Window XMLHttpRequest XMLHttpRequestUpload")
	frames := strings.Fields("HTMLElement HTMLFrameElement HTMLIFrameElement")

	return !flow.isChecked(object) || slices.ContainsFunc(
		presentMembers(flow.graph.analyzer.checker.GetTypeAtLocation(object)), func(member *shimchecker.Type) bool {
			if isGlobalType(member) {
				return false
			}

			symbol := member.Symbol()
			if symbol == nil || !isPlatformSymbol(symbol) {
				return true
			}

			name := symbol.Name()
			isElement := (strings.HasPrefix(name, "HTML") || strings.HasPrefix(name, "SVG")) &&
				strings.HasSuffix(name, elementSuffix)

			return !slices.Contains(others, name) && (!isElement || slices.Contains(frames, name))
		},
	)
}

// isPageObject reports whether an entity is an object that a call of the platform makes for a page,
// such as an element.
func (flow *programFlow) isPageObject(held *entity) bool {
	if held.node == nil || held.node.Kind != shimast.KindCallExpression {
		return false
	}

	known, isKnown := flow.events.objects[held]
	if !isKnown {
		known = flow.isChecked(held.node) && flow.graph.analyzer.belongsToPage(held.node)
		flow.events.objects[held] = known
	}

	return known
}

// insert is keepArgument for a call that puts nodes into a page. Every element can hold every such
// node: the object of the call can be one of the nodes itself, so a cell for each call and each
// element held everything as often as there are calls.
func (flow *programFlow) insert(call *callFlow, argument *valueCell) {
	nodes := flow.events.nodes

	// A function or a class is no node: the page takes its text.
	filter := keepsEverything()
	filter.functions, filter.classes = true, true
	flow.moveFiltered(argument, nodes, filter)

	// Behind a spread the argument is a list of nodes.
	if call.spread {
		flow.eachOrGroup(argument, func(held *entity) { flow.membersOf(held, nodes) })
	}

	flow.eachOrGroup(call.receiver, func(held *entity) {
		if flow.events.holders[held] {
			return
		}

		flow.events.holders[held] = true
		flow.each(flow.only(held), func(element *entity) {
			flow.put(flow.member(element, elementsName), flow.groupOf(nodes))
		})
	})
}

// raise runs the listeners of the events that a function of the page raises.
func (flow *programFlow) raise(run *libraryRun) {
	events, call := flow.events, run.call

	switch run.behaviour.raises {
	case raisesNothing:
		return
	case insertsNodes, changesText, raisesNamed:
		flow.raiseFor(call.site, run.behaviour.raises, run.behaviour.events)

		return
	case raisesAll:
		flow.runListeners(call.site, events.every)
		flow.askTexts(call.site, events.texts)
	case raisesFocus:
		flow.runNamed(call.site, focusEvents)
	case raisesAbort:
		flow.runListeners(call.site, events.listenersOf(abortMethod))
	case raisesGiven:
		flow.giveAway(call)
		flow.raiseGiven(call)
	default:
	}

	flow.onceFor(run)
	flow.runListeners(call.site, events.listenersOf(anyEvent))
	flow.runListeners(call.site, events.passed)
	flow.passWaiting()
}

// runNamed runs the listeners of some events. An element can have a text as its listener.
func (flow *programFlow) runNamed(site *shimast.Node, names string) {
	for _, name := range listedNames(names) {
		flow.runListeners(site, flow.events.listenersOf(name))
	}

	if slices.ContainsFunc(listedNames(names), func(name string) bool { return flow.hasAttribute(site, name) }) {
		flow.askTexts(site, flow.events.texts)
	}
}

// passWaiting gives other code the values that waited for the first event.
func (flow *programFlow) passWaiting() {
	if flow.events.isRaised {
		return
	}

	flow.events.isRaised = true
	for _, value := range flow.events.waiting {
		flow.move(value, flow.events.passed)
	}
}

// raiseGiven runs the listeners of the event that dispatchEvent gets.
func (flow *programFlow) raiseGiven(call *callFlow) {
	name := flow.raisedName(call.site)

	if name == anyEvent || name == clickEvent {
		flow.runListeners(call.site, flow.events.every)
	} else {
		flow.runListeners(call.site, flow.events.listenersOf(name))
	}

	if name == anyEvent || flow.hasAttribute(call.site, name) {
		flow.askTexts(call.site, flow.events.texts)
	}
}

// runListeners lets a place run every function that a cell of listeners holds.
func (flow *programFlow) runListeners(site *shimast.Node, listeners *valueCell) {
	if flow.given == nil {
		flow.handOver(site, flow.groupOf(listeners))
	} else {
		flow.giveKept(site, listeners)
	}
}

// raisedName is the name of the event that a call of dispatchEvent makes, or anyEvent: a new
// object of the platform with a written name, also behind a constant that nothing else changes.
func (flow *programFlow) raisedName(call *shimast.Node) string {
	if call.Kind != shimast.KindCallExpression || len(call.Arguments()) != singleArgument {
		return anyEvent
	}

	made := skipOuter(call.Arguments()[settings.FirstArgument])
	if symbol := flow.graph.analyzer.variableOf(made); symbol != nil {
		if !flow.isOnlyDispatched(symbol) {
			return anyEvent
		}

		made = skipOuter(symbol.ValueDeclaration().Initializer())
	}

	return flow.nameOfEvent(made)
}

// nameOfEvent is the name of a new object of the platform, or anyEvent.
func (flow *programFlow) nameOfEvent(made *shimast.Node) string {
	if made.Kind != shimast.KindNewExpression || len(made.Arguments()) == settings.EmptyLength ||
		!flow.graph.analyzer.isPlatformName(skipOuter(made.Expression())) {
		return anyEvent
	}

	name, isKnown := flow.keyName(made.Arguments()[settings.FirstArgument])
	if !isKnown {
		return anyEvent
	}

	return name
}

// isOnlyDispatched reports whether a variable is a constant that only dispatchEvent gets.
func (flow *programFlow) isOnlyDispatched(symbol *shimast.Symbol) bool {
	declaration := symbol.ValueDeclaration()

	return isNamedConstant(declaration) && flow.graph.analyzer.everyMention(symbol, func(use *shimast.Node) bool {
		return use == declaration.Name() || flow.isDispatched(use)
	})
}

// isDispatched reports whether a use of an event is the argument of dispatchEvent.
func (flow *programFlow) isDispatched(use *shimast.Node) bool {
	call := use.Parent

	return call.Kind == shimast.KindCallExpression && slices.Contains(call.Arguments(), use) &&
		flow.callsLibrary(call, "EventTarget.dispatchEvent")
}

// hasAttribute reports whether an element of a page has an attribute for the listener of an
// event, such as onclick.
func (flow *programFlow) hasAttribute(site *shimast.Node, name string) bool {
	checker := flow.graph.analyzer.checker
	handlers := checker.ResolveName("GlobalEventHandlers", site, shimast.SymbolFlagsType, false)

	return handlers == nil ||
		checker.GetPropertyOfType(checker.GetDeclaredTypeOfSymbol(handlers), handlerPrefix+name) != nil
}

// runInserted lets a place that puts nodes into a page run what is loaded there at once.
func (flow *programFlow) runInserted(site *shimast.Node) {
	flow.runListeners(site, flow.events.inserted)
	flow.askTexts(site, flow.events.loadTexts)
}

// askTexts leaves a place undecided when a text of the program can hold a listener that it runs:
// the plugin does not see the code of the text.
func (flow *programFlow) askTexts(site *shimast.Node, texts *listenerTexts) {
	texts.sites = append(texts.sites, site)

	if !texts.isRead {
		texts.isRead = true
		if texts.handlers.areIn(flow.graph.analyzer) {
			flow.findText(texts)
		}
	}

	if texts.isFound {
		flow.undecideOnce(site, false, unseenListener)
	}
}

// findText notes that a text of the program can hold a listener.
func (flow *programFlow) findText(texts *listenerTexts) {
	texts.isFound = true
	for _, site := range texts.sites {
		flow.undecideOnce(site, false, unseenListener)
	}
}

// textGap stands in a text for a part that the program calculates.
const textGap = "\x00"

// handlerTexts finds the texts that give an element a listener. The expressions are compiled once,
// because every text of the program is asked.
type handlerTexts struct {
	// written finds the attribute itself, and begun one whose name goes on with a calculated part, as
	// in "<iframe on" + event + "=run()>".
	written, begun *regexp.Regexp
	// named finds a text that is nothing but such a name, and nameless an attribute whose whole name is
	// calculated: "<iframe " + name + "=run()>". Only both together give a listener.
	named, nameless *regexp.Regexp
	// later are the elements that raise the event in a later task, and quoted the values of
	// attributes: nothing in them is an attribute.
	later, quoted *regexp.Regexp
}

// listenersInTexts finds the listeners of every event.
func listenersInTexts() *handlerTexts { return textsWithHandler(`[a-z]+`, `[^\s\S]`) }

// loadListenersInTexts finds the listeners of load that can run while the element comes into the
// page. A picture, a script and a style raise load in a later task
// (https://html.spec.whatwg.org/multipage/images.html#update-the-image-data), and every other
// element, such as an iframe, counts as one that does so at once.
func loadListenersInTexts() *handlerTexts {
	return textsWithHandler(loadEvent, `(?i)<(img|link|script|style)\s[^<>]*`)
}

func textsWithHandler(events, later string) *handlerTexts {
	const start = `<[a-z][^<>]*[\s"'/]`

	return &handlerTexts{
		written: regexp.MustCompile(`(?i)(^|[\s"'/])on` + events + `\s*=`),
		begun: regexp.MustCompile(`(?i)` + start + `on?[a-z]*` + textGap + `[a-z` + textGap + `]*\s*=|` +
			start + `on[a-z]*` + textGap),
		named:    regexp.MustCompile(`(?i)^on` + events + `$`),
		nameless: regexp.MustCompile(`(?i)` + start + textGap + `\s*=`),
		later:    regexp.MustCompile(later),
		quoted:   regexp.MustCompile(`=\s*("[^"]*"|'[^']*')`),
	}
}

// areIn reports whether the texts of the program can give an element a listener.
func (texts *handlerTexts) areIn(analyzer *Analyzer) bool {
	return analyzer.hasText(texts.holds) ||
		analyzer.hasText(texts.nameless.MatchString) && analyzer.hasText(texts.named.MatchString)
}

// holds reports whether a text gives an element a listener by itself.
func (texts *handlerTexts) holds(text string) bool {
	text = texts.later.ReplaceAllString(text, "")

	return texts.written.MatchString(text) ||
		strings.Contains(text, textGap) && texts.begun.MatchString(texts.quoted.ReplaceAllString(text, `=""`))
}

// hasText reports whether one of the texts of the program is one that is asked for. The parts of a
// template and of a sum are also asked for as one text.
func (analyzer *Analyzer) hasText(isMeant func(text string) bool) bool {
	var has func(node *shimast.Node) bool

	has = func(node *shimast.Node) bool {
		switch node.Kind {
		case shimast.KindStringLiteral, shimast.KindNoSubstitutionTemplateLiteral, shimast.KindTemplateHead,
			shimast.KindTemplateMiddle, shimast.KindTemplateTail:
			return isMeant(node.Text())
		case shimast.KindTemplateExpression, shimast.KindBinaryExpression:
			return !isPartOfSum(node) && isMeant(joinedText(node)) || node.ForEachChild(has)
		default:
			return node.ForEachChild(has)
		}
	}

	return slices.ContainsFunc(analyzer.followedFiles(), func(file *shimast.SourceFile) bool {
		return file.AsNode().ForEachChild(has)
	})
}

// isPartOfSum reports whether a longer sum has an expression as its left side.
func isPartOfSum(node *shimast.Node) bool {
	return isSum(node) && isSum(node.Parent) && node.Parent.AsBinaryExpression().Left == node
}

func isSum(node *shimast.Node) bool {
	return node.Kind == shimast.KindBinaryExpression &&
		node.AsBinaryExpression().OperatorToken.Kind == shimast.KindPlusToken
}

// joinedText is the text of a template or of a sum, with textGap for each part that is calculated.
func joinedText(node *shimast.Node) string {
	var parts []string

	for isSum(node) {
		parts = append(parts, joinedText(skipOuter(node.AsBinaryExpression().Right)))
		node = skipOuter(node.AsBinaryExpression().Left)
	}

	switch node.Kind {
	case shimast.KindStringLiteral, shimast.KindNoSubstitutionTemplateLiteral:
		parts = append(parts, node.Text())
	case shimast.KindTemplateExpression:
		template := node.AsTemplateExpression()
		text := strings.Builder{}
		text.WriteString(template.Head.Text())

		for _, span := range template.TemplateSpans.Nodes {
			text.WriteString(joinedText(skipOuter(span.Expression())))
			text.WriteString(span.AsTemplateSpan().Literal.Text())
		}

		parts = append(parts, text.String())
	default:
		parts = append(parts, textGap)
	}

	slices.Reverse(parts)

	return strings.Join(parts, "")
}

// makeForPage notes what a call makes that runs a text later: a script, or an attribute that
// holds a listener. A name that is not known can be one of them. The name of the attribute of a listener
// always starts with on
// (https://html.spec.whatwg.org/multipage/webappapis.html#event-handler-content-attributes).
func (flow *programFlow) makeForPage(run *libraryRun) {
	_, method, _ := strings.Cut(run.name, memberSeparator)
	position := settings.FirstArgument

	if strings.HasSuffix(method, "NS") || method == documentMaker {
		position = settings.SecondArgument
	}

	switch {
	case givesNoName(method):
	case strings.Contains(method, "Attribute"):
		flow.makeAttribute(run, position)
	case strings.HasPrefix(method, "create") && !flow.namesNoScript(run, method, position),
		flow.graph.analyzer.copiesScript(run.call.site, method):
		flow.events.makesScripts = true
		flow.move(flow.events.every, flow.events.scripts)
		flow.move(flow.events.scripts, flow.events.inserted)
	default:
	}
}

// copiesScript reports whether a call copies an element whose type is that of a script. The copy of a script
// that had no text has not run either, so it runs the text that the program gives it
// (https://html.spec.whatwg.org/multipage/scripting.html#script-processing-model).
func (analyzer *Analyzer) copiesScript(site *shimast.Node, method string) bool {
	if site.Kind != shimast.KindCallExpression {
		return false
	}

	copied := skipOuter(site.Expression())

	switch {
	case method == "importNode" && len(site.Arguments()) > settings.EmptyLength:
		copied = site.Arguments()[settings.FirstArgument]
	case method == cloningMethod && isMemberAccess(copied):
		copied = copied.Expression()
	default:
		return false
	}

	return slices.ContainsFunc(presentMembers(analyzer.checker.GetTypeAtLocation(copied)), analyzer.isScript)
}

// isScript reports whether a type is that of a script in HTML or in SVG.
func (analyzer *Analyzer) isScript(element *shimchecker.Type) bool {
	return element.Symbol() != nil && element.Symbol().Name() == "SVGScriptElement" ||
		analyzer.checker.GetPropertyOfType(element, "noModule") != nil
}

// documentMaker makes a document with an element that has the given name
// (https://dom.spec.whatwg.org/#dom-domimplementation-createdocument).
const documentMaker = "createDocument"

// givesNoName reports whether a method whose name says that it makes something, or that it is about an
// attribute, gives no element and no attribute a name that the program chooses. Every other such method
// counts as one that does.
func givesNoName(method string) bool {
	return slices.Contains(slices.Concat(
		// They make nodes that are no elements, a document with the elements html, head, title and body, or
		// objects that go through nodes (https://dom.spec.whatwg.org/#interface-document,
		// https://dom.spec.whatwg.org/#dom-domimplementation-createhtmldocument).
		listedNames("createCDATASection createComment createDocumentFragment createDocumentType createEvent "+
			"createHTMLDocument createNodeIterator createProcessingInstruction createRange createTextNode "+
			"createTreeWalker"),
		// The standard says which part of a table they make (https://html.spec.whatwg.org/multipage/tables.html).
		listedNames("createCaption createTBody createTFoot createTHead"),
		// They make pictures and addresses, and no node (https://html.spec.whatwg.org/multipage/canvas.html,
		// https://w3c.github.io/FileAPI/#dfn-createObjectURL).
		listedNames("createConicGradient createImageData createLinearGradient createObjectURL createPattern "+
			"createRadialGradient"),
		// They read or remove an attribute, or get one that createAttribute has made
		// (https://dom.spec.whatwg.org/#interface-element).
		listedNames("getAttribute getAttributeNS getAttributeNames getAttributeNode getAttributeNodeNS "+
			"hasAttribute hasAttributeNS hasAttributes removeAttribute removeAttributeNS removeAttributeNode "+
			"setAttributeNode setAttributeNodeNS"),
	), method)
}

// namesNoScript reports whether the element that a call makes is no script. The element of a new document
// is one only when its name without a prefix is script, and null or an empty name gives none.
func (flow *programFlow) namesNoScript(run *libraryRun, method string, position int) bool {
	if method != documentMaker {
		return flow.namesNo(run.call, position, func(name string) bool {
			return !flow.graph.analyzer.isInertElement(run.call.site, name)
		})
	}

	return isWrittenMissing(run.call.site, position) || flow.namesNo(run.call, position, func(name string) bool {
		return name[strings.LastIndex(name, prefixSign)+singleMember:] == scriptTag
	})
}

const (
	// prefixSign stands between the prefix and the name of an element.
	prefixSign = ":"
	scriptTag  = "script"
)

// isWrittenMissing reports whether a call has null or undefined at a position.
func isWrittenMissing(call *shimast.Node, position int) bool {
	return call.Kind == shimast.KindCallExpression && position < len(call.Arguments()) &&
		!slices.ContainsFunc(call.Arguments(), isSpread) && isMissingValue(call.Arguments()[position])
}

// isInertElement reports whether an element with a name runs no text as code. The declarations name
// every element of the standard with its type, and only the types of a script have a text that runs
// (https://html.spec.whatwg.org/multipage/scripting.html#script-processing-model). A name with a hyphen
// is one of a custom element, and any other name gives an unknown element, which does nothing
// (https://html.spec.whatwg.org/multipage/dom.html#elements-in-the-dom). A name with a prefix counts
// as one that is not known.
func (analyzer *Analyzer) isInertElement(site *shimast.Node, name string) bool {
	name = strings.ToLower(name)
	if strings.Contains(name, nameHyphen) {
		return true
	}

	elements := analyzer.elementsNamed(site, name)

	return len(elements) > settings.EmptyLength && all(elements, func(element *shimchecker.Type) bool {
		return element.Symbol() != nil && !analyzer.isScript(element)
	})
}

// elementsNamed are the types of the elements that the declarations of a page know under a name.
func (analyzer *Analyzer) elementsNamed(site *shimast.Node, name string) []*shimchecker.Type {
	var elements []*shimchecker.Type

	for _, declared := range listedNames("HTMLElementTagNameMap SVGElementTagNameMap MathMLElementTagNameMap") {
		symbol := analyzer.checker.ResolveName(declared, site, shimast.SymbolFlagsType, false)
		if symbol == nil {
			return nil
		}

		names := analyzer.checker.GetDeclaredTypeOfSymbol(symbol)
		if element := analyzer.checker.GetPropertyOfType(names, name); element != nil {
			elements = append(elements, analyzer.checker.GetTypeOfSymbol(element))
		}
	}

	return elements
}

// makeAttribute is makeForPage for an attribute, whose name is the argument at a position.
func (flow *programFlow) makeAttribute(run *libraryRun, position int) {
	texts, loadTexts := flow.events.texts, flow.events.loadTexts
	isListener := func(name string) bool { return strings.HasPrefix(strings.ToLower(name), handlerPrefix) }
	isLoad := func(name string) bool { return strings.EqualFold(name, handlerPrefix+loadEvent) }

	if !texts.isFound && !flow.namesNo(run.call, position, isListener) {
		flow.findText(texts)
	}

	if !loadTexts.isFound && flow.canGetLoad(run) && !flow.namesNo(run.call, position, isLoad) {
		flow.findText(loadTexts)
	}
}

// canGetLoad reports whether the element that a call gives an attribute can be a frame. An
// attribute that has no element yet can come to every one.
func (flow *programFlow) canGetLoad(run *libraryRun) bool {
	if run.call.site.Kind != shimast.KindCallExpression || !strings.HasPrefix(run.name, elementTypeName) {
		return true
	}

	callee := skipOuter(run.call.site.Expression())

	return !isMemberAccess(callee) || flow.canBeFrame(callee.Expression())
}

// namesNo reports whether an argument of a call is a text of which each value is written in the
// program, and none is one of some names.
func (flow *programFlow) namesNo(call *callFlow, position int, isName func(name string) bool) bool {
	if call.site.Kind != shimast.KindCallExpression || position >= len(call.site.Arguments()) ||
		position >= len(call.arguments) || slices.ContainsFunc(call.site.Arguments(), isSpread) ||
		flow.of(call.site.Arguments()[position]) != call.arguments[position] {
		return false
	}

	return flow.isNoneOf(call.site.Arguments()[position], isName, map[*shimast.Node]bool{})
}

// isNoneOf is namesNo for an expression. A parameter has the texts of the calls of its function
// in the program; what other code gives is the duty of that code.
func (flow *programFlow) isNoneOf(text *shimast.Node, isName func(name string) bool, seen map[*shimast.Node]bool) bool {
	text = skipOuter(text)

	if name, isKnown := flow.keyName(text); isKnown {
		return !isName(name)
	}

	if branches := choicesOf(text); branches != nil {
		return all(branches, func(branch *shimast.Node) bool { return flow.isNoneOf(branch, isName, seen) })
	}

	symbol := flow.graph.analyzer.variableOf(text)

	return flow.readsPageName(text) || symbol != nil && symbol.ValueDeclaration() != nil &&
		symbol.ValueDeclaration().Kind == shimast.KindParameter && flow.getsNoneOf(symbol, isName, seen)
}

// readsPageName reports whether an expression reads the name of an attribute or of a node. It never changes
// (https://dom.spec.whatwg.org/#interface-attr, https://dom.spec.whatwg.org/#dom-node-nodename), so it
// comes from outside, or from a place of the program that gave the name and is asked itself (makeForPage).
func (flow *programFlow) readsPageName(expression *shimast.Node) bool {
	name := accessedName(expression)
	if name == nil {
		return false
	}

	symbol := flow.graph.analyzer.checker.GetSymbolAtLocation(name)

	return symbol != nil && symbol.Parent() != nil && isPlatformSymbol(symbol.Parent()) &&
		slices.Contains(
			listedNames("Attr.localName Attr.name Element.localName Element.tagName Node.nodeName"),
			symbol.Parent().Name()+memberSeparator+symbol.Name()) &&
		flow.isChecked(expression.Expression())
}

// getsNoneOf is isNoneOf for a parameter.
func (flow *programFlow) getsNoneOf(
	symbol *shimast.Symbol, isName func(name string) bool, seen map[*shimast.Node]bool,
) bool {
	parameter := symbol.ValueDeclaration()
	if seen[parameter] {
		return true
	}

	seen[parameter] = true
	function := parameter.Parent

	return !isPatternOrRest(parameter) && parameter.Initializer() == nil && isCode(function) &&
		!mentionsArguments(function) && !flow.graph.analyzer.assignsParameter(parameter) &&
		flow.graph.analyzer.isOnlyCalled(function, func(call *shimast.Node) bool {
			given := argumentGiven(call, symbol)

			return given != nil && !slices.ContainsFunc(call.Arguments(), isSpread) &&
				flow.isNoneOf(given, isName, seen)
		})
}

// writeListener notes what is written to a member of an object that the page or other code can
// have: element.onclick = run registers a listener.
func (flow *programFlow) writeListener(held *entity, use *memberUse) {
	isPart := held.kind == objectEntity && held.mixed
	if !isPart && !slices.Contains([]entityKind{outsideEntity, libraryEntity, unknownEntity}, held.kind) {
		return
	}

	switch name, isHandler := strings.CutPrefix(use.name, handlerPrefix); {
	case use.named && isHandler:
		flow.hearWritten(name, use)
	case !use.named && !flow.writesList(use.site):
		flow.hearWritten(anyEvent, use)
	case !isPart:
		flow.passOn(use.written)
	default:
	}
}

// hearWritten notes the listener that is written to a member of an object.
func (flow *programFlow) hearWritten(name string, use *memberUse) {
	flow.hear(name, use.written)

	if !isMemberAccess(use.site) || flow.canBeFrame(use.site.Expression()) {
		flow.hearInserted(name, use.written)
	}
}

// writeListeners is writeListener for Object.assign, which can write each member of what it gets.
func (flow *programFlow) writeListeners(call *callFlow, target *entity, given *valueCell) {
	if target.kind == outsideEntity || target.kind == libraryEntity || target.kind == objectEntity && target.mixed {
		flow.hear(anyEvent, given)

		if call.site.Kind != shimast.KindCallExpression || call.spread ||
			len(call.site.Arguments()) == settings.EmptyLength ||
			flow.canBeFrame(call.site.Arguments()[settings.FirstArgument]) {
			flow.hearInserted(anyEvent, given)
		}
	}
}

// raisesOnce reports whether a function raises its event once for each object: click does
// nothing while the click of the element runs
// (https://html.spec.whatwg.org/multipage/interaction.html#dom-click), and abort does nothing for a
// signal that is aborted (https://dom.spec.whatwg.org/#abortsignal-signal-abort).
func (function endingFunction) raisesOnce() bool {
	return function.raises == raisesAll || function.raises == raisesAbort
}

// onceFor notes the code that makes the only object of such a call: a constant has one object
// each time when the code around it runs.
func (flow *programFlow) onceFor(run *libraryRun) {
	site := run.call.site
	if !run.behaviour.raisesOnce() || site.Kind != shimast.KindCallExpression {
		return
	}

	callee := skipOuter(site.Expression())
	if callee.Kind != shimast.KindPropertyAccessExpression {
		return
	}

	symbol := flow.graph.analyzer.variableOf(callee.Expression())
	if symbol != nil && isConstant(symbol) {
		flow.graph.once[site] = flow.graph.runner(symbol.ValueDeclaration())
	}
}

// repeats reports whether a call can run its code without an end. One that raises an event once
// for each object can do so only when the recursion makes such objects again and again, so the
// code that makes them has to run in it. The code of a file runs once.
//
// A place that only takes elements out of the page runs what happens to them, which can take out others:
// this ends with the last element, unless code of the recursion makes or moves some.
func (graph *callGraph) repeats(run graphRun) bool {
	if graph.leaving[run.code] && graph.removals[run.site] && graph.makes[run.site] == nil {
		return graph.reaches(run.code, func(code *shimast.Node) bool { return graph.makers[code] })
	}

	maker, isOnce := graph.once[run.site]

	return !isOnce || maker.Kind != shimast.KindSourceFile &&
		graph.reaches(run.from, func(code *shimast.Node) bool { return code == maker })
}

// repeated are the parts that are left of a part without the calls that cannot repeat.
func (graph *callGraph) repeated(part *recursivePart) []*recursivePart {
	isOrdered := graph.makesInOrder(part)

	runs := slices.DeleteFunc(slices.Clone(part.runs), func(run graphRun) bool {
		return isOrdered && graph.makes[run.site] != nil || !graph.repeats(run)
	})
	if len(runs) == len(part.runs) {
		return []*recursivePart{part}
	}

	return circles(part.codes, runs)
}
