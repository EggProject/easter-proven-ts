package analyze

import (
	"maps"
	"slices"
	"strconv"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// TypeScript drops the name of a contract from its own types: for the checker
// a PositiveOrZeroNumber is a number. So the plugin works out itself what a
// generic type, a mapped type or a conditional type stands for, on the written
// types, with the shapes its type parameters stand for.

// identityMark stands before a number that tells types apart which look alike.
const identityMark = "#"

// typeScope is what the type parameters inside of a generic declaration stand
// for, at one use of it.
type typeScope struct {
	// parameters are the shapes of the type parameters.
	parameters map[*shimast.Symbol]*shape
	// declared are the types of the checker that they stand for, where they are known.
	declared map[*shimast.Symbol]*shimchecker.Type
	// open are the type parameters that stand for a type parameter of a
	// function or class, whose argument is not known here.
	open map[*shimast.Symbol]bool
	// shapes are the resolved annotations inside of the declaration.
	shapes map[*shimast.Node]*shape
	// self is the object type whose members are resolved, for the type this. It is
	// nil where the class around says all that is known.
	self *shape
	// outer is the scope of the use, and declaration what is used there.
	outer       *typeScope
	declaration *shimast.Node
}

// waitingShape is a shape that can be filled only once other shapes are.
type waitingShape struct {
	resolved *shape
	scope    *typeScope
	fill     func()
	sources  []*shape
}

// inner is a scope with one more type parameter.
func (scope *typeScope) inner(parameter *shimast.Symbol, stands *shape) *typeScope {
	next := scope.copied()
	next.parameters[parameter] = stands
	delete(next.open, parameter)
	delete(next.declared, parameter)

	return next
}

// copied is a scope in which the same is known, and no annotation is resolved yet. The scope
// can be nil.
func (scope *typeScope) copied() *typeScope {
	next := &typeScope{
		parameters: map[*shimast.Symbol]*shape{}, open: map[*shimast.Symbol]bool{},
		shapes: map[*shimast.Node]*shape{}, outer: scope, declaration: nil, self: nil,
		declared: map[*shimast.Symbol]*shimchecker.Type{},
	}
	if scope != nil {
		next.self = scope.self
		maps.Copy(next.parameters, scope.parameters)
		maps.Copy(next.open, scope.open)
		maps.Copy(next.declared, scope.declared)
	}

	return next
}

// standing are the shapes that the type parameters stand for, also without a scope.
func (scope *typeScope) standing() map[*shimast.Symbol]*shape {
	if scope == nil {
		return nil
	}

	return scope.parameters
}

// uses counts how often a declaration is being resolved around a scope.
func (scope *typeScope) uses(declaration *shimast.Node) int {
	count := settings.EmptyLength

	for ; scope != nil; scope = scope.outer {
		if scope.declaration == declaration {
			count++
		}
	}

	return count
}

// within runs resolve in a scope.
func (analyzer *Analyzer) within(scope *typeScope, resolve func()) {
	outer := analyzer.scope
	analyzer.scope = scope

	resolve()

	analyzer.scope = outer
}

// shapeWithin is the shape of an annotation in a scope.
func (analyzer *Analyzer) shapeWithin(scope *typeScope, typeNode *shimast.Node) *shape {
	var resolved *shape

	analyzer.within(scope, func() { resolved = analyzer.shapeOf(typeNode) })

	return resolved
}

// resolvedAnnotations are the annotations already resolved in the scope.
func (analyzer *Analyzer) resolvedAnnotations() map[*shimast.Node]*shape {
	if analyzer.scope != nil {
		return analyzer.scope.shapes
	}

	return analyzer.shapes
}

// fillAfter fills a shape in the current scope, once the sources are filled. A
// type can refer to itself, so a source can be a shape that is still being
// resolved: nothing may be read from its fields before that.
func (analyzer *Analyzer) fillAfter(resolved *shape, sources []*shape, fill func()) {
	analyzer.incomplete[resolved] = true

	if slices.ContainsFunc(sources, analyzer.isIncomplete) {
		analyzer.waiting = append(analyzer.waiting, waitingShape{
			resolved: resolved, sources: sources, scope: analyzer.scope, fill: fill,
		})

		return
	}

	fill()
	analyzer.markFilled(resolved)
}

func (analyzer *Analyzer) isIncomplete(current *shape) bool { return analyzer.incomplete[current] }

// giveUpWaiting ends the shapes that wait for one another, as in a type
// parameter whose constraint is computed from the parameter itself: none of them
// is ever filled, so they cannot be checked.
func (analyzer *Analyzer) giveUpWaiting() {
	for current := range analyzer.incomplete {
		*current = *newShape(shapeUnsupported, current.name)
	}

	clear(analyzer.incomplete)
	analyzer.waiting = nil
}

// markFilled marks a shape as filled and fills those that waited for it.
func (analyzer *Analyzer) markFilled(resolved *shape) {
	analyzer.markComplete(resolved)

	for {
		index := slices.IndexFunc(analyzer.waiting, func(waiting waitingShape) bool {
			return !slices.ContainsFunc(waiting.sources, analyzer.isIncomplete)
		})
		if index == notFound {
			return
		}

		next := analyzer.waiting[index]
		analyzer.waiting = slices.Delete(analyzer.waiting, index, index+singleMember)
		analyzer.within(next.scope, next.fill)
		analyzer.markComplete(next.resolved)
	}
}

// markComplete ends the wait for a shape. One that was filled with an intersection is
// a copy of it, so it is merged by itself.
func (analyzer *Analyzer) markComplete(resolved *shape) {
	delete(analyzer.incomplete, resolved)

	if resolved.kind == shapeIntersection {
		analyzer.unmerged = append(analyzer.unmerged, resolved)
	}
}

// shapeOfParameter is the shape a type parameter stands for: its type argument in the
// scope, or what its constraint allows.
func (analyzer *Analyzer) shapeOfParameter(symbol *shimast.Symbol) *shape {
	if analyzer.scope != nil {
		if known, found := analyzer.scope.parameters[symbol]; found {
			return known
		}
	}

	if len(symbol.Declarations()) == settings.EmptyLength {
		return unresolvedShape()
	}

	declaration := symbol.Declarations()[settings.FirstElement]
	if known, found := analyzer.declaredShapes[declaration]; found {
		return known
	}

	resolved := newShape(shapeObject, symbol.Name())
	resolved.declaration = declaration
	analyzer.declaredShapes[declaration] = resolved
	analyzer.incomplete[resolved] = true

	constraint := analyzer.constraintShape(declaration)
	if constraint.kind != shapeObject {
		// The one shape of a contract is compared by its address.
		analyzer.declaredShapes[declaration] = constraint
	}

	analyzer.fillAfter(resolved, []*shape{constraint}, func() { *resolved = *constraint })

	return analyzer.declaredShapes[declaration]
}

// constraintShape is the shape of the constraint of a type parameter outside
// of any use of its declaration.
func (analyzer *Analyzer) constraintShape(declaration *shimast.Node) *shape {
	if declaration.Kind != shimast.KindTypeParameter {
		return unresolvedShape()
	}

	parameter := declaration.AsTypeParameterDeclaration()
	if parameter.Constraint == nil {
		return unresolvedShape()
	}

	return analyzer.shapeWithin(nil, parameter.Constraint)
}

// isOpen reports whether an annotation depends on a type argument that is not
// known here. A type parameter that typeNode declares itself is no question from
// outside.
func (analyzer *Analyzer) isOpen(typeNode *shimast.Node) bool {
	return analyzer.namesOpen(typeNode, func(declaration *shimast.Node) bool {
		return !isInside(declaration, typeNode)
	})
}

// namesOpen reports whether an annotation names a type parameter whose argument
// is not known here, and whose declarations are all from outside.
func (analyzer *Analyzer) namesOpen(typeNode *shimast.Node, isOutside func(declaration *shimast.Node) bool) bool {
	open := false

	var visit func(node *shimast.Node) bool

	visit = func(node *shimast.Node) bool {
		open = open || analyzer.isOpenName(referencedName(node), isOutside)

		return open || node.ForEachChild(visit)
	}
	visit(typeNode)

	return open
}

// isOpenName reports whether a name is a type parameter whose argument is not
// known. The name can be nil.
func (analyzer *Analyzer) isOpenName(name *shimast.Node, isOutside func(declaration *shimast.Node) bool) bool {
	if name == nil {
		return false
	}

	symbol := resolveTypeSymbol(analyzer.checker, name)
	if symbol == nil || symbol.Flags()&shimast.SymbolFlagsTypeParameter == noFlags ||
		slices.ContainsFunc(symbol.Declarations(), func(declaration *shimast.Node) bool {
			return !isOutside(declaration)
		}) {
		return false
	}

	if analyzer.scope == nil {
		return true
	}

	_, bound := analyzer.scope.parameters[symbol]

	return !bound || analyzer.scope.open[symbol]
}

func isInside(node, outer *shimast.Node) bool {
	for ; node != nil; node = node.Parent {
		if node == outer {
			return true
		}
	}

	return false
}

// usedShape is the shape of a generic declaration at one use of it. One that stands inside of
// itself without an end, and has a condition there, is a type the plugin cannot check: every
// part of it down to the limit would only repeat that.
func (analyzer *Analyzer) usedShape(
	typeNode *shimast.Node,
	symbol *shimast.Symbol,
	declaration *shimast.Node,
) *shape {
	depth := analyzer.scope.uses(declaration)
	if depth > settings.EmptyLength && analyzer.endless[declaration] || analyzer.grows(declaration, depth) {
		cut := analyzer.notStructural(typeNode)
		analyzer.endless[declaration] = analyzer.endless[declaration] || cut.kind == shapeUnsupported

		return cut
	}

	scope := analyzer.scopeOfUse(typeNode, declaration)
	resolved := analyzer.shapeInScope(symbol, declaration, scope)

	if depth == settings.EmptyLength && analyzer.endless[declaration] {
		delete(analyzer.endless, declaration)

		resolved = analyzer.notStructural(typeNode)
		analyzer.usedShapes[analyzer.useOf(declaration, scope)] = resolved
	}

	return resolved
}

// grows reports whether a generic type stands so deep or so often inside of itself that its
// type arguments are other ones each time, without an end.
func (analyzer *Analyzer) grows(declaration *shimast.Node, depth int) bool {
	if depth == settings.EmptyLength {
		analyzer.nestedUses[declaration] = settings.EmptyLength
	}

	analyzer.nestedUses[declaration]++

	return depth >= settings.TypeRecursionLimit || analyzer.nestedUses[declaration] > settings.TypeUseLimit
}

// shapeInScope is the shape of a generic declaration, once for the same type arguments.
func (analyzer *Analyzer) shapeInScope(symbol *shimast.Symbol, declaration *shimast.Node, scope *typeScope) *shape {
	key := analyzer.useOf(declaration, scope)
	if known, found := analyzer.usedShapes[key]; found {
		return known
	}

	resolved := newShape(shapeObject, nameOfUse(symbol, declaration, scope))
	resolved.declaration = declaration
	resolved.use = scope
	analyzer.usedShapes[key] = resolved
	scope.self = resolved

	analyzer.within(scope, func() { analyzer.fillDeclared(resolved, symbol, declaration) })

	return resolved
}

// scopeOfUse gives each type parameter of a generic declaration what it stands
// for at a use: its type argument, its default, or what its constraint allows.
func (analyzer *Analyzer) scopeOfUse(typeNode, declaration *shimast.Node) *typeScope {
	scope := &typeScope{
		parameters: map[*shimast.Symbol]*shape{}, open: map[*shimast.Symbol]bool{},
		shapes: map[*shimast.Node]*shape{}, outer: analyzer.scope, declaration: declaration,
		self: nil, declared: map[*shimast.Symbol]*shimchecker.Type{},
	}
	arguments := typeNode.TypeArguments()

	for index, parameter := range declaration.TypeParameters() {
		symbol := parameter.Symbol()

		switch fallback := parameter.AsTypeParameterDeclaration().DefaultType; {
		case index < len(arguments):
			scope.parameters[symbol] = analyzer.argumentWithin(scope, analyzer.shapeOf(arguments[index]), parameter)
			scope.open[symbol] = analyzer.isOpen(arguments[index])
			scope.declared[symbol] = analyzer.checkerTypeOf(arguments[index])
		case fallback != nil && (len(arguments) > settings.EmptyLength || !isCall(typeNode)):
			stands := analyzer.argumentWithin(scope, analyzer.shapeWithin(scope, fallback), parameter)
			// What was resolved before all parameters are known is not kept.
			scope.shapes = map[*shimast.Node]*shape{}
			scope.parameters[symbol] = stands
			// type Row<Item, Same = Item> leaves Same as open as Item.
			analyzer.within(scope, func() {
				scope.open[symbol] = analyzer.isOpen(fallback)
				scope.declared[symbol] = analyzer.checkerTypeOf(fallback)
			})
		default:
			scope.parameters[symbol] = analyzer.constraintShape(parameter)
			scope.open[symbol] = true
		}
	}

	return scope
}

// isCall reports whether TypeScript infers the type arguments that are not
// written: a type and an extends clause take the defaults in their place.
func isCall(use *shimast.Node) bool {
	return use.Kind == shimast.KindCallExpression || use.Kind == shimast.KindNewExpression || isOpening(use)
}

// argumentWithin is what a type argument stands for. TypeScript accepts number
// where the constraint asks for a PositiveNumber, because it knows no
// contracts, so the condition of the constraint counts as well.
func (analyzer *Analyzer) argumentWithin(scope *typeScope, stands *shape, parameter *shimast.Node) *shape {
	constraint := parameter.AsTypeParameterDeclaration().Constraint
	if constraint == nil || !analyzer.containsContract(constraint) {
		return stands
	}

	demanded := analyzer.shapeWithin(scope, constraint)
	if analyzer.identityOf(stands) == analyzer.identityOf(demanded) ||
		len(analyzer.incomplete) == settings.EmptyLength && analyzer.preserves(stands, demanded) &&
			(!analyzer.hasReadonlyCondition(demanded) || analyzer.fulfils(stands, demanded, map[shapePair]bool{})) {
		return stands
	}

	if len(analyzer.incomplete) == settings.EmptyLength {
		return analyzer.listOfBoth(stands, demanded)
	}

	return analyzer.intersectionOf([]*shape{stands, demanded})
}

// listOfBoth is the intersection of two types. That of two lists is one list of which each
// element is of both types, and not two lists side by side.
func (analyzer *Analyzer) listOfBoth(first, second *shape) *shape {
	if first.kind != shapeArray || second.kind != shapeArray {
		return analyzer.intersectionOf([]*shape{first, second})
	}

	joined := arrayShape(analyzer.intersectionOf([]*shape{first.element(), second.element()}))
	joined.readonly = first.readonly && second.readonly
	joined.name = first.name + intersectionSeparator + second.name

	return joined
}

// hasReadonlyCondition reports whether a type has a readonly field, list or collection with a
// condition, which preserves leaves out: nothing is written through it, but it is read.
func (analyzer *Analyzer) hasReadonlyCondition(declared *shape) bool {
	return findPart(declared, func(part *shape) bool {
		return part.readonly && analyzer.hasConditions(part) || slices.ContainsFunc(part.fields, func(one *field) bool {
			return one.readonly && analyzer.hasConditions(one.shape)
		})
	}, map[*shape]bool{}) != nil
}

// useOf identifies a use of a generic declaration by its type arguments.
func (analyzer *Analyzer) useOf(declaration *shimast.Node, scope *typeScope) typeUse {
	parameters := declaration.TypeParameters()
	keys := make([]string, settings.EmptyLength, len(parameters))

	for _, parameter := range parameters {
		symbol := parameter.Symbol()
		keys = append(keys, analyzer.identityOf(scope.parameters[symbol])+strconv.FormatBool(scope.open[symbol]))
	}

	return typeUse{declaration: declaration, arguments: strings.Join(keys, argumentSeparator)}
}

// nameOfUse names a use of a generic declaration: Box<Item>.
func nameOfUse(symbol *shimast.Symbol, declaration *shimast.Node, scope *typeScope) string {
	parameters := declaration.TypeParameters()
	stands := make([]*shape, settings.EmptyLength, len(parameters))

	for _, parameter := range parameters {
		stands = append(stands, scope.parameters[parameter.Symbol()])
	}

	return nameOfDeclared(symbol, declaration) + "<" + joinedNames(stands, argumentSeparator) + ">"
}

// typeUse is a generic declaration with the identities of its type arguments.
type typeUse struct {
	declaration *shimast.Node
	arguments   string
}

// identityOf is equal for two shapes that are built alike: an array, a union
// or another combination made anew from the same shapes is the same type.
func (analyzer *Analyzer) identityOf(current *shape) string {
	hasIndexes := current.indexed != nil || len(current.signatures) > settings.EmptyLength
	if hasIndexes || analyzer.incomplete[current] || analyzer.identifying[current] {
		return analyzer.numberOf(current)
	}

	analyzer.identifying[current] = true
	defer delete(analyzer.identifying, current)

	switch current.kind {
	case shapeArray, shapeTuple, shapeUnion, shapeIntersection, shapeMap, shapeSet, shapeLiteral, shapeTypeof,
		shapeInstance:
		parts := make([]string, settings.EmptyLength, len(current.members))
		for _, member := range current.members {
			parts = append(parts, analyzer.identityOf(member))
		}

		return strconv.Itoa(int(current.kind)) + strconv.FormatBool(current.readonly) +
			analyzer.identityOfEnumeration(current) + strconv.FormatBool(current.void) + current.literal +
			"(" + strings.Join(parts, argumentSeparator) + ")"
	case shapeNever, shapeNonNullish, shapeNonPrimitive, shapeAnything:
		return analyzer.identityOfKeyword(current)
	default:
		return analyzer.identityOfDeclared(current)
	}
}

// identityOfEnumeration tells the enums apart whose members can have the same values.
func (analyzer *Analyzer) identityOfEnumeration(current *shape) string {
	if current.enumeration == nil {
		return ""
	}

	return identityMark + strconv.Itoa(analyzer.numberOfType(analyzer.checker.GetTypeAtLocation(current.enumeration)))
}

// identityOfKeyword is identityOf for a type without a structure. Two promises are the same
// type only when they give the same, and URL is another type than Headers, of which the
// plugin reads neither.
func (analyzer *Analyzer) identityOfKeyword(current *shape) string {
	identity := strconv.Itoa(int(current.kind)) + strconv.FormatBool(current.unresolved) +
		strconv.FormatBool(current.contractFree) + strconv.FormatBool(current.outside) +
		strconv.FormatBool(current.fixed)
	if current.promised != nil {
		identity += "(" + analyzer.identityOf(current.promised) + ")"
	}

	if current.unresolved && isIdentified(current) {
		written := analyzer.checker.GetTypeAtLocation(current.written)
		identity += identityMark + strconv.Itoa(analyzer.numberOfType(written))
	}

	return identity
}

// numberOfType identifies a type of the checker.
func (analyzer *Analyzer) numberOfType(declared *shimchecker.Type) int {
	number, found := analyzer.typeNumbers[declared]
	if !found {
		number = len(analyzer.typeNumbers)
		analyzer.typeNumbers[declared] = number
	}

	return number
}

// identityOfDeclared is identityOf for a type that its declaration identifies. Nothing
// declares that of an object literal, and it is made anew each time it is asked for.
func (analyzer *Analyzer) identityOfDeclared(current *shape) string {
	switch {
	case isWrittenFunction(current):
		return analyzer.identityOfFunction(current)
	case !current.inferred:
		return analyzer.numberOf(current)
	default:
	}

	parts := make([]string, settings.EmptyLength, len(current.fields))

	for _, one := range current.fields {
		parts = append(parts, strconv.Quote(one.name)+strconv.FormatBool(one.optional)+
			strconv.FormatBool(one.readonly)+strconv.FormatBool(one.method)+analyzer.identityOf(one.shape))
	}

	slices.Sort(parts)

	return strconv.Itoa(int(current.kind)) + "{" + strings.Join(parts, argumentSeparator) + "}"
}

// isWrittenFunction reports whether a type is that of a function in the code whose signature
// says everything about it.
func isWrittenFunction(current *shape) bool {
	signature := current.signature

	return current.kind == shapeFunction && signature != nil && current.scope == nil && signature.Body() != nil &&
		len(signature.TypeParameters()) == settings.EmptyLength &&
		signature.Type() != nil && signature.Type().Kind != shimast.KindTypePredicate &&
		!slices.ContainsFunc(signature.Parameters(), func(parameter *shimast.Node) bool {
			return parameter.Type() == nil
		})
}

// identityOfFunction is identityOf for isWrittenFunction: two functions that take and return
// the same types have one type.
func (analyzer *Analyzer) identityOfFunction(current *shape) string {
	parameters := current.signature.Parameters()
	parts := make([]string, settings.EmptyLength, len(parameters))

	for _, parameter := range parameters {
		parts = append(parts, strconv.FormatBool(parameter.QuestionToken() != nil || parameter.Initializer() != nil)+
			strconv.FormatBool(isRestParameter(parameter))+analyzer.identityOf(analyzer.shapeOf(parameter.Type())))
	}

	return strconv.Itoa(int(current.kind)) + "[" + strings.Join(parts, argumentSeparator) + "]" +
		analyzer.identityOf(analyzer.shapeOf(current.signature.Type()))
}

// numberOf identifies a shape by itself, and not by what it is built of.
func (analyzer *Analyzer) numberOf(current *shape) string {
	number, found := analyzer.identities[current]
	if !found {
		number = len(analyzer.identities)
		analyzer.identities[current] = number
	}

	return identityMark + strconv.Itoa(number)
}
