package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// The type this is that of the object that a member is used on: an instance of
// the class around it, or of one that extends it and can have more conditions.
// A class resolves the members that it inherits again, with itself as this.

// isThisType reports whether a written type is this, or typeof this inside of a
// class.
func (analyzer *Analyzer) isThisType(typeNode *shimast.Node) bool {
	return analyzer.classOfThisType(typeNode) != nil
}

// classOfThisType is the class or the interface that the type this or typeof
// this belongs to, or nil for any other type. The value of this in a static
// member is the class and no instance.
func (analyzer *Analyzer) classOfThisType(typeNode *shimast.Node) *shimast.Node {
	if typeNode.Kind != shimast.KindThisType && !analyzer.isTypeOfThis(typeNode) {
		return nil
	}

	for member := typeNode; member.Parent != nil; member = member.Parent {
		if !declaresObjectType(member.Parent) {
			continue
		}

		if member.ModifierFlags()&shimast.ModifierFlagsStatic != noFlags {
			return nil
		}

		return member.Parent
	}

	return nil
}

// isTypeOfThis reports whether a written type is typeof this in a class. In a
// function this is a parameter with a type of its own.
func (analyzer *Analyzer) isTypeOfThis(typeNode *shimast.Node) bool {
	if typeNode.Kind != shimast.KindTypeQuery || !isThisName(typeNode) {
		return false
	}

	symbol := resolveTypeSymbol(analyzer.checker, referencedName(typeNode))

	return symbol != nil && slices.ContainsFunc(symbol.Declarations(), isClassLike)
}

func declaresObjectType(declaration *shimast.Node) bool {
	return isClassLike(declaration) || declaration.Kind == shimast.KindInterfaceDeclaration
}

func isThisName(typeNode *shimast.Node) bool {
	name := referencedName(typeNode)

	return nodeText(sourceFileOf(name), name) == thisKeyword
}

// thisShape is the shape of the type this: the object type whose members are
// resolved, or else the class around it.
func (analyzer *Analyzer) thisShape(typeNode *shimast.Node) *shape {
	if analyzer.scope != nil && analyzer.scope.self != nil {
		return analyzer.scope.self
	}

	class := analyzer.classOfThisType(typeNode)
	if class == nil || class.Symbol() == nil || !analyzer.projectFiles.has(sourceFileOf(class)) {
		return analyzer.notStructural(typeNode)
	}

	return analyzer.shapeOfClass(class)
}

// anonymousClass is what messages of TypeScript call a class without a name.
const anonymousClass = "(Anonymous class)"

// nameOfDeclared is the name of a declared type, and of a class without a name
// that of the variable it stands in, as in the messages of TypeScript.
func nameOfDeclared(symbol *shimast.Symbol, declaration *shimast.Node) string {
	if declaration.Kind != shimast.KindClassExpression || declaration.Name() != nil {
		return symbol.Name()
	}

	variable := declaration.Parent
	if variable.Kind == shimast.KindVariableDeclaration && variable.Name().Kind == shimast.KindIdentifier {
		return variable.Name().Text()
	}

	return anonymousClass
}

// thisHasContract reports whether the type this may carry a library contract.
func (analyzer *Analyzer) thisHasContract(class *shimast.Node, seen map[*shimast.Node]bool) bool {
	if analyzer.scope != nil && analyzer.scope.self != nil {
		return analyzer.mayHaveConditions(analyzer.scope.self)
	}

	return analyzer.declaresContract(class, seen)
}

// thisIn is the type this that stands in a written type, or nil.
func (analyzer *Analyzer) thisIn(typeNode *shimast.Node) *shimast.Node {
	var found *shimast.Node

	var visit func(node *shimast.Node) bool

	visit = func(node *shimast.Node) bool {
		if analyzer.isThisType(node) {
			found = node
		}

		return found != nil || node.ForEachChild(visit)
	}

	if typeNode != nil {
		visit(typeNode)
	}

	return found
}

// inheritedWithThis are the inherited fields of an interface or class in whose
// type this stands, with resolved as this.
func (analyzer *Analyzer) inheritedWithThis(resolved *shape, declaration *shimast.Node) []*field {
	var inherited []*field

	for _, extended := range heritageOf(declaration) {
		for _, base := range analyzer.extendedDeclarations(extended) {
			scope := analyzer.scopeOfUse(extended, base)
			scope.self = resolved

			analyzer.within(scope, func() {
				inherited = replaceFields(inherited, analyzer.inheritedWithThis(resolved, base))
				inherited = analyzer.replaceWithThis(inherited, base.Members())
			})
		}
	}

	return inherited
}

// extendedDeclarations are the interfaces and classes of the project that a type
// after extends names, without those that are extended without an end.
func (analyzer *Analyzer) extendedDeclarations(extended *shimast.Node) []*shimast.Node {
	symbol := resolveTypeSymbol(analyzer.checker, referencedName(extended))
	if symbol == nil {
		return nil
	}

	return slices.DeleteFunc(slices.Clone(symbol.Declarations()), func(base *shimast.Node) bool {
		return !declaresObjectType(base) || !analyzer.projectFiles.has(sourceFileOf(base)) ||
			analyzer.scope.uses(base) >= settings.TypeRecursionLimit
	})
}

// replaceWithThis are the inherited fields after a class or interface that has
// members of its own: one without this ends the inherited one of its name.
func (analyzer *Analyzer) replaceWithThis(inherited []*field, members []*shimast.Node) []*field {
	var own []*shimast.Node

	for _, member := range members {
		if name, named := analyzer.fieldName(member); named {
			inherited = slices.DeleteFunc(inherited, func(earlier *field) bool { return earlier.name == name })
		}

		if analyzer.thisIn(member) != nil {
			own = append(own, member)
		}
	}

	return append(inherited, withOverloads(analyzer.memberFields(own))...)
}

// withThisOf are the fields of an intersection, where this is the whole intersection in the
// signatures of all its members: item.next() of a Chain & Item gives a Chain & Item.
func (analyzer *Analyzer) withThisOf(fields []*field, whole *shape) []*field {
	resolved := make([]*field, settings.EmptyLength, len(fields))

	for _, one := range fields {
		next := *one
		next.shape = analyzer.functionWithThis(one.shape, whole)
		resolved = append(resolved, &next)
	}

	return resolved
}

// functionWithThis is the type of a function in which this is an object type. Any other type
// stays as it is.
func (analyzer *Analyzer) functionWithThis(current, self *shape) *shape {
	if !slices.ContainsFunc(functionsIn(current), func(function *shape) bool {
		return analyzer.thisIn(function.signature) != nil
	}) {
		return current
	}

	next := *current
	if current.signature != nil {
		next.scope = current.scope.copied()
		next.scope.self = self
	}

	next.members = make([]*shape, settings.EmptyLength, len(current.members))
	for _, member := range current.members {
		next.members = append(next.members, analyzer.functionWithThis(member, self))
	}

	return &next
}
