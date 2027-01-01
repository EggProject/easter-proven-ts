package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// The type that TypeScript infers for a value has lost the conditions of numbers and texts, but a
// function type in it still leads to the declaration that it comes from, which has them.

// functionAnswers are the functions that the types of the checker show: the shape of a type, and the
// one of a declaration.
type functionAnswers struct {
	functionShapes     map[*shimchecker.Type]*shape
	declaredSignatures map[*shimast.Node]*shape
	// shownInside counts how often a generic type stands inside of itself where shownFunctions is.
	shownInside map[*shimast.Symbol]int
	// calledObjects are the functions that the objects of a type are, or nil.
	calledObjects map[*shape]*shape
	// withCondition, withFunction and breakable remember for a type whether it has a condition, whether a
	// function stands in it, whether a function in it states what this is and whether a value can break it
	// (remembered).
	withCondition, withFunction, withThis, breakable map[*shape]bool
	// givingArguments remembers givesOnlyArguments.
	givingArguments map[*shimast.Node]bool
	// structures are the types of packages with their structure.
	structures map[*shape]*shape
	// staticMembers are the static members of a class.
	staticMembers map[*shimast.Node][]*field
	// assumedGiving are the functions whose answer in givingArguments is assumed until the walk over their
	// bodies ends.
	assumedGiving []*shimast.Node
}

func newFunctionAnswers() functionAnswers {
	return functionAnswers{
		functionShapes: map[*shimchecker.Type]*shape{}, declaredSignatures: map[*shimast.Node]*shape{},
		givingArguments: map[*shimast.Node]bool{}, assumedGiving: nil,
		calledObjects: map[*shape]*shape{}, staticMembers: map[*shimast.Node][]*field{},
		shownInside: map[*shimast.Symbol]int{}, structures: map[*shape]*shape{},
		withCondition: map[*shape]bool{}, withFunction: map[*shape]bool{},
		withThis: map[*shape]bool{}, breakable: map[*shape]bool{},
	}
}

// shownFunctions is the shape of a type of the checker as far as functions stand in it. What the
// type arguments of a generic function type stand for is not known there.
func (analyzer *Analyzer) shownFunctions(current *shimchecker.Type) *shape {
	if current == nil || current.Flags()&shimchecker.TypeFlagsAnyOrUnknown != noFlags {
		return anythingShape()
	}

	if !mayBeObject(current) {
		return literalShape(undefinedText)
	}

	if known, found := analyzer.functionShapes[current]; found {
		return known
	}

	if analyzer.shownInside[current.Symbol()] > settings.TypeRecursionLimit {
		// type Grow<Value> = Map<string, Grow<Value[]>> has no end.
		return unresolvedShape()
	}

	resolved := unresolvedShape()
	// A type can refer to itself.
	analyzer.functionShapes[current] = resolved

	analyzer.shownInside[current.Symbol()]++
	*resolved = *analyzer.newShownFunctions(current)
	analyzer.shownInside[current.Symbol()]--

	return resolved
}

func (analyzer *Analyzer) newShownFunctions(current *shimchecker.Type) *shape {
	if declared := analyzer.shownDeclaration(current); declared != nil {
		return declared
	}

	name := analyzer.checker.TypeToString(current)
	if combined := analyzer.shownCombination(current, name); combined != nil {
		return combined
	}

	if functions := analyzer.declaredFunctions(current); len(functions) > settings.EmptyLength {
		return newShape(shapeFunction, name, functions...)
	}

	if collection := analyzer.shownCollection(current, name); collection != nil {
		return collection
	}

	if current.Flags()&shimchecker.TypeFlagsObject == noFlags || isOutsideType(current) {
		return unresolvedShape()
	}

	resolved := newShape(shapeObject, name)
	for _, property := range analyzer.checker.GetPropertiesOfType(current) {
		resolved.fields = append(resolved.fields, analyzer.shownField(property))
	}

	return resolved
}

// shownCombination is the shape of a union or an intersection, or nil.
func (analyzer *Analyzer) shownCombination(current *shimchecker.Type, name string) *shape {
	kind := shapeUnion

	switch {
	case current.Flags()&shimchecker.TypeFlagsIntersection != noFlags:
		kind = shapeIntersection
	case current.Flags()&shimchecker.TypeFlagsUnion == noFlags:
		return nil
	default:
	}

	return newShape(kind, name, shapesOfEach(current.Types(), analyzer.shownFunctions)...)
}

