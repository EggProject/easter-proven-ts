package analyze

import (
	"maps"
	"slices"
	"strconv"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// TypeScript drops the name of a contract from its own types: for the checker
// a PositiveOrZeroNumber is a number. So the plugin works out itself what a
// generic type, a mapped type or a conditional type stands for, on the written
// types, with the shapes its type parameters stand for.

// typeScope is what the type parameters inside of a generic declaration stand
// for, at one use of it.
type typeScope struct {
	// parameters are the shapes of the type parameters.
	parameters map[*shimast.Symbol]*shape
	// open are the type parameters that stand for a type parameter of a
	// function or class, whose argument is not known here.
	open map[*shimast.Symbol]bool
	// shapes are the resolved annotations inside of the declaration.
	shapes map[*shimast.Node]*shape
	// outer is the scope of the use, and declaration what is used there.
	outer       *typeScope
	declaration *shimast.Node
}

// recursionLimit is how often a generic type can stand inside of itself with
// other type arguments each time, before the plugin gives up.
const recursionLimit = 8

// waitingShape is a shape that can be filled only once other shapes are.
type waitingShape struct {
	resolved *shape
	source   *shape
	scope    *typeScope
	fill     func()
}

// inner is a scope with one more type parameter.
func (scope *typeScope) inner(parameter *shimast.Symbol, stands *shape) *typeScope {
	next := &typeScope{
		parameters: map[*shimast.Symbol]*shape{}, open: map[*shimast.Symbol]bool{},
		shapes: map[*shimast.Node]*shape{}, outer: scope, declaration: nil,
	}
	if scope != nil {
		maps.Copy(next.parameters, scope.parameters)
		maps.Copy(next.open, scope.open)
	}

	next.parameters[parameter] = stands
	delete(next.open, parameter)

	return next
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

// fillAfter fills a shape in the current scope, once source is filled. A type
// can refer to itself, so source can be a shape that is still being resolved:
// nothing may be read from its fields before that.
func (analyzer *Analyzer) fillAfter(resolved, source *shape, fill func()) {
	analyzer.incomplete[resolved] = true

	if source != nil && analyzer.incomplete[source] {
		analyzer.waiting = append(analyzer.waiting, waitingShape{
			resolved: resolved, source: source, scope: analyzer.scope, fill: fill,
		})

		return
	}

	fill()
	analyzer.completed(resolved)
}

// completed marks a shape as filled and fills those that waited for it.
func (analyzer *Analyzer) completed(resolved *shape) {
	delete(analyzer.incomplete, resolved)

	for {
		index := slices.IndexFunc(analyzer.waiting, func(waiting waitingShape) bool {
			return !analyzer.incomplete[waiting.source]
		})
		if index == notFound {
			return
		}

		next := analyzer.waiting[index]
		analyzer.waiting = slices.Delete(analyzer.waiting, index, index+singleMember)
		analyzer.within(next.scope, next.fill)
		delete(analyzer.incomplete, next.resolved)
	}
}

// standsFor is the shape a type parameter stands for: its type argument in the
// scope, or what its constraint allows.
func (analyzer *Analyzer) standsFor(symbol *shimast.Symbol) *shape {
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
	analyzer.declaredShapes[declaration] = resolved
	analyzer.incomplete[resolved] = true

	constraint := analyzer.constraintShape(declaration)
	if constraint.kind != shapeObject {
		// The one shape of a contract is compared by its address.
		analyzer.declaredShapes[declaration] = constraint
	}

	analyzer.fillAfter(resolved, constraint, func() { *resolved = *constraint })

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
// known here.
func (analyzer *Analyzer) isOpen(typeNode *shimast.Node) bool {
	open := false

	var visit func(node *shimast.Node) bool

	visit = func(node *shimast.Node) bool {
		open = open || analyzer.isOpenName(referencedName(node), typeNode)

		return open || node.ForEachChild(visit)
	}
	visit(typeNode)

	return open
}

// isOpenName reports whether a name in typeNode is a type parameter whose
// argument is not known. The name can be nil.
func (analyzer *Analyzer) isOpenName(name, typeNode *shimast.Node) bool {
	if name == nil {
		return false
	}

	symbol := resolveTypeSymbol(analyzer.checker, name)

	return symbol != nil && symbol.Flags()&shimast.SymbolFlagsTypeParameter != noFlags &&
		analyzer.isOpenParameter(symbol, typeNode)
}

// isOpenParameter reports whether the argument of a type parameter is not
// known. One that typeNode declares itself is no question from outside.
func (analyzer *Analyzer) isOpenParameter(symbol *shimast.Symbol, typeNode *shimast.Node) bool {
	for _, declaration := range symbol.Declarations() {
		if isInside(declaration, typeNode) {
			return false
		}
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

// usedShape is the shape of a generic declaration at one use of it.
func (analyzer *Analyzer) usedShape(
	typeNode *shimast.Node,
	symbol *shimast.Symbol,
	declaration *shimast.Node,
) *shape {
	scope := analyzer.scopeOfUse(typeNode, declaration)
	if analyzer.scope.uses(declaration) >= recursionLimit {
		return analyzer.notStructural(typeNode)
	}

	key := analyzer.useOf(declaration, scope)
	if known, found := analyzer.usedShapes[key]; found {
		return known
	}

	resolved := newShape(shapeObject, nameOfUse(symbol, declaration, scope))
	resolved.declaration = declaration
	analyzer.usedShapes[key] = resolved

	analyzer.within(scope, func() { analyzer.fillDeclared(resolved, symbol, declaration) })

	return resolved
}

// scopeOfUse gives each type parameter of a generic declaration what it stands
// for at a use: its type argument, its default, or what its constraint allows.
func (analyzer *Analyzer) scopeOfUse(typeNode, declaration *shimast.Node) *typeScope {
	scope := &typeScope{
		parameters: map[*shimast.Symbol]*shape{}, open: map[*shimast.Symbol]bool{},
		shapes: map[*shimast.Node]*shape{}, outer: analyzer.scope, declaration: declaration,
	}
	arguments := typeNode.TypeArguments()

	for index, parameter := range declaration.TypeParameters() {
		symbol := parameter.Symbol()

		switch fallback := parameter.AsTypeParameterDeclaration().DefaultType; {
		case index < len(arguments):
			scope.parameters[symbol] = analyzer.shapeOf(arguments[index])
			scope.open[symbol] = analyzer.isOpen(arguments[index])
		case fallback != nil:
			stands := analyzer.shapeWithin(scope, fallback)
			// What was resolved before all parameters are known is not kept.
			scope.shapes = map[*shimast.Node]*shape{}
			scope.parameters[symbol] = stands
		default:
			scope.parameters[symbol] = analyzer.constraintShape(parameter)
			scope.open[symbol] = true
		}
	}

	return scope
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

	return symbol.Name() + "<" + joinedNames(stands, argumentSeparator) + ">"
}

// typeUse is a generic declaration with the identities of its type arguments.
type typeUse struct {
	declaration *shimast.Node
	arguments   string
}

// identityOf is equal for two shapes that are built alike: an array, a union
// or another combination made anew from the same shapes is the same type.
func (analyzer *Analyzer) identityOf(current *shape) string {
	switch current.kind {
	case shapeArray, shapeTuple, shapeUnion, shapeIntersection, shapeMap, shapeSet, shapeLiteral, shapeTypeof,
		shapeInstance:
		if analyzer.incomplete[current] {
			break
		}

		parts := make([]string, settings.EmptyLength, len(current.members))
		for _, member := range current.members {
			parts = append(parts, analyzer.identityOf(member))
		}

		return strconv.Itoa(int(current.kind)) + strconv.FormatBool(current.readonly) + current.literal +
			"(" + strings.Join(parts, argumentSeparator) + ")"
	case shapeNever, shapeNonNullish, shapeNonPrimitive, shapeAnything:
		return strconv.Itoa(int(current.kind)) + strconv.FormatBool(current.unresolved)
	default:
	}

	number, found := analyzer.identities[current]
	if !found {
		number = len(analyzer.identities)
		analyzer.identities[current] = number
	}

	return "#" + strconv.Itoa(number)
}
