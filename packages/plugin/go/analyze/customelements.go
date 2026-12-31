package analyze

import (
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// A program can define elements of its own. The page runs their methods, which the standard calls
// reactions, before the function returns that makes, moves or changes such an element
// (https://html.spec.whatwg.org/multipage/custom-elements.html#cereactions). So a place that does this
// gets an edge to the reactions of each own element that it can make, move or change.
//
// A chain of reactions without an end makes new elements again and again, or moves the same ones again
// and again, because a page has a finite number of nodes. The place that makes an element, or that puts
// it anywhere, has the edge. So what stands inside of an element that only moves needs none, as long as
// no place of the program moves nodes that the page has already (foundElements.isHeld).

// elementKey names some own elements: those with a name, those of a class, or all.
type elementKey struct {
	class *shimast.Node
	name  string
}

const (
	// unnamedElement stands for the elements that are defined under a name that is not known.
	unnamedElement = "?"
	// copiedElement stands for the elements that a template can hold, and calculatedElement for those
	// that a text can hold of which the program calculates a part.
	copiedElement     = "<template>"
	calculatedElement = "<text>"
	// anyAttribute stands for an attribute whose name is not known.
	anyAttribute      = ""
	attributeReaction = "attributeChangedCallback"
	// elementConstructor gives the object that new made, and no other element of the page
	// (https://html.spec.whatwg.org/multipage/dom.html#html-element-constructors).
	elementConstructor = "HTMLElement.new"
	leavingReaction    = "disconnectedCallback"
	formReaction       = "formAssociatedCallback"
	disabledReaction   = "formDisabledCallback"
	// nameHyphen stands in the name of each own element, and of no other one.
	nameHyphen       = "-"
	definingFunction = "CustomElementRegistry.define"
)

// elementReactions are the methods of some own elements that the page runs.
type elementReactions struct {
	// makes are the constructors, and lives everything that runs when an element is made or moves.
	makes, lives *sharedCalls
	// leaves run when an element goes out of the page, and resets when a form gets its first values.
	leaves, resets *sharedCalls
	// attributes run when an attribute with the name changes.
	attributes map[string]*sharedCalls
}

// ownElements are the own elements of a program.
type ownElements struct {
	reactions map[elementKey]*elementReactions
	// classes are the classes that the program defines, by the names of their elements.
	classes map[string][]*shimast.Node
	// kept are the elements in the markup of the program (elementsKept), found when a place asks.
	kept map[keptMarkup]*foundElements
	// waiting are the places that can run reactions, as long as no element is defined, and held those
	// that move an element whose content is not followed, as long as nothing moves the nodes of the page.
	waiting, held []func()
	// isDefined says that the program defines an element, and moves that a place moves nodes that the
	// page has already.
	isDefined, moves bool
}

func newOwnElements() *ownElements {
	return &ownElements{
		reactions: map[elementKey]*elementReactions{}, classes: map[string][]*shimast.Node{},
		kept: map[keptMarkup]*foundElements{}, waiting: nil, held: nil, isDefined: false, moves: false,
	}
}

// reactionsOf are the reactions of the elements with a key.
func (flow *programFlow) reactionsOf(key elementKey) *elementReactions {
	own := flow.events.own
	if own.reactions[key] == nil {
		shared := func() *sharedCalls { return newSharedCalls(flow.giveBack()) }
		own.reactions[key] = &elementReactions{
			makes: shared(), lives: shared(), leaves: shared(), resets: shared(), attributes: map[string]*sharedCalls{},
		}
	}

	return own.reactions[key]
}

// attribute are the reactions to a change of one attribute.
func (reactions *elementReactions) attribute(flow *programFlow, name string) *sharedCalls {
	if reactions.attributes[name] == nil {
		reactions.attributes[name] = newSharedCalls(flow.giveBack())
	}

	return reactions.attributes[name]
}

// whenDefined does something as soon as the program defines an element: without one, no place runs a
// reaction, and nothing is searched.
func (flow *programFlow) whenDefined(run func()) {
	if own := flow.events.own; own.isDefined {
		run()
	} else {
		own.waiting = append(own.waiting, run)
	}
}

// defineElement follows customElements.define. It reads which attributes the class observes, and turns
// the elements with the name that the page has already into own ones
// (https://html.spec.whatwg.org/multipage/custom-elements.html#dom-customelementregistry-define).
func (flow *programFlow) defineElement(call *callFlow) {
	name := flow.definedName(call.site)

	flow.each(call.argument(settings.SecondArgument), func(class *entity) {
		switch class.kind {
		case classEntity:
			flow.defineClass(call.site, name, class)
		case unknownEntity:
			flow.undecideOnce(call.site, false, "the class of the element is not known")
		default:
		}
	})
}

// definedName is the name under which a call defines an element.
func (flow *programFlow) definedName(site *shimast.Node) string {
	if site.Kind != shimast.KindCallExpression || len(site.Arguments()) == settings.EmptyLength {
		return unnamedElement
	}

	name, isKnown := flow.keyName(site.Arguments()[settings.FirstArgument])
	if !isKnown {
		return unnamedElement
	}

	return name
}

// defineClass defines the elements of one class.
func (flow *programFlow) defineClass(site *shimast.Node, name string, class *entity) {
	for _, member := range []string{"observedAttributes", "formAssociated", "disabledFeatures"} {
		flow.readByPage(site, class, member)
	}

	for _, key := range []elementKey{
		{name: name, class: nil}, {name: "", class: class.node}, {name: "", class: nil},
	} {
		flow.fillReactions(flow.reactionsOf(key), class)
	}

	flow.graph.defined = append(flow.graph.defined, class.node)
	flow.events.own.classes[name] = append(flow.events.own.classes[name], class.node)

	flow.runShared(site, flow.reactionsOf(elementKey{name: "", class: class.node}).lives)
	flow.beginReactions()
}

// readByPage runs the accessors under a name, which the page reads.
func (flow *programFlow) readByPage(site *shimast.Node, held *entity, name string) {
	flow.each(flow.hiddenMember(held, name).getters, func(getter *entity) {
		flow.runHidden(site, getter, flow.only(held), nil, flow.ignored)
	})
}

// beginReactions lets the places run that waited for the first own element.
func (flow *programFlow) beginReactions() {
	own := flow.events.own
	if own.isDefined {
		return
	}

	own.isDefined = true
	for _, run := range own.waiting {
		run()
	}
}

// fillReactions adds the reactions of a class
// (https://html.spec.whatwg.org/multipage/custom-elements.html#custom-element-reactions).
func (flow *programFlow) fillReactions(reactions *elementReactions, class *entity) {
	instance := flow.class(class.node).instance

	share := func(calls *sharedCalls, names ...string) {
		for _, name := range names {
			flow.each(flow.hiddenMember(instance, name).values, func(method *entity) {
				flow.share(calls, method, flow.only(instance))
			})
		}
	}

	flow.shareClass(reactions.makes, class)
	flow.shareClass(reactions.lives, class)
	share(reactions.lives, "connectedCallback", leavingReaction, "adoptedCallback", "connectedMoveCallback",
		attributeReaction, formReaction, disabledReaction)
	share(reactions.leaves, leavingReaction, formReaction, disabledReaction)
	share(reactions.resets, "formResetCallback")

	for _, name := range flow.observedAttributes(class.node) {
		share(reactions.attribute(flow, name), attributeReaction)
		// A place that changes an attribute whose name is not known can change each one.
		share(reactions.attribute(flow, anyAttribute), attributeReaction)
	}

	share(reactions.attribute(flow, "form"), formReaction)
	share(reactions.attribute(flow, "disabled"), disabledReaction)
	flow.each(flow.hiddenMember(instance, leavingReaction).values, func(method *entity) {
		flow.graph.leaving[method.node] = true
	})
}

// observedAttributes are the names of the attributes whose changes a class wants to know, or only
// everyAttribute when the program calculates them.
func (flow *programFlow) observedAttributes(class *shimast.Node) []string {
	checker := flow.graph.analyzer.checker

	member := checker.GetPropertyOfType(checker.GetTypeOfSymbol(class.Symbol()), "observedAttributes")
	if member == nil || member.ValueDeclaration() == nil {
		return nil
	}

	declaration := member.ValueDeclaration()

	switch {
	case declaration.Kind == shimast.KindPropertyDeclaration && declaration.Initializer() != nil:
		return flow.attributesIn([]*shimast.Node{declaration.Initializer()})
	case declaration.Kind == shimast.KindGetAccessor && declaration.Body() != nil:
		return flow.attributesIn(returnedBy(declaration))
	default:
		return []string{everyAttribute}
	}
}

// attributesIn are the names in some written lists, or only everyAttribute.
func (flow *programFlow) attributesIn(lists []*shimast.Node) []string {
	var names []string

	for _, list := range lists {
		list = flow.graph.analyzer.behindConstant(skipOuter(list))
		if list.Kind != shimast.KindArrayLiteralExpression {
			return []string{everyAttribute}
		}

		for _, element := range list.AsArrayLiteralExpression().Elements.Nodes {
			names = append(names, flow.attributeIn(element))
		}
	}

	return names
}

// attributeIn is the name that an element of such a list gives, or everyAttribute.
func (flow *programFlow) attributeIn(element *shimast.Node) string {
	name, isKnown := flow.keyName(element)
	if !isKnown {
		return everyAttribute
	}

	return strings.ToLower(name)
}

// everyAttribute stands for the attributes of a class whose list the program calculates.
const everyAttribute = "*"

// changeAttribute lets a place run the reactions to a change of an attribute of an element.
func (flow *programFlow) changeAttribute(site, element *shimast.Node, name string) {
	flow.whenDefined(func() {
		if flow.canBeOwnElement(element) {
			found := flow.elementChanged(site, element)
			flow.runReactions(site, found, func(reactions *elementReactions) []*sharedCalls {
				return reactions.toAttribute(flow, name)
			})
		}
	})
}

// elementChanged are the own elements that an expression can be. One that comes out of a template or of a
// text has every name.
func (flow *programFlow) elementChanged(site, element *shimast.Node) *foundElements {
	found := flow.elementsIn(site, nil, element)
	if found.isCopy || found.isText {
		return allElements(nil)
	}

	return found
}

// toAttribute are the reactions to a change of the attribute with a name, or of any one.
func (reactions *elementReactions) toAttribute(flow *programFlow, name string) []*sharedCalls {
	if name == anyAttribute {
		return []*sharedCalls{reactions.attribute(flow, anyAttribute)}
	}

	return []*sharedCalls{reactions.attribute(flow, strings.ToLower(name)), reactions.attribute(flow, everyAttribute)}
}

// canBeOwnElement reports whether an own element can have the type of an expression: it extends
// HTMLElement itself, and none of the elements of the standard.
func (flow *programFlow) canBeOwnElement(element *shimast.Node) bool {
	wide := listedNames("ChildNode Element EventTarget HTMLElement Node ParentNode")

	return slices.ContainsFunc(presentMembers(flow.graph.analyzer.checker.GetTypeAtLocation(element)),
		func(member *shimchecker.Type) bool {
			return member.Symbol() == nil || !isPlatformSymbol(member.Symbol()) ||
				slices.Contains(wide, member.Symbol().Name())
		})
}

// allElements stands for each own element.
func allElements(*shimast.Node) *foundElements {
	return &foundElements{names: nil, classes: nil, isAny: true, isCopy: false, isText: false, isHeld: false}
}

// makeElements lets a place run everything that happens to the elements that it makes or moves. The
// search finds them for this of one class, or for every one.
func (flow *programFlow) makeElements(site *shimast.Node, search func(this *shimast.Node) *foundElements) {
	found := search(nil)
	if found.isAny {
		flow.beginMoves()
	}

	if len(flow.keysOf(found)) > settings.EmptyLength {
		flow.graph.makers[flow.runnerOf(site)] = true
		flow.graph.makes[site] = append(flow.graph.makes[site], func(class *shimast.Node) ([]*shimast.Node, bool) {
			return flow.classesOf(search(class))
		})
	}

	flow.runReactions(site, found, func(reactions *elementReactions) []*sharedCalls {
		return []*sharedCalls{reactions.lives}
	})

	if !found.isAny && found.isHeld {
		flow.whenMoved(func() { flow.makeElements(site, allElements) })
	}
}

// beginMoves notes that a place moves nodes that the page has already.
func (flow *programFlow) beginMoves() {
	own := flow.events.own
	if own.moves {
		return
	}

	own.moves = true
	for _, run := range own.held {
		run()
	}
}

// whenMoved does something as soon as a place moves nodes that the page has already.
func (flow *programFlow) whenMoved(run func()) {
	if own := flow.events.own; own.moves {
		run()
	} else {
		own.held = append(own.held, run)
	}
}

// removeElements lets a place run what happens to the elements that it takes out of the page.
func (flow *programFlow) removeElements(site *shimast.Node) {
	flow.runShared(site, flow.reactionsOf(elementKey{name: "", class: nil}).leaves)
	flow.graph.removals[site] = true
}

// runReactions lets a place run some reactions of the elements that were found.
func (flow *programFlow) runReactions(
	site *shimast.Node, found *foundElements, chosen func(reactions *elementReactions) []*sharedCalls,
) {
	for _, key := range flow.keysOf(found) {
		for _, calls := range chosen(flow.reactionsOf(key)) {
			flow.runShared(site, calls)
		}
	}
}

// classesOf are the classes of the elements that were found, when they are known.
func (flow *programFlow) classesOf(found *foundElements) ([]*shimast.Node, bool) {
	own := flow.events.own

	classes := slices.Concat(found.classes, own.classes[unnamedElement])
	for _, name := range found.names {
		classes = append(classes, own.classes[name]...)
	}

	return classes, !found.isAny && !found.isCopy && !found.isText && !found.isHeld
}

// keysOf are the keys of the elements that were found. An element with a name can also be one that is
// defined under a name which is not known.
func (flow *programFlow) keysOf(found *foundElements) []elementKey {
	names, isAny := flow.namesOf(found)
	if isAny {
		return []elementKey{{name: "", class: nil}}
	}

	var keys []elementKey
	for _, name := range names {
		keys = append(keys, elementKey{name: name, class: nil})
	}

	for _, class := range found.classes {
		keys = append(keys, elementKey{name: "", class: class})
	}

	return keys
}

// namesOf are the names of the elements that were found, or true when they can have each name.
func (flow *programFlow) namesOf(found *foundElements) ([]string, bool) {
	names, isAny := slices.Clone(found.names), found.isAny

	if found.isCopy {
		names = append(names, copiedElement)
		isAny = isAny || flow.elementsInMarkup(copiedElement, fillsTemplate).isAny
	}

	if found.isText {
		names = append(names, calculatedElement)
		isAny = isAny || flow.elementsInMarkup(calculatedElement, goesAnywhere).isAny
	}

	if len(names) > settings.EmptyLength {
		names = append(names, unnamedElement)
	}

	return names, isAny
}

// elementsInMarkup are the elements whose names stand in the markup that the program keeps. What the
// file of the page holds is no code of the program.
func (flow *programFlow) elementsInMarkup(name string, least keptMarkup) *foundElements {
	own := flow.events.own
	if own.kept[least] != nil {
		return own.kept[least]
	}

	own.kept[least] = flow.elementsKept(least)
	all := flow.reactionsOf(elementKey{name: name, class: nil})

	for _, name := range own.kept[least].names {
		flow.joinReactions(flow.reactionsOf(elementKey{name: name, class: nil}), all)
	}

	return own.kept[least]
}

// joinReactions adds the reactions of some elements to those of others.
func (flow *programFlow) joinReactions(inner, outer *elementReactions) {
	flow.joinCalls(inner.makes, outer.makes)
	flow.joinCalls(inner.lives, outer.lives)
	flow.joinCalls(inner.leaves, outer.leaves)
	flow.joinCalls(inner.resets, outer.resets)
}
