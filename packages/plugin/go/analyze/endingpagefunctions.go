package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// Most functions of a page read something, or put an event into a queue: the listeners of select,
// toggle, close, play and selectionchange run in a later task. A few raise an event before they
// return, and those name it here.

const (
	ranges          = settings.DocumentAddress + "#dom-range-"
	selections      = settings.WebPagesAddress + "form-elements.html#dom-select-"
	forms           = settings.WebPagesAddress + "forms.html#dom-form-"
	optionsTypeName = "HTMLOptionsCollection"
	inputTypeName   = "HTMLInputElement"
	areaTypeName    = "HTMLTextAreaElement"
	selectTypeName  = "HTMLSelectElement"
	formTypeName    = "HTMLFormElement"
	rangeTypeName   = "Range"
	requestTypeName = "XMLHttpRequest"
	registry        = settings.WebPagesAddress + "custom-elements.html#dom-customelementregistry-"
	// registryTypeName is the interface of customElements.
	registryTypeName = "CustomElementRegistry"
	// focusEvents are raised when an element gets or loses the focus
	// (https://html.spec.whatwg.org/multipage/interaction.html#focus-update-steps).
	focusEvents = " blur change focus focusin focusout"
	// addressEvents are raised when the page goes to another place in itself, or the program writes an entry
	// into its history
	// (https://html.spec.whatwg.org/multipage/nav-history-apis.html#fire-a-push/replace/reload-navigate-event).
	addressEvents = "navigate navigateerror navigatesuccess currententrychange dispose abort"
	// placeEvents are raised when the page goes to a fragment of itself: it writes the address, raises
	// popstate, opens what hides the fragment and gives it the focus
	// (https://html.spec.whatwg.org/multipage/browsing-the-web.html#navigate-fragid).
	placeEvents = addressEvents + " popstate beforematch" + focusEvents
	// changeEvents are raised when a dialog or a popover opens or closes
	// (https://html.spec.whatwg.org/multipage/popover.html#show-popover).
	changeEvents = "beforetoggle cancel" + focusEvents
	// requestEvents are those of a request. A request that waits for its answer raises all of
	// them in send, any other one only loadstart (https://xhr.spec.whatwg.org/#the-send()-method).
	requestEvents = "readystatechange loadstart progress abort error load timeout loadend"
)

// treeReaders are the functions that read the nodes of a page or make objects for them.
func treeReaders() []endingGroup {
	const (
		document  = settings.DocumentAddress + "#dom-"
		pages     = settings.WebPagesAddress
		selecting = settings.SelectionAddress + "#dom-"
		viewing   = settings.LayoutViewAddress + "#dom-"
	)

	reads, finds := behaving(readsCallbacks).converting(), behaving(readsCallbacks).finding()
	// A filter runs at every step, and no rule follows it there.
	unfiltered := reads.plainBehind(thirdArgument)

	return []endingGroup{
		{
			documentTypeName, document + documentPart, "createCDATASection createProcessingInstruction",
			reads.standingApart(),
		},
		{documentTypeName, document + documentPart, "createNodeIterator createTreeWalker", unfiltered},
		{"DocumentFragment", document + "nonelementparentnode-", "getElementById", finds},
		{"DOMImplementation", document + "domimplementation-", "createDocument createDocumentType " +
			"createHTMLDocument hasFeature", reads},
		{"NodeIterator", document + "nodeiterator-", "detach nextNode previousNode", finds},
		{"TreeWalker", document + "treewalker-", "firstChild lastChild nextNode nextSibling parentNode " +
			"previousNode previousSibling", finds},
		{"CharacterData", document + "characterdata-", "substringData", reads},
		{rangeTypeName, ranges, "cloneRange collapse compareBoundaryPoints comparePoint detach " +
			"intersectsNode isPointInRange selectNode selectNodeContents setEnd setEndAfter setEndBefore " +
			"setStart setStartAfter setStartBefore", reads},
		{rangeTypeName, viewing + "range-", "getBoundingClientRect getClientRects", reads},
		{"Selection", selecting + "selection-", "addRange collapse collapseToEnd collapseToStart containsNode " +
			"empty extend getComposedRanges getRangeAt modify removeAllRanges removeRange selectAllChildren " +
			"setBaseAndExtent setPosition", reads},
		{documentTypeName, selecting + documentPart, selectionReader, reads},
		{"Window", selecting + "window-", selectionReader, reads},
		{"DocumentOrShadowRoot", viewing + documentPart, "elementFromPoint elementsFromPoint", finds},
		{documentTypeName, viewing + documentPart, "caretPositionFromPoint", finds},
		{"HTMLSlotElement", pages + "scripting.html#dom-slot-", "assignedElements assignedNodes", finds},
		{selectTypeName, selections, "item namedItem", finds},
		{
			"HTMLFormControlsCollection", pages + "common-dom-interfaces.html#dom-htmlformcontrolscollection-",
			"namedItem", finds,
		},
		{elementTypeName, pages + "dynamic-markup-insertion.html#dom-element-", "getHTML", reads},
		{registryTypeName, registry, "get getName initialize upgrade whenDefined", reads},
		// An element that extends one of the standard is not followed.
		{registryTypeName, registry, "define", reads.plainBehind(thirdArgument)},
	}
}

