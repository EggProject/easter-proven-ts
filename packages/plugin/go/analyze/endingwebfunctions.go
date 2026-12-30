package analyze

import (
	"slices"
	"strings"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// The names that stand in several groups, and the parts of their addresses.
const (
	elementTypeName = "Element"
	itemFunction    = "item"
	abortMethod     = "abort"
	addressName     = "URL"
	formDataName    = "FormData"
	headersName     = "Headers"
	nodeName        = "Node"
	storageName     = "Storage"
	documentPart    = "document-"
	elementPart     = "element-"
	nodePart        = "node-"
)

// An operation of the platform converts each argument to the type that its interface declares:
// a text and a number run toString and valueOf, a dictionary the getters of its members and a
// sequence its iterator (https://webidl.spec.whatwg.org/#js-type-mapping). The functions here do
// nothing else that runs code of the program before they return. Which ones do, such as those
// that raise an event, stands in testdata/functions-in-no-list.txt.

// writingFunctions are the functions that end and that change an object of the program which was
// there before. They are not in endingFunctions: the rules for loops and for sizes count a
// function there as one that changes nothing, unless they name it themselves (onlyReads).
func writingFunctions() []endingGroup {
	reads := behaving(readsCallbacks).converting()
	defining := behaving(givesCallbacks)
	defining.defines = true

	return []endingGroup{
		{objectConstructorName, objectClauses, "create defineProperties defineProperty setPrototypeOf", defining},
		{reflectObject, reflectClauses, "defineProperty deleteProperty set setPrototypeOf", defining},
		{"TextEncoder", settings.EncodingAddress + "#dom-textencoder-", "encodeInto", reads},
		{
			"Crypto", settings.CryptographyAddress + "#Crypto-method-", "getRandomValues",
			behaving(givesCallbacks).converting(),
		},
	}
}

// pageWriters are the functions that end and that change only what the platform keeps, such as
// the elements of a page. No list, Set or Map of the program is another one behind them, but a
// loop over what the platform keeps, such as the children of an element, can be longer: no rule
// proves the end of such a loop.
func pageWriters() []endingGroup {
	const pages = settings.WebPagesAddress

	reads, texts := behaving(readsCallbacks).converting(), behaving(readsCallbacks).convertingTexts()

	return slices.Concat(elementWriters(), eventRaisers(), []endingGroup{
		{headersName, settings.FetchAddress + "#dom-headers-", "append delete set", texts},
		{formDataName, settings.FormDataAddress + "#dom-formdata-", "append delete set", texts},
		{storageName, pages + "webstorage.html#dom-storage-", "clear removeItem setItem", texts},
		{
			elementTypeName,
			settings.LayoutViewAddress + "#dom-element-",
			"scroll scrollBy scrollIntoView scrollTo",
			reads,
		},
		{"Window", settings.LayoutViewAddress + "#dom-window-", "scroll scrollBy scrollTo", reads},
		{"Event", settings.DocumentAddress + "#dom-event-", "initEvent preventDefault stopImmediatePropagation " +
			"stopPropagation", reads},
		{"WebSocket", settings.WebSocketAddress + "#dom-websocket-", "close send", reads},
		{"EventSource", pages + "server-sent-events.html#dom-eventsource-", "close", reads},
		{"CanvasState", pages + "canvas.html#dom-context-2d-", "reset restore", reads},
	})
}

// elementWriters are the functions that make elements and change the tree of a page.
//
// The focused element loses the focus when it leaves the page, and some browsers raise blur then.
// Each of these events needs a call of focus before it, whose edges lead to the listeners of blur
// already.
func elementWriters() []endingGroup {
	const document = settings.DocumentAddress + "#dom-"

	keeps := behaving(keepsCallbacks).converting()
	makes := behaving(readsCallbacks).converting().standingApart()
	texts := behaving(readsCallbacks).convertingTexts()
	inserts := behaving(keepsCallbacks).convertingTexts()
	inserts.raises = insertsNodes

	return []endingGroup{
		{documentTypeName, document + documentPart, "createElement createElementNS", makes},
		{documentTypeName, document + documentPart, "adoptNode importNode", keeps.standingApart()},
		{nodeName, document + nodePart, "appendChild insertBefore replaceChild", inserts},
		{nodeName, document + nodePart, "cloneNode", keeps},
		{nodeName, document + nodePart, "normalize removeChild", texts},
		{"ParentNode", document + "parentnode-", "append prepend replaceChildren", inserts},
		{"ChildNode", document + "childnode-", "after before replaceWith", inserts},
		{"ChildNode", document + "childnode-", "remove", texts},
		{elementTypeName, document + elementPart, "insertAdjacentElement", inserts},
		{
			elementTypeName,
			settings.WebPagesAddress + "dynamic-markup-insertion.html#dom-element-",
			"insertAdjacentHTML",
			inserts,
		},
		{elementTypeName, document + elementPart, "insertAdjacentText removeAttribute removeAttributeNS " +
			"setAttribute setAttributeNS toggleAttribute", texts},
		{"DOMTokenList", document + "domtokenlist-", "add remove replace toggle", texts},
		{"HTMLSelectElement", settings.WebPagesAddress + "form-elements.html#dom-select-", "add", inserts},
		{"HTMLSelectElement", settings.WebPagesAddress + "form-elements.html#dom-select-", "remove", texts},
		{"HTMLTableElement", settings.WebPagesAddress + "tables.html#dom-table-", "createCaption createTBody " +
			"createTFoot createTHead deleteCaption deleteRow deleteTFoot deleteTHead insertRow", texts},
		{"HTMLTableRowElement", settings.WebPagesAddress + "tables.html#dom-tr-", "deleteCell insertCell", texts},
		{"HTMLTableSectionElement", settings.WebPagesAddress + "tables.html#dom-tbody-", "deleteRow insertRow", texts},
	}
}

// eventRaisers are the functions that run listeners before they return.
func eventRaisers() []endingGroup {
	const pages = settings.WebPagesAddress + "interaction.html#dom-"

	raising := func(events raisedEvents) endingFunction {
		function := behaving(readsCallbacks).converting().standingApart()
		function.raises = events

		return function
	}

	return []endingGroup{
		{"EventTarget", settings.DocumentAddress + "#dom-eventtarget-", "dispatchEvent", raising(raisesGiven)},
		{"AbortController", settings.DocumentAddress + "#dom-abortcontroller-", abortMethod, raising(raisesAbort)},
		{"HTMLElement", pages, "click", raising(raisesAll)},
		{"HTMLOrSVGOrMathMLElement", pages, "blur focus", raising(raisesFocus)},
	}
}

// emptyFormData is the constructor of FormData. With a form it raises an event (https://
// html.spec.whatwg.org/multipage/form-control-infrastructure.html#constructing-the-form-data-set).
func emptyFormData() endingFunction {
	making := behaving(readsCallbacks)
	making.clause, making.alone = settings.FormDataAddress+"#dom-formdata", true

	return making
}

// pageFunctions are the functions of a web page: its elements, its events, its requests and
// what it stores.
func pageFunctions() []endingGroup {
	const (
		document = settings.DocumentAddress + "#dom-"
		pages    = settings.WebPagesAddress
	)

	reads := behaving(readsCallbacks).converting()
	keeps := behaving(keepsCallbacks).converting()
	finds := behaving(readsCallbacks).finding()

	return []endingGroup{
		{elementTypeName, document + elementPart, "closest getAttribute getAttributeNS getAttributeNames " +
			"getAttributeNode getAttributeNodeNS getElementsByClassName getElementsByTagName " +
			"getElementsByTagNameNS hasAttribute hasAttributeNS hasAttributes matches webkitMatchesSelector", finds},
		{elementTypeName, settings.LayoutViewAddress + "#dom-element-", "checkVisibility getBoundingClientRect " +
			"getClientRects", reads},
		{nodeName, document + nodePart, "compareDocumentPosition contains getRootNode hasChildNodes " +
			"isDefaultNamespace isEqualNode isSameNode lookupNamespaceURI lookupPrefix", reads},
		{documentTypeName, document + documentPart, "createAttribute createAttributeNS createComment " +
			"createDocumentFragment createEvent createRange createTextNode", reads.standingApart()},
		{documentTypeName, document + documentPart, "getElementsByClassName getElementsByTagName " +
			"getElementsByTagNameNS", finds},
		{documentTypeName, pages + "dom.html#dom-document-", "getElementsByName", finds},
		{documentTypeName, pages + "interaction.html#dom-document-", "hasFocus", reads},
		{"NodeList NodeListOf", document + "nodelist-", itemFunction, finds},
		{"HTMLCollectionBase HTMLCollectionOf", document + "htmlcollection-", itemFunction, finds},
		{"HTMLCollection HTMLCollectionOf", document + "htmlcollection-", "namedItem", finds},
		{"NamedNodeMap", document + "namednodemap-", "getNamedItem getNamedItemNS item", finds},
		{"DOMTokenList", document + "domtokenlist-", "contains item supports", finds},
		{
			"Event", document + "event-", "composedPath",
			reads,
		},
		{"KeyboardEvent", settings.UserEventsAddress + "#dom-keyboardevent-", "getModifierState", reads},
		{"AbortSignal", document + "abortsignal-", "any timeout", reads},
		{"AbortSignal", document + "abortsignal-", abortMethod, keeps},
	}
}

// exchangeFunctions are the functions for requests, messages, files and what a page stores.
func exchangeFunctions() []endingGroup {
	const (
		pages = settings.WebPagesAddress
		files = settings.FileAddress + "#dfn-"
	)

	reads := behaving(readsCallbacks).converting()

	return []endingGroup{
		{addressName, settings.UniformResourceLocatorAddress + "#dom-url-", "canParse parse toJSON", reads},
		{headersName, settings.FetchAddress + "#dom-headers-", "get getSetCookie has", reads},
		{"Request", settings.FetchAddress + "#dom-request-", "clone", reads},
		{"Response", settings.FetchAddress + "#dom-response-", "clone error redirect", reads},
		{formDataName, settings.FormDataAddress + "#dom-formdata-", "get getAll has", reads},
		{"Blob", files, sliceMethod, reads},
		{addressName, files, "createObjectURL revokeObjectURL", reads},
		{"FileReader", files, "readAsArrayBuffer readAsDataURL readAsText", reads},
		{"FileList", files, itemFunction, reads},
		{"Clipboard", settings.ClipboardAddress + "#dom-clipboard-", "readText writeText", reads},
		{"DOMParser", pages + "dynamic-markup-insertion.html#dom-domparser-", "parseFromString", reads},
		{"XMLSerializer", pages + "dynamic-markup-insertion.html#dom-xmlserializer-", "serializeToString", reads},
		{"Blob", settings.FileAddress + "#dom-blob-", "arrayBuffer bytes stream text", reads},
		{"TextDecoder", settings.EncodingAddress + "#dom-textdecoder-", "decode", reads},
		{"TextEncoder", settings.EncodingAddress + "#dom-textencoder-", "encode", reads},
		{"Crypto", settings.CryptographyAddress + "#Crypto-method-", "randomUUID", reads},
		{"SubtleCrypto", settings.CryptographyAddress + "#SubtleCrypto-method-", "decrypt deriveBits deriveKey " +
			"digest encrypt exportKey generateKey importKey sign unwrapKey verify wrapKey", reads},
		{storageName, pages + "webstorage.html#dom-storage-", "getItem key", reads},
		{"History", pages + "nav-history-apis.html#dom-history-", "back forward go", reads},
		{
			performanceTypeName,
			settings.UserTimingAddress + "#dom-performance-",
			"clearMarks clearMeasures mark measure",
			reads.readingTrees(),
		},
		{performanceTypeName, settings.PerformanceTimelineAddress + "#dom-performance-", "getEntries " +
			"getEntriesByName getEntriesByType", reads},
		{
			"MutationObserver",
			settings.DocumentAddress + "#dom-mutationobserver-",
			"disconnect observe takeRecords",
			reads,
		},
		{"ResizeObserver", settings.ResizeObserverAddress + "#dom-resizeobserver-", observing, reads},
		{
			"IntersectionObserver", settings.IntersectionAddress + "#dom-intersectionobserver-",
			observing + " takeRecords", reads,
		},
		{
			"PerformanceObserver", settings.PerformanceTimelineAddress + "#dom-performanceobserver-",
			"disconnect observe takeRecords", reads,
		},
		{"Worker", pages + "workers.html#dom-worker-", "postMessage terminate", reads.readingTrees()},
		{"MessagePort", pages + "web-messaging.html#dom-messageport-", "close postMessage " +
			"start", reads.readingTrees()},
		{
			"BroadcastChannel", pages + "web-messaging.html#dom-broadcastchannel-", "close postMessage",
			reads.readingTrees(),
		},
	}
}

const (
	documentTypeName    = "Document"
	performanceTypeName = "Performance"
	// observing are the methods of an object that calls its callback for the elements it got.
	observing = "disconnect observe unobserve"
)

// canvasFunctions are the functions that draw on a canvas.
func canvasFunctions() []endingGroup {
	const (
		canvas  = settings.WebPagesAddress + "canvas.html#dom-"
		drawing = canvas + "context-2d-"
	)

	reads := behaving(readsCallbacks).converting()

	return []endingGroup{
		{"CanvasDrawImage", drawing, "drawImage", reads},
		{"CanvasDrawPath", drawing, "beginPath clip fill isPointInPath isPointInStroke stroke", reads},
		{"CanvasFillStrokeStyles", drawing, "createConicGradient createLinearGradient createPattern " +
			"createRadialGradient", reads},
		{"CanvasImageData", drawing, "createImageData getImageData putImageData", reads},
		{"CanvasPath", drawing, "arc arcTo bezierCurveTo closePath ellipse lineTo moveTo quadraticCurveTo rect " +
			"roundRect", reads},
		{"CanvasPathDrawingStyles", drawing, "getLineDash setLineDash", reads},
		{"CanvasRect", drawing, "clearRect fillRect strokeRect", reads},
		{"CanvasState", drawing, "isContextLost save", reads},
		{"CanvasText", drawing, "fillText measureText strokeText", reads},
		{"CanvasTransform", drawing, "getTransform resetTransform rotate scale setTransform transform " +
			"translate", reads},
		{"CanvasGradient", canvas + "canvasgradient-", "addColorStop", reads},
		{"CanvasPattern", canvas + "canvaspattern-", "setTransform", reads},
		{"HTMLCanvasElement", canvas + "canvas-", "getContext toDataURL", reads},
		{"HTMLCanvasElement", canvas + "canvas-", "toBlob", behaving(defersCallbacks).converting()},
		{"Path2D", canvas + "path2d-", "addPath", reads},
	}
}

// pageConstructors are the constructors and the plain functions of a web page. The prefix is
// the whole address.
func pageConstructors() []endingGroup {
	const (
		pages    = settings.WebPagesAddress
		messages = pages + "web-messaging.html#dom-"
		events   = settings.UserEventsAddress + "#dom-"
	)

	reads := behaving(readsCallbacks).converting()
	keeps := behaving(keepsCallbacks).converting()
	defers := behaving(defersCallbacks).converting()
	runs := behaving(runsCallbacks).converting()

	return []endingGroup{
		{"", settings.UniformResourceLocatorAddress + "#dom-url-href", "URL.toString", reads},
		{
			"", settings.UniformResourceLocatorAddress + "#urlsearchparams-stringification-behavior",
			"URLSearchParams.toString", reads,
		},
		{"", settings.FetchAddress + "#dom-headers", "Headers.new", reads},
		{"", settings.FetchAddress + "#dom-request", "Request.new", keeps},
		{"", settings.DocumentAddress + "#dom-abortcontroller-abortcontroller", "AbortController.new", reads},
		{"", settings.DocumentAddress + "#dom-customevent-customevent", "CustomEvent.new", keeps},
		{"", events + "uievent-uievent", "UIEvent.new", keeps},
		{"", events + "focusevent-focusevent", "FocusEvent.new", keeps},
		{"", events + "keyboardevent-keyboardevent", "KeyboardEvent.new", keeps},
		{"", events + "inputevent-inputevent", "InputEvent.new", keeps},
		{"", settings.DocumentAddress + "#dom-mutationobserver-mutationobserver", "MutationObserver.new", runs},
		{"", settings.FileAddress + "#dom-blob-blob", "Blob.new", reads},
		{"", settings.FileAddress + "#filereaderConstrctr", "FileReader.new", reads},
		{"", pages + "dynamic-markup-insertion.html#dom-domparser-constructor", "DOMParser.new", reads},
		{"", pages + "dynamic-markup-insertion.html#dom-xmlserializer-constructor", "XMLSerializer.new", reads},
		{"", settings.FileAddress + "#dom-file-file", "File.new", reads},
		{"", settings.EncodingAddress + "#dom-textdecoder", "TextDecoder.new", reads},
		{"", settings.EncodingAddress + "#dom-textencoder", "TextEncoder.new", reads},
		{"", settings.WebSocketAddress + "#dom-websocket-websocket", "WebSocket.new", reads},
		{"", pages + "server-sent-events.html#dom-eventsource", "EventSource.new", reads},
		{"", pages + "workers.html#dom-worker", "Worker.new", reads},
		{"", messages + "messagechannel", "MessageChannel.new", reads},
		{"", messages + "broadcastchannel", "BroadcastChannel.new", reads},
		{"", messages + "window-postmessage", "Window.postMessage postMessage", reads.readingTrees()},
		{"", pages + "webappapis.html#dom-atob", inWindow("atob"), reads},
		{"", pages + "webappapis.html#dom-btoa", inWindow("btoa"), reads},
		{"", pages + "canvas.html#dom-path2d", "Path2D.new", reads},
		{"", settings.LayoutViewAddress + "#dom-window-matchmedia", "Window.matchMedia matchMedia", reads},
		{"", settings.StyleAddress + "#dom-window-getcomputedstyle", "Window.getComputedStyle " +
			"getComputedStyle", reads},
		{"", settings.IdleCallbackAddress + "#dom-window-requestidlecallback", "Window.requestIdleCallback " +
			"requestIdleCallback", defers},
		{"", settings.IdleCallbackAddress + "#dom-window-cancelidlecallback", "Window.cancelIdleCallback " +
			"cancelIdleCallback", reads},
		{"", settings.ResizeObserverAddress + "#dom-resizeobserver-resizeobserver", "ResizeObserver.new", defers},
		{
			"", settings.IntersectionAddress + "#dom-intersectionobserver-intersectionobserver",
			"IntersectionObserver.new", defers,
		},
		{
			"", settings.PerformanceTimelineAddress + "#dom-performanceobserver-constructor", "PerformanceObserver.new",
			defers,
		},
	}
}

// nodeFunctions are functions of Node.js. The prefix is the page of its documentation, which
// names the arguments, texts and objects with options, and no code of the program that runs.
// The functions that open a file are left out: to open a named pipe waits until another program
// opens it too, which may never happen (https://pubs.opengroup.org/onlinepubs/9799919799/functions/open.html).
func nodeFunctions() []endingGroup {
	const documentation = settings.NodeDocumentationAddress

	reads, keeps := behaving(readsCallbacks).converting(), behaving(keepsCallbacks).converting()

	return []endingGroup{
		{"", documentation + "path.html", ownedBy("path", "basename dirname extname format isAbsolute join "+
			"normalize parse relative resolve toNamespacedPath"), reads},
		{"", documentation + "fs.html", ownedBy("node:fs", "existsSync mkdirSync readdirSync renameSync "+
			"rmSync unlinkSync"), reads},
		{
			"", documentation + "os.html", ownedBy("node:os", "arch availableParallelism cpus endianness freemem "+
				"homedir hostname loadavg machine networkInterfaces platform release tmpdir totalmem type uptime "+
				"userInfo version"),
			reads,
		},
		{"", documentation + "url.html", ownedBy("node:url", "domainToASCII domainToUnicode fileURLToPath "+
			"pathToFileURL urlToHttpOptions"), reads},
		{"", documentation + "process.html", ownedBy("Process", "availableMemory constrainedMemory cpuUsage cwd "+
			"getegid geteuid getgid getgroups getuid resourceUsage uptime"), reads},
		{"", documentation + "process.html", "HRTime.call HRTime.bigint MemoryUsageFn.call MemoryUsageFn.rss", reads},
		{"", documentation + "buffer.html", "BufferConstructor.from", keeps},
	}
}

// ownedBy are the names of the members of an interface or of a module.
func ownedBy(owner, names string) string {
	return owner + memberSeparator + strings.ReplaceAll(names, nameSeparator, nameSeparator+owner+memberSeparator)
}
