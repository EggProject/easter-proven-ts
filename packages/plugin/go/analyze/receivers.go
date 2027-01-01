package analyze

import (
	"cmp"
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// The declaration of a field or a method of a generic type names type
// parameters, and the declaration of a field of a mapped type is that of the type
// it is made from. What the field is, is known only from the type of the object
// that the field is written to or the method is called on: value of a
// Box<PositiveNumber> is a PositiveNumber.

// fieldType is the type of the field that an access names, or nil when it
// depends on the type of an object that the plugin does not follow. A read runs the
// get of a field.
func (prover *prover) fieldType(name *shimast.Node) *shape {
	symbol := prover.symbolOf(name)
	if !isMemberAccess(name.Parent) {
		return prover.writtenType(name, symbol)
	}

	object := name.Parent.Expression()
	if !prover.hasSeveralTypes(object, symbol) {
		if declared := prover.writtenType(name, symbol); declared != nil {
			return cmp.Or(prover.fieldOfWhole(object, name.Text()), declared)
		}
	}

	if declared := prover.memberOf(prover.objectType(object), name.Text()); declared != nil {
		return declared
	}

	return prover.spreadFieldType(object, name.Text())
}

// askedOfField are the types that a value stored in a field has to be of, for a name or a key
// that can stand for the field. The symbol is that of the type to which TypeScript has
// narrowed the object, so its declarations are asked first. The object can be any one of a
// union, so the types of all its members are asked one by one: as one intersection,
// PositiveNumber and null would be never, which asks for nothing. An object that the plugin
// does not follow leaves the type open.
func (prover *prover) askedOfField(name *shimast.Node, symbol *shimast.Symbol, text string) []*shape {
	if !isMemberAccess(name.Parent) {
		return prover.askedByDeclarations(name, symbol)
	}

	object := name.Parent.Expression()
	if !prover.hasSeveralTypes(object, symbol) {
		if asked := prover.askedByDeclarations(name, symbol); asked != nil {
			return prover.withAskedByType(asked, object, symbol, text)
		}
	}

	if asked := prover.memberTypes(prover.objectType(object), text); asked != nil {
		return prover.withAskedBySets(asked, name, symbol)
	}

	if copied := prover.spreadFieldType(object, text); copied != nil {
		return []*shape{copied}
	}

	return []*shape{prover.openField(name)}
}

// isWrittenByClass reports whether a write into a field runs the set of a class, which can take
// another type than the get gives and proves itself what it does with the value.
func (prover *prover) isWrittenByClass(object *shimast.Node, symbol *shimast.Symbol, text string) bool {
	declared := prover.objectType(object)
	if declared == nil || len(typedSets(symbol)) == settings.EmptyLength {
		return false
	}

	written, found := declared.field(text)

	return found && written.computed
}

// withAskedByType adds what the get of a field and the whole type of an object ask of a value
// stored in it, which the declaration of the field does not show.
func (prover *prover) withAskedByType(
	asked []*shape, object *shimast.Node, symbol *shimast.Symbol, text string,
) []*shape {
	asked = append(asked, prover.readAfterSet(object, symbol, text)...)
	if prover.isWrittenByClass(object, symbol, text) {
		return asked
	}

	if held := prover.fieldOfWhole(object, text); held != nil {
		return prover.analyzer.appendAlike(asked, held)
	}

	return asked
}

// fieldOfWhole is the type with a condition that a field has in an interface, or in an
// intersection, which has no declaration of its own. It is nil for another object and for a
// field without a condition. Of two extended interfaces, TypeScript names only the field of the
// first one.
func (prover *prover) fieldOfWhole(object *shimast.Node, text string) *shape {
	declared := prover.objectType(object)
	if declared == nil || declared.kind != shapeObject ||
		declared.declaration != nil && declared.declaration.Kind != shimast.KindInterfaceDeclaration {
		return nil
	}

	if held, found := prover.analyzer.valueUnder(declared, text); found && prover.analyzer.hasConditions(held) {
		return held
	}

	return nil
}

// withAskedBySets adds the types that the sets of a field ask for, when the object can be one of
// several types: a set can take another type than its get gives.
func (prover *prover) withAskedBySets(asked []*shape, name *shimast.Node, symbol *shimast.Symbol) []*shape {
	for _, declaration := range typedSets(symbol) {
		if !prover.dependsOnObject(name, declaration) {
			asked = prover.analyzer.appendAlike(asked, prover.analyzer.shapeOf(writtenAnnotation(declaration)))
		} else if !slices.ContainsFunc(asked, isUnsupported) {
			// One type that cannot be checked reports the write already.
			asked = append(asked, prover.openField(name))
		}
	}

	return asked
}

// typedSets are the sets of a field that state the type they take.
func typedSets(symbol *shimast.Symbol) []*shimast.Node {
	if symbol == nil {
		return nil
	}

	return slices.DeleteFunc(slices.Clone(symbol.Declarations()), func(declaration *shimast.Node) bool {
		return declaration.Kind != shimast.KindSetAccessor || writtenAnnotation(declaration) == nil
	})
}

func isUnsupported(one *shape) bool { return one.kind == shapeUnsupported }

// readAfterSet are the types that the get of a field gives when an object type declares both a
// get and a set. The object can be a plain one, { price: 1 }, which gives back what was stored
// in it, so a value stored has to be of these types too. A class has code between the two.
func (prover *prover) readAfterSet(object *shimast.Node, symbol *shimast.Symbol, text string) []*shape {
	if symbol == nil || !slices.ContainsFunc(symbol.Declarations(), func(declaration *shimast.Node) bool {
		return declaration.Kind == shimast.KindSetAccessor && !isClassLike(declaration.Parent)
	}) {
		return nil
	}

	return prover.memberTypes(prover.objectType(object), text)
}

// askedByDeclarations are the types that the declarations of a field ask of a value stored in
// it, or nil when they are not those of the object. A value stored runs the set of the field,
// which can have another type than its get (TypeScript 5.1).
func (prover *prover) askedByDeclarations(name *shimast.Node, symbol *shimast.Symbol) []*shape {
	declarations, known := prover.declarationsOf(name, symbol, shimast.KindSetAccessor)
	if !known {
		return nil
	}

	if len(declarations) == settings.EmptyLength && symbol != nil {
		return prover.askedWithoutDeclaration(name, symbol)
	}

	var asked []*shape

	for _, declaration := range declarations {
		declared := prover.analyzer.shapeOf(writtenAnnotation(declaration))
		if declaration.QuestionToken() != nil {
			declared = prover.analyzer.unionOf([]*shape{declared, literalShape(undefinedText)})
		}

		asked = prover.analyzer.appendAlike(asked, declared)
	}

	return askedOrAnything(asked)
}

// askedWithoutDeclaration is askedByDeclarations for a field without a written type.
func (prover *prover) askedWithoutDeclaration(name *shimast.Node, symbol *shimast.Symbol) []*shape {
	if given := prover.givenToField(symbol); given != nil {
		return []*shape{given}
	}

	// Of { price: 1 } the declaration says nothing, but the variable can hold an Item.
	if isMemberAccess(name.Parent) &&
		prover.memberTypes(prover.objectType(name.Parent.Expression()), symbol.Name()) != nil {
		return nil
	}

	return askedOrAnything(nil)
}

// hasSeveralTypes reports whether a spread can have copied a field into an object, or the
// object is one of several, or of another type than TypeScript shows. TypeScript names only one
// declaration for the field then, also when there are several.
func (prover *prover) hasSeveralTypes(object *shimast.Node, symbol *shimast.Symbol) bool {
	if symbol == nil || len(typedDeclarations(symbol, shimast.KindGetAccessor)) == settings.EmptyLength {
		return false
	}

	made := prover.objectType(object)

	return made != nil && (made.inferred || made.kind == shapeUnion || prover.getsOtherValues(object) ||
		prover.showsAnotherType(object, made))
}

// getsOtherValues reports whether an object is a variable that is assigned to and has no
// annotation, or comes out of one: TypeScript shows it as the type of its first value.
func (prover *prover) getsOtherValues(object *shimast.Node) bool {
	source := skipOuter(object)
	if isMemberAccess(source) {
		return prover.getsOtherValues(source.Expression())
	}

	if source.Kind != shimast.KindIdentifier {
		return false
	}

	symbol := prover.symbolOf(source)

	return symbol != nil && slices.ContainsFunc(symbol.Declarations(), func(declaration *shimast.Node) bool {
		if isAssignable(declaration) {
			return declaration.Type() == nil
		}

		given := sourceOfConstant(declaration)

		return given != nil && given.End() < source.Pos() && prover.getsOtherValues(given)
	})
}

// sourceOfConstant is what a constant without an annotation is made of or walks over, or nil.
func sourceOfConstant(declaration *shimast.Node) *shimast.Node {
	if declaration.Kind != shimast.KindVariableDeclaration || declaration.Type() != nil {
		return nil
	}

	if around := declaration.Parent.Parent; around.Kind == shimast.KindForOfStatement {
		return around.Expression()
	}

	return declaration.Initializer()
}

// showsAnotherType reports whether TypeScript shows an object as another type than the one
// whose fields the plugin knows: the wider one of a variable that got a value of both.
func (prover *prover) showsAnotherType(object *shimast.Node, made *shape) bool {
	return made.kind == shapeObject && !made.open &&
		!prover.analyzer.agreesWithOne(made, typeParts(prover.analyzer.checker.GetTypeAtLocation(object)))
}

// isLiteralKey reports whether the key of an element access is written out.
func isLiteralKey(key *shimast.Node) bool {
	return key.Kind == shimast.KindStringLiteral || key.Kind == shimast.KindNumericLiteral ||
		key.Kind == shimast.KindNoSubstitutionTemplateLiteral
}

// writtenType is the type that the declarations of a field say, or nil when that
// is not the type it has in the object.
func (prover *prover) writtenType(name *shimast.Node, symbol *shimast.Symbol) *shape {
	typed, known := prover.declarationsOf(name, symbol, shimast.KindGetAccessor)
	if !known {
		return nil
	}

	// A field of an intersection has the types of all its declarations.
	var declared []*shape
	for _, declaration := range typed {
		declared = prover.analyzer.appendAlike(declared, prover.analyzer.shapeOf(writtenAnnotation(declaration)))
	}

	if len(declared) == settings.EmptyLength {
		return anythingShape()
	}

	return prover.analyzer.intersectionOf(declared)
}

// declarationsOf are the declarations that say the type of a field in the object it is read
// from or written to, or false when they do not.
func (prover *prover) declarationsOf(
	name *shimast.Node, symbol *shimast.Symbol, accessor shimast.Kind,
) ([]*shimast.Node, bool) {
	if symbol == nil {
		// TypeScript shows Map<string, Item> | Map<any, any> as Map<any, any>.
		return nil, !isMemberAccess(name.Parent) ||
			prover.memberOf(prover.objectType(name.Parent.Expression()), name.Text()) == nil
	}

	if prover.isMappedField(name, symbol) {
		return nil, false
	}

	typed := typedDeclarations(symbol, accessor)

	return typed, !slices.ContainsFunc(typed, func(declaration *shimast.Node) bool {
		return prover.dependsOnObject(name, declaration)
	})
}

// typedDeclarations are the declarations that say the type of a field. Of a get
// and a set, only the asked accessor counts when the field has it.
func typedDeclarations(symbol *shimast.Symbol, accessor shimast.Kind) []*shimast.Node {
	hasAccessor := slices.ContainsFunc(symbol.Declarations(), func(declaration *shimast.Node) bool {
		return declaration.Kind == accessor
	})

	return slices.DeleteFunc(slices.Clone(symbol.Declarations()), func(declaration *shimast.Node) bool {
		return !declaresField(declaration) || writtenAnnotation(declaration) == nil ||
			hasAccessor && declaration.Kind != accessor && isAccessorKind(declaration.Kind)
	})
}

// writtenAnnotation is the type in the declaration of a field, or nil.
func writtenAnnotation(declaration *shimast.Node) *shimast.Node {
	if declaration.Kind == shimast.KindSetAccessor && len(declaration.Parameters()) > settings.EmptyLength {
		return declaration.Parameters()[settings.FirstElement].Type()
	}

	return declaration.Type()
}

// isMappedField reports whether a member that is accessed is one of a mapped
// type, such as a Record: the compiler makes a symbol for it that belongs to no
// declaration. A field that several types of a union have is made the same way, but
// it can belong to the declaration that only one of them has.
func (prover *prover) isMappedField(name *shimast.Node, symbol *shimast.Symbol) bool {
	return isMemberAccess(name.Parent) && (isMadeForType(symbol) ||
		prover.isMappedIn(prover.analyzer.checker.GetTypeAtLocation(name.Parent.Expression()), symbol.Name()))
}

// isMappedIn reports whether a type of a union or an intersection has a field that
// belongs to no declaration.
func (prover *prover) isMappedIn(object *shimchecker.Type, name string) bool {
	return object.Flags()&shimchecker.TypeFlagsUnionOrIntersection != noFlags &&
		slices.ContainsFunc(object.Types(), func(member *shimchecker.Type) bool {
			return slices.ContainsFunc(
				shimchecker.Checker_getPropertiesOfType(prover.analyzer.checker, member),
				func(property *shimast.Symbol) bool { return property.Name() == name && isMadeForType(property) },
			) || prover.isMappedIn(member, name)
		})
}

// isMadeForType reports whether the compiler has made a symbol for a field that
// belongs to no declaration. The one it makes for globalThis.Date, which several files
// of the library declare, is no property.
func isMadeForType(symbol *shimast.Symbol) bool {
	return symbol.Flags()&shimast.SymbolFlagsTransient != noFlags &&
		symbol.Flags()&shimast.SymbolFlagsProperty != noFlags && shimast.SymbolParentOf(symbol) == nil
}

// dependsOnObject reports whether the type of a member is known only from the
// type of the object it belongs to. Inside of its own class, a type parameter
// stands for itself. What a package declares is not resolved at all.
func (prover *prover) dependsOnObject(name, declaration *shimast.Node) bool {
	return isMemberAccess(name.Parent) &&
		prover.analyzer.projectFiles.has(sourceFileOf(declaration)) &&
		(prover.analyzer.isOpen(writtenAnnotation(declaration)) ||
			prover.analyzer.thisIn(writtenAnnotation(declaration)) != nil) &&
		classOfThis(skipOuter(name.Parent.Expression())) != declarationAround(declaration)
}

// classOfThis is the class whose object a this is, or nil: a function that states the type of
// its this can be called on another object.
func classOfThis(expression *shimast.Node) *shimast.Node {
	if expression.Kind != shimast.KindThisKeyword {
		return nil
	}

	owner := thisOwner(expression)
	if owner == nil || !isClassLike(owner.Parent) ||
		owner.ModifierFlags()&shimast.ModifierFlagsStatic != noFlags || statedThis(owner) != nil {
		return nil
	}

	return owner.Parent
}

// statedThis is the parameter that states the type of this in a function, or nil.
func statedThis(owner *shimast.Node) *shimast.Node {
	if owner == nil || !shimast.IsFunctionLike(owner) {
		return nil
	}

	return thisParameterOf(owner)
}

// declarationAround is the class or the interface that a member, or a parameter that
// makes one, stands in.
func declarationAround(declaration *shimast.Node) *shimast.Node {
	if declaration.Kind == shimast.KindParameter {
		return declaration.Parent.Parent
	}

	return declaration.Parent
}

// calleeType is the type of what is called: a method of an object, or a function
// that a name or an expression gives.
func (prover *prover) calleeType(callee *shimast.Node) *shape {
	switch {
	case callee.Kind == shimast.KindPropertyAccessExpression:
		return prover.calledMember(callee.Expression(), callee.Name().Text())
	case callee.Kind == shimast.KindElementAccessExpression &&
		isLiteralKey(callee.AsElementAccessExpression().ArgumentExpression):
		return prover.calledMember(callee.Expression(), callee.AsElementAccessExpression().ArgumentExpression.Text())
	default:
		return prover.objectType(callee)
	}
}

// calledMember is the type of a method: an argument has to be of the parameter types of
// all that it can be.
func (prover *prover) calledMember(object *shimast.Node, name string) *shape {
	structure := prover.analyzer.structureOf(prover.objectType(object))

	return prover.joinedMember(structure, name, prover.analyzer.intersectionOf)
}

// methodScopes are what the type parameters around a callee stand for at a call
// of it, one for each type that the callee can have. There is none when the type
// of the callee, or of the object it is a method of, does not tell.
func (prover *prover) methodScopes(call, callee *shimast.Node) []*typeScope {
	method := prover.calleeType(calleeOf(call))
	if method == nil {
		return nil
	}

	var scopes []*typeScope

	for _, function := range prover.analyzer.calledFunctions(method) {
		if function.signature == callee {
			scopes = append(scopes, function.scope)
		}
	}

	return scopes
}

// functionsIn are the functions that a value of a type can be: those of a union
// or an intersection, and the overloads of a function.
func functionsIn(current *shape) []*shape {
	var functions []*shape

	switch current.kind {
	case shapeFunction:
		// A function with overloads has no signature of its own.
		if current.signature != nil {
			functions = append(functions, current)
		}
	case shapeUnion, shapeIntersection:
	default:
		return nil
	}

	for _, member := range current.members {
		functions = append(functions, functionsIn(member)...)
	}

	return functions
}

// memberOf is the type of a field of an object type that is read, or nil.
func (prover *prover) memberOf(container *shape, name string) *shape {
	return prover.joinedMember(container, name, prover.analyzer.unionOf)
}

// joinedMember is the type of a field of an object type, or nil. A field that each
// member of a union has is of one of their types when it is read, and what is given to a
// method has to be of all of them.
func (prover *prover) joinedMember(container *shape, name string, join func(types []*shape) *shape) *shape {
	declared := prover.memberTypes(container, name)
	if declared == nil {
		return nil
	}

	return join(declared)
}

// memberTypes are the types of a field in every object type that an object can be of, or nil
// when one of them does not tell.
func (prover *prover) memberTypes(container *shape, name string) []*shape {
	if container == nil {
		return nil
	}

	var declared []*shape

	for _, member := range distributed(container) {
		if isNullish(member) {
			continue
		}

		found := prover.analyzer.fieldOf(member, name)
		if found == nil {
			return nil
		}

		declared = prover.analyzer.appendAlike(declared, found)
	}

	return declared
}

// fieldOf is the type of a field of one object type, or nil. No field of a type without a
// condition has one.
func (analyzer *Analyzer) fieldOf(member *shape, name string) *shape {
	if found, known := analyzer.valueUnder(member, name); known {
		return found
	}

	if analyzer.isContractFree(member, map[*shape]bool{}) {
		return freeShape()
	}

	return nil
}

// isObjectWithoutContract reports whether an access is to an object whose type
// is known and has no condition: then no field or method of it has one either.
func (prover *prover) isObjectWithoutContract(access *shimast.Node) bool {
	if !isMemberAccess(access) {
		return false
	}

	declared := prover.objectType(access.Expression())

	return declared != nil && declared.kind != shapeNever &&
		prover.analyzer.isContractFree(declared, map[*shape]bool{})
}

// objectType is the declared type of an expression whose fields are accessed,
// or nil when the plugin does not follow where the object comes from. While it is
// worked out it is nil too, so that a const that is made of itself ends.
func (prover *prover) objectType(expression *shimast.Node) *shape {
	if known, found := prover.objectTypes[expression]; found {
		return known
	}

	prover.objectTypes[expression] = nil
	depth := len(prover.resolving)
	prover.resolving = append(prover.resolving, expression)

	resolved := prover.narrowed(prover.typeOfObject(expression), expression)

	prover.resolving = prover.resolving[:depth]
	if resolved == nil && prover.variables.waits {
		delete(prover.objectTypes, expression)
	} else {
		prover.objectTypes[expression] = resolved
	}

	return resolved
}

// narrowed is a union without the members that TypeScript has excluded where an
// expression stands: undefined and null that it does not have there, and the types that
// its declaration lists and it does not have there. A type that the declaration does not
// list stays: TypeScript leaves B out of A | B when every B is an A, and the value is still
// one. Those that differ only in a condition stay together.
func (prover *prover) narrowed(declared *shape, expression *shimast.Node) *shape {
	if declared == nil || declared.kind != shapeUnion {
		return declared
	}

	types := typeParts(prover.analyzer.checker.GetTypeAtLocation(expression))
	listed := prover.analyzer.listedTypes(expression)

	kept := slices.DeleteFunc(flattened(declared), func(member *shape) bool {
		return !prover.analyzer.agreesWithOne(member, types) &&
			(isNullish(member) || prover.analyzer.agreesWithOne(member, listed))
	})
	if len(kept) == settings.EmptyLength {
		return declared
	}

	return prover.analyzer.unionOf(kept)
}

// agreesWithOne reports whether a type is one of the types of the checker.
func (analyzer *Analyzer) agreesWithOne(member *shape, types []*shimchecker.Type) bool {
	return slices.ContainsFunc(types, func(one *shimchecker.Type) bool {
		return analyzer.partsAgree([]*shape{member}, []*shimchecker.Type{one})
	})
}

// listedTypes are the types that the declaration of a variable or of a field lists, before
// anything is excluded, or nil for another expression.
func (analyzer *Analyzer) listedTypes(expression *shimast.Node) []*shimchecker.Type {
	name := skipOuter(expression)

	switch name.Kind {
	case shimast.KindPropertyAccessExpression:
		name = name.Name()
	case shimast.KindElementAccessExpression:
		return analyzer.listedUnderKey(name.AsElementAccessExpression())
	default:
	}

	symbol := analyzer.checker.GetSymbolAtLocation(name)
	if symbol == nil {
		return nil
	}

	return typeParts(shimchecker.Checker_getTypeOfSymbol(analyzer.checker, symbol))
}

// listedUnderKey are the types that the type of an object lists for the value under a key.
func (analyzer *Analyzer) listedUnderKey(access *shimast.ElementAccessExpression) []*shimchecker.Type {
	container := analyzer.checker.GetTypeAtLocation(access.Expression)

	if name, known := analyzer.singleNameOfKey(access.ArgumentExpression); known {
		if property := analyzer.checker.GetPropertyOfType(container, name); property != nil {
			return typeParts(shimchecker.Checker_getTypeOfSymbol(analyzer.checker, property))
		}
	}

	var listed []*shimchecker.Type
	for _, index := range shimchecker.Checker_getIndexInfosOfType(analyzer.checker, container) {
		listed = append(listed, typeParts(index.ValueType())...)
	}

	return listed
}

func (prover *prover) typeOfObject(expression *shimast.Node) *shape {
	if assertion := outerAssertion(expression); assertion != nil {
		return prover.analyzer.shapeOf(assertedType(assertion))
	}

	expression = skipOuter(expression)

	switch expression.Kind {
	case shimast.KindNewExpression:
		if made := prover.collectionType(expression); made != nil {
			return made
		}

		return prover.instanceType(expression)
	case shimast.KindCallExpression:
		return prover.returnedType(expression)
	case shimast.KindTaggedTemplateExpression:
		return prover.taggedType(expression)
	case shimast.KindThisKeyword:
		return prover.typeOfThis(expression)
	case shimast.KindSuperKeyword:
		return prover.extendedType(expression)
	case shimast.KindAwaitExpression:
		return prover.awaitedType(skipOuter(expression.Expression()))
	default:
		return prover.readType(expression)
	}
}

// typeOfThis is the type of this in a function that states it, in a class, or in a method of
// an object literal. What is asked of a literal by the place it stands in is not looked at.
func (prover *prover) typeOfThis(expression *shimast.Node) *shape {
	owner := thisOwner(expression)
	if stated := statedThis(owner); stated != nil {
		return prover.analyzer.shapeOf(stated.Type())
	}

	if owner == nil || owner.Parent.Kind != shimast.KindObjectLiteralExpression {
		return prover.ownType(classOfThis(expression))
	}

	if prover.analyzer.checker.GetContextualType(owner.Parent, noFlags) != nil {
		return nil
	}

	return prover.objectType(owner.Parent)
}

// taggedType is the declared type of what the function before a template returns. What the
// template says of its type parameters is not followed.
func (prover *prover) taggedType(template *shimast.Node) *shape {
	returned := prover.returnAnnotation(template)
	if returned == nil || prover.analyzer.isOpen(returned) || prover.analyzer.thisIn(returned) != nil {
		return nil
	}

	return prover.analyzer.shapeOf(returned)
}

// ownType is the type of the objects of a class inside of it.
func (prover *prover) ownType(class *shimast.Node) *shape {
	if class == nil || class.Symbol() == nil {
		return nil
	}

	return prover.analyzer.whole(func() *shape { return prover.analyzer.shapeOfClass(class) })
}

// extendedType is the type that the class around super extends.
func (prover *prover) extendedType(expression *shimast.Node) *shape {
	extended := extendedNode(expression)
	if extended == nil {
		return nil
	}

	return prover.analyzer.shapeOf(extended)
}

// extendedNode is the type in the extends clause of the class around super.
func extendedNode(expression *shimast.Node) *shimast.Node {
	for outer := expression.Parent; outer != nil; outer = outer.Parent {
		if !isClassLike(outer) {
			continue
		}

		return extendedOf(outer)
	}

	return nil
}

// extendedOf is the type in the extends clause of a class, or nil.
func extendedOf(class *shimast.Node) *shimast.Node {
	if extended := heritageOf(class); len(extended) > settings.EmptyLength {
		return extended[settings.FirstElement]
	}

	return nil
}

// readType is the type of an object that is read from where it stands already.
func (prover *prover) readType(expression *shimast.Node) *shape {
	switch expression.Kind {
	case shimast.KindIdentifier:
		return prover.namedType(expression)
	case shimast.KindPropertyAccessExpression:
		return prover.typeOfReadField(expression.Name())
	case shimast.KindElementAccessExpression:
		return prover.elementType(expression)
	case shimast.KindConditionalExpression:
		either := expression.AsConditionalExpression()

		return prover.eitherType(either.WhenTrue, either.WhenFalse)
	case shimast.KindBinaryExpression:
		return prover.operationType(expression.AsBinaryExpression())
	case shimast.KindObjectLiteralExpression, shimast.KindJsxAttributes:
		return prover.attributesType(expression)
	case shimast.KindArrayLiteralExpression:
		return prover.listType(expression)
	case shimast.KindArrowFunction, shimast.KindFunctionExpression:
		return prover.analyzer.signatureShape(expression, expression)
	default:
		return nil
	}
}

// typeOfReadField is the type of a field that is an object itself. The type that
// the checker infers for a field without a written one does not say its
// conditions.
func (prover *prover) typeOfReadField(name *shimast.Node) *shape {
	declared := prover.fieldType(name)
	symbol := prover.symbolOf(name)

	if declared != nil && declared.kind == shapeAnything && symbol != nil &&
		len(typedDeclarations(symbol, shimast.KindGetAccessor)) == settings.EmptyLength {
		return prover.typeOfUntypedField(name, symbol)
	}

	return declared
}

// typeOfUntypedField is typeOfReadField for a field without a written type.
func (prover *prover) typeOfUntypedField(name *shimast.Node, symbol *shimast.Symbol) *shape {
	made := prover.memberOf(prover.objectType(name.Parent.Expression()), name.Text())
	if made != nil && prover.analyzer.hasConditions(made) {
		return made
	}

	if given := prover.givenToField(symbol); given != nil {
		return given
	}

	if made != nil {
		return made
	}

	return unresolvedShape()
}

// givenToField is the type of a field of a class that has only an initial value, or nil. That
// of a generic class can name its type parameters.
func (prover *prover) givenToField(symbol *shimast.Symbol) *shape {
	if len(symbol.Declarations()) != singleDeclaration {
		return nil
	}

	field := symbol.Declarations()[settings.FirstElement]
	if field.Kind != shimast.KindPropertyDeclaration || field.Type() != nil || field.Initializer() == nil ||
		prover.analyzer.namesTypeParameter(field) {
		return nil
	}

	return prover.objectType(field.Initializer())
}

// eitherType is the type of one of two expressions.
func (prover *prover) eitherType(first, second *shimast.Node) *shape {
	var parts []*shape

	for _, expression := range prover.analyzer.withoutNewEmpty([]*shimast.Node{first, second}) {
		found := prover.partType(expression)
		if found == nil {
			return nil
		}

		parts = append(parts, found)
	}

	return prover.analyzer.unionOf(parts)
}

// operationType is the type of what an operator gives that can give an object: one of its
// operands, or the last one.
func (prover *prover) operationType(operation *shimast.BinaryExpression) *shape {
	switch operation.OperatorToken.Kind {
	case shimast.KindQuestionQuestionToken, shimast.KindBarBarToken,
		shimast.KindQuestionQuestionEqualsToken, shimast.KindBarBarEqualsToken:
		return prover.eitherType(operation.Left, operation.Right)
	case shimast.KindAmpersandAmpersandToken, shimast.KindAmpersandAmpersandEqualsToken:
		return prover.guardedType(operation)
	case shimast.KindEqualsToken, shimast.KindCommaToken:
		return prover.objectType(operation.Right)
	default:
		return nil
	}
}

// guardedType is the type of first && second. No object is false, so the first operand gives
// only a value that is none.
func (prover *prover) guardedType(operation *shimast.BinaryExpression) *shape {
	given := prover.partType(operation.Right)
	if given == nil {
		return nil
	}

	parts := []*shape{given}

	for _, one := range typeParts(prover.analyzer.checker.GetTypeAtLocation(operation.Left)) {
		if !mayBeObject(one) {
			parts = prover.analyzer.appendAlike(parts, prover.analyzer.primitiveType(one))
		}
	}

	return prover.analyzer.unionOf(parts)
}

// elementType is the type of boxes[index] or holder["box"].
func (prover *prover) elementType(access *shimast.Node) *shape {
	key := access.AsElementAccessExpression().ArgumentExpression
	container := prover.objectType(access.Expression())

	names, known := prover.analyzer.namesOfKey(key)
	if !known || len(names) == settings.EmptyLength {
		return prover.elementTypeOf(container)
	}

	var parts []*shape

	for _, name := range names.sorted() {
		found := prover.memberOrElement(container, name)
		if found == nil {
			return nil
		}

		parts = prover.analyzer.appendAlike(parts, found)
	}

	return prover.analyzer.unionOf(parts)
}

func (prover *prover) memberOrElement(container *shape, name string) *shape {
	if declared := prover.memberOf(container, name); declared != nil {
		return declared
	}

	return prover.elementTypeOf(container)
}

// elementTypeOf is analyzer.elementOf. A value under a key that is not known can be each
// of those of an object.
func (prover *prover) elementTypeOf(container *shape) *shape {
	if container == nil || container.kind != shapeObject || container.indexed == nil || container.partlyIndexed {
		return prover.analyzer.elementOf(container)
	}

	return prover.analyzer.unionOf(append(shapesIn(container), container.indexed))
}

// elementOf is the type of every element of an array, a tuple or a Set, and of every
// entry of a Map, or nil for any other type.
func (analyzer *Analyzer) elementOf(container *shape) *shape {
	if container == nil {
		return nil
	}

	switch container.kind {
	case shapeArray, shapeSet:
		return container.element()
	case shapeTuple:
		return analyzer.unionOf(container.members)
	case shapeMap:
		return newShape(shapeTuple, container.name, container.members...)
	case shapeUnion:
		return analyzer.elementOfEach(container.members)
	default:
		if analyzer.isContractFree(container, map[*shape]bool{}) {
			return freeShape()
		}

		return nil
	}
}

// elementOfEach is elementOf for a list that is one of several, or nil when one of them
// is no list.
func (analyzer *Analyzer) elementOfEach(lists []*shape) *shape {
	var elements []*shape

	for _, list := range lists {
		if isNullish(list) {
			continue
		}

		element := analyzer.elementOf(list)
		if element == nil {
			return nil
		}

		elements = analyzer.appendAlike(elements, element)
	}

	return analyzer.unionOf(elements)
}

// changedType is the type through which a list is changed, or nil. The annotation alone
// shows less: that of a generic function names a type parameter.
func (prover *prover) changedType(list *shimast.Node) *shape {
	if inferred := prover.objectType(list); inferred != nil && !inferred.unresolved {
		return inferred
	}

	return prover.analyzer.writtenType(list)
}

// namedType is the type of the variable that an expression names, at that place.
func (prover *prover) namedType(name *shimast.Node) *shape {
	symbol := prover.symbolOf(name)
	if symbol != nil && len(symbol.Declarations()) == singleDeclaration {
		if declaration := symbol.Declarations()[settings.FirstElement]; isAssignable(declaration) {
			if latest := prover.latestValue(name, declaration); latest != nil {
				return latest
			}
		}
	}

	return prover.variableType(symbol)
}

// variableType is the declared type of a variable, or the type of what it is
// made of.
func (prover *prover) variableType(symbol *shimast.Symbol) *shape {
	if symbol == nil || len(symbol.Declarations()) == settings.EmptyLength {
		return nil
	}

	return prover.boundType(symbol.Declarations()[settings.FirstElement])
}

// boundType is the type of what a variable, a parameter or an element of a
// pattern is bound to. Without an annotation, a variable that gets another value
// has the types of all its values, which TypeScript does not tell apart.
func (prover *prover) boundType(declaration *shimast.Node) *shape {
	if isAssignable(declaration) {
		return prover.assignedType(declaration)
	}

	return prover.initialType(declaration)
}

// initialType is the type of what a declaration itself gives to a variable.
func (prover *prover) initialType(declaration *shimast.Node) *shape {
	switch {
	case declaration.Kind == shimast.KindBindingElement:
		return prover.takenType(declaration)
	case declaration.Kind != shimast.KindVariableDeclaration && declaration.Kind != shimast.KindParameter:
		return nil
	case declaration.Type() != nil:
		return prover.analyzer.shapeOf(declaration.Type())
	case declaration.Kind == shimast.KindParameter:
		return nil
	case declaration.Initializer() == nil:
	case startsEmpty(declaration):
		return prover.assignedType(declaration)
	default:
		return prover.objectType(declaration.Initializer())
	}

	if loop := declaration.Parent.Parent; loop.Kind == shimast.KindForOfStatement {
		return prover.stepType(loop)
	}

	return nil
}

// stepType is the type of what a for...of gives to its variable in one round: for await waits
// for the element.
func (prover *prover) stepType(loop *shimast.Node) *shape {
	element := prover.elementTypeOf(prover.objectType(loop.Expression()))
	if element == nil || !isForAwait(loop) {
		return element
	}

	return prover.settledShape(element)
}

// takenType is the type of what an element of a pattern takes out of the value
// that the pattern takes apart.
func (prover *prover) takenType(element *shimast.Node) *shape {
	pattern := element.Parent

	container := prover.initialType(pattern.Parent)
	if container == nil {
		return nil
	}

	index := slices.Index(pattern.Elements(), element)

	taken, known := prover.analyzer.patternPart(pattern, index, prover.analyzer.withoutMembers(container, isNullish))
	if !known {
		return nil
	}

	if element.Initializer() == nil || prover.analyzer.isNewEmpty(element.Initializer()) {
		return taken
	}

	fallback := prover.objectType(element.Initializer())
	if fallback == nil {
		return nil
	}

	return prover.analyzer.unionOf([]*shape{taken, fallback})
}

// instanceType is the type of what new Box<Item>() makes.
func (prover *prover) instanceType(call *shimast.Node) *shape {
	class := prover.analyzer.classNamed(calleeOf(call))

	switch {
	case class == nil || class.Symbol() == nil:
		return nil
	case len(class.TypeParameters()) == settings.EmptyLength:
		return prover.ownType(class)
	case !prover.analyzer.writesTypeArguments(call):
		return prover.inferredInstance(call, class)
	default:
		return prover.analyzer.whole(func() *shape {
			use := prover.analyzer.instantiationOf(call)

			return prover.analyzer.usedShape(use, prover.analyzer.symbolOfClass(class), class)
		})
	}
}

// classNamed is the class that an expression names, also one that is imported or
// that stands in a constant, or is, or nil.
func (analyzer *Analyzer) classNamed(expression *shimast.Node) *shimast.Node {
	if isClassLike(expression) {
		return expression
	}

	symbol := analyzer.symbolOfNamed(expression)
	if symbol == nil {
		return nil
	}

	if index := slices.IndexFunc(symbol.Declarations(), isClassLike); index != notFound {
		return symbol.Declarations()[index]
	}

	return analyzer.classInConstant(symbol.Declarations())
}

// symbolOfNamed is the symbol of what an expression names, and for a field of an object literal
// that is written as { Box }, that of the variable.
func (analyzer *Analyzer) symbolOfNamed(expression *shimast.Node) *shimast.Symbol {
	symbol := resolveTypeSymbol(analyzer.checker, expression)
	if symbol == nil || len(symbol.Declarations()) != singleDeclaration {
		return symbol
	}

	field := symbol.Declarations()[settings.FirstElement]

	switch field.Kind {
	case shimast.KindShorthandPropertyAssignment:
		return analyzer.checker.GetShorthandAssignmentValueSymbol(field)
	case shimast.KindPropertyAssignment:
		if value := skipOuter(field.Initializer()); value.Kind == shimast.KindIdentifier {
			return resolveTypeSymbol(analyzer.checker, value)
		}
	default:
	}

	return symbol
}

// classInConstant is the class that a constant holds, also through other constants, or nil.
func (analyzer *Analyzer) classInConstant(declarations []*shimast.Node) *shimast.Node {
	return analyzer.classBehind(declarations, map[*shimast.Node]bool{})
}

func (analyzer *Analyzer) classBehind(declarations []*shimast.Node, seen map[*shimast.Node]bool) *shimast.Node {
	if class := slices.IndexFunc(declarations, isClassLike); class != notFound {
		return declarations[class]
	}

	held := heldByConstant(declarations)
	if held == nil || isClassLike(held) {
		return held
	}

	symbol := analyzer.symbolOfNamed(held)
	if symbol == nil || seen[held] {
		return nil
	}

	seen[held] = true

	return analyzer.classBehind(symbol.Declarations(), seen)
}

// heldByConstant is the class or the name that a constant holds, or nil.
func heldByConstant(declarations []*shimast.Node) *shimast.Node {
	index := slices.IndexFunc(declarations, holdsConstant)
	if index == notFound {
		return nil
	}

	held := skipOuter(declarations[index].Initializer())
	if held.Kind != shimast.KindIdentifier && !isClassLike(held) {
		return nil
	}

	return held
}

// holdsConstant reports whether a declaration is a constant with a value.
func holdsConstant(declaration *shimast.Node) bool {
	return declaration.Kind == shimast.KindVariableDeclaration && isConstantDeclaration(declaration) &&
		declaration.Initializer() != nil
}

// tellsTypeArguments reports whether what a call makes has no condition that
// its type arguments do not say. TypeScript infers those that are not written
// from the arguments, and number from a PositiveNumber, but an object that is
// passed can be what the call returns, and a default can be taken.
func (prover *prover) tellsTypeArguments(call, callee *shimast.Node) bool {
	return prover.analyzer.writesTypeArguments(call) ||
		!slices.ContainsFunc(argumentsOf(call), prover.mayPassConditions) &&
			!slices.ContainsFunc(callee.TypeParameters(), func(parameter *shimast.Node) bool {
				fallback := parameter.AsTypeParameterDeclaration().DefaultType

				return fallback != nil && prover.analyzer.containsContract(fallback)
			})
}

// mayPassConditions reports whether an argument can be an object with
// conditions.
func (prover *prover) mayPassConditions(argument *shimast.Node) bool {
	passed := prover.analyzer.checker.GetTypeAtLocation(argument)
	if !mayBeObject(passed) || prover.analyzer.foreignType(passed) {
		return false
	}

	if declared := prover.objectType(argument); declared != nil {
		return prover.analyzer.mayHaveConditions(declared)
	}

	return outerAssertion(argument) != nil || prover.mayMakeConditions(skipOuter(argument))
}

// mayMakeConditions is mayPassConditions for an expression without a declared type:
// a function shows what it takes and returns, and a literal has only what is written
// into it.
func (prover *prover) mayMakeConditions(made *shimast.Node) bool {
	switch made.Kind {
	case shimast.KindArrowFunction, shimast.KindFunctionExpression:
		return slices.ContainsFunc(signatureTypes(made), prover.mayNameConditions)
	case shimast.KindArrayLiteralExpression:
		return slices.ContainsFunc(made.Elements(), func(element *shimast.Node) bool {
			return prover.mayPassConditions(spreadOr(element))
		})
	case shimast.KindObjectLiteralExpression:
		return slices.ContainsFunc(made.Properties(), func(property *shimast.Node) bool {
			return prover.mayWriteConditions(property)
		})
	case shimast.KindIdentifier:
		return prover.mayHoldConditions(prover.symbolOf(made))
	case shimast.KindNewExpression:
		return !prover.analyzer.namedOutside(prover.analyzer.checker.GetTypeAtLocation(made)) ||
			slices.ContainsFunc(made.TypeArguments(), prover.mayNameConditions) ||
			slices.ContainsFunc(made.Arguments(), prover.mayPassConditions)
	default:
		return true
	}
}

func (prover *prover) mayNameConditions(typeNode *shimast.Node) bool {
	return typeNode == nil || prover.analyzer.isOpen(typeNode) || prover.analyzer.containsContract(typeNode)
}

// mayWriteConditions is mayPassConditions for what a property writes into an object
// literal. A method, a get and a set count as one with conditions.
func (prover *prover) mayWriteConditions(property *shimast.Node) bool {
	switch property.Kind {
	case shimast.KindPropertyAssignment, shimast.KindSpreadAssignment:
		return prover.mayPassConditions(spreadOr(property))
	case shimast.KindShorthandPropertyAssignment:
		return mayBeObject(prover.analyzer.checker.GetTypeAtLocation(property.Name())) &&
			prover.mayHoldConditions(prover.assignedSymbol(property.Name()))
	default:
		return true
	}
}

// spreadOr is the expression in a part of a literal: ...parts, name: value, or an
// element itself.
func spreadOr(part *shimast.Node) *shimast.Node {
	switch part.Kind {
	case shimast.KindSpreadElement, shimast.KindSpreadAssignment:
		return part.Expression()
	case shimast.KindPropertyAssignment:
		return part.Initializer()
	default:
		return part
	}
}

// mayHoldConditions is mayPassConditions for a variable. One without a declared type
// has to be a constant, whose value is written where it is declared. TypeScript refuses
// const list = [list], and it counts as one with conditions.
func (prover *prover) mayHoldConditions(symbol *shimast.Symbol) bool {
	if declared := prover.variableType(symbol); declared != nil {
		return prover.analyzer.mayHaveConditions(declared)
	}

	if symbol == nil || len(symbol.Declarations()) != singleDeclaration || prover.readConstants[symbol] {
		return true
	}

	prover.readConstants[symbol] = true
	defer delete(prover.readConstants, symbol)

	constant := symbol.Declarations()[settings.FirstElement]
	if startsEmpty(constant) {
		// A list without a known type has what is put into it.
		return len(prover.putInto(constant)) > settings.EmptyLength
	}

	return constant.Kind != shimast.KindVariableDeclaration || !isConstantDeclaration(constant) ||
		constant.Type() != nil || constant.Initializer() == nil || prover.mayPassConditions(constant.Initializer())
}

func mayBeObject(current *shimchecker.Type) bool {
	if current.Flags()&shimchecker.TypeFlagsUnion != noFlags {
		return slices.ContainsFunc(current.Types(), mayBeObject)
	}

	return current.Flags()&primitiveFlags == noFlags
}

// returnedType is the declared type of what a call returns.
func (prover *prover) returnedType(call *shimast.Node) *shape {
	if taken := prover.takenByMethod(call); taken != nil {
		return taken
	}

	if bound := prover.typeOfBound(call); bound != nil {
		return bound
	}

	returned := prover.returnAnnotation(call)
	if returned == nil {
		return nil
	}

	return prover.typeAtCall(call, returned.Parent, returned)
}

// awaitedType is the declared type of what the Promise that an expression gives
// resolves to.
func (prover *prover) awaitedType(promise *shimast.Node) *shape {
	if promise.Kind == shimast.KindCallExpression {
		returned := prover.returnAnnotation(promise)
		if promised := prover.analyzer.promisedType(returned); promised != nil {
			return prover.typeAtCall(promise, returned.Parent, promised)
		}
	}

	declared := prover.objectType(promise)
	if declared == nil {
		return nil
	}

	return prover.settledShape(declared)
}

// settledShape is the type of what a value of a declared type settles to, or nil.
func (prover *prover) settledShape(declared *shape) *shape {
	awaited, known := prover.analyzer.awaitedShape(declared)
	if !known {
		return nil
	}

	return awaited
}

// returnAnnotation is the return type that the callee of a call declares, or nil.
func (prover *prover) returnAnnotation(call *shimast.Node) *shimast.Node {
	signature := prover.analyzer.checker.GetResolvedSignature(call)
	if signature == nil || signature.Declaration() == nil {
		return nil
	}

	return signature.Declaration().Type()
}

// typeAtCall is an annotation of a callee at a call of it, or nil when it
// depends on a type parameter that nothing written says.
func (prover *prover) typeAtCall(call, callee, annotation *shimast.Node) *shape {
	if !prover.analyzer.isOpen(annotation) && prover.analyzer.thisIn(annotation) == nil {
		return prover.analyzer.shapeOf(annotation)
	}

	return prover.genericTypeAtCall(call, callee, annotation)
}

// genericTypeAtCall is typeAtCall for an annotation that names a type parameter or this.
func (prover *prover) genericTypeAtCall(call, callee, annotation *shimast.Node) *shape {
	if len(callee.TypeParameters()) == settings.EmptyLength && !prover.analyzer.containsContract(annotation) &&
		prover.isObjectWithoutContract(calleeOf(call)) {
		return freeShape()
	}

	scopes, known := prover.callScopes(call, callee)
	if !known && prover.isUnexplained(call, callee, annotation) {
		return nil
	}

	if len(callee.TypeParameters()) > settings.EmptyLength && !prover.analyzer.writesTypeArguments(call) {
		scopes = prover.inferredScopes(call, callee, annotation, scopes)
	}

	if scopes == nil {
		return nil
	}

	return prover.analyzer.givenByCallee(
		prover.analyzer.unionOf(prover.analyzer.shapesWithin(scopes, annotation)), annotation)
}

// inferredScopes are the scopes of a call with what its arguments say of the type parameters,
// or nil when they do not say what the annotation needs.
func (prover *prover) inferredScopes(
	call, callee, annotation *shimast.Node, scopes []*typeScope,
) []*typeScope {
	inferred := prover.inferredArguments(call, callee, callee.TypeParameters())
	if !prover.saysTypeArguments(callee, annotation, inferred) && !prover.tellsTypeArguments(call, callee) {
		return nil
	}

	return prover.analyzer.withInferredArguments(callee, scopes, inferred)
}

// givenByCallee is the type of a result: a list that a function of the standard library
// returns is a new one, as in Array.from(prices).
func (analyzer *Analyzer) givenByCallee(found *shape, annotation *shimast.Node) *shape {
	if found.kind == shapeArray && isStandardLibraryFile(sourceFileOf(annotation)) {
		return analyzer.newList(found.element())
	}

	return found
}

// takenByMethod is the type of what a method takes out of an array, a Set or a
// Map, or nil for any other call.
func (prover *prover) takenByMethod(call *shimast.Node) *shape {
	accessed := calleeOf(call)
	if accessed.Kind != shimast.KindPropertyAccessExpression {
		return nil
	}

	container := prover.objectType(accessed.Expression())
	if container == nil {
		return nil
	}

	container = prover.analyzer.withoutMembers(container, isNullish)
	method := accessed.Name().Text()

	switch container.kind {
	case shapeMap:
		return takenFromMap(container, method)
	case shapeSet:
		return takenFromSet(container, method)
	case shapeArray:
		return prover.takenFromArray(call, container, method)
	default:
	}

	return nil
}

func takenFromSet(container *shape, method string) *shape {
	switch method {
	case valuesMethod, keysMethod:
		return container
	case entriesMethod:
		return arrayShape(newShape(shapeTuple, container.name, container.element(), container.element()))
	default:
		return nil
	}
}

func takenFromMap(container *shape, method string) *shape {
	switch method {
	case getMethod:
		return container.members[valueMember]
	case valuesMethod:
		return arrayShape(container.members[valueMember])
	case keysMethod:
		return arrayShape(container.members[keyMember])
	case entriesMethod:
		return container
	default:
		return nil
	}
}
