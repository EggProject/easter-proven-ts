package analyze

import (
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// constructionCode is what new runs for one class of the project, without its base
// class: the initializers of its fields and the constructor
// (https://tc39.es/ecma262/multipage/abstract-operations.html#sec-initializeinstanceelements).
type constructionCode struct {
	initializers []*shimast.Node
	// constructor is nil when the class has none: then the arguments go on to the base
	// class.
	constructor *shimast.Node
	// fields are the names of the fields. Where a class assigns them, a base class can
	// have a setter with such a name.
	fields []string
}

// constructionOf is the code that new runs for a class, and whether it is known: a
// decorator can replace the class, a method and the first value of a field, and a
// calculated name can be that of every setter.
func constructionOf(class *shimast.Node) (constructionCode, bool) {
	code := constructionCode{initializers: nil, constructor: nil, fields: nil}

	if holdsDecorator(class) || slices.ContainsFunc(class.Members(), hasCalculatedName) {
		return code, false
	}

	for _, member := range class.Members() {
		code.add(member)
	}

	return code, true
}

// add records what a member of the class runs when an object is made.
func (code *constructionCode) add(member *shimast.Node) {
	if member.Kind == shimast.KindConstructor && member.Body() != nil {
		code.constructor = member
		code.fields = append(code.fields, fieldsOfParameters(member)...)
	}

	if !isFieldOfObject(member) {
		return
	}

	code.fields = append(code.fields, nameText(member.Name()))
	if member.Initializer() != nil {
		code.initializers = append(code.initializers, member.Initializer())
	}
}

// isFieldOfObject reports whether a member is a field that every object of its class
// gets.
func isFieldOfObject(member *shimast.Node) bool {
	return member.Kind == shimast.KindPropertyDeclaration &&
		member.ModifierFlags()&shimast.ModifierFlagsStatic == noFlags
}

func hasCalculatedName(member *shimast.Node) bool {
	return isFieldOfObject(member) && member.Name().Kind == shimast.KindComputedPropertyName
}

// fieldsOfParameters are the names of the parameters of a constructor that are fields
// of the class, such as in constructor(readonly name: string).
func fieldsOfParameters(constructor *shimast.Node) []string {
	var fields []string

	for _, parameter := range constructor.Parameters() {
		if parameter.ModifierFlags()&shimast.ModifierFlagsParameterPropertyModifier != noFlags {
			fields = append(fields, nameText(parameter.Name()))
		}
	}

	return fields
}

// callsBaseClass reports whether a call runs the constructor of the base class.
func callsBaseClass(call *shimast.Node) bool {
	return call.Kind == shimast.KindCallExpression && call.Expression().Kind == shimast.KindSuperKeyword
}

// constructsPlainly reports whether the constructor of a class of the library that a
// class of the project extends runs no code of the project. The one of a Set calls add
// for each element, which the class can replace, and the one of a Promise calls what it
// gets, so only an error with a text and its cause, a list, a Set or a Map without elements, and a
// class that takes nothing are known. An error reads the member cause of its second argument and
// converts nothing else of it (https://tc39.es/ecma262/multipage/fundamental-objects.html#sec-installerrorcause).
func (analyzer *Analyzer) constructsPlainly(base, site *shimast.Node) bool {
	isCall := site.Kind == shimast.KindCallExpression || site.Kind == shimast.KindNewExpression

	return analyzer.takesNothing(base) || isCall && base.Kind == shimast.KindIdentifier &&
		analyzer.isGlobalLibrary(base) && analyzer.takesPlainly(base.Text(), site.Arguments())
}

// takesPlainly is constructsPlainly for the name of the class and the arguments.
func (analyzer *Analyzer) takesPlainly(name string, arguments []*shimast.Node) bool {
	switch {
	case slices.Contains(errorsWithCause(), name):
		if len(arguments) > singleArgument && analyzer.givesPlainCause(arguments[settings.SecondArgument]) {
			arguments = arguments[:settings.SecondArgument]
		}

		return analyzer.arePrimitive(arguments) && !slices.ContainsFunc(arguments, func(argument *shimast.Node) bool {
			return outerAssertion(argument) != nil
		})
	case slices.Contains([]string{arrayTypeName, mapTypeName, setTypeName}, name):
		return len(arguments) == settings.EmptyLength
	default:
		return false
	}
}

// takesNothing reports whether a class of the library has a constructor that reads no argument and runs
// no code of the project (https://dom.spec.whatwg.org/#dom-eventtarget-eventtarget,
// https://html.spec.whatwg.org/multipage/dom.html#html-element-constructors).
func (analyzer *Analyzer) takesNothing(class *shimast.Node) bool {
	return class.Kind == shimast.KindIdentifier && analyzer.isGlobalLibrary(class) &&
		slices.Contains([]string{"EventTarget", pageElementName}, class.Text())
}

// errorsWithCause are the classes of the errors whose constructor gets a message and its options
// (https://tc39.es/ecma262/multipage/fundamental-objects.html#sec-nativeerror).
func errorsWithCause() []string {
	return []string{
		errorTypeName, "EvalError", rangeErrorTypeName, "ReferenceError", "SyntaxError", typeErrorTypeName, "URIError",
	}
}

// givesPlainCause reports whether an argument is an object with written names and values, of which
// the constructor of an error reads the member cause without running code.
func (analyzer *Analyzer) givesPlainCause(argument *shimast.Node) bool {
	return argument.Kind == shimast.KindObjectLiteralExpression &&
		len(analyzer.accessorsNamed("cause", readAccess, nil)) == settings.EmptyLength &&
		!slices.ContainsFunc(argument.AsObjectLiteralExpression().Properties.Nodes, func(member *shimast.Node) bool {
			return member.Kind != shimast.KindShorthandPropertyAssignment &&
				(member.Kind != shimast.KindPropertyAssignment || member.Name().Kind != shimast.KindIdentifier ||
					member.Name().Text() == ancestorMember)
		})
}

// inConstruction searches the code that new runs for a class of the project.
func (found *growth) inConstruction(call *shimast.Node) {
	class := found.analyzer.endingClassNamed(skipOuter(call.Expression()))
	if class == nil {
		found.unknown = true
	} else {
		found.inClass(class, call)
	}
}

// inClass searches the code of a class, once, and of its base class. A constructor
// calls the one of the base class itself, so inCall finds it there.
func (found *growth) inClass(class, call *shimast.Node) {
	code, isKnown := constructionOf(class)
	if !isKnown {
		found.unknown = true

		return
	}

	if found.enters(class) {
		for _, name := range code.fields {
			found.inAccessors(name, writeAccess)
		}

		for _, initializer := range code.initializers {
			found.initializers = append(found.initializers, initializer)
			found.search(initializer)
		}
	}

	if code.constructor != nil {
		found.inFunction(code.constructor)
	} else {
		found.inBaseClass(class, call)
	}
}

// inBaseClass searches the code of the class that a class extends, which gets the
// arguments of a call.
func (found *growth) inBaseClass(class, call *shimast.Node) {
	base := extendedClass(class)
	if base == nil {
		return
	}

	if known := found.analyzer.endingClassNamed(base); found.analyzer.searchListReplacements().prototypes {
		found.unknown = true
	} else if known != nil {
		found.inClass(known, call)
	} else if !found.analyzer.constructsPlainly(base, call) {
		found.unknown = true
	}
}

// inConstruction searches the code that new runs for a class of the project.
func (growth *growthSearch) inConstruction(call *shimast.Node) {
	class := growth.analyzer.endingClassNamed(skipOuter(call.Expression()))
	if class == nil {
		growth.inUnknown(call)
	} else {
		growth.inClass(class, call)
	}
}

// inClass searches the code of a class and of its base class. A constructor calls the
// one of the base class itself, with the arguments that inCall finds there.
func (growth *growthSearch) inClass(class, call *shimast.Node) {
	code, isKnown := growth.inFields(class, call)
	if !isKnown {
		return
	}

	if code.constructor != nil {
		growth.inFunction(call, code.constructor)
	} else {
		growth.inBaseClass(class, call)
	}
}

// inHiddenClass is inClass for a class that other code can construct at a place, with
// arguments that the place does not show.
func (growth *growthSearch) inHiddenClass(class, site *shimast.Node) {
	if !growth.analyzer.takesOwnArguments(class) {
		growth.inUnknown(site)

		return
	}

	wasHidden := growth.isHidden
	growth.isHidden = true

	if code, isKnown := growth.inFields(class, site); isKnown && code.constructor != nil {
		growth.inHidden(code.constructor, func() {
			growth.inParameters(code.constructor)
			growth.inCode(code.constructor.Body())
		})
	} else if base := extendedClass(class); isKnown && base != nil && !growth.analyzer.takesNothing(base) {
		growth.inHiddenClass(growth.analyzer.endingClassNamed(base), site)
	}

	growth.isHidden = wasHidden
}

// takesOwnArguments reports whether the arguments of a class go to no constructor but one of
// the project: a class without a constructor hands them to its base class.
func (analyzer *Analyzer) takesOwnArguments(class *shimast.Node) bool {
	for class != nil && constructorOf(class) == nil {
		base := extendedClass(class)
		if base == nil || analyzer.takesNothing(base) {
			return true
		}

		if analyzer.searchListReplacements().prototypes {
			return false
		}

		class = analyzer.endingClassNamed(base)
	}

	return class != nil
}

// inFields searches what the fields of a class run, and gives its code when that is known.
func (growth *growthSearch) inFields(class, call *shimast.Node) (constructionCode, bool) {
	code, isKnown := constructionOf(class)
	if !isKnown {
		growth.inUnknown(call)

		return code, false
	}

	if growth.enters(class) {
		for _, name := range code.fields {
			growth.inAccessors(call, growth.analyzer.accessorsNamed(name, writeAccess, nil))
		}

		for _, initializer := range code.initializers {
			growth.inCode(initializer)
		}
	}

	return code, true
}

// inBaseClass searches the code of the class that a class extends, which gets the
// arguments of a call.
func (growth *growthSearch) inBaseClass(class, call *shimast.Node) {
	base := extendedClass(class)
	if base == nil {
		return
	}

	if known := growth.analyzer.endingClassNamed(base); growth.analyzer.searchListReplacements().prototypes {
		growth.inUnknown(call)
	} else if known != nil {
		growth.inClass(known, call)
	} else if !growth.analyzer.constructsPlainly(base, call) {
		growth.inUnknown(call)
	}
}

// extendedClass is the expression of the class that a class extends, or nil.
func extendedClass(class *shimast.Node) *shimast.Node {
	clauses := class.ClassLikeData().HeritageClauses
	if clauses == nil {
		return nil
	}

	for _, clause := range clauses.Nodes {
		if clause.AsHeritageClause().Token == shimast.KindExtendsKeyword {
			return skipOuter(clause.AsHeritageClause().Types.Nodes[settings.FirstArgument].Expression())
		}
	}

	return nil
}

// endingClassNamed is the class of the project that a name stands for, or nil, also for one
// that extends itself through others.
func (analyzer *Analyzer) endingClassNamed(name *shimast.Node) *shimast.Node {
	class := analyzer.declaredClass(name)

	seen := []*shimast.Node{}

	for current := class; current != nil; {
		if slices.Contains(seen, current) {
			return nil
		}

		seen = append(seen, current)

		base := extendedClass(current)
		if base == nil {
			break
		}

		current = analyzer.declaredClass(base)
	}

	return class
}

// declaredClass is the declaration of the class that a name stands for, or nil, also
// when code assigns another value to this name.
func (analyzer *Analyzer) declaredClass(name *shimast.Node) *shimast.Node {
	symbol := analyzer.namedVariable(memberOfModule(analyzer, name))
	if symbol == nil || symbol.ValueDeclaration() == nil ||
		symbol.ValueDeclaration().Kind != shimast.KindClassDeclaration ||
		!analyzer.isProjectFile(sourceFileOf(symbol.ValueDeclaration())) || analyzer.isAssignedAnywhere(symbol) {
		return nil
	}

	return symbol.ValueDeclaration()
}

// memberOfModule is the name behind the namespace of a module, such as Shape in shapes.Shape with
// import * as shapes, or the expression itself. Only its module gives such a name a value
// (https://tc39.es/ecma262/multipage/ordinary-and-exotic-objects-behaviours.html#sec-module-namespace-exotic-objects).
func memberOfModule(analyzer *Analyzer, expression *shimast.Node) *shimast.Node {
	exported := analyzer.behindModules(expression)
	if len(exported.between) > settings.EmptyLength {
		return skipOuter(expression)
	}

	return exported.name
}

// exportedMember is the name of what a module exports, or an expression that names none, and the names
// of the modules with export * as that stand between the import and it.
type exportedMember struct {
	name    *shimast.Node
	between []string
}

// behindModules is memberOfModule also where modules with export * as stand between, such as round in
// shapes.round.Shape, with the names of those. Another file can write them where a module is an object
// as CommonJS, which the caller has to ask.
func (analyzer *Analyzer) behindModules(expression *shimast.Node) exportedMember {
	expression = skipOuter(expression)
	if expression.Kind != shimast.KindPropertyAccessExpression {
		return exportedMember{name: expression, between: nil}
	}

	var between []string

	object := skipOuter(expression.Expression())
	for object.Kind == shimast.KindPropertyAccessExpression &&
		analyzer.isDeclaredAs(object.Name(), shimast.KindNamespaceExport) {
		between = append(between, object.Name().Text())
		object = skipOuter(object.Expression())
	}

	slices.Reverse(between)

	if object.Kind != shimast.KindIdentifier || !analyzer.isDeclaredAs(object, shimast.KindNamespaceImport) ||
		analyzer.isGivenModule(analyzer.checker.GetSymbolAtLocation(object), between) {
		return exportedMember{name: expression, between: nil}
	}

	return exportedMember{name: expression.Name(), between: between}
}

// isDeclaredAs reports whether a declaration of a kind gives a name its meaning.
func (analyzer *Analyzer) isDeclaredAs(name *shimast.Node, kind shimast.Kind) bool {
	symbol := analyzer.checker.GetSymbolAtLocation(name)

	return symbol != nil && slices.ContainsFunc(symbol.Declarations(), func(declaration *shimast.Node) bool {
		return declaration.Kind == kind
	})
}

// moduleBehind is a module that a file reaches through an import, and the names of the modules with
// export * as on the way, one behind the other.
type moduleBehind struct {
	imported *shimast.Symbol
	between  string
}

// isGivenModule reports whether a file does more with the namespace of a module, or with one on the way
// to it, than to read its members. Every name behind the namespace asks it, so the answer is kept.
func (analyzer *Analyzer) isGivenModule(imported *shimast.Symbol, between []string) bool {
	asked := moduleBehind{imported: imported, between: strings.Join(between, settings.Space)}

	isGiven, isKnown := analyzer.givenModules[asked]
	if !isKnown {
		isGiven = slices.ContainsFunc(analyzer.usesOfImport(imported), func(use *shimast.Node) bool {
			return givesModuleAway(use, between)
		})
		analyzer.givenModules[asked] = isGiven
	}

	return isGiven
}

// usesOfImport are the places of the file that name an import, without its declaration.
func (analyzer *Analyzer) usesOfImport(imported *shimast.Symbol) []*shimast.Node {
	var uses []*shimast.Node

	for _, declaration := range imported.Declarations() {
		for _, place := range analyzer.placesNamed(imported.Name()) {
			if sourceFileOf(place) == sourceFileOf(declaration) && place.Parent != declaration &&
				analyzer.checker.GetSymbolAtLocation(place) == imported {
				uses = append(uses, place)
			}
		}
	}

	return uses
}

// givesModuleAway reports whether a use of the namespace of a module does more than to read one
// of its members, or one of the module that the names between lead to. As CommonJS, the namespace is an
// object that other code can change.
func givesModuleAway(use *shimast.Node, between []string) bool {
	if use.Parent.Kind == shimast.KindQualifiedName {
		return false
	}

	access := withOuter(use).Parent
	if !isMemberAccess(access) || access.Expression() != withOuter(use) || isWriteTarget(access) {
		return true
	}

	if len(between) == settings.EmptyLength {
		return false
	}

	// A name in brackets can be the one of the next module.
	if access.Kind != shimast.KindPropertyAccessExpression {
		return true
	}

	return access.Name().Text() == between[settings.FirstElement] &&
		givesModuleAway(access, between[singleElement:])
}