// shownDeclaration is the shape of an interface or of the instances of a class of the project, whose
// members show every condition, or nil. The type arguments of a generic one have lost theirs.
func (analyzer *Analyzer) shownDeclaration(current *shimchecker.Type) *shape {
	symbol := current.Symbol()
	if symbol == nil || current.Flags()&shimchecker.TypeFlagsObject == noFlags ||
		current.ObjectFlags()&shimchecker.ObjectFlagsClassOrInterface == noFlags {
		return nil
	}

	declaration := symbol.Declarations()[settings.FirstElement]
	if !declaresObjectType(declaration) || len(declaration.TypeParameters()) > settings.EmptyLength ||
		!analyzer.projectFiles.has(sourceFileOf(declaration)) {
		return nil
	}

	return analyzer.declaredShape(symbol, declaration)
}

// declaredFunctions are the functions that a value of a type can be called as.
func (analyzer *Analyzer) declaredFunctions(current *shimchecker.Type) []*shape {
	var functions []*shape

	for _, signature := range analyzer.signaturesOf(current) {
		declaration := signature.Declaration()
		if class := constructedClass(current); class != nil {
			declaration = class
		}

		if declaration != nil && !slices.Contains(functions, analyzer.shownFunction(declaration)) {
			functions = append(functions, analyzer.shownFunction(declaration))
		}
	}

	return functions
}

// constructedClass is the class whose constructor a type is, or nil. TypeScript names for it the
// constructor, which can stand in a class that this one extends, or nothing.
func constructedClass(current *shimchecker.Type) *shimast.Node {
	if current.Symbol() == nil || current.Flags()&shimchecker.TypeFlagsObject == noFlags ||
		current.ObjectFlags()&shimchecker.ObjectFlagsAnonymous == noFlags {
		return nil
	}

	for _, declaration := range current.Symbol().Declarations() {
		if isClassLike(declaration) {
			return declaration
		}
	}

	return nil
}

// shownMembers is shownFunctions with the members of an object of the standard library that a
// declared type asks for. The object has too many of them to show all. made is the type that the
// annotations show, or nil: it has the conditions of the type arguments.
func (analyzer *Analyzer) shownMembers(current *shimchecker.Type, declared, made *shape) *shape {
	shown := analyzer.shownFunctions(current)
	if declared.kind != shapeObject || !isOutsideType(current) {
		return shown
	}

	arguments := argumentsOfLibraryType(made)
	if len(arguments) == settings.EmptyLength {
		arguments = shapesOfEach(analyzer.typeArguments(current), analyzer.shownFunctions)
	}

	shown = newShape(shapeObject, analyzer.checker.TypeToString(current))

	for _, asked := range declared.fields {
		if property := analyzer.checker.GetPropertyOfType(current, asked.name); property != nil {
			member := analyzer.shownField(property)
			member.shape = analyzer.withTypeArguments(member.shape, current, arguments)
			shown.fields = append(shown.fields, member)
		}
	}

	return shown
}

// withTypeArguments is a function among the members of a type of the standard library, whose type
// parameters stand for the type arguments of that type.
func (analyzer *Analyzer) withTypeArguments(
	function *shape, owner *shimchecker.Type, arguments []*shape,
) *shape {
	if function.kind != shapeFunction {
		return function
	}

	stands := map[*shimast.Symbol]*shape{}

	for index, own := range owner.Symbol().Declarations()[settings.FirstElement].TypeParameters() {
		if index < len(arguments) {
			stands[analyzer.checker.GetSymbolAtLocation(own.Name())] = arguments[index]
		}
	}

	functions := make([]*shape, settings.EmptyLength, len(function.members))

	for _, signature := range functionsIn(function) {
		used := *signature
		used.scope = used.scope.completedWith(stands)
		functions = append(functions, &used)
	}

	return analyzer.functionWithThis(
		newShape(shapeFunction, function.name, functions...), analyzer.shownFunctions(owner))
}

func (analyzer *Analyzer) shownField(property *shimast.Symbol) *field {
	return &field{
		name: property.Name(), optional: property.Flags()&shimast.SymbolFlagsOptional != noFlags,
		shape:    analyzer.shownFunctions(shimchecker.Checker_getTypeOfSymbol(analyzer.checker, property)),
		readonly: false, private: false, numeric: false, method: false, computed: false, inferred: false,
	}
}

// shownFunction is the one shape of a declaration, so that two types which lead to it are seen
// to be the same.
func (analyzer *Analyzer) shownFunction(declaration *shimast.Node) *shape {
	if _, found := analyzer.declaredSignatures[declaration]; !found {
		// What this is there depends on the object that the function was read from.
		analyzer.within(nil, func() {
			analyzer.declaredSignatures[declaration] = analyzer.functionWithThis(
				analyzer.signatureShape(declaration, declaration), unresolvedShape())
		})
	}

	return analyzer.declaredSignatures[declaration]
}

