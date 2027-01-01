package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// A method can run before the constructor has set every field, and then it reads undefined from a field
// that its type declares as present. TypeScript does not follow the calls of a constructor
// (https://github.com/microsoft/TypeScript/issues/30462). So a field of this counts as set only when no
// code that stands in front of its value can reach the new object: the rule of a safe initialization
// (https://docs.scala-lang.org/scala3/reference/other-new-features/safe-initialization.html).

// isSetForMethods reports whether every method that reads a field of this finds its value.
func (analyzer *Analyzer) isSetForMethods(this *shimast.Node, field *shimast.Symbol) bool {
	if all(field.Declarations(), func(declaration *shimast.Node) bool { return isAccessorKind(declaration.Kind) }) {
		return true
	}

	declaration := field.Declarations()[settings.FirstElement]
	owner := declarationAround(declaration)

	switch {
	case len(field.Declarations()) != singleDeclaration:
		return false
	case !isClass(owner):
		// An object literal has all of its members before one of them can run. What only an
		// interface declares, no class sets, but the library sets its own.
		return classOfThis(this) == nil || isPlatformSymbol(field)
	case isStatic(declaration):
		return !analyzer.isDeclaredBelow(declaration) && isSetBeforeStaticCode(declaration)
	default:
		return !analyzer.isDeclaredBelow(declaration) && analyzer.isSetInPeace(declaration, owner)
	}
}

// isDeclaredBelow reports whether a class of the project declares a field of a class that it extends
// again: between super(...) and its own value the new field is undefined
// (https://tc39.es/ecma262/#sec-initializeinstanceelements).
func (analyzer *Analyzer) isDeclaredBelow(field *shimast.Node) bool {
	if field.Name().Kind == shimast.KindPrivateIdentifier {
		return false
	}

	return slices.ContainsFunc(analyzer.memberIndex().subclasses[declarationAround(field)],
		func(class *shimast.Node) bool {
			code, isKnown := constructionOf(class)

			return !isKnown || slices.Contains(code.fields, nameText(field.Name())) ||
				slices.ContainsFunc(class.Members(), func(member *shimast.Node) bool {
					return isStatic(member) && member.Name() != nil && nameText(member.Name()) == nameText(field.Name())
				})
		})
}

// isSetBeforeStaticCode reports whether a static field gets its value before any code runs that the
// class has for its static members.
func isSetBeforeStaticCode(field *shimast.Node) bool {
	members := field.Parent.Members()

	return field.Initializer() != nil && !holdsDecorator(field.Parent) &&
		all(members[:slices.Index(members, field)+singleMember], func(member *shimast.Node) bool {
			return member.Kind != shimast.KindClassStaticBlockDeclaration &&
				(!isStatic(member) || member.Initializer() == nil || runsNoCode(member.Initializer()))
		})
}

// isSetInPeace reports whether nothing can reach a new object before a field of it has its value.
func (analyzer *Analyzer) isSetInPeace(field, class *shimast.Node) bool {
	const withoutValue = shimast.ModifierFlagsAbstract | shimast.ModifierFlagsAmbient

	if field.ModifierFlags()&withoutValue != noFlags || constructorReturns(class) {
		return false
	}

	var before []*shimast.Node

	if constructor := constructorOf(class); constructor != nil {
		before = slices.Concat(constructor.Parameters(), statementsUntilSet(field, constructor))
	}

	return analyzer.isPeaceful(class, before) && analyzer.hasPeacefulBase(class, []*shimast.Node{class})
}

// statementsUntilSet are the statements of the constructor that run before a field has its value, with
// the one that sets it. A field with a value of its own, also a parameter, has it when super(...) has
// run. Where no statement sets a field for certain, as in two branches, it has its value at the end:
// TypeScript reports every other one (https://www.typescriptlang.org/tsconfig/#strictPropertyInitialization).
func statementsUntilSet(field, constructor *shimast.Node) []*shimast.Node {
	statements := constructor.Body().Statements()
	hasValue := field.Kind == shimast.KindParameter || field.Initializer() != nil

	if hasValue && extendedBy(constructor.Parent) == nil {
		return nil
	}

	setting := slices.IndexFunc(statements, func(statement *shimast.Node) bool {
		if hasValue {
			return statement.Kind == shimast.KindExpressionStatement && callsBaseClass(statement.Expression())
		}

		return setsFieldOfThis(statement, nameText(field.Name()))
	})
	if setting < settings.FirstElement {
		return statements
	}

	return statements[:setting+singleMember]
}

// setsFieldOfThis reports whether a statement is this.name = value.
func setsFieldOfThis(statement *shimast.Node, name string) bool {
	if statement.Kind != shimast.KindExpressionStatement || !isPlainAssignment(statement.Expression()) {
		return false
	}

	target := statement.Expression().AsBinaryExpression().Left

	return target.Kind == shimast.KindPropertyAccessExpression &&
		target.Expression().Kind == shimast.KindThisKeyword && nameText(target.Name()) == name
}

