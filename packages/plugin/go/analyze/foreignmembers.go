package analyze

import (
	"iter"
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// TypeScript compares types by their structure, so an object that no class of
// the project made can be a value of the type of a class: an array of a class
// with push, a function of a class with call, a namespace or a module of a class
// whose members it exports, an object of a package. A class with a private or a
// protected member has none but its own objects, except where an assertion gives
// another one its type.

// foreignKey is a member of a value of a type.
type foreignKey struct {
	receiver *shimchecker.Type
	name     string
}

// foreignMembers are the functions that a call of a member of a class can run
// because the value is such an object.
func (analyzer *Analyzer) foreignMembers(name string, receiver *shimchecker.Type) []memberFunction {
	if receiver == nil || slices.Contains(objectMethods(), name) || !analyzer.isOfClass(receiver) {
		return nil
	}

	index := analyzer.memberIndex()
	asked := foreignKey{receiver: receiver, name: name}

	known, found := index.behindClass[asked]
	if !found {
		known = analyzer.searchForeign(name, receiver)
		index.behindClass[asked] = known
	}

	return known
}

// isOfClass reports whether a type is that of a class of the project. The value
// of this is always an object of the class: its type is a type parameter with
// the symbol of the class.
func (analyzer *Analyzer) isOfClass(receiver *shimchecker.Type) bool {
	if receiver.Flags()&shimchecker.TypeFlagsUnionOrIntersection != noFlags {
		return slices.ContainsFunc(receiver.Types(), analyzer.isOfClass)
	}

	if receiver.Flags()&shimchecker.TypeFlagsTypeParameter != noFlags && analyzer.classOf(receiver) != nil {
		return false
	}

	return analyzer.classOf(analyzer.checker.GetApparentType(receiver)) != nil
}

// collectClaimed records that an assertion gives an object the type of a class
// that it does not have, or a type that hides what it is.
func (analyzer *Analyzer) collectClaimed(source, target *shimchecker.Type) {
	for _, member := range membersOfUnion(source) {
		if member.Symbol() == nil {
			continue
		}

		if member.Symbol().ValueDeclaration() == nil {
			// An interface: it shows not what has its members.
			analyzer.collectUnseen(target)
		}

		analyzer.claims(member.Symbol(), target)
	}
}

func (analyzer *Analyzer) claims(made *shimast.Symbol, target *shimchecker.Type) {
	claimed := analyzer.effects.members.claimed

	if target.Flags()&shimchecker.TypeFlagsAny != noFlags {
		claimed[made] = append(claimed[made], nil)
	}

	for _, member := range membersOfUnion(target) {
		if class := analyzer.classOf(member); class != nil {
			claimed[made] = append(claimed[made], class)
		}
	}
}

// collectUnseen records the members of an object whose type does not show who
// made it: code outside the project did, or the type hides it.
func (analyzer *Analyzer) collectUnseen(current *shimchecker.Type) {
	addCallable(analyzer, analyzer.effects.members.unseen, current)
}

func addCallable(analyzer *Analyzer, owners map[string][]*shimchecker.Type, current *shimchecker.Type) {
	for _, member := range shimchecker.Checker_getPropertiesOfType(analyzer.checker, current) {
		if !isDeclaredByPackage(member.ValueDeclaration()) &&
			analyzer.canTypeBeCalled(shimchecker.Checker_getTypeOfSymbol(analyzer.checker, member)) {
			owners[member.Name()] = append(owners[member.Name()], current)
		}
	}
}

// collectFromAny are the types that a value of the type any gets where it
// stands, by the names of their members.
func (analyzer *Analyzer) collectFromAny() map[string][]*shimchecker.Type {
	owners := map[string][]*shimchecker.Type{}
	seen := map[*shimchecker.Type]bool{}

	analyzer.eachUntyped(analyzer.parsesText, func(expected *shimchecker.Type) {
		analyzer.addExpected(owners, seen, expected)
	})

	return owners
}

// eachUntyped visits the type that the code around each value of the type any asks
// for, without the values that isText accepts.
func (analyzer *Analyzer) eachUntyped(
	isText func(node *shimast.Node) bool, visit func(expected *shimchecker.Type),
) {
	var search func(node *shimast.Node) bool

	search = func(node *shimast.Node) bool {
		if shimast.IsExpressionNode(node) && !isTypeNode(node) && analyzer.holdsAny(node) &&
			!isText(node) {
			visit(analyzer.checker.GetContextualType(node, wholeContext))
		}

		return node.ForEachChild(search)
	}

	for _, file := range analyzer.program.SourceFiles() {
		if analyzer.isProjectFile(file) {
			search(file.AsNode())
		}
	}
}

// holdsAny reports whether an expression has the type any, or one such as any[]
// that TypeScript accepts in the place of every other array.
func (analyzer *Analyzer) holdsAny(node *shimast.Node) bool {
	current := analyzer.checker.GetTypeAtLocation(node)

	return current != nil && (current.Flags()&shimchecker.TypeFlagsAny != noFlags ||
		slices.ContainsFunc(analyzer.typeArguments(current), func(argument *shimchecker.Type) bool {
			return argument.Flags()&shimchecker.TypeFlagsAny != noFlags
		}))
}

// addExpected adds the members of a type and of the types it holds.
func (analyzer *Analyzer) addExpected(
	owners map[string][]*shimchecker.Type, seen map[*shimchecker.Type]bool, expected *shimchecker.Type,
) {
	for open := []*shimchecker.Type{expected}; len(open) > settings.EmptyLength; open = open[singleArgument:] {
		current := open[settings.FirstElement]
		if hidesObject(current) || seen[current] || !analyzer.isReferenceType(current) {
			continue
		}

		if len(seen) >= settings.MaximumSearchedTypes {
			owners[anyName] = append(owners[anyName], nil)

			return
		}

		seen[current] = true

		addCallable(analyzer, owners, current)

		open = append(open, analyzer.broughtParts(current)...)
	}
}

func membersOfUnion(current *shimchecker.Type) []*shimchecker.Type {
	if current.Flags()&shimchecker.TypeFlagsUnionOrIntersection != noFlags {
		return current.Types()
	}

	return []*shimchecker.Type{current}
}

// hasTypeOf reports whether TypeScript accepts an object of a type as a value of
// the type of a class. A type with parameters of its own (Set<Element>) shows
// only which members its objects have.
func (analyzer *Analyzer) hasTypeOf(owner, receiver *shimchecker.Type) bool {
	if len(analyzer.typeArguments(owner)) == settings.EmptyLength {
		return analyzer.checker.IsTypeAssignableTo(owner, receiver)
	}

	return analyzer.hasMembersOf(owner, receiver)
}

// standsBehind reports whether an object of a type can be a value of the type
// of a class.
func (analyzer *Analyzer) standsBehind(owner, receiver *shimchecker.Type) bool {
	index := analyzer.memberIndex()

	return analyzer.hasTypeOf(owner, receiver) ||
		slices.ContainsFunc(index.claimed[owner.Symbol()], func(class *shimast.Node) bool {
			return class == nil || slices.ContainsFunc(membersOfUnion(receiver), func(member *shimchecker.Type) bool {
				asked := analyzer.classOf(analyzer.checker.GetApparentType(member))

				return asked == class || slices.Contains(index.subclasses[asked], class)
			})
		})
}

// isUnseen reports whether an object whose type does not show who made it can
// be behind the type of a class.
func (analyzer *Analyzer) isUnseen(name string, receiver *shimchecker.Type) bool {
	index := analyzer.memberIndex()

	return len(index.fromAny()[anyName]) > settings.EmptyLength ||
		slices.ContainsFunc(slices.Concat(index.unseen[name], index.fromAny()[name]),
			func(owner *shimchecker.Type) bool { return analyzer.standsBehind(owner, receiver) })
}

func (analyzer *Analyzer) searchForeign(name string, receiver *shimchecker.Type) []memberFunction {
	if analyzer.isUnseen(name, receiver) {
		return []memberFunction{unknownMember()}
	}

	var functions []memberFunction

	for owner := range analyzer.foreignOwners(receiver) {
		if function, found := analyzer.foreignMember(owner, receiver, name); found {
			functions = append(functions, function)
		}

		if len(functions) > settings.EmptyLength && functions[len(functions)-singleArgument] == unknownMember() {
			// A function nobody knows can do what all the others do.
			return []memberFunction{unknownMember()}
		}
	}

	return functions
}

// foreignOwners are the types of the objects with one of the members of a type,
// each made only when it is asked for: the library has thousands.
func (analyzer *Analyzer) foreignOwners(receiver *shimchecker.Type) iter.Seq[*shimchecker.Type] {
	return func(yield func(owner *shimchecker.Type) bool) {
		for _, declaration := range analyzer.foreignDeclarations(receiver) {
			if !all(analyzer.objectTypes(declaration), yield) {
				return
			}
		}
	}
}

// foreignDeclarations are the declarations that have one of the members of a
// type. A type that inherits the member itself declares one of the others.
func (analyzer *Analyzer) foreignDeclarations(receiver *shimchecker.Type) []*shimast.Node {
	var found []*shimast.Node

	declarations := analyzer.memberIndex().foreign()
	seen := map[*shimast.Node]bool{}

	for _, member := range shimchecker.Checker_getPropertiesOfType(
		analyzer.checker, analyzer.checker.GetApparentType(receiver),
	) {
		for _, declaration := range declarations[member.Name()] {
			if !seen[declaration] {
				seen[declaration] = true

				found = append(found, declaration)
			}
		}
	}

	return found
}

// foreignMember is the function that a type has under a name, and false when its
// objects cannot be values of the type of a class.
func (analyzer *Analyzer) foreignMember(
	owner, receiver *shimchecker.Type, name string,
) (memberFunction, bool) {
	member := analyzer.checker.GetPropertyOfType(owner, name)
	if member == nil || !analyzer.standsBehind(owner, receiver) ||
		!analyzer.canTypeBeCalled(shimchecker.Checker_getTypeOfSymbol(analyzer.checker, member)) {
		return unknownMember(), false
	}

	function := analyzer.functionOfSymbol(analyzer.withoutAlias(member))
	if function == nil {
		return unknownMember(), true
	}

	return projectMember(function), true
}

// objectMethods are the methods that every object has. Those of the library
// neither change nor keep what they get, and the functions of the project that
// they run count by their names.
func objectMethods() []string {
	return []string{
		convertMethod, localeTextMethod, valueOfMethod, "hasOwnProperty", "isPrototypeOf", "propertyIsEnumerable",
	}
}

// objectTypes are the types of the objects that a declaration describes.
func (analyzer *Analyzer) objectTypes(declaration *shimast.Node) []*shimchecker.Type {
	if declaration.Kind == shimast.KindTypeLiteral || declaration.Kind == shimast.KindIntersectionType {
		return []*shimchecker.Type{analyzer.checker.GetTypeAtLocation(declaration)}
	}

	symbol := analyzer.declaredSymbol(declaration)
	if symbol == nil {
		return nil
	}

	made := shimchecker.Checker_getTypeOfSymbol(analyzer.checker, symbol)

	switch {
	case declaration.Kind == shimast.KindInterfaceDeclaration:
		return []*shimchecker.Type{shimchecker.Checker_getDeclaredTypeOfSymbol(analyzer.checker, symbol)}
	case isClass(declaration):
		return []*shimchecker.Type{shimchecker.Checker_getDeclaredTypeOfSymbol(analyzer.checker, symbol), made}
	default:
		return []*shimchecker.Type{made}
	}
}

// declaredSymbol is the symbol of a declaration together with the others of the
// same name: several files of the library declare parts of one interface.
func (analyzer *Analyzer) declaredSymbol(declaration *shimast.Node) *shimast.Symbol {
	if declaration.Kind == shimast.KindSourceFile || declaration.Name() == nil {
		return declaration.Symbol()
	}

	return analyzer.checker.GetSymbolAtLocation(declaration.Name())
}

// collectForeign finds what else than a class or an object literal of the
// project has members, by the names of the members.
func (analyzer *Analyzer) collectForeign() map[string][]*shimast.Node {
	declarations := map[string][]*shimast.Node{}

	for _, file := range analyzer.program.TSProgram.SourceFiles() {
		visitModules(file.AsNode(), func(node *shimast.Node) {
			addNames(declarations, node, analyzer.exportsOf(node))
		})

		if !analyzer.isProjectFile(file) {
			visitAll(file.AsNode(), func(node *shimast.Node) {
				addNames(declarations, node, analyzer.membersOf(node))
			})
		}
	}

	return declarations
}

func addNames(declarations map[string][]*shimast.Node, node *shimast.Node, members []*shimast.Symbol) {
	for _, member := range members {
		declarations[member.Name()] = append(declarations[member.Name()], node)
	}
}

// visitModules visits a file and the namespaces in it.
func visitModules(node *shimast.Node, visit func(node *shimast.Node)) {
	if node.Kind != shimast.KindModuleBlock {
		visit(node)
	}

	node.ForEachChild(func(child *shimast.Node) bool {
		if child.Kind == shimast.KindModuleDeclaration || child.Kind == shimast.KindModuleBlock {
			visitModules(child, visit)
		}

		return false
	})
}

func visitAll(node *shimast.Node, visit func(node *shimast.Node)) {
	visit(node)
	node.ForEachChild(func(child *shimast.Node) bool {
		visitAll(child, visit)

		return false
	})
}

// exportsOf are what a file or a namespace gives others.
func (analyzer *Analyzer) exportsOf(module *shimast.Node) []*shimast.Symbol {
	if module.Symbol() == nil {
		return nil
	}

	return shimchecker.Checker_getExportsOfModule(analyzer.checker, module.Symbol())
}

// membersOf are the members a declaration of a type writes. What inherits from several
// others has the members of all of them together, which none of them has.
func (analyzer *Analyzer) membersOf(declaration *shimast.Node) []*shimast.Symbol {
	switch declaration.Kind {
	case shimast.KindInterfaceDeclaration, shimast.KindTypeLiteral, shimast.KindClassDeclaration:
	case shimast.KindIntersectionType:
		return shimchecker.Checker_getPropertiesOfType(
			analyzer.checker, analyzer.checker.GetTypeAtLocation(declaration))
	default:
		return nil
	}

	if declaration.Kind == shimast.KindInterfaceDeclaration && extendsSeveral(declaration) {
		return shimchecker.Checker_getPropertiesOfType(analyzer.checker,
			shimchecker.Checker_getDeclaredTypeOfSymbol(analyzer.checker, analyzer.declaredSymbol(declaration)))
	}

	members := make([]*shimast.Symbol, settings.EmptyLength, len(declaration.Members()))

	for _, member := range declaration.Members() {
		if member.Symbol() != nil {
			members = append(members, member.Symbol())
		}
	}

	return members
}

// extendsSeveral reports whether an interface extends more than one type.
func extendsSeveral(declaration *shimast.Node) bool {
	clauses := declaration.AsInterfaceDeclaration().HeritageClauses

	return clauses != nil && len(clauses.Nodes) > settings.EmptyLength &&
		len(clauses.Nodes[settings.FirstElement].AsHeritageClause().Types.Nodes) > singleArgument
}
