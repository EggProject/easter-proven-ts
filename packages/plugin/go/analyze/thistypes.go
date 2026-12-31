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
	walk := &thisWalk{analyzer: analyzer, resolved: resolved, known: map[*shimast.Node][]*field{}}

	return walk.inherited(declaration)
}

// thisWalk is one search of inheritedWithThis. It keeps the fields of each base without type
// parameters, because two interfaces can extend the same ones at every level.
type thisWalk struct {
	analyzer *Analyzer
	resolved *shape
	known    map[*shimast.Node][]*field
}

func (walk *thisWalk) inherited(declaration *shimast.Node) []*field {
	if known, found := walk.known[declaration]; found {
		return known
	}

	extends := heritageOf(declaration)
	if len(extends) == settings.EmptyLength {
		return nil
	}

	var inherited []*field

	for _, extended := range extends {
		inherited = walk.analyzer.joinFields(inherited, walk.inheritedFrom(extended))
	}

	if len(declaration.TypeParameters()) == settings.EmptyLength {
		walk.known[declaration] = inherited
	}

	return inherited
}

// inheritedFrom are the fields of one extended type.
func (walk *thisWalk) inheritedFrom(extended *shimast.Node) []*field {
	analyzer := walk.analyzer
	extended = analyzer.givenByAlias(extended)

	var inherited []*field

	if alias := analyzer.aliasNamed(extended); alias != nil {
		behind, _ := analyzer.writtenBehind(extended, alias)

		// The type arguments behind the name can be those that the name gets here.
		analyzer.within(analyzer.scopeOfUse(extended, alias), func() {
			inherited = walk.inheritedFrom(behind)
		})

		return inherited
	}

	bases := analyzer.extendedDeclarations(extended)

	// withBases runs a task for each declaration of the base, with resolved as this.
	withBases := func(task func(base *shimast.Node)) {
		for _, base := range bases {
			scope := analyzer.scopeOfUse(extended, base)
			scope.self = walk.resolved

			analyzer.within(scope, func() { task(base) })
		}
	}

	withBases(func(base *shimast.Node) {
		inherited = analyzer.joinFields(inherited, walk.inherited(base))
	})

	var own []*field

	withBases(func(base *shimast.Node) {
		own = append(own, analyzer.fieldsWithThis(bases, base.Members())...)
		inherited = analyzer.withoutDeclared(inherited, base.Members())
	})

	return append(inherited, analyzer.withOverloads(own)...)
}

// extendedDeclarations are the interfaces and classes of the project that a type
// after extends names, without those that are extended without an end.
func (analyzer *Analyzer) extendedDeclarations(extended *shimast.Node) []*shimast.Node {
	symbol := analyzer.symbolNamed(analyzer.behindAliases(extended))
	if symbol == nil {
		return nil
	}

	return slices.DeleteFunc(slices.Clone(symbol.Declarations()), func(base *shimast.Node) bool {
		return !declaresObjectType(base) || !analyzer.projectFiles.has(sourceFileOf(base)) ||
			analyzer.scope.uses(base) >= settings.TypeRecursionLimit
	})
}

// behindAliases is the reference to a type that is no alias: what the aliases before it stand
// for. The type parameters of these aliases can still stand in it.
func (analyzer *Analyzer) behindAliases(reference *shimast.Node) *shimast.Node {
	reference = analyzer.givenByAlias(reference)
	if alias := analyzer.aliasNamed(reference); alias != nil {
		behind, _ := analyzer.writtenBehind(reference, alias)

		return analyzer.behindAliases(behind)
	}

	return reference
}

// givenByAlias is the type argument that a reference to an alias stands for, as in Same<Item>
// with type Same<Value> = Value, or else the reference itself.
func (analyzer *Analyzer) givenByAlias(reference *shimast.Node) *shimast.Node {
	reference = withoutTypeParentheses(reference)

	alias := analyzer.aliasNamed(reference)
	if alias == nil {
		return reference
	}

	if behind, isArgument := analyzer.writtenBehind(reference, alias); isArgument {
		return analyzer.givenByAlias(behind)
	}

	return reference
}