// shownCollection is the shape of a list, a Map, a Set or a Promise, or of what can be read as a
// list, or nil.
func (analyzer *Analyzer) shownCollection(current *shimchecker.Type, name string) *shape {
	arguments := analyzer.typeArguments(current)

	switch {
	case shimchecker.IsTupleType(current):
		return newShape(shapeTuple, name, shapesOfEach(arguments, analyzer.shownFunctions)...)
	case len(arguments) == settings.EmptyLength || current.Symbol() == nil || !isOutsideType(current):
		return nil
	case isReadAsList(current.Symbol().Name()), givesElements(current.Symbol().Name()):
		return arrayShape(analyzer.shownFunctions(arguments[settings.FirstElement]))
	case current.Symbol().Name() == promiseTypeName:
		resolved := unresolvedShape()
		resolved.promised = analyzer.shownFunctions(arguments[settings.FirstElement])

		return resolved
	default:
		return analyzer.inferredCollection(current, analyzer.shownFunctions)
	}
}

// isOutsideType reports whether a type is an interface of the standard library. A mapped type of it,
// such as Omit, has the members of the type that it is made from.
func isOutsideType(current *shimchecker.Type) bool {
	if current.Symbol() == nil || len(current.Symbol().Declarations()) == settings.EmptyLength {
		return false
	}

	declaration := current.Symbol().Declarations()[settings.FirstElement]

	return declaration.Kind == shimast.KindInterfaceDeclaration && isStandardLibraryFile(sourceFileOf(declaration))
}

// givesElements reports whether the first type argument of a type of the standard library is the
// type of the elements that its values give.
func givesElements(name string) bool {
	return slices.Contains([]string{
		"ConcatArray", "IterableIterator", "AsyncIterable", "AsyncIterableIterator", "Generator", "AsyncGenerator",
		iteratorInterface, iteratorTypeName, "ArrayIterator", "SetIterator", asyncIteratorInterface,
		"AsyncIteratorObject",
	}, name)
}

// calledAs is the function that the values of a type are, or nil: an object type can have the
// signature of a function among its members.
func (analyzer *Analyzer) calledAs(current *shape) *shape {
	current = analyzer.structureOf(current)
	if current.kind == shapeFunction {
		if len(functionsIn(current)) == settings.EmptyLength {
			// The type Function says nothing about its values.
			return nil
		}

		return current
	}

	if current.kind != shapeObject || !current.open {
		return nil
	}

	if _, found := analyzer.calledObjects[current]; !found {
		analyzer.calledObjects[current] = analyzer.signaturesAmongMembers(current)
	}

	return analyzer.calledObjects[current]
}

// calledFunctions are the functions that a value of a type can be called as: those of each member of
// a union or an intersection.
func (analyzer *Analyzer) calledFunctions(current *shape) []*shape {
	if called := analyzer.calledAs(current); called != nil {
		return functionsIn(called)
	}

	structure := analyzer.structureOf(current)
	if structure.kind != shapeUnion && structure.kind != shapeIntersection {
		return nil
	}

	var functions []*shape
	for _, member := range structure.members {
		functions = append(functions, analyzer.calledFunctions(member)...)
	}

	return functions
}

func (analyzer *Analyzer) signaturesAmongMembers(current *shape) *shape {
	var shown *shimchecker.Type

	switch {
	case current.declaration != nil && isNamedType(current.declaration) && !isClassLike(current.declaration):
		shown = shimchecker.Checker_getDeclaredTypeOfSymbol(analyzer.checker, current.declaration.Symbol())
	case current.written != nil:
		shown = analyzer.checker.GetTypeFromTypeNode(current.written)
	default:
		return nil
	}

	functions := analyzer.declaredFunctions(shown)
	if len(functions) == settings.EmptyLength {
		return nil
	}

	for index, function := range functions {
		used := *function
		used.scope = analyzer.scopeOfSignature(current, function.signature)
		functions[index] = &used
	}

	return newShape(shapeFunction, current.name, functions...)
}

