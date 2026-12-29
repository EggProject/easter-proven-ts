package analyze

import (
	"cmp"
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// A file of a package can run code that no file of the package shows: a text, or a file that
// it loads by a computed name. Such code can change a function of JavaScript itself. A list of
// the ways to it is never complete, so this file lists the names and the modules that lead to
// none, and every other one counts as a way.

// harmlessGlobals are the names of global values that run no text and load no file. The first
// ones belong to JavaScript, the others to Node.js and the browsers
// (https://tc39.es/ecma262/#sec-global-object, https://nodejs.org/api/globals.html).
func harmlessGlobals() []string {
	return strings.Fields(`
		AggregateError Array ArrayBuffer Atomics BigInt BigInt64Array BigUint64Array Boolean DataView Date Error
		EvalError FinalizationRegistry Float16Array Float32Array Float64Array Infinity Int16Array Int32Array Int8Array
		Intl Iterator JSON Map Math NaN Number Object Promise Proxy RangeError ReferenceError Reflect RegExp Set
		SharedArrayBuffer String Symbol SyntaxError TypeError URIError Uint16Array Uint32Array Uint8Array
		Uint8ClampedArray WeakMap WeakRef WeakSet arguments decodeURI decodeURIComponent encodeURI encodeURIComponent
		escape isFinite isNaN parseFloat parseInt undefined unescape

		AbortController AbortSignal Buffer DOMException Event EventTarget TextDecoder TextEncoder URL URLSearchParams
		__dirname __filename atob btoa clearImmediate clearInterval clearTimeout console crypto exports performance
		queueMicrotask setImmediate structuredClone`)
}

// harmlessModules are the modules of Node.js that run no text and load no file in the place
// where the package runs. A child process and a worker have functions of JavaScript of their own
// (https://nodejs.org/api/).
func harmlessModules() []string {
	return strings.Fields(`
		assert assert/strict async_hooks buffer child_process cluster constants crypto dgram diagnostics_channel dns
		dns/promises domain events fs fs/promises http http2 https net os path path/posix path/win32 perf_hooks
		punycode querystring readline readline/promises stream stream/consumers stream/promises stream/web
		string_decoder timers/promises tls trace_events tty url util util/types worker_threads zlib`)
}

// otherModules are the modules of Node.js that need no node: before their name and are not in
// the list above. In a browser the functions of timers run a text. A new module of Node.js always needs it
// (https://nodejs.org/api/modules.html#built-in-modules-with-mandatory-node-prefix).
func otherModules() []string {
	return strings.Fields("inspector inspector/promises module process repl sys timers v8 vm wasi")
}

// wayToUnseenCode is the first place of a file that can run code which no file of the package
// shows, or nil.
func (analyzer *Analyzer) wayToUnseenCode(file *shimast.SourceFile) *shimast.Node {
	return cmp.Or(
		unknownModule(file),
		analyzer.unknownGlobal(file),
		analyzer.firstUse(file, processName, analyzer.keepsProcess),
		analyzer.wayOutOfModule(file),
	)
}

// uncastPlace is the placement of a node in the code of a package. A type in a comment, as in
// /** @type {any} */ (Math), stands around the value in the tree and changes nothing.
func uncastPlace(node *shimast.Node) placement {
	placed := outerParent(node)
	for placed.parent != nil && skipOuter(placed.parent) != placed.parent {
		placed = outerParent(placed.parent)
	}

	return placed
}

// modulesOf are the texts that name the modules which a file loads. Those of the types in its
// comments, as in @param {import("prices").Price} price, load nothing.
func modulesOf(file *shimast.SourceFile) []*shimast.Node {
	return slices.DeleteFunc(slices.Clone(file.Imports()), func(specifier *shimast.Node) bool {
		return specifier.Parent.Kind == shimast.KindJSImportDeclaration || isTypeNode(specifier.Parent)
	})
}

// loadsOtherPackage reports whether a file loads a module that is neither a file of its own
// package nor a harmless one of Node.js. The paths out of the package, and the names of the
// package itself, are refused before (whyOneFileIsNotKnown).
func loadsOtherPackage(file *shimast.SourceFile) bool {
	return slices.ContainsFunc(modulesOf(file), func(specifier *shimast.Node) bool {
		return !isRelative(specifier.Text()) &&
			!slices.Contains(harmlessModules(), strings.TrimPrefix(specifier.Text(), "node:"))
	})
}

// unknownModule is the first import of a module of Node.js that is not harmless, or nil.
func unknownModule(file *shimast.SourceFile) *shimast.Node {
	for _, specifier := range modulesOf(file) {
		name, isOfNode := strings.CutPrefix(specifier.Text(), "node:")
		if isOfNode && !slices.Contains(harmlessModules(), name) || slices.Contains(otherModules(), name) {
			return specifier
		}
	}

	return nil
}

// unknownGlobal is the first use of a global value that is not harmless, by its own name or as
// a member of the global object, or nil.
func (analyzer *Analyzer) unknownGlobal(file *shimast.SourceFile) *shimast.Node {
	return firstNode(file.AsNode(), func(node *shimast.Node) bool {
		if node.Kind == shimast.KindMetaProperty {
			return loadsWithMeta(node)
		}

		return node.Kind == shimast.KindIdentifier && !isNameInDeclaration(node) && analyzer.isUseOfGlobal(node) &&
			analyzer.isUnknownGlobal(node)
	})
}

func (analyzer *Analyzer) isUnknownGlobal(use *shimast.Node) bool {
	if !slices.Contains(globalObjects(), use.Text()) {
		return !analyzer.isHarmlessGlobal(use, use.Text())
	}

	member := uncastPlace(use).parent

	return isAccess(member) && !isWritten(member) &&
		!analyzer.isHarmlessGlobal(member, textOfKey(keyOfAccess(member)))
}

// loadsWithMeta reports whether import.meta is used for more than a harmless member. Bun has
// a function there that loads every file (https://bun.com/reference/globals/ImportMeta/require).
func loadsWithMeta(meta *shimast.Node) bool {
	member := uncastPlace(meta).parent
	harmless := []string{"dirname", "env", "filename", mainMember, "resolve", "url"}

	return meta.Name().Text() == "meta" && !isQuestionAboutType(meta) &&
		(!isAccess(member) || !slices.Contains(harmless, textOfKey(keyOfAccess(member))))
}

// isHarmlessGlobal reports whether a use of the global value with a name runs no text and
// loads no file. The names that another function of this package looks at count as harmless.
func (analyzer *Analyzer) isHarmlessGlobal(use *shimast.Node, name string) bool {
	switch {
	case slices.Contains(slices.Concat(harmlessGlobals(), globalObjects()), name), isQuestionAboutType(use):
		return true
	case slices.Contains(append(codeMakers(), moduleName, requireName), name):
		return use.Kind == shimast.KindIdentifier
	case name == processName:
		return use.Kind == shimast.KindIdentifier || readsHarmlessMember(use)
	default:
		return isNameOfTimer(name) && analyzer.startsWrittenFunction(use)
	}
}

// startsWrittenFunction reports whether a use of a timer calls it with a function that a file
// of the package writes.
func (analyzer *Analyzer) startsWrittenFunction(timer *shimast.Node) bool {
	placed := uncastPlace(timer)

	return placed.parent.Kind == shimast.KindCallExpression && placed.parent.Expression() == placed.child &&
		analyzer.runsWrittenFunction(placed.parent)
}

// keepsProcess reports whether a use of the name process is one of an own variable, or reads a
// member of the global object that leads to no code.
func (analyzer *Analyzer) keepsProcess(use *shimast.Node) bool {
	return use.Kind == shimast.KindIdentifier && !analyzer.isUseOfGlobal(use) || readsHarmlessMember(use)
}

// runsWrittenFunction reports whether the first argument of a call is a function that a file of the
// package writes. A browser runs a text in its place as code.
func (analyzer *Analyzer) runsWrittenFunction(call *shimast.Node) bool {
	return len(call.Arguments()) > settings.EmptyLength &&
		isClassOrFunction(analyzer.originOf(call.Arguments()[settings.FirstElement]))
}

func isNameOfTimer(name string) bool { return name == "setTimeout" || name == "setInterval" }

// isNameInDeclaration reports whether an identifier is no use of a value: the name in an
// import or an export, the member that a pattern takes, a label, or new.target.
func isNameInDeclaration(name *shimast.Node) bool {
	switch parent := name.Parent; parent.Kind {
	case shimast.KindImportSpecifier, shimast.KindNamespaceExport, shimast.KindMetaProperty,
		shimast.KindLabeledStatement, shimast.KindBreakStatement, shimast.KindContinueStatement,
		shimast.KindImportAttribute, shimast.KindJsxAttribute:
		return true
	case shimast.KindExportSpecifier:
		return parent.Name() == name && parent.PropertyName() != nil ||
			parent.Parent.Parent.AsExportDeclaration().ModuleSpecifier != nil
	case shimast.KindBindingElement:
		return parent.PropertyName() == name
	default:
		return false
	}
}
