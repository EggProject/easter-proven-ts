package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
)

// writtenType is the declared type through which an expression can be
// written: read from the annotation of the binding, the field, the element or
// the function it names, because TypeScript drops the condition of a number
// or a string from its own types. It is nil when no annotation shows it.
func (analyzer *Analyzer) writtenType(expression *shimast.Node) *shape {
	if assertion := outerAssertion(expression); assertion != nil {
		return analyzer.shapeOf(assertedType(assertion))
	}

	expression = skipOuter(expression)

	switch expression.Kind {
	case shimast.KindIdentifier:
		return analyzer.bindingType(analyzer.valueSymbol(expression))
	case shimast.KindThisKeyword:
		return analyzer.receiverType(expression)
	case shimast.KindPropertyAccessExpression:
		return analyzer.memberType(analyzer.valueSymbol(expression.Name()))
	case shimast.KindElementAccessExpression:
		return elementType(analyzer.writtenType(expression.Expression()))
	case shimast.KindAwaitExpression:
		return analyzer.writtenType(expression.Expression())
	case shimast.KindCallExpression:
		return analyzer.resultType(expression)
	case shimast.KindNewExpression:
		return analyzer.madeType(expression)
	default:
		return nil
	}
}

// madeType is the type of a new object: of a class of the project, or of a
// collection whose type arguments are written.
func (analyzer *Analyzer) madeType(expression *shimast.Node) *shape {
	class := skipOuter(expression.Expression())
	if declared := analyzer.classType(analyzer.valueSymbol(class)); declared != nil {
		return declared
	}

	if class.Kind != shimast.KindIdentifier || expression.TypeArguments() == nil ||
		!analyzer.callsStandardLibrary(expression) {
		return nil
	}

	return analyzer.standardLibraryShape(expression, class.Text())
}

// resultType is the declared type of the result of a call of a function of
// the project.
func (analyzer *Analyzer) resultType(call *shimast.Node) *shape {
	declaration := analyzer.projectCallee(call)
	if declaration == nil || analyzer.returnedType(declaration) == nil {
		return nil
	}

	return analyzer.shapeOf(analyzer.returnedType(declaration))
}

// memberType is the declared type of a field.
func (analyzer *Analyzer) memberType(symbol *shimast.Symbol) *shape {
	if symbol == nil {
		return nil
	}

	for _, declaration := range symbol.Declarations() {
		switch declaration.Kind {
		case shimast.KindPropertySignature, shimast.KindPropertyDeclaration, shimast.KindParameter:
			if declaration.Type() != nil {
				return analyzer.shapeOf(declaration.Type())
			}
		default:
		}
	}

	return nil
}

// bindingType is the type of a variable or a parameter: the declared one, or
// the type of the value it is read from.
func (analyzer *Analyzer) bindingType(symbol *shimast.Symbol) *shape {
	if symbol == nil || symbol.ValueDeclaration() == nil {
		return nil
	}

	if known, found := analyzer.bindingTypes[symbol]; found {
		return known
	}

	// A variable can be read from itself.
	analyzer.bindingTypes[symbol] = nil
	analyzer.bindingTypes[symbol] = analyzer.declarationType(symbol.ValueDeclaration())

	return analyzer.bindingTypes[symbol]
}

func (analyzer *Analyzer) declarationType(declaration *shimast.Node) *shape {
	switch {
	case declaration.Kind == shimast.KindBindingElement:
		return analyzer.patternPartType(declaration)
	case declaration.Kind != shimast.KindVariableDeclaration && declaration.Kind != shimast.KindParameter:
		return nil
	case declaration.Type() != nil:
		return analyzer.shapeOf(declaration.Type())
	case declaration.Initializer() != nil:
		return analyzer.writtenType(declaration.Initializer())
	case declaration.Parent.Parent != nil && declaration.Parent.Parent.Kind == shimast.KindForOfStatement:
		return elementType(analyzer.writtenType(declaration.Parent.Parent.AsForInOrOfStatement().Expression))
	default:
		return nil
	}
}

// patternPartType is the type of a name in a pattern. A default value and a
// rest element have a type of their own, which is not followed.
func (analyzer *Analyzer) patternPartType(element *shimast.Node) *shape {
	if element.Initializer() != nil || element.AsBindingElement().DotDotDotToken != nil {
		return nil
	}

	around := analyzer.declarationType(element.Parent.Parent)
	if around == nil {
		return nil
	}

	inner, _ := optionalInner(around)
	if element.Parent.Kind == shimast.KindArrayBindingPattern {
		return elementType(inner)
	}

	key := element.PropertyName()
	if key == nil {
		key = element.Name()
	}

	name, named := literalPropertyName(key)
	if part, found := inner.field(name); named && found {
		return part.shape
	}

	return nil
}

