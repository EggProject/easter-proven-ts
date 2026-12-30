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
//
// The page registers no class for elements here: customElements.define is in no list, so a
// program that defines one has a message already.

// raisedEvents are the listeners that a function of the page runs before it returns.
type raisedEvents int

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
	// insertsNodes puts elements into the page. An iframe with an empty page is loaded at once
	// (https://html.spec.whatwg.org/multipage/iframe-embed-object.html#process-the-iframe-attributes),
	// and the text of a script runs at once.
	insertsNodes
)

const (
	clickEvent = "click"
	loadEvent  = "load"
	scriptTag  = "script"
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
	// passed holds what other code got from the program: it can listen to every event.
	passed *valueCell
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
}

// listenerTexts are the texts of a program that can be attributes with a listener of some events.
type listenerTexts struct {
	// holds reports whether a text of the program has such an attribute.
	holds func(text string) bool
	// sites are the places that raise one of the events.
	sites []*shimast.Node
	// isRead says that the texts of the program were searched, and isFound that there is one.
	isRead, isFound bool
}

func newPageEvents() *pageEvents {
	return &pageEvents{
		heard: map[string]*valueCell{}, every: newCell(), inserted: newCell(), passed: newCell(), waiting: nil,
		isRaised:  false,
		texts:     &listenerTexts{holds: holdsListener, sites: nil, isRead: false, isFound: false},
		loadTexts: &listenerTexts{holds: holdsLoadListener, sites: nil, isRead: false, isFound: false},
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

	if options := call.Arguments(); len(options) > thirdArgument && !leavesCapture(skipOuter(options[thirdArgument])) {
		return true
	}

	callee := skipOuter(call.Expression())

	return callee.Kind != shimast.KindIdentifier &&
		(!isMemberAccess(callee) || flow.canBeFrame(callee.Expression()))
}

// leavesCapture reports whether the options of a listener are written and do not capture.
func leavesCapture(options *shimast.Node) bool {
	return options.Kind == shimast.KindFalseKeyword ||
		options.Kind == shimast.KindObjectLiteralExpression &&
			all(options.AsObjectLiteralExpression().Properties.Nodes, func(property *shimast.Node) bool {
				return property.Kind == shimast.KindPropertyAssignment && nameText(property.Name()) != "" &&
					nameText(property.Name()) != "capture"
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
	flow.move(argument, nodes)
	flow.eachOrGroup(argument, func(held *entity) { flow.membersOf(held, nodes) })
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
	case insertsNodes:
		flow.runInserted(call.site)

		return
	case raisesAll:
		flow.runListeners(call.site, events.every)
		flow.askTexts(call.site, events.texts)
	case raisesFocus:
		for _, name := range listedNames("blur change focus focusin focusout") {
			flow.runListeners(call.site, events.listenersOf(name))
		}

		flow.askTexts(call.site, events.texts)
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
		if flow.graph.analyzer.hasText(texts.holds) {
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

// holdsListener reports whether a text has an attribute with a listener.
func holdsListener(text string) bool {
	return regexp.MustCompile(`(?i)(^|[\s"'/])on[a-z]+\s*=`).MatchString(text)
}

// holdsLoadListener reports whether a text has an attribute with a listener of load that can run
// while the element comes into the page. A picture, a script and a style raise load in a later task
// (https://html.spec.whatwg.org/multipage/images.html#update-the-image-data), and every other
// element, such as an iframe, counts as one that does so at once.
func holdsLoadListener(text string) bool {
	const attribute = `(?i)(^|[\s"'/])onload\s*=`

	later := regexp.MustCompile(`(?i)<(img|link|script|style)\s[^<>]*`)

	return regexp.MustCompile(attribute).MatchString(later.ReplaceAllString(text, ""))
}

// hasText reports whether one of the texts of the program is one that is asked for.
func (analyzer *Analyzer) hasText(isMeant func(text string) bool) bool {
	var has func(node *shimast.Node) bool

	has = func(node *shimast.Node) bool {
		switch node.Kind {
		case shimast.KindStringLiteral, shimast.KindNoSubstitutionTemplateLiteral, shimast.KindTemplateHead,
			shimast.KindTemplateMiddle, shimast.KindTemplateTail:
			return isMeant(node.Text())
		default:
			return node.ForEachChild(has)
		}
	}

	return slices.ContainsFunc(analyzer.followedFiles(), func(file *shimast.SourceFile) bool {
		return file.AsNode().ForEachChild(has)
	})
}

// makeForPage notes what a call makes that runs a text later: a script, or an attribute that
// holds a listener. A name that is not known can be one of them.
func (flow *programFlow) makeForPage(run *libraryRun) {
	_, method, _ := strings.Cut(run.name, memberSeparator)
	position, isElement := settings.FirstArgument, strings.HasPrefix(method, "createElement")

	if strings.HasSuffix(method, "NS") {
		position = settings.SecondArgument
	}

	isScript := func(name string) bool {
		return strings.ToLower(name[strings.LastIndex(name, ":")+singleMember:]) == scriptTag
	}

	switch {
	case isElement && !flow.namesNo(run.call, position, isScript):
		flow.move(flow.events.every, flow.events.inserted)
	case slices.Contains([]string{
		"createAttribute", "createAttributeNS", "setAttribute", "setAttributeNS", "toggleAttribute",
	}, method):
		flow.makeAttribute(run, position)
	default:
	}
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

	return symbol != nil && symbol.ValueDeclaration() != nil &&
		symbol.ValueDeclaration().Kind == shimast.KindParameter && flow.getsNoneOf(symbol, isName, seen)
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
func (graph *callGraph) repeats(run codeRun) bool {
	maker, isOnce := graph.once[run.site]

	return !isOnce || maker.Kind != shimast.KindSourceFile &&
		graph.reaches(run.from, func(code *shimast.Node) bool { return code == maker })
}

// repeated are the parts that are left of a part without the calls that cannot repeat.
func (graph *callGraph) repeated(part *recursivePart) []*recursivePart {
	runs := slices.DeleteFunc(slices.Clone(part.runs), func(run codeRun) bool { return !graph.repeats(run) })
	if len(runs) == len(part.runs) {
		return []*recursivePart{part}
	}

	return circles(part.codes, runs)
}