// stateReaders are the functions of a page that read or change the state of one object of the
// platform.
func stateReaders() []endingGroup {
	const (
		pages     = settings.WebPagesAddress
		styles    = settings.StyleAddress + "#dom-"
		requests  = settings.FormDataAddress + "#dom-xmlhttprequest-"
		animating = settings.AnimationsAddress + "#dom-"
	)

	reads, keeps := behaving(readsCallbacks).converting(), behaving(keepsCallbacks).converting()

	return []endingGroup{
		{"CSSRuleList", styles + "cssrulelist-", itemFunction, reads},
		{
			"CSSStyleDeclarationBase", styles + "cssstyledeclaration-", "getPropertyPriority getPropertyValue item",
			reads,
		},
		{"HTMLMediaElement", pages + "media.html#dom-navigator-", "canPlayType", reads},
		{"DataTransfer", pages + "dnd.html#dom-datatransfer-", "clearData getData setData setDragImage", reads},
		{"DataTransferItem", pages + "dnd.html#dom-datatransferitem-", "getAsFile", reads},
		{requestTypeName, requests, "getAllResponseHeaders getResponseHeader overrideMimeType setRequestHeader", reads},
		{"Animatable", animating + "animatable-", "animate getAnimations", keeps},
		{"DocumentOrShadowRoot", animating + "documentorshadowroot-", "getAnimations", reads},
		{"Animation", animating + "animation-", "cancel commitStyles finish pause persist play reverse " +
			"updatePlaybackRate", reads},
		{"AnimationEffect", animating + "animationeffect-", "getComputedTiming getTiming updateTiming", reads},
	}
}