// elementType is the type of the elements of an array or a Set, or nil.
func elementType(declared *shape) *shape {
	if declared == nil {
		return nil
	}

	inner, _ := optionalInner(declared)
	if inner.kind != shapeArray && inner.kind != shapeSet {
		return nil
	}

	return inner.element()
}

// receiverType is the type of this in a member of a class.
func (analyzer *Analyzer) receiverType(this *shimast.Node) *shape {
	owner := thisOwner(this)
	if owner == nil || owner.Parent == nil || !isClass(owner.Parent) {
		return nil
	}

	return analyzer.classShape(owner.Parent)
}

func (analyzer *Analyzer) classType(symbol *shimast.Symbol) *shape {
	if symbol == nil || symbol.ValueDeclaration() == nil || !isClass(symbol.ValueDeclaration()) ||
		!analyzer.isProjectFile(sourceFileOf(symbol.ValueDeclaration())) {
		return nil
	}

	return analyzer.classShape(symbol.ValueDeclaration())
}

// classShape is the type of the objects of a class with the fields that only
// the class sees: its methods write them, too.
func (analyzer *Analyzer) classShape(class *shimast.Node) *shape {
	if known, found := analyzer.classShapes[class]; found {
		return known
	}

	resolved := newShape(shapeObject, thisKeyword)
	analyzer.classShapes[class] = resolved
	resolved.fields = analyzer.declarationFields([]*shimast.Node{class})

	for _, member := range class.Members() {
		if isInstanceField(member) && member.Name().Kind == shimast.KindPrivateIdentifier {
			resolved.fields = append(resolved.fields, &field{
				name: member.Name().Text(), shape: analyzer.shapeOf(member.Type()), optional: false, readonly: false,
				method: false,
			})
		}
	}

	return resolved
}

// keepsConditions reports whether no write that a reference of type held
// allows can break a condition of a value of type relied, wherever the one
// can hold a part of the other. A type that is not known can break it.
func (analyzer *Analyzer) keepsConditions(held, relied *shape) bool {
	if relied != nil && !analyzer.hasConditions(relied) {
		return true
	}

	return held != nil && relied != nil &&
		!slices.ContainsFunc(objectsIn(held), func(target *shape) bool { return analyzer.writeBreaks(target, relied) })
}

// writeBreaks reports whether a write to an object of type target can break a
// condition of an object that a value of type relied holds. A function writes
// what it captures, which has holders of its own, and an object of a class
// outside the project is no object of the project.
func (analyzer *Analyzer) writeBreaks(target, relied *shape) bool {
	switch target.kind {
	case shapeFunction:
		return false
	case shapeObject, shapeArray, shapeMap, shapeSet, shapeTuple:
		return slices.ContainsFunc(objectsIn(relied), func(source *shape) bool {
			return analyzer.weakerName(target, source)
		})
	default:
		return !target.outside && !target.fixed
	}
}

// writesReadonly reports whether a place of type held allows a write that a
// parameter of type given does not: a readonly field or element of the one can
// be written in the other. The parameter type does not show the conditions the
// argument has there.
func writesReadonly(held, given *shape, seen map[shapePair]bool) bool {
	pair := shapePair{target: held, source: given}
	if held == given || given == nil || seen[pair] {
		return false
	}

	if held == nil {
		return true
	}

	seen[pair] = true
	heldInner, _ := optionalInner(held)
	givenInner, _ := optionalInner(given)

	if heldInner.kind == shapeAnything {
		return !heldInner.outside && !heldInner.fixed
	}

	return heldInner.kind == givenInner.kind && writesReadonlyParts(heldInner, givenInner, seen)
}

func writesReadonlyParts(held, given *shape, seen map[shapePair]bool) bool {
	switch held.kind {
	case shapeArray:
		return given.readonly && !held.readonly || writesReadonly(held.element(), given.element(), seen)
	case shapeObject:
		return slices.ContainsFunc(given.fields, func(givenField *field) bool {
			heldField, found := held.field(givenField.name)

			return found && (givenField.readonly && !heldField.readonly ||
				writesReadonly(heldField.shape, givenField.shape, seen))
		})
	default:
		return false
	}
}

// placedType is the type of the elements an array method or a method of a
// collection stores its argument at index in, or nil.
func (analyzer *Analyzer) placedType(container *shimast.Node, index int) *shape {
	declared := analyzer.writtenType(container)
	if declared == nil {
		return nil
	}

	inner, _ := optionalInner(declared)
	if inner.kind == shapeMap {
		return inner.members[min(index, valueMember)]
	}

	return elementType(inner)
}
