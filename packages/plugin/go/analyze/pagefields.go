package analyze

import (
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// A write to a field of a page can run code before it ends: new elements load, a new address raises
// events. The standard says for each field what a write does, so every field stands in a list, with
// its place there. A write to a field that is in none, such as one that a later version of TypeScript
// declares, is not known to end.

// pageFields are fields of one interface that behave alike.
type pageFields struct {
	owner, address, names string
	// raises is what a write runs before it ends, and events are the names for raisesNamed.
	events string
	raises raisedEvents
	// isWhole says that the address is the one of every field, and not the beginning of it.
	isWhole bool
}

// clauseOf is the place of a field in its standard.
func (fields *pageFields) clauseOf(name string) string {
	if fields.isWhole {
		return fields.address
	}

	return fields.address + strings.ToLower(name)
}

// uniformInterfaces are the interfaces whose fields all do the same, which their standard says once:
// the properties of a style, and the attributes for assistive programs.
func uniformInterfaces() map[string]string {
	return map[string]string{
		"ARIAMixin":          settings.AccessibilityAddress + "#dom-ariamixin",
		"CSSStyleProperties": settings.StyleAddress + "#dom-cssstyleproperties-camel_cased_attribute",
	}
}

// raisingFields are the fields that run code of the program before a write ends.
func raisingFields() []pageFields {
	const frames = "navigate navigateerror navigatesuccess currententrychange dispose"

	raising := func(raises raisedEvents, events string, fields []pageFields) []pageFields {
		for index := range fields {
			fields[index].raises, fields[index].events = raises, events
		}

		return fields
	}

	return slices.Concat(
		raising(insertsNodes, "", fieldsOf(settings.WebPagesAddress, false, `
		Document dom.html#dom-document- body
		Element dynamic-markup-insertion.html#dom-element- innerHTML outerHTML
		ShadowRoot dynamic-markup-insertion.html#dom-shadowroot- innerHTML
		HTMLTableElement tables.html#dom-table- caption tFoot tHead
		`)),
		raising(changesText, "", fieldsOf(settings.WebPagesAddress, false, `
		HTMLElement dom.html#dom- innerText outerText
		HTMLScriptElement scripting.html#dom-script- text
		`)),
		raising(changesText, "", fieldsOf(settings.DocumentAddress, false, `
		Attr #dom-node- textContent
		CharacterData #dom-node- textContent
		CharacterData #dom-characterdata- data
		DocumentFragment #dom-node- textContent
		Element #dom-node- textContent
		Node #dom-node- nodeValue textContent
		`)),
		raising(raisesNamed, focusEvents, fieldsOf(settings.WebPagesAddress, true, `
		Document interaction.html#designMode designMode
		`)),
		raising(raisesNamed, placeEvents, fieldsOf(settings.WebPagesAddress, false, `
		Document nav-history-apis.html#dom-document- location
		Location nav-history-apis.html#dom-location- hash host hostname href pathname port protocol search
		Window nav-history-apis.html#dom- location
		`)),
		raising(raisesNamed, changeEvents, fieldsOf(settings.WebPagesAddress, false, `
		HTMLElement popover.html#dom- popover
		`)),
		raising(raisesNamed, frames, fieldsOf(settings.WebPagesAddress, false, `
		HTMLFrameElement obsolete.html#dom-frame- src
		HTMLIFrameElement iframe-embed-object.html#dom-iframe- src srcdoc
		`)),
	)
}

const unlistedField = " is not in the list of the fields whose write ends"

// fieldsOfPage are the listed fields by their names, such as HTMLElement.title.
func fieldsOfPage() map[string]pageFields {
	listed := map[string]pageFields{}

	for _, fields := range slices.Concat(
		objectFields(), elementFields(), controlFields(), fieldsOfOtherStandards(), styleFields(), raisingFields(),
	) {
		for _, name := range listedNames(fields.names) {
			listed[fields.owner+memberSeparator+name] = fields
		}
	}

	return listed
}

// writePage runs what a write to a member runs when a page declares it. Without a symbol its name is
// not known.
func (flow *programFlow) writePage(symbol *shimast.Symbol, use *memberUse) {
	switch {
	case !isMemberAccess(use.site):
	case flow.writesData(use.site):
		flow.writeData(use.site)
	case symbol == nil && !use.named:
		flow.writeUnnamedField(use.site)
	case symbol != nil && isFieldOfPage(symbol, flow.graph.analyzer.checker.GetTypeAtLocation(use.site.Expression())):
		flow.writeField(use.site, use.site.Expression(), symbol)
	default:
	}
}

// writesData reports whether an access names a member of the data of an element
// (https://html.spec.whatwg.org/multipage/dom.html#dom-dataset).
func (flow *programFlow) writesData(access *shimast.Node) bool {
	return slices.ContainsFunc(
		presentMembers(flow.graph.analyzer.checker.GetTypeAtLocation(access.Expression())),
		func(member *shimchecker.Type) bool {
			return member.Symbol() != nil && isPlatformSymbol(member.Symbol()) &&
				member.Symbol().Name() == "DOMStringMap"
		},
	)
}

// writeData runs what a write to such a member, or its removal, runs: it changes an attribute.
func (flow *programFlow) writeData(access *shimast.Node) {
	if !flow.writesData(access) {
		return
	}

	name := anyAttribute
	if member := accessedName(access); member != nil {
		name = dataAttribute(member.Text())
	}

	flow.changeAttribute(access, elementBehind(flow.graph.analyzer, access.Expression()), name)
}

// writeField runs what a write to a field of a page runs. The written value of a handler, such as
// onclick, is a listener (writeListener).
func (flow *programFlow) writeField(site, object *shimast.Node, symbol *shimast.Symbol) {
	flow.reactToWrite(site, object, symbol.Name())

	if isInertField(symbol) {
		return
	}

	name := symbol.Parent().Name() + memberSeparator + symbol.Name()

	fields, isListed := flow.fields[name]
	if !isListed {
		flow.undecideOnce(site, false, name+unlistedField)

		return
	}

	flow.raiseFor(site, fields.raises, fields.events)
}

// isInertField reports whether the standard says for all fields like this one that a write runs nothing.
func isInertField(symbol *shimast.Symbol) bool {
	return symbol.Parent() == nil || isHandlerName(symbol.Name()) ||
		uniformInterfaces()[symbol.Parent().Name()] != ""
}

// setsField reports whether an access names a field that a page declares. Its setter converts what is
// written and stands on a prototype, so the write replaces no function of the library. writeField says
// what it runs.
func (flow *programFlow) setsField(use *memberUse) bool {
	if !use.named || use.site.Kind != shimast.KindPropertyAccessExpression {
		return false
	}

	analyzer := flow.graph.analyzer
	symbol := analyzer.checker.GetSymbolAtLocation(use.site.Name())

	return symbol != nil && isFieldOfPage(symbol, analyzer.checker.GetTypeAtLocation(use.site.Expression()))
}

// isHandlerName reports whether a member holds a listener: the name of each one starts with on
// (https://html.spec.whatwg.org/multipage/webappapis.html#event-handlers).
func isHandlerName(name string) bool { return strings.HasPrefix(name, handlerPrefix) }

// raiseFor runs what a write or a call of a function runs that raises events with known names.
func (flow *programFlow) raiseFor(site *shimast.Node, raises raisedEvents, events string) {
	switch raises {
	case insertsNodes:
		flow.runInserted(site)
	case changesText:
		flow.runListeners(site, flow.events.scripts)
	case raisesNamed:
		flow.runNamed(site, events)
		flow.runListeners(site, flow.events.listenersOf(anyEvent))
		flow.runListeners(site, flow.events.passed)
		flow.passWaiting()
	default:
	}
}

// isFieldOfPage reports whether a member is a field that a page declares, of an object that the
// platform makes. A dictionary, such as RequestInit, is an object of the program: no global variable
// has its name, and its members run nothing.
func isFieldOfPage(symbol *shimast.Symbol, object *shimchecker.Type) bool {
	isField := slices.ContainsFunc(symbol.Declarations(), func(declaration *shimast.Node) bool {
		return isOfPage(declaration) && (declaration.Kind == shimast.KindPropertySignature ||
			declaration.Kind == shimast.KindGetAccessor || declaration.Kind == shimast.KindSetAccessor)
	})

	return isField && (symbol.Parent() != nil && isMadeByPlatform(symbol.Parent()) ||
		slices.ContainsFunc(presentMembers(object), func(member *shimchecker.Type) bool {
			return member.Symbol() == nil || isMadeByPlatform(member.Symbol())
		}))
}

// isMadeByPlatform reports whether an interface has a constructor object of its name.
func isMadeByPlatform(symbol *shimast.Symbol) bool {
	return symbol.Flags()&shimast.SymbolFlagsVariable != noFlags
}

// writeFieldsOf is writeField for a write whose name is not known: it can be each field of the
// object that the written value or the key has a name for.
func (flow *programFlow) writeFieldsOf(site, object *shimast.Node, isNamed func(name string) bool) {
	checker := flow.graph.analyzer.checker

	for _, member := range presentMembers(checker.GetTypeAtLocation(object)) {
		if member.Symbol() == nil || !isPlatformSymbol(member.Symbol()) {
			continue
		}

		for _, field := range slices.DeleteFunc(
			slices.Clone(checker.GetPropertiesOfType(member)), func(symbol *shimast.Symbol) bool {
				return !isNamed(symbol.Name()) || !isFieldOfPage(symbol, member) || isReadonly(symbol)
			},
		) {
			flow.writeField(site, object, field)
		}
	}
}

// isReadonly reports whether the declarations let nobody write a field.
func isReadonly(symbol *shimast.Symbol) bool {
	return !slices.ContainsFunc(symbol.Declarations(), func(declaration *shimast.Node) bool {
		return declaration.Kind == shimast.KindSetAccessor || declaration.Kind == shimast.KindPropertySignature &&
			declaration.ModifierFlags()&shimast.ModifierFlagsReadonly == noFlags
	})
}

// writeUnnamedField is writeFieldsOf for an access such as element[key].
func (flow *programFlow) writeUnnamedField(access *shimast.Node) {
	if access.Kind != shimast.KindElementAccessExpression {
		return
	}

	analyzer := flow.graph.analyzer
	key := access.AsElementAccessExpression().ArgumentExpression
	names, isKnown := analyzer.namesOfKey(key)
	isNumber := isNumberType(analyzer.checker.GetTypeAtLocation(key))

	flow.writeFieldsOf(access, access.Expression(), func(name string) bool {
		return isKnown && names[name] || !isKnown && !isNumber
	})
}

// writeAssigned is writeFieldsOf for Object.assign: it writes the members of the objects behind the
// first one. It reports whether each of them is a field that a page declares.
func (flow *programFlow) writeAssigned(call *shimast.Node) bool {
	if call.Kind != shimast.KindCallExpression || slices.ContainsFunc(call.Arguments(), isSpread) ||
		len(call.Arguments()) == settings.EmptyLength {
		return false
	}

	target := call.Arguments()[settings.FirstArgument]
	setsFields := true

	for _, source := range call.Arguments()[settings.SecondArgument:] {
		names, isKnown := flow.namesIn(source)
		setsFields = setsFields && isKnown && flow.haveFields(target, names)

		flow.writeFieldsOf(call, target, func(name string) bool { return !isKnown || names[name] })
	}

	return setsFields
}

// namesIn are the names of the members of an object, or false when the object is not written there: the
// type of any other one can leave out a member that it has.
func (flow *programFlow) namesIn(object *shimast.Node) (nameSet, bool) {
	object = skipOuter(object)
	if object.Kind != shimast.KindObjectLiteralExpression {
		return nil, false
	}

	names := nameSet{}

	for _, property := range object.AsObjectLiteralExpression().Properties.Nodes {
		if property.Name() == nil {
			return nil, false
		}

		name, isKnown := flow.memberName(property.Name())
		if !isKnown {
			return nil, false
		}

		names[name] = true
	}

	return names, true
}

// haveFields reports whether each value of an expression has a field that a page declares under
// every one of some names.
func (flow *programFlow) haveFields(object *shimast.Node, names nameSet) bool {
	analyzer := flow.graph.analyzer
	members := presentMembers(analyzer.checker.GetTypeAtLocation(object))

	return len(members) > settings.EmptyLength && all(members, func(member *shimchecker.Type) bool {
		for name := range names {
			symbol := analyzer.checker.GetPropertyOfType(member, name)
			if symbol == nil || !isFieldOfPage(symbol, member) {
				return false
			}
		}

		return true
	})
}