// treeChangers are the functions that change the nodes, the attributes and the controls of a page and
// raise no event before they return. A new text in a script runs it
// (https://html.spec.whatwg.org/multipage/scripting.html#script-processing-model).
func treeChangers() []endingGroup {
	const (
		document = settings.DocumentAddress + "#dom-"
		pages    = settings.WebPagesAddress
		controls = pages + "form-control-infrastructure.html#dom-"
	)

	reads, texts := behaving(readsCallbacks).converting(), behaving(readsCallbacks).convertingTexts()
	inserts := behaving(keepsCallbacks).convertingTexts()
	inserts.raises = insertsNodes
	rewrites := texts
	rewrites.raises = changesText

	return []endingGroup{
		{"CharacterData", document + "characterdata-", "appendData deleteData insertData replaceData", rewrites},
		{"Text", document + "text-", "splitText", rewrites},
		{parentTypeName, document + "parentnode-", "moveBefore", inserts},
		{rangeTypeName, ranges, "insertNode surroundContents", inserts},
		{rangeTypeName, ranges, "cloneContents deleteContents extractContents", texts},
		{"Selection", settings.SelectionAddress + "#dom-selection-", "deleteFromDocument", texts},
		{elementTypeName, document + elementPart, "removeAttributeNode setAttributeNode setAttributeNodeNS", texts},
		{elementTypeName, document + elementPart, "attachShadow", reads},
		{"NamedNodeMap", document + "namednodemap-", "removeNamedItem removeNamedItemNS setNamedItem " +
			"setNamedItemNS", texts},
		{elementTypeName, pages + "dynamic-markup-insertion.html#dom-element-", "setHTML setHTMLUnsafe", inserts},
		{"ShadowRoot", pages + "dynamic-markup-insertion.html#dom-shadowroot-", "setHTMLUnsafe", inserts},
		{pageElementName, pages + "custom-elements.html#dom-", "attachInternals", reads},
		{"ElementInternals", pages + "custom-elements.html#dom-elementinternals-", "setFormValue setValidity", reads},
		{optionsTypeName, pages + "common-dom-interfaces.html#dom-htmloptionscollection-", "add", inserts},
		{optionsTypeName, pages + "common-dom-interfaces.html#dom-htmloptionscollection-", removeMethod, texts},
		{selectTypeName, selections, "add", inserts},
		{selectTypeName, selections, removeMethod, texts},
		{"HTMLTableElement", pages + "tables.html#dom-table-", "createCaption createTBody " +
			"createTFoot createTHead deleteCaption deleteRow deleteTFoot deleteTHead insertRow", texts},
		{"HTMLTableRowElement", pages + "tables.html#dom-tr-", "deleteCell insertCell", texts},
		{"HTMLTableSectionElement", pages + "tables.html#dom-tbody-", "deleteRow insertRow", texts},
		{"HTMLSlotElement", pages + "scripting.html#dom-slot-", "assign", reads},
		{
			inputTypeName + " " + areaTypeName, controls + "textarea/input-", "select setRangeText setSelectionRange",
			reads,
		},
		{"HTMLButtonElement HTMLFieldSetElement HTMLInputElement HTMLObjectElement HTMLOutputElement " +
			"HTMLSelectElement HTMLTextAreaElement", controls + "cva-", "setCustomValidity", reads},
		{inputTypeName, pages + "input.html#dom-input-", "stepDown stepUp", reads},
		{"HTMLMediaElement", pages + "media.html#dom-media-", "fastSeek load pause play", reads},
		{"DataTransferItemList", pages + "dnd.html#dom-datatransferitemlist-", "add clear remove", reads},
		{
			"CSSStyleDeclarationBase", settings.StyleAddress + "#dom-cssstyledeclaration-",
			"removeProperty setProperty", texts,
		},
		{
			"CSSStyleSheet", settings.StyleAddress + "#dom-cssstylesheet-", "deleteRule insertRule replace replaceSync",
			texts,
		},
	}
}

// namedRaisers are the functions that raise events before they return whose names their standard
// says.
func namedRaisers() []endingGroup {
	const (
		pages       = settings.WebPagesAddress
		validity    = "invalid" + focusEvents
		constraints = pages + "form-control-infrastructure.html#dom-cva-"
	)

	return []endingGroup{
		{formTypeName, forms, "reset", raisingNamed("reset")},
		// A form with the method dialog closes the dialog around it.
		{formTypeName, forms, "submit", raisingNamed("formdata " + changeEvents)},
		{
			formTypeName, forms, "requestSubmit",
			raisingNamed("submit formdata " + validity + " " + changeEvents),
		},
		{formTypeName, forms, validityMethods, raisingNamed(validity)},
		{
			"HTMLButtonElement HTMLFieldSetElement HTMLInputElement HTMLObjectElement HTMLOutputElement " +
				"HTMLSelectElement HTMLTextAreaElement", constraints, validityMethods,
			raisingNamed(validity),
		},
		{
			"ElementInternals", pages + "form-control-infrastructure.html#dom-elementinternals-",
			validityMethods, raisingNamed(validity),
		},
		{
			"HTMLDialogElement", pages + "interactive-elements.html#dom-dialog-", "close requestClose show showModal",
			raisingNamed(changeEvents),
		},
		{
			pageElementName, pages + "popover.html#dom-", "hidePopover showPopover togglePopover",
			raisingNamed(changeEvents),
		},
		{
			"History", pages + "nav-history-apis.html#dom-history-", "pushState replaceState",
			raisingNamed(addressEvents),
		},
		{
			"Location", pages + "nav-history-apis.html#dom-location-", "assign reload replace",
			raisingNamed(placeEvents),
		},
		{"FileReader", settings.FileAddress + "#dfn-", abortMethod, raisingNamed("abort loadend")},
		{
			requestTypeName, settings.FormDataAddress + "#dom-xmlhttprequest-", "abort send",
			raisingNamed(requestEvents),
		},
		// A request that is opened with false waits in send for an answer that may never come.
		{
			requestTypeName, settings.FormDataAddress + "#dom-xmlhttprequest-", "open",
			raisingNamed(requestEvents).plainBehind(thirdArgument),
		},
	}
}

