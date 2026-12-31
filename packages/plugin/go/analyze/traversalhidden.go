package analyze

import (
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// hiddenTraversals are the iterators that a call reads although it does not name the method in front of
// its arguments, as in Iterator.prototype.toArray.call(numbers) and in all() with
// const all = numbers.toArray.bind(numbers). The call graph has the function of the library that runs there.
func (analyzer *Analyzer) hiddenTraversals(file *shimast.SourceFile, call *shimast.Node) []*traversal {
	callee := skipOuter(call.Expression())
	if call.Kind != shimast.KindCallExpression || analyzer.namesReader(call, callee) {
		return nil
	}

	library, _ := analyzer.libraryAtPlace(call)

	readers := slices.DeleteFunc(library, func(name string) bool { return !readsItsIterator(name) })
	if len(readers) == settings.EmptyLength {
		return nil
	}

	object := analyzer.objectPassed(call, callee, readers)
	if object == nil {
		// Nothing says which iterator it is, so the function stands for it, and it has no end.
		object = callee
	}

	read := traversalOf(object, object, callText(file, call))
	read.whole, read.code = call, call.Arguments()

	if analyzer.functionPassed(call, callee) != nil {
		// The function itself is no code that runs between two elements.
		if passed, isKnown := analyzer.argumentsPassed(call); isKnown {
			read.code = passed
		}
	}

	return []*traversal{read}
}

// namesReader reports whether a call names a method of the library in front of its arguments:
// libraryTraversals judges it by its name.
func (analyzer *Analyzer) namesReader(call, callee *shimast.Node) bool {
	return isMemberAccess(callee) && analyzer.callsStandardLibrary(call) &&
		analyzer.functionPassed(call, callee) == nil && analyzer.isIterable(callee.Expression()) &&
		analyzer.collectionOf(analyzer.checker.GetTypeAtLocation(callee.Expression())) == noCollection
}

// readsItsIterator reports whether a function of the library is a method of an iterator that can read it to
// its end, at once or in one step of the iterator that it gives. The other ones take one step, or none.
func readsItsIterator(name string) bool {
	owner, method, _ := strings.Cut(name, memberSeparator)

	return owner == iteratorTypeName && !takesOneStep(method)
}

// takesOneStep reports whether a method of an iterator takes at most one step of it, or gives an iterator whose
// steps do: next, return and throw
// (https://tc39.es/ecma262/multipage/control-abstraction-objects.html#sec-iterator-interface),
// map and take (https://tc39.es/ecma262/multipage/control-abstraction-objects.html#sec-iterator.prototype.map),
// the iterator itself, its disposal, which calls return, and what every object has. Every other method of an
// iterator counts as one that reads it to its end. A symbol has the name that the call graph gives it and the
// one that the code around it gives it (nameOfKey).
func takesOneStep(method string) bool {
	return slices.Contains([]string{
		nextName, returnMember, throwMember, mapMethod, takeMethod,
		"[Symbol.iterator]", iteratorSymbol, "[Symbol.dispose]", symbolNameSign + "dispose",
		toStringMember, toLocaleStringMember, valueOfMember, "hasOwnProperty", "isPrototypeOf", "propertyIsEnumerable",
	}, method)
}

// objectPassed is the value of this that a call gives one of some functions of the library, or nil when
// nothing shows it. Whether the program can replace call, apply or bind is a question of the proof that calls end.
func (analyzer *Analyzer) objectPassed(call, callee *shimast.Node, readers []string) *shimast.Node {
	if isMemberAccess(callee) && analyzer.functionPassed(call, callee) == nil {
		// The type of the method can hide that it is one of the library. Another method calls the reader back.
		name, isKnown := analyzer.accessedName(callee)
		if !isKnown || !slices.Contains(readers, iteratorTypeName+memberSeparator+name) {
			return nil
		}

		return callee.Expression()
	}

	passed := analyzer.argumentsWithThis(call, callee)
	if len(passed) == settings.EmptyLength || isSpread(passed[settings.FirstArgument]) {
		return nil
	}

	return passed[settings.FirstArgument]
}

// argumentsWithThis are the arguments of call, apply or Reflect.apply from this on, or the ones of the bind
// that made the constant which a call names, or none.
func (analyzer *Analyzer) argumentsWithThis(call, callee *shimast.Node) []*shimast.Node {
	switch {
	case callee.Kind == shimast.KindPropertyAccessExpression && analyzer.reflects(callee):
		return call.Arguments()[min(singleArgument, len(call.Arguments())):]
	case analyzer.functionPassed(call, callee) != nil:
		return call.Arguments()
	default:
	}

	bind := analyzer.behindConstant(callee)
	if bind.Kind != shimast.KindCallExpression {
		return nil
	}

	if name := skipOuter(bind.Expression()); isMemberAccess(name) && analyzer.mayRunReceiver(bind, name, bindMethod) {
		return bind.Arguments()
	}

	return nil
}