// hasPeacefulBase reports whether the constructors of all classes above one give the new object to no
// code: a method that they call can be one of the class below. The classes below are those that the
// search comes from, because a class can extend itself in a program with errors.
func (analyzer *Analyzer) hasPeacefulBase(class *shimast.Node, below []*shimast.Node) bool {
	base := extendedBy(class)
	if base == nil {
		return true
	}

	// The constructor of an error calls no method of the new object
	// (https://tc39.es/ecma262/multipage/fundamental-objects.html#sec-error-message).
	if base.Kind == shimast.KindIdentifier && analyzer.isGlobalLibrary(base) {
		return slices.Contains(errorsWithCause(), base.Text()) && !analyzer.isRebased(class)
	}

	extended := analyzer.projectClass(base)

	return extended != nil && !slices.Contains(below, extended) && !analyzer.isRebased(class) &&
		!constructorReturns(extended) && analyzer.isPeaceful(extended, codeOfConstructor(extended)) &&
		analyzer.hasPeacefulBase(extended, append(below, extended))
}

// codeOfConstructor are the parameters and the statements of the constructor of a class, if it has one.
func codeOfConstructor(class *shimast.Node) []*shimast.Node {
	constructor := constructorOf(class)
	if constructor == nil {
		return nil
	}

	return slices.Concat(constructor.Parameters(), constructor.Body().Statements())
}

// peace is what the code in front of the value of a field does with the new object.
type peace struct {
	analyzer *Analyzer
	// stores says that a function that names this stands in a field, and reads that a field was read: both
	// together can run the function.
	stores bool
	reads  bool
	// isBroken says that the object can be reached in another way.
	isBroken bool
}

// isPeaceful reports whether the initial values of a class and a part of its constructor give the new
// object to no code. A class with a decorator can run any code.
func (analyzer *Analyzer) isPeaceful(class *shimast.Node, code []*shimast.Node) bool {
	construction, isKnown := constructionOf(class)
	if !isKnown {
		return false
	}

	search := peace{analyzer: analyzer, stores: false, reads: false, isBroken: false}

	for _, initializer := range construction.initializers {
		search.inStored(initializer)
	}

	for _, part := range code {
		search.in(part)
	}

	return !search.isBroken && (!search.stores || !search.reads)
}

// in searches code for what it does with the new object.
func (search *peace) in(node *shimast.Node) {
	switch {
	case hasOwnThis(node):
	case node.Kind == shimast.KindArrowFunction:
		// It can run at once, and then it reads the fields before they are set.
		search.isBroken = search.isBroken || namesNewObject(node)
	case isPlainAssignment(node) && search.namesField(node.AsBinaryExpression().Left):
		search.inStored(node.AsBinaryExpression().Right)
	case search.namesField(node):
		search.reads = true
	default:
		search.isBroken = search.isBroken || givesObjectAway(node)

		node.ForEachChild(func(part *shimast.Node) bool {
			search.in(part)

			return false
		})
	}
}

// givesObjectAway reports whether a node is this, of which every use but a field can give the object
// away, or super in super.name, which runs a method with it.
func givesObjectAway(node *shimast.Node) bool {
	return node.Kind == shimast.KindThisKeyword ||
		node.Kind == shimast.KindSuperKeyword && !callsBaseClass(node.Parent)
}

// inStored searches a value that a field gets. A function there runs only when somebody reads the field.
func (search *peace) inStored(value *shimast.Node) {
	if inner := skipOuter(value); inner.Kind == shimast.KindArrowFunction {
		search.stores = search.stores || namesNewObject(inner)

		return
	}

	search.in(value)
}

// namesNewObject reports whether an arrow function names this, or a member of it through super.
func namesNewObject(function *shimast.Node) bool {
	return hasPart(function, func(part *shimast.Node) bool {
		return part.Kind == shimast.KindThisKeyword || part.Kind == shimast.KindSuperKeyword
	})
}

// hasOwnThis reports whether this is another object in a function.
func hasOwnThis(node *shimast.Node) bool {
	return node.Kind == shimast.KindFunctionExpression || node.Kind == shimast.KindFunctionDeclaration
}

// namesField reports whether an expression is this.name with a field that runs no code.
func (search *peace) namesField(node *shimast.Node) bool {
	if node.Kind != shimast.KindPropertyAccessExpression || node.Expression().Kind != shimast.KindThisKeyword {
		return false
	}

	symbol := search.analyzer.valueSymbol(node.Name())

	return symbol != nil && all(symbol.Declarations(), func(declaration *shimast.Node) bool {
		return declaration.Kind == shimast.KindPropertyDeclaration || isParameterProperty(declaration)
	})
}