// scopeOfSignature is what the type parameters around a signature stand for in a type that has it:
// the signature stands in the generic type that this one is a use of, or in one that it extends.
func (analyzer *Analyzer) scopeOfSignature(current *shape, signature *shimast.Node) *typeScope {
	owner, used := signature.Parent, current.declaration
	if current.use != nil {
		// An alias has the scope of the type that it names.
		used = current.use.declaration
	}

	switch {
	case owner.Kind != shimast.KindInterfaceDeclaration || used == nil || owner.Symbol() == used.Symbol():
		return current.use
	case isTypeAlias(used):
		return knownScope(analyzer.scopeOfBase(used.Type(), owner, current.use), owner)
	default:
		return knownScope(analyzer.scopeInHeritage(used, owner, current.use), owner)
	}
}

// knownScope is a scope, or one in which nothing is known of the type parameters of a type when the
// way to it is not followed.
func knownScope(scope *typeScope, owner *shimast.Node) *typeScope {
	if scope != nil {
		return scope
	}

	hidden := map[*shimast.Symbol]*shape{}
	for _, parameter := range owner.TypeParameters() {
		hidden[parameter.Symbol()] = newShape(shapeUnsupported, nodeText(sourceFileOf(owner), parameter))
	}

	return scope.completedWith(hidden)
}

// scopeInHeritage is what the type parameters of an interface stand for in one that extends it, or nil.
func (analyzer *Analyzer) scopeInHeritage(extending, wanted *shimast.Node, outer *typeScope) *typeScope {
	for _, declaration := range extending.Symbol().Declarations() {
		for _, extended := range heritageOf(declaration) {
			if scope := analyzer.scopeOfBase(extended, wanted, outer); scope != nil {
				return scope
			}
		}
	}

	return nil
}

// scopeOfBase is scopeInHeritage for one type that is extended, or the type behind its name.
func (analyzer *Analyzer) scopeOfBase(extended, wanted *shimast.Node, outer *typeScope) *typeScope {
	if extended.Kind == shimast.KindIntersectionType || extended.Kind == shimast.KindParenthesizedType {
		var found *typeScope

		extended.ForEachChild(func(part *shimast.Node) bool {
			found = analyzer.scopeOfBase(part, wanted, outer)

			return found != nil
		})

		return found
	}

	symbol := analyzer.symbolOfBase(extended)
	if symbol == nil || outer.uses(declarationOfType(symbol)) > settings.EmptyLength {
		return nil
	}

	base := declarationOfType(symbol)

	var scope *typeScope

	analyzer.within(outer, func() { scope = analyzer.scopeOfUse(extended, base) })

	switch {
	case slices.Contains(symbol.Declarations(), wanted):
		return scope
	case isTypeAlias(base):
		return analyzer.scopeOfBase(base.Type(), wanted, scope)
	default:
		return analyzer.scopeInHeritage(base, wanted, scope)
	}
}

// symbolOfBase is the interface or the alias that a base type names, or nil.
func (analyzer *Analyzer) symbolOfBase(extended *shimast.Node) *shimast.Symbol {
	name := referencedName(extended)
	if name == nil {
		return nil
	}

	symbol := resolveTypeSymbol(analyzer.checker, name)
	if symbol == nil || len(symbol.Declarations()) == settings.EmptyLength {
		return nil
	}

	if base := declarationOfType(symbol); !isTypeAlias(base) && base.Kind != shimast.KindInterfaceDeclaration {
		return nil
	}

	return symbol
}

// staticFields are the static members of the class that a function is.
func (analyzer *Analyzer) staticFields(function *shape) []*field {
	signatures := functionsIn(function)
	if len(signatures) == settings.EmptyLength || !isClassLike(signatures[settings.FirstElement].signature) {
		return nil
	}

	class := signatures[settings.FirstElement].signature
	if known, found := analyzer.staticMembers[class]; found {
		return known
	}

	// A static member can hold the class itself.
	analyzer.staticMembers[class] = nil

	var fields []*field

	constructor := shimchecker.Checker_getTypeOfSymbol(analyzer.checker, class.Symbol())
	for _, property := range analyzer.checker.GetPropertiesOfType(constructor) {
		if static := analyzer.staticField(property); static != nil {
			fields = append(fields, static)
		}
	}

	analyzer.staticMembers[class] = fields

	return fields
}

func (analyzer *Analyzer) staticField(property *shimast.Symbol) *field {
	declaration := property.ValueDeclaration()
	if declaration == nil || !isClassLike(declaration.Parent) {
		return nil
	}

	var static *field

	analyzer.within(nil, func() {
		if shown, isField := analyzer.memberShape(declaration, property.Name()); isField {
			static = &field{
				name: property.Name(), shape: shown, readonly: isReadonlyMember(declaration),
				optional: false, private: false, numeric: false, method: false, computed: false, inferred: false,
			}
		}
	})

	return static
}
