package analyze

import (
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// The standards mark each function and field that runs reactions with [CEReactions]
// (https://html.spec.whatwg.org/multipage/custom-elements.html#cereactions). These lists say what each
// one does with elements. A function that changes the tree and stands in none of them counts as one that
// moves each element.

const (
	// ariaPrefix begins the name of each field and attribute for accessibility.
	ariaPrefix      = "aria"
	styleMember     = "style"
	classListMember = "classList"
	classAttribute  = "class"
)

// reactingWay is what a function of a page does with own elements.
type reactingWay uint8

const (
	// reactsNever is every function that changes no element.
	reactsNever reactingWay = iota
	// reactsToAll is a function of which no list says what it does.
	reactsToAll
	// putsArguments puts its arguments into the page, and replacesArguments takes others away too.
	putsArguments
	replacesArguments
	// putsMarkup reads its last text as markup, and replacesMarkup the first one.
	putsMarkup
	replacesMarkup
	// removesElements takes elements away.
	removesElements
	// makesNamed makes an element by its name, and copiesObject and copiesArgument make copies.
	makesNamed
	copiesObject
	copiesArgument
	// changesNamed changes the attribute that an argument names, changesUnnamed any one.
	changesNamed
	changesUnnamed
	// changesClass changes a list such as that of the classes, changesStyle the style of an element.
	changesClass
	changesStyle
	// resetsForm gives the elements of a form their first values.
	resetsForm
	// definesElement defines an own element.
	definesElement
)

// reactingFunctions are the functions that run reactions, by their names.
func reactingFunctions() map[string]reactingWay {
	ways := map[string]reactingWay{}

	for way, names := range map[reactingWay]string{
		putsArguments: "ChildNode.after ChildNode.before Document.adoptNode Element.insertAdjacentElement " +
			"HTMLOptionsCollection.add HTMLSelectElement.add Node.appendChild Node.insertBefore ParentNode.append " +
			"ParentNode.moveBefore ParentNode.prepend Range.insertNode Range.surroundContents",
		replacesArguments: "ChildNode.replaceWith Node.replaceChild ParentNode.replaceChildren",
		putsMarkup:        "Element.insertAdjacentHTML",
		replacesMarkup:    "Element.setHTML Element.setHTMLUnsafe ShadowRoot.setHTMLUnsafe",
		removesElements: "ChildNode.remove HTMLOptionsCollection.remove HTMLSelectElement.remove " +
			"HTMLTableElement.deleteCaption HTMLTableElement.deleteRow HTMLTableElement.deleteTFoot " +
			"HTMLTableElement.deleteTHead HTMLTableRowElement.deleteCell HTMLTableSectionElement.deleteRow " +
			"Node.removeChild Range.deleteContents Selection.deleteFromDocument",
		makesNamed:     "Document.createElement Document.createElementNS",
		copiesObject:   "Node.cloneNode",
		copiesArgument: "Document.importNode",
		changesNamed: "Element.removeAttribute Element.removeAttributeNS Element.setAttribute Element.setAttributeNS " +
			"Element.toggleAttribute",
		changesUnnamed: "Element.removeAttributeNode Element.setAttributeNode Element.setAttributeNodeNS " +
			"NamedNodeMap.removeNamedItem NamedNodeMap.removeNamedItemNS NamedNodeMap.setNamedItem " +
			"NamedNodeMap.setNamedItemNS",
		changesClass: "DOMTokenList.add DOMTokenList.remove DOMTokenList.replace DOMTokenList.toggle",
		changesStyle: "Animation.commitStyles CSSStyleDeclarationBase.removeProperty " +
			"CSSStyleDeclarationBase.setProperty",
		reactsToAll: "CustomElementRegistry.initialize CustomElementRegistry.upgrade Range.cloneContents " +
			"Range.extractContents",
		resetsForm:     "HTMLFormElement.reset",
		definesElement: definingFunction,
	} {
		for _, name := range listedNames(names) {
			ways[name] = way
		}
	}

	return ways
}

// react runs the reactions that a function of a page causes.
func (flow *programFlow) react(run *libraryRun) {
	way, isKnown := flow.reacting[listedName(run.name)]
	if !isKnown && run.behaviour.raises == insertsNodes {
		way = reactsToAll
	}

	switch way {
	case reactsNever:
	case definesElement:
		flow.defineElement(run.call)
	default:
		flow.whenDefined(func() { flow.reactTo(run.call.site, way) })
	}
}

// reactTo is react for a call in the source. Another way to run such a function hides its arguments.
func (flow *programFlow) reactTo(site *shimast.Node, way reactingWay) {
	if site.Kind != shimast.KindCallExpression || !isMemberAccess(skipOuter(site.Expression())) {
		flow.reactToAll(site)

		return
	}

	switch way {
	case putsArguments, replacesArguments, putsMarkup, replacesMarkup, makesNamed, copiesObject, copiesArgument:
		flow.makeElements(site, func(this *shimast.Node) *foundElements { return flow.elementsPut(site, this, way) })
	case changesNamed, changesUnnamed, changesClass, changesStyle:
		element := elementBehind(flow.graph.analyzer, skipOuter(site.Expression()).Expression())
		flow.changeAttribute(site, element, flow.attributeNamed(site, way))
	case resetsForm:
		flow.runShared(site, flow.reactionsOf(elementKey{name: "", class: nil}).resets)
	case removesElements:
	default:
		flow.reactToAll(site)
	}

	if way.removes() {
		flow.removeElements(site)
	}
}

// removes reports whether a function takes elements away.
func (way reactingWay) removes() bool {
	return way == replacesArguments || way == replacesMarkup || way == removesElements
}

// elementsPut are the elements that a call makes, or puts into the page.
func (flow *programFlow) elementsPut(site, this *shimast.Node, way reactingWay) *foundElements {
	switch way {
	case putsArguments, replacesArguments:
		return flow.elementsIn(site, this, site.Arguments()...)
	case putsMarkup, replacesMarkup:
		return flow.elementsOfMarkup(this, site.Arguments())
	default:
		return flow.elementsIn(site, this, site)
	}
}

// reactToAll lets a place run every reaction of every own element.
func (flow *programFlow) reactToAll(site *shimast.Node) {
	flow.makeElements(site, allElements)
	flow.runShared(site, flow.reactionsOf(elementKey{name: "", class: nil}).resets)
}

// attributeNamed is the attribute that a call changes, or anyAttribute.
func (flow *programFlow) attributeNamed(call *shimast.Node, way reactingWay) string {
	callee := skipOuter(call.Expression())

	switch way {
	case changesClass:
		if accessedNameIs(flow.graph.analyzer.behindConstant(skipOuter(callee.Expression())), classListMember) {
			return classAttribute
		}

		return anyAttribute
	case changesStyle:
		return styleMember
	case changesNamed:
		position := settings.FirstArgument
		if name := accessedName(callee); name != nil && strings.HasSuffix(name.Text(), "NS") {
			position = settings.SecondArgument
		}

		return flow.attributeAt(call, position)
	default:
		return anyAttribute
	}
}

// attributeAt is the name that an argument of a call gives, or anyAttribute.
func (flow *programFlow) attributeAt(call *shimast.Node, position int) string {
	if position >= len(call.Arguments()) {
		return anyAttribute
	}

	name, isKnown := flow.keyName(call.Arguments()[position])
	if !isKnown {
		return anyAttribute
	}

	return name
}

// elementBehind is the element of a list or an object that belongs to it, such as element.classList.
func elementBehind(analyzer *Analyzer, object *shimast.Node) *shimast.Node {
	parts := listedNames("attributes classList dataset part style")

	held := analyzer.behindConstant(skipOuter(object))
	if name := accessedName(held); name != nil && slices.Contains(parts, name.Text()) &&
		analyzer.belongsToPlatform(held) {
		return held.Expression()
	}

	return object
}

// reactToWrite runs the reactions that a write to a field of an object of a page causes. A field of an
// element changes the attribute with its name, and a few of them change what stands in the element.
func (flow *programFlow) reactToWrite(site, object *shimast.Node, name string) {
	if isHandlerName(name) {
		return
	}

	flow.whenDefined(func() {
		switch reactingFields()[name] {
		case replacesMarkup:
			flow.makeElements(site, func(this *shimast.Node) *foundElements { return flow.elementsWritten(site, this) })
			flow.removeElements(site)
		case removesElements:
			flow.removeElements(site)
		case reactsToAll:
			flow.reactToAll(site)
		default:
			flow.changeAttribute(site, elementBehind(flow.graph.analyzer, object), flow.attributeOf(object, name))
		}

		if flow.canBeAttribute(object) {
			flow.runShared(site, flow.reactionsOf(elementKey{name: "", class: nil}).attribute(flow, anyAttribute))
		}
	})
}

// reactingFields are the fields that change what stands in an element, by their names. Every other field
// of an element changes its attribute.
func reactingFields() map[string]reactingWay {
	ways := map[string]reactingWay{}

	for way, names := range map[reactingWay]string{
		replacesMarkup:  "innerHTML outerHTML",
		removesElements: "data innerText length nodeValue outerText text textContent",
		reactsToAll:     "body caption tFoot tHead",
	} {
		for _, name := range listedNames(names) {
			ways[name] = way
		}
	}

	return ways
}

// canBeAttribute reports whether an object can be an attribute itself, whose text a write changes
// (https://dom.spec.whatwg.org/#set-an-existing-attribute-value).
func (flow *programFlow) canBeAttribute(object *shimast.Node) bool {
	return slices.ContainsFunc(
		presentMembers(flow.graph.analyzer.checker.GetTypeAtLocation(object)), func(member *shimchecker.Type) bool {
			return member.Symbol() != nil && isPlatformSymbol(member.Symbol()) &&
				slices.Contains([]string{"Attr", "Node"}, member.Symbol().Name())
		},
	)
}

// elementsWritten are the elements in the markup that an assignment writes.
func (flow *programFlow) elementsWritten(site, this *shimast.Node) *foundElements {
	if !isMemberAccess(site) {
		return allElements(nil)
	}

	written, _ := writtenValue(site)
	if written == nil {
		return allElements(nil)
	}

	return flow.elementsOfMarkup(this, []*shimast.Node{written})
}

// attributeOf is the attribute that a field of an element, or a member of its style or of its data, changes.
func (flow *programFlow) attributeOf(object *shimast.Node, field string) string {
	object = flow.graph.analyzer.behindConstant(skipOuter(object))

	switch {
	case accessedNameIs(object, styleMember):
		return styleMember
	case accessedNameIs(object, "dataset"):
		return dataAttribute(field)
	case field == "className" || accessedNameIs(object, classListMember):
		return classAttribute
	case strings.HasPrefix(field, ariaPrefix):
		// The field ariaOwnsElements belongs to aria-owns (https://w3c.github.io/aria/#ARIAMixin).
		field = strings.TrimSuffix(strings.TrimSuffix(field, "Elements"), "Element")

		return ariaPrefix + "-" + strings.TrimPrefix(field, ariaPrefix)
	default:
		return field
	}
}

// dataAttribute is the attribute of a member of dataset: a capital letter becomes a small one behind a
// hyphen (https://html.spec.whatwg.org/multipage/dom.html#dom-dataset).
func dataAttribute(member string) string {
	attribute := strings.Builder{}
	attribute.WriteString("data-")

	for _, letter := range member {
		if letter >= 'A' && letter <= 'Z' {
			attribute.WriteString("-")
		}

		attribute.WriteRune(letter)
	}

	return attribute.String()
}
