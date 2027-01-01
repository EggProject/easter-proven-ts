package analyze

import (
	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"
	shimscanner "github.com/microsoft/typescript-go/shim/scanner"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// An element <Price amount={1} /> is a call of the function that makes it, with the component, the
// object of its attributes and its children
// (https://www.typescriptlang.org/docs/handbook/jsx.html). A maker of the project is followed like
// every other function. Of one that a package has nobody sees whether it ends, nor when it runs the
// component.

// jsx is an element.
func (flow *programFlow) jsx(node *shimast.Node, into *valueCell) {
	maker := flow.graph.analyzer.makerOf(sourceFileOf(node), node)
	if flow.isOwnMaker(maker) {
		flow.runMaker(node, maker, into)

		return
	}

	flow.put(into, flow.foreign(node))

	if !flow.isInsideForeignElement(node) {
		if flow.isKnownMaker(maker) {
			flow.undecideOnce(node, true, "a package creates and renders the element")
		} else {
			flow.undecideOnce(node, false, "the function that makes the element is not known")
		}
	}

	if component := componentOf(node); component != nil {
		flow.each(flow.of(component), func(target *entity) {
			flow.runHidden(node, target, newCell(), []*valueCell{flow.only(flow.attributes())}, flow.ignored)
		})
	}
}

// componentOf is the name of the component of an element, or nil for a fragment and for an element
// that the library knows by its name, such as <p />.
func componentOf(node *shimast.Node) *shimast.Node {
	opening := openingOf(node)
	if opening == nil {
		return nil
	}

	component := opening.TagName()
	if component.Kind == shimast.KindPropertyAccessExpression ||
		component.Kind == shimast.KindIdentifier && !shimscanner.IsIntrinsicJsxName(component.Text()) {
		return component
	}

	return nil
}

// isInsideForeignElement reports whether an element is a part of another one that the project does not
// make, and no function stands between them: the report of that one is for everything inside of it.
func (flow *programFlow) isInsideForeignElement(node *shimast.Node) bool {
	for parent := node.Parent; parent != nil && !isCode(parent); parent = parent.Parent {
		if isJSX(parent) && !flow.isOwnMaker(flow.graph.analyzer.makerOf(sourceFileOf(parent), parent)) {
			return true
		}
	}

	return false
}

// isOwnMaker reports whether the project has each function that the type of a maker shows.
func (flow *programFlow) isOwnMaker(maker elementMaker) bool {
	return flow.isKnownMaker(maker) && all(flow.signaturesOf(maker), func(signature *shimchecker.Signature) bool {
		return !flow.isForeign(signature.Declaration())
	})
}

// isKnownMaker reports whether the type of a maker shows functions, and the source declares each of them.
func (flow *programFlow) isKnownMaker(maker elementMaker) bool {
	signatures := flow.signaturesOf(maker)

	return len(signatures) > settings.EmptyLength && all(signatures, func(signature *shimchecker.Signature) bool {
		return signature.Declaration() != nil
	}) && all(maker.names, func(name *shimast.Symbol) bool { return name.ValueDeclaration() != nil })
}

// signaturesOf are the functions that the type of a maker shows.
func (flow *programFlow) signaturesOf(maker elementMaker) []*shimchecker.Signature {
	if maker.made == nil {
		return nil
	}

	return flow.graph.analyzer.checker.GetSignaturesOfType(maker.made, shimchecker.SignatureKindCall)
}

// runMaker follows the call of a maker of the project.
func (flow *programFlow) runMaker(node *shimast.Node, maker elementMaker, into *valueCell) {
	made, receiver := newCell(), newCell()
	first := maker.names[settings.FirstElement]
	// The element can be a text. Its maker is a function all the same, so the declaration says what it is.
	flow.symbolValue(first.ValueDeclaration(), first, made)

	for _, member := range maker.names[singleMember:] {
		receiver = made
		made = newCell()
		use := flow.newUse(node, receiver, made)
		use.name, use.named, use.hidden = nameOfKey(member.Name()), true, true
		flow.reach(use, member)
	}

	call := flow.newCall(node, receiver, into)
	call.arguments = flow.givenToMaker(node)
	// A spread child moves the ones after it, and each runtime has an order of its own behind the attributes.
	call.spread = true
	flow.calls = append(flow.calls, call)
	flow.enterAll(call, made)
}

// givenToMaker are the component, the object of the attributes, which has the children too, and each
// attribute and child on its own.
func (flow *programFlow) givenToMaker(node *shimast.Node) []*valueCell {
	children := newCell()
	for _, child := range childrenOfElement(node) {
		flow.move(flow.childOf(child), children)
	}

	arguments := []*valueCell{flow.componentGiven(node), children}

	held := newEntity(objectEntity, node)
	flow.made[node] = held
	arguments = append(arguments, flow.only(held))

	if opening := openingOf(node); opening != nil {
		for _, attribute := range opening.Attributes().Properties() {
			flow.giveAttribute(held, attribute)

			if isKey(attribute) {
				arguments = append(arguments, flow.member(held, attribute.Name().Text()))
			}
		}
	}

	several := newEntity(objectEntity, node)
	flow.move(children, flow.member(several, elementsName))
	flow.move(children, flow.member(held, childrenName))
	flow.put(flow.member(held, childrenName), several)

	return arguments
}

// componentGiven is the component that a maker gets.
func (flow *programFlow) componentGiven(node *shimast.Node) *valueCell {
	switch named := componentOf(node); {
	case named != nil:
		return flow.of(named)
	case openingOf(node) == nil:
		// The maker of a fragment gets a function that the element does not name.
		return flow.only(flow.unknown)
	default:
		return newCell()
	}
}

// giveAttribute writes an attribute into the object that the maker gets.
func (flow *programFlow) giveAttribute(held *entity, attribute *shimast.Node) {
	if attribute.Kind == shimast.KindJsxSpreadAttribute {
		flow.copyMembers(attribute, held, flow.of(attribute.Expression()))

		return
	}

	if given := attributeExpression(attribute); given != nil {
		flow.move(flow.of(given), flow.member(held, nameOfKey(attribute.Name().Text())))
	}
}

// childOf is what a child of an element can hold.
func (flow *programFlow) childOf(child *shimast.Node) *valueCell {
	switch {
	case child.Kind == shimast.KindJsxText:
		return newCell()
	case isSpreadChild(child):
		return flow.iterate(child, flow.of(child.Expression()))
	case child.Kind == shimast.KindJsxExpression:
		return flow.of(child.Expression())
	default:
		return flow.of(child)
	}
}
