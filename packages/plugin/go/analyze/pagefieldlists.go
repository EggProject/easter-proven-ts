package analyze

import (
	"slices"
	"strings"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// The standards say of these fields that a write to them runs no code of the program before it ends:
// it changes an attribute, a value or a style, and what follows from it, such as a new picture, comes
// in a later task. Each line has the interface, its place in the standard and its fields. The address
// of a field is the place and the name in small letters behind it.

// fieldsOf reads the lines of one standard. With isWhole the place is that of all fields of the line.
func fieldsOf(standard string, isWhole bool, lines string) []pageFields {
	var listed []pageFields

	for line := range strings.Lines(strings.TrimSpace(lines)) {
		owner, rest, _ := strings.Cut(strings.TrimSpace(line), " ")
		place, names, _ := strings.Cut(rest, " ")
		listed = append(listed, pageFields{
			owner: owner, address: standard + place, names: names, isWhole: isWhole, raises: raisesNothing, events: "",
		})
	}

	return listed
}

// objectFields are the fields of the standard of pages, for objects and the first elements.
func objectFields() []pageFields {
	return slices.Concat(
		fieldsOf(settings.WebPagesAddress, false, `
		BeforeUnloadEvent nav-history-apis.html#dom-beforeunloadevent- returnValue
		CanvasCompositing canvas.html#dom-context-2d- globalAlpha globalCompositeOperation
		CanvasFillStrokeStyles canvas.html#dom-context-2d- fillStyle strokeStyle
		CanvasFilters canvas.html#dom-context-2d- filter
		CanvasImageSmoothing canvas.html#dom-context-2d- imageSmoothingEnabled imageSmoothingQuality
		CanvasPathDrawingStyles canvas.html#dom-context-2d- lineCap lineDashOffset lineJoin lineWidth miterLimit
		CanvasShadowStyles canvas.html#dom-context-2d- shadowBlur shadowColor shadowOffsetX shadowOffsetY
		CanvasTextDrawingStyles canvas.html#dom-context-2d- direction font fontKerning fontStretch fontVariantCaps lang
		CanvasTextDrawingStyles canvas.html#dom-context-2d- letterSpacing textAlign textBaseline textRendering
		CanvasTextDrawingStyles canvas.html#dom-context-2d- wordSpacing
		DOMTokenList infrastructure.html#dom-domtokenlist- value
		DataTransfer dnd.html#dom-datatransfer- dropEffect effectAllowed
		Document browsers.html#dom-document- domain
		Document dom.html#document. title
		Document dom.html#dom-document- cookie dir
		Document obsolete.html#dom-document- alinkColor bgColor fgColor linkColor vlinkColor
		ElementContentEditable interaction.html#dom- contentEditable enterKeyHint inputMode
		HTMLAnchorElement obsolete.html#dom-a- charset coords name rev shape
		HTMLAnchorElement text-level-semantics.html#dom-a- download ping referrerPolicy rel relList text
		HTMLAreaElement image-maps.html#dom-area- alt coords download ping referrerPolicy rel relList shape
		HTMLAreaElement obsolete.html#dom-area- noHref
		HTMLBRElement obsolete.html#dom-br- clear
		HTMLBaseElement semantics.html#dom-base- href target
		HTMLBodyElement obsolete.html#dom-body- aLink background bgColor link text vLink
		HTMLButtonElement form-control-infrastructure.html#dom-fs- formAction formEnctype formMethod
		HTMLButtonElement form-elements.html#dom-button- command commandForElement disabled formNoValidate formTarget
		HTMLButtonElement form-elements.html#dom-button- name type value
		HTMLCanvasElement canvas.html#dom-canvas- height width
		HTMLDListElement obsolete.html#dom-dl- compact
		HTMLDataElement text-level-semantics.html#dom-data- value
		HTMLDetailsElement interactive-elements.html#dom-details- name open
		HTMLDialogElement interactive-elements.html#dom-dialog- closedBy open returnValue
		HTMLDirectoryElement obsolete.html#dom-dir- compact
		HTMLDivElement obsolete.html#dom-div- align
		HTMLElement dnd.html#dom- draggable
		HTMLElement dom.html#dom- accessKey dir inert lang title translate
		HTMLElement interaction.html#dom- autocapitalize autocorrect hidden spellcheck writingSuggestions
		HTMLEmbedElement iframe-embed-object.html#dom-embed- height src type width
		HTMLEmbedElement obsolete.html#dom-embed- align name
		HTMLFieldSetElement form-elements.html#dom-fieldset- disabled name
		HTMLFontElement obsolete.html#dom-font- color face size
		HTMLFormElement form-control-infrastructure.html#dom-fs- action encoding enctype method
		HTMLFormElement forms.html#dom-form- acceptCharset autocomplete name rel relList
		HTMLFormElement forms.html#dom-fs- noValidate target
		HTMLFrameElement obsolete.html#dom-frame- frameBorder longDesc marginHeight marginWidth name noResize scrolling
		HTMLFrameSetElement obsolete.html#dom-frameset- cols rows
		HTMLHRElement obsolete.html#dom-hr- align color noShade size width
		HTMLHtmlElement obsolete.html#dom-html- version
		`),
	)
}

// elementFields are the fields of the standard of pages, for further elements.
func elementFields() []pageFields {
	return slices.Concat(
		fieldsOf(settings.WebPagesAddress, false, `
		HTMLHyperlinkElementUtils forms.html#dom-fs- target
		HTMLHyperlinkElementUtils links.html#dom-hyperlink- href
		HTMLIFrameElement iframe-embed-object.html#dom-dim- height width
		HTMLIFrameElement iframe-embed-object.html#dom-iframe- allow allowFullscreen loading name referrerPolicy sandbox
		HTMLIFrameElement obsolete.html#dom-iframe- align frameBorder longDesc marginHeight marginWidth scrolling
		HTMLImageElement embedded-content.html#dom-img- alt crossOrigin decoding fetchPriority height isMap loading
		HTMLImageElement embedded-content.html#dom-img- referrerPolicy sizes src srcset useMap width
		HTMLImageElement obsolete.html#dom-img- align border hspace longDesc lowsrc name vspace
		HTMLInputElement form-control-infrastructure.html#dom-fe- autocomplete
		HTMLInputElement form-control-infrastructure.html#dom-fs- formAction formEnctype formMethod
		HTMLInputElement form-control-infrastructure.html#dom-textarea/input- selectionDirection selectionEnd
		HTMLInputElement form-control-infrastructure.html#dom-textarea/input- selectionStart
		HTMLInputElement input.html#dom-fe- disabled name
		HTMLInputElement input.html#dom-fs- formNoValidate formTarget
		HTMLInputElement input.html#dom-input- accept alt checked colorSpace defaultChecked defaultValue dirName files
		HTMLInputElement input.html#dom-input- height indeterminate max maxLength min minLength multiple pattern
		HTMLInputElement input.html#dom-input- placeholder readOnly required size src step type value valueAsDate
		HTMLInputElement input.html#dom-input- valueAsNumber width
		HTMLInputElement obsolete.html#dom-input- align useMap
		HTMLLIElement grouping-content.html#dom-li- value
		HTMLLIElement obsolete.html#dom-li- type
		HTMLLabelElement forms.html#dom-label- htmlFor
		HTMLLegendElement obsolete.html#dom-legend- align
		HTMLLinkElement obsolete.html#dom-link- charset rev target
		HTMLLinkElement semantics.html#dom-link- as blocking crossOrigin disabled fetchPriority href hreflang imageSizes
		HTMLLinkElement semantics.html#dom-link- imageSrcset integrity media referrerPolicy rel relList sizes type
		HTMLMapElement image-maps.html#dom-map- name
		HTMLMarqueeElement obsolete.html#dom-marquee- behavior bgColor direction height hspace loop scrollAmount
		HTMLMarqueeElement obsolete.html#dom-marquee- scrollDelay trueSpeed vspace width
		HTMLMediaElement media.html#dom-media- autoplay controls crossOrigin currentTime defaultMuted
		HTMLMediaElement media.html#dom-media- defaultPlaybackRate loop muted playbackRate preload preservesPitch src
		HTMLMediaElement media.html#dom-media- srcObject volume
		HTMLMenuElement obsolete.html#dom-menu- compact
		HTMLMetaElement obsolete.html#dom-meta- scheme
		HTMLMetaElement semantics.html#dom-meta- content httpEquiv media name
		HTMLMeterElement form-elements.html#dom-meter- high low max min optimum value
		HTMLModElement edits.html#dom-mod- cite dateTime
		HTMLOListElement grouping-content.html#dom-ol- reversed start type
		HTMLOListElement obsolete.html#dom-ol- compact
		HTMLObjectElement iframe-embed-object.html#dom-object- data height name type width
		HTMLObjectElement obsolete.html#dom-object- align archive border code codeBase codeType declare hspace standby
		HTMLObjectElement obsolete.html#dom-object- useMap vspace
		HTMLOptGroupElement form-elements.html#dom-optgroup- disabled label
		HTMLOptionElement form-elements.html#dom-option- defaultSelected disabled label selected text value
		HTMLOptionsCollection common-dom-interfaces.html#dom-htmloptionscollection- length selectedIndex
		HTMLOrSVGOrMathMLElement dom.html#dom-fe- autofocus
		HTMLOrSVGOrMathMLElement interaction.html#dom- tabIndex
		HTMLOrSVGOrMathMLElement urls-and-fetching.html#dom-noncedelement- nonce
		`),
	)
}

// controlFields are the fields of the standard of pages, for controls, tables and the window.
func controlFields() []pageFields {
	return slices.Concat(
		fieldsOf(settings.WebPagesAddress, false, `
		HTMLOutputElement form-elements.html#dom-output- defaultValue htmlFor name value
		HTMLParagraphElement obsolete.html#dom-p- align
		HTMLParamElement obsolete.html#dom-param- name type value valueType
		HTMLPreElement obsolete.html#dom-pre- width
		HTMLProgressElement form-elements.html#dom-progress- max value
		HTMLQuoteElement grouping-content.html#dom-quote- cite
		HTMLScriptElement obsolete.html#dom-script- charset event htmlFor
		HTMLScriptElement scripting.html#dom-script- async blocking crossOrigin defer fetchPriority integrity noModule
		HTMLScriptElement scripting.html#dom-script- referrerPolicy src type
		HTMLSelectElement form-control-infrastructure.html#dom-fe- autocomplete
		HTMLSelectElement form-elements.html#dom-select- disabled length multiple name required selectedIndex size value
		HTMLSlotElement scripting.html#dom-slot- name
		HTMLSourceElement embedded-content.html#dom-source- height media sizes src srcset type width
		HTMLStyleElement obsolete.html#dom-style- type
		HTMLStyleElement semantics.html#dom-style- blocking disabled media
		HTMLTableCaptionElement obsolete.html#dom-caption- align
		HTMLTableCellElement obsolete.html#dom-tdth- align axis bgColor ch chOff height noWrap vAlign width
		HTMLTableCellElement tables.html#dom-tdth- colSpan headers rowSpan
		HTMLTableCellElement tables.html#dom-th- abbr scope
		HTMLTableColElement obsolete.html#dom-col- align ch chOff vAlign width
		HTMLTableColElement tables.html#dom-colgroup- span
		HTMLTableElement obsolete.html#dom-table- align bgColor border cellPadding cellSpacing frame rules summary width
		HTMLTableRowElement obsolete.html#dom-tr- align bgColor ch chOff vAlign
		HTMLTableSectionElement obsolete.html#dom-tbody- align ch chOff vAlign
		HTMLTemplateElement scripting.html#dom-template- shadowRootClonable shadowRootCustomElementRegistry
		HTMLTemplateElement scripting.html#dom-template- shadowRootDelegatesFocus shadowRootMode shadowRootSerializable
		HTMLTextAreaElement form-control-infrastructure.html#dom-fe- autocomplete
		HTMLTextAreaElement form-control-infrastructure.html#dom-textarea/input- selectionDirection selectionEnd
		HTMLTextAreaElement form-control-infrastructure.html#dom-textarea/input- selectionStart
		HTMLTextAreaElement form-elements.html#dom-textarea- cols defaultValue dirName disabled maxLength minLength name
		HTMLTextAreaElement form-elements.html#dom-textarea- placeholder readOnly required rows value wrap
		HTMLTimeElement text-level-semantics.html#dom-time- dateTime
		HTMLTitleElement semantics.html#dom-title- text
		HTMLTrackElement media.html#dom-track- default kind label src srclang
		HTMLUListElement obsolete.html#dom-ul- compact type
		HTMLVideoElement media.html#dom-video- height playsInline poster width
		HyperlinkElementUtils links.html#dom-a- hreflang type
		HyperlinkElementUtils links.html#dom-hyperlink- hash host hostname password pathname port protocol search
		HyperlinkElementUtils links.html#dom-hyperlink- username
		OffscreenCanvas canvas.html#dom-offscreencanvas- height width
		PopoverTargetAttributes popover.html#dom- popoverTargetAction popoverTargetElement
		RadioNodeList common-dom-interfaces.html#dom-radionodelist- value
		TextTrack media.html#dom-texttrack- mode
		TextTrackCue media.html#dom-texttrackcue- endTime id pauseOnExit startTime
		Window nav-history-apis.html#dom- name opener
		Window nav-history-apis.html#dom-window- status
		`),
	)
}

// fieldsOfOtherStandards are the fields of nodes, addresses, inputs and requests.
func fieldsOfOtherStandards() []pageFields {
	return slices.Concat(
		fieldsOf(settings.DocumentAddress, false, `
		Attr #dom-attr- value
		Element #dom-element- classList className slot
		Element #dom-element- id
		Event #dom-event- cancelBubble returnValue
		TreeWalker #dom-treewalker- currentNode
		`),
		fieldsOf(settings.LayoutViewAddress, false, `
		Element #dom-element- scrollLeft scrollTop
		`),
		fieldsOf(settings.UniformResourceLocatorAddress, false, `
		URL #dom-url- hash host hostname href password pathname port protocol search username
		`),
		fieldsOf(settings.FormDataAddress, false, `
		XMLHttpRequest #dom-xmlhttprequest- responseType timeout withCredentials
		`),
		fieldsOf(settings.MediaCaptureAddress, false, `
		HTMLInputElement #dom-htmlinputelement- capture
		`),
		fieldsOf(settings.FileEntriesAddress, false, `
		HTMLInputElement #dom-htmlinputelement- webkitdirectory
		`),
		fieldsOf(settings.WebSocketAddress, false, `
		WebSocket #dom-websocket- binaryType
		`),
		fieldsOf(settings.WebPagesAddress, true, `
		History nav-history-apis.html#dom-history-scroll-restoration scrollRestoration
		`),
	)
}

// styleFields are the fields of styles, animations and drawings.
func styleFields() []pageFields {
	return slices.Concat(
		fieldsOf(settings.AnimationsAddress, false, `
		Animation #dom-animation- currentTime effect id playbackRate startTime timeline
		KeyframeEffect #dom-keyframeeffect- composite pseudoElement target
		`),
		fieldsOf(settings.StyleAddress, false, `
		CSSImportRule #dom-cssimportrule- media
		CSSPageDescriptors #dom-csspagedescriptors- margin marginBottom marginLeft marginRight marginTop size
		CSSPageRule #dom-csspagerule- selectorText style
		CSSRule #dom-cssrule- cssText
		CSSStyleDeclarationBase #dom-cssstyledeclaration- cssText
		CSSStyleRule #dom-cssstylerule- selectorText style
		DocumentOrShadowRoot #dom-documentorshadowroot- adoptedStyleSheets
		ElementCSSInlineStyle #dom-elementcssinlinestyle- style
		MediaList #dom-medialist- mediaText
		StyleSheet #dom-stylesheet- disabled media
		`),
		fieldsOf(settings.ShadowAddress, false, `
		Element #dom-element- part
		`),
		fieldsOf(settings.GeometryAddress, false, `
		DOMRect #dom-domrect- height width x y
		`),
		fieldsOf(settings.DrawingAddress, true, `
		SVGAngle #InterfaceSVGAngle value valueAsString valueInSpecifiedUnits
		SVGAnimatedBoolean #InterfaceSVGAnimatedBoolean baseVal
		SVGAnimatedEnumeration #InterfaceSVGAnimatedEnumeration baseVal
		SVGAnimatedInteger #InterfaceSVGAnimatedInteger baseVal
		SVGAnimatedNumber #InterfaceSVGAnimatedNumber baseVal
		SVGAnimatedString #InterfaceSVGAnimatedString baseVal
		SVGLength #InterfaceSVGLength value valueAsString valueInSpecifiedUnits
		SVGNumber #InterfaceSVGNumber value
		`),
	)
}