// raisingNamed is a function that raises some events before it returns.
func raisingNamed(events string) endingFunction {
	function := behaving(readsCallbacks).converting().standingApart()
	function.raises, function.events = raisesNamed, events

	return function
}

// plainBehind says that only a call ends whose arguments from a position on are left out, or are
// written as true, null or undefined.
func (function endingFunction) plainBehind(position uint8) endingFunction {
	function.plainFrom = position

	return function
}

// isPlainCall reports whether a call has no argument with which nothing shows that its function ends.
func (function endingFunction) isPlainCall(call *shimast.Node) bool {
	if function.plainFrom == settings.EmptyLength {
		return true
	}

	if call.Kind != shimast.KindCallExpression || slices.ContainsFunc(call.Arguments(), isSpread) {
		return false
	}

	arguments := call.Arguments()

	return len(arguments) <= int(function.plainFrom) ||
		all(arguments[function.plainFrom:], func(argument *shimast.Node) bool {
			return isMissingValue(argument) || skipOuter(argument).Kind == shimast.KindTrueKeyword
		})
}

// objectConstructors are the constructors and plain functions of a page that make an object and
// raise nothing. The prefix is the whole address.
func objectConstructors() []endingGroup {
	const (
		document = settings.DocumentAddress + "#dom-"
		pages    = settings.WebPagesAddress
	)

	reads, keeps := behaving(readsCallbacks).converting(), behaving(keepsCallbacks).converting()

	return []endingGroup{
		{"", document + "comment-comment", "Comment.new", reads},
		{"", document + "documentfragment-documentfragment", "DocumentFragment.new", reads},
		{"", ranges + "range", "Range.new", reads},
		{"", document + "text-text", "Text.new", reads},
		{"", ranges + "stringifier", "Range.toString", reads},
		{"", settings.SelectionAddress + "#dom-selection-stringifier", "Selection.toString", reads},
		{"", settings.SelectionAddress + "#dom-window-getselection", selectionReader, reads},
		{"", pages + "form-elements.html#dom-option", "Option.new", reads},
		{"", pages + "embedded-content.html#dom-image", "Image.new", reads},
		{"", pages + "media.html#dom-audio", "Audio.new", reads},
		{"", pages + "dom.html#html-element-constructors", "HTMLElement.new", reads},
		{"", settings.FormDataAddress + "#dom-xmlhttprequest", "XMLHttpRequest.new", reads},
		{"", settings.StyleAddress + "#dom-cssstylesheet-cssstylesheet", "CSSStyleSheet.new", reads},
		// The constructor of every event does the same (https://dom.spec.whatwg.org/#constructing-events).
		{"", settings.DocumentAddress + "#constructing-events", "ClipboardEvent.new CompositionEvent.new " +
			"DragEvent.new ErrorEvent.new FormDataEvent.new HashChangeEvent.new MessageEvent.new MouseEvent.new " +
			"PageTransitionEvent.new PointerEvent.new PopStateEvent.new ProgressEvent.new StorageEvent.new " +
			"SubmitEvent.new ToggleEvent.new TouchEvent.new TransitionEvent.new WheelEvent.new", keeps},
	}
}

// raisingConstructors are the constructors and plain functions of a page that raise events before they
// return.
func raisingConstructors() []endingGroup {
	const pages = settings.WebPagesAddress

	return []endingGroup{
		{"", pages + "nav-history-apis.html#dom-open", "Window.open open", raisingNamed(placeEvents)},
		{
			"", pages + "webappapis.html#dom-reporterror", "WindowOrWorkerGlobalScope.reportError reportError",
			raisingNamed("error"),
		},
		{"", settings.FormDataAddress + "#dom-formdata", "FormData.new", raisingNamed("formdata")},
	}
}