// writtenBehind is the written type that a reference to an alias stands for, and whether it is a
// type argument of the reference. Any other one stands in the alias, with its type parameters:
// also the default of a parameter, as in type Usual<Label, Value = Linked<Label>> = Value.
func (analyzer *Analyzer) writtenBehind(reference, alias *shimast.Node) (*shimast.Node, bool) {
	behind, arguments := analyzer.givenByAlias(alias.Type()), reference.TypeArguments()

	// The default of a parameter can only name a parameter before it.
	for range alias.TypeParameters() {
		position := analyzer.parameterNamed(behind, alias)
		if position < settings.FirstElement {
			break
		}

		if position < len(arguments) {
			return arguments[position], true
		}

		fallback := alias.TypeParameters()[position].AsTypeParameterDeclaration().DefaultType
		if fallback == nil {
			break
		}

		behind = analyzer.givenByAlias(fallback)
	}

	return behind, false
}

// parameterNamed is the position of the type parameter of an alias that a written type names, or
// a negative number.
func (analyzer *Analyzer) parameterNamed(typeNode, alias *shimast.Node) int {
	named := analyzer.symbolNamed(typeNode)

	return slices.IndexFunc(alias.TypeParameters(), func(parameter *shimast.Node) bool {
		return named != nil && parameter.Symbol() == named
	})
}

// symbolNamed is what a written type names, or nil for a type without a name, such as { price: number }.
func (analyzer *Analyzer) symbolNamed(typeNode *shimast.Node) *shimast.Symbol {
	name := referencedName(typeNode)
	if name == nil {
		return nil
	}

	return resolveTypeSymbol(analyzer.checker, name)
}

// aliasNamed is the declaration of the type alias that a written type names, when it is another
// name of a declared type, with or without type arguments, or nil.
func (analyzer *Analyzer) aliasNamed(typeNode *shimast.Node) *shimast.Node {
	symbol := analyzer.symbolNamed(typeNode)
	if symbol == nil || len(symbol.Declarations()) != singleMember {
		return nil
	}

	alias := symbol.Declarations()[settings.FirstElement]
	if !isTypeAlias(alias) || withoutTypeParentheses(alias.Type()).Kind != shimast.KindTypeReference {
		return nil
	}

	return alias
}

// withoutDeclared are the inherited fields that a class or interface does not declare again.
func (analyzer *Analyzer) withoutDeclared(inherited []*field, members []*shimast.Node) []*field {
	for _, member := range members {
		if name, named := analyzer.fieldName(member); named && !isStatic(member) {
			inherited = slices.DeleteFunc(inherited, func(earlier *field) bool { return earlier.name == name })
		}
	}

	return inherited
}

// fieldsWithThis are the fields of a declaration in whose type this stands, with all overloads
// of such a method, also those that other declarations of the same type have.
func (analyzer *Analyzer) fieldsWithThis(declarations, members []*shimast.Node) []*field {
	names := map[string]bool{}

	for _, declaration := range declarations {
		analyzer.addNamesWithThis(names, declaration.Members())
	}

	return analyzer.memberFields(slices.DeleteFunc(slices.Clone(members), func(member *shimast.Node) bool {
		name, named := analyzer.fieldName(member)

		return (!named || !names[name]) && analyzer.thisIn(member) == nil
	}))
}

// addNamesWithThis adds the names of the fields in whose type this stands.
func (analyzer *Analyzer) addNamesWithThis(names map[string]bool, members []*shimast.Node) {
	for _, member := range members {
		if name, named := analyzer.fieldName(member); named && !isStatic(member) && analyzer.thisIn(member) != nil {
			names[name] = true
		}
	}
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
