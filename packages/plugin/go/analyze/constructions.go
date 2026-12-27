package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// construction is what a new expression or super(...) runs of the classes of
// the project.
type construction struct {
	// library is the class of the standard library the classes extend, when none
	// of them has a constructor.
	library *shimast.Node
	// runs are the classes without a constructor whose fields get values, from
	// the class made to its bases, and the first constructor written.
	runs []*shimast.Node
	// unseen is set when a decorator, or a base class that is not known, can
	// run other code.
	unseen bool
	// replaced is set when the project can give one of these classes another prototype
	// (collectRebased): any class of it can then be the base.
	replaced bool
}

// constructionOf is the construction of a new expression whose class is known
// (projectClass), or of super(...); nil for another call. TypeScript resolves the call to
// the constructor that is written, and shows neither the fields of the classes
// before it nor those of a class without any.
func (analyzer *Analyzer) constructionOf(node *shimast.Node) *construction {
	class := analyzer.constructedBy(node)
	if class == nil {
		return nil
	}

	result := &construction{runs: nil, library: nil, unseen: false, replaced: false}
	seen := map[*shimast.Node]bool{}

	if calleeOf(node).Kind == shimast.KindSuperKeyword {
		result.replaced = analyzer.isRebased(classAround(node))
	}

	for class != nil && !seen[class] {
		seen[class] = true
		result.replaced = result.replaced || analyzer.isRebased(class)
		class = analyzer.constructs(result, class)
	}

	// Another constructor can stand in the place of the inherited one.
	result.unseen = result.unseen || result.replaced

	return result
}

// constructs adds what one class runs, and returns the class whose constructor
// runs next, or nil when a constructor written in the project says that or
// none is left.
func (analyzer *Analyzer) constructs(made *construction, class *shimast.Node) *shimast.Node {
	// A decorator adds code to what is written, and takes none of it away.
	made.unseen = made.unseen || hasDecorator(class)

	if constructor := constructorOf(class); constructor != nil {
		made.runs = append(made.runs, constructor)

		return nil
	}

	if hasFieldValues(class) || hasDecorator(class) {
		made.runs = append(made.runs, class)
	}

	base := extendedBy(class)
	next := analyzer.projectClass(base)

	if base != nil && next == nil {
		made.library = base
		made.unseen = made.unseen || !analyzer.namesLibraryClass(base)
	}

	return next
}

// constructedBy is the class of the project a call makes an object of, or nil.
func (analyzer *Analyzer) constructedBy(node *shimast.Node) *shimast.Node {
	return analyzer.projectClass(classValue(node))
}

// classValue is the expression whose class new makes an object of, or whose constructor
// super(...) calls; nil for another call.
func classValue(node *shimast.Node) *shimast.Node {
	callee := calleeOf(node)

	switch {
	case callee.Kind == shimast.KindSuperKeyword:
		return extendedBy(classAround(node))
	case node.Kind == shimast.KindNewExpression:
		return callee
	default:
		return nil
	}
}

func classAround(node *shimast.Node) *shimast.Node {
	for current := node.Parent; current != nil; current = current.Parent {
		if isClass(current) {
			return current
		}
	}

	return nil
}

// extendedBy is the expression a class extends, or nil.
func extendedBy(class *shimast.Node) *shimast.Node {
	if class == nil || class.ClassLikeData().HeritageClauses == nil {
		return nil
	}

	for _, clause := range class.ClassLikeData().HeritageClauses.Nodes {
		if heritage := clause.AsHeritageClause(); heritage.Token == shimast.KindExtendsKeyword &&
			len(heritage.Types.Nodes) > settings.EmptyLength {
			return skipOuter(heritage.Types.Nodes[settings.FirstElement].Expression())
		}
	}

	return nil
}

// projectClass is the class of the project that an expression always stands for: one
// that is written there, or that it names (standsFor); nil for any other. The
// value of this and of new.target can be a class that extends the one around it, and a
// class that is only declared hides what it runs.
func (analyzer *Analyzer) projectClass(expression *shimast.Node) *shimast.Node {
	if expression == nil {
		return nil
	}

	class := analyzer.standsFor(expression)
	if class.Kind == shimast.KindIdentifier {
		class = declarationOf(analyzer.valueSymbol(class))
	}

	if class == nil || !isClass(class) || !analyzer.isProjectFile(sourceFileOf(class)) || isAmbient(class) {
		return nil
	}

	return class
}

// standsFor is the expression or the declaration whose value an expression always
// has: it follows constants, and the members that nothing in the project replaces.
// What it cannot follow stands for itself.
func (analyzer *Analyzer) standsFor(expression *shimast.Node) *shimast.Node {
	return analyzer.followed(expression, map[*shimast.Node]bool{})
}

// followed is standsFor that ends at an expression seen before.
func (analyzer *Analyzer) followed(expression *shimast.Node, seen map[*shimast.Node]bool) *shimast.Node {
	expression = skipOuter(expression)

	for !seen[expression] {
		seen[expression] = true

		next := analyzer.fixedValue(expression, seen)
		if next == nil {
			break
		}

		expression = skipOuter(next)
	}

	return expression
}

// fixedValue is what gives a constant or a member its only value, or nil.
func (analyzer *Analyzer) fixedValue(expression *shimast.Node, seen map[*shimast.Node]bool) *shimast.Node {
	switch expression.Kind {
	case shimast.KindExpressionWithTypeArguments:
		// Low<number> is the class Low.
		return expression.Expression()
	case shimast.KindIdentifier:
		return analyzer.fixedVariable(expression, seen)
	case shimast.KindPropertyAccessExpression, shimast.KindElementAccessExpression:
		if name, known := analyzer.accessedName(expression); known {
			return analyzer.fixedMember(expression.Expression(), name, seen)
		}

		return nil
	default:
		return nil
	}
}

// fixedVariable is what gives a constant its value, or nil.
func (analyzer *Analyzer) fixedVariable(name *shimast.Node, seen map[*shimast.Node]bool) *shimast.Node {
	symbol := analyzer.valueSymbol(name)
	if value := constantInitializer(symbol); value != nil {
		return value
	}

	if element := declarationOf(symbol); element != nil && element.Kind == shimast.KindBindingElement {
		return analyzer.fixedElement(element, seen)
	}

	return nil
}

// fixedElement is the member that a constant takes out of an object with a pattern:
// const { Low } = Shop.
func (analyzer *Analyzer) fixedElement(element *shimast.Node, seen map[*shimast.Node]bool) *shimast.Node {
	variable := element.Parent.Parent
	if !isPlainElement(element) || element.AsBindingElement().DotDotDotToken != nil ||
		variable.Kind != shimast.KindVariableDeclaration || !isConstantDeclaration(variable) ||
		variable.Initializer() == nil {
		return nil
	}

	return analyzer.fixedMember(variable.Initializer(), nameText(keyOfPart(element)), seen)
}

// fixedMember is what a member of an object is declared as, or the value written for
// it, when the object is a namespace, a module, a class or a literal that a constant
// holds, and nothing in the project writes the member. A variable that only has the
// type of such an object can hold another one.
func (analyzer *Analyzer) fixedMember(
	object *shimast.Node, name string, seen map[*shimast.Node]bool,
) *shimast.Node {
	owner := analyzer.followed(object, seen)
	declared := owner

	if owner.Kind == shimast.KindIdentifier {
		declared = declarationOf(analyzer.valueSymbol(owner))
	}

	if declared == nil {
		return nil
	}

	// Nothing can write a member of a module.
	if declared.Kind == shimast.KindSourceFile {
		return analyzer.fixedExport(owner, name)
	}

	if analyzer.isReplacedIn(name, owner) {
		return nil
	}

	switch declared.Kind {
	case shimast.KindModuleDeclaration:
		return analyzer.fixedExport(owner, name)
	case shimast.KindClassDeclaration, shimast.KindClassExpression:
		return analyzer.fixedStatic(declared, name)
	case shimast.KindObjectLiteralExpression:
		return analyzer.fixedProperty(declared, name)
	default:
		return nil
	}
}

// fixedExport is what a namespace or a module declares under a name, or the value of a
// constant there. The members of the library keep their own names (namesLibraryClass).
func (analyzer *Analyzer) fixedExport(module *shimast.Node, name string) *shimast.Node {
	symbol := analyzer.withoutAlias(
		analyzer.checker.GetPropertyOfType(analyzer.checker.GetTypeAtLocation(module), name))
	if symbol == nil || inStandardLibrary(symbol) {
		return nil
	}

	if value := constantInitializer(symbol); value != nil {
		return value
	}

	return symbol.ValueDeclaration()
}

// fixedStatic is the value of a static field of a class.
func (analyzer *Analyzer) fixedStatic(class *shimast.Node, name string) *shimast.Node {
	if hasDecorator(class) {
		return nil
	}

	members := class.Members()

	index := slices.IndexFunc(members, func(member *shimast.Node) bool {
		return member.Kind == shimast.KindPropertyDeclaration && isStatic(member) && analyzer.isWritten(member, name)
	})
	if index < settings.FirstElement {
		return nil
	}

	return members[index].Initializer()
}

// isWritten reports whether a member is written with a name.
func (analyzer *Analyzer) isWritten(member *shimast.Node, name string) bool {
	written, known := analyzer.nameWritten(member.Name())

	return known && written == name
}

// fixedProperty is the value that an object literal gives a member. A spread and a
// name that is not known can give it another one.
func (analyzer *Analyzer) fixedProperty(literal *shimast.Node, name string) *shimast.Node {
	var value *shimast.Node

	for _, property := range literal.Properties() {
		if property.Kind == shimast.KindSpreadAssignment {
			return nil
		}

		written, known := analyzer.nameWritten(property.Name())

		switch {
		case !known:
			return nil
		case written != name:
		case property.Kind == shimast.KindPropertyAssignment:
			value = property.Initializer()
		case property.Kind == shimast.KindShorthandPropertyAssignment:
			value = property.Name()
		default:
			return nil
		}
	}

	return value
}

func constructorOf(class *shimast.Node) *shimast.Node {
	for _, member := range class.Members() {
		if member.Kind == shimast.KindConstructor && member.Body() != nil {
			return member
		}
	}

	return nil
}

func hasFieldValues(class *shimast.Node) bool {
	return slices.ContainsFunc(class.Members(), func(member *shimast.Node) bool {
		return isInstanceField(member) && member.Initializer() != nil
	})
}

// hasDecorator reports whether a decorator stands on a class or on one of its
// members: it can replace the class and the value of a field, and add code
// that runs when an object is made.
func hasDecorator(class *shimast.Node) bool {
	return class.ModifierFlags()&shimast.ModifierFlagsDecorator != noFlags ||
		slices.ContainsFunc(class.Members(), func(member *shimast.Node) bool {
			return member.ModifierFlags()&shimast.ModifierFlagsDecorator != noFlags
		})
}

// constructionEffects is what a construction does. Another constructor can be
// in the place of an inherited one when the prototype of a class is changed.
func (analyzer *Analyzer) constructionEffects(made *construction, declaration *shimast.Node) *functionEffects {
	// Without a constructor the only effects are those of the fields.
	result := noEffects(nil)
	for _, run := range slices.Backward(made.runs) {
		result = analyzer.included(result, run)
	}

	if made.unseen {
		result.include(invisibleEffects(declaration))
	}

	// A function under a name that is not known can be written as the prototype.
	key := memberKey{name: anyName, kind: calledMember}
	if analyzer.hasMember(key) {
		named := analyzer.disturbanceByName(key)
		result.disturbed = result.disturbed.joined(&named)
		result.byLibrary = result.byLibrary.joined(&named)
	}

	return result
}

// included is an effect together with that of another function. The parameters
// are those of the constructor, which comes first.
func (analyzer *Analyzer) included(result *functionEffects, run *shimast.Node) *functionEffects {
	if isClass(run) {
		result.include(analyzer.effectsOf(run))

		return result
	}

	constructor := analyzer.effectsOf(run).copied()
	constructor.include(result)

	return constructor
}

// leavesProject reports whether a class extends one that the project does not
// declare, also through another class.
func (analyzer *Analyzer) leavesProject(class *shimast.Node) bool {
	seen := map[*shimast.Node]bool{}

	for class != nil && !seen[class] {
		seen[class] = true

		base := extendedBy(class)
		if base == nil {
			return false
		}

		class = analyzer.projectClass(base)
	}

	return true
}

// collectInheriting adds the constructor of a class that extends one from
// outside the project: the methods of an array, a promise and a regular
// expression run it for their result.
func (analyzer *Analyzer) collectInheriting(class *shimast.Node) {
	if !analyzer.leavesProject(class) {
		return
	}

	index := analyzer.effects.members

	switch constructor := constructorOf(class); {
	case hasDecorator(class):
		index.inheriting = append(index.inheriting, unknownMember())
	case constructor != nil:
		index.inheriting = append(index.inheriting, projectMember(constructor))
	case hasFieldValues(class):
		index.inheriting = append(index.inheriting, projectMember(class))
	default:
	}
}

// evaluatedClass starts a new epoch where a class is written whose decorators,
// computed names, static fields or static blocks can change something: they
// run there.
func (prover *prover) evaluatedClass(class *shimast.Node) {
	if !prover.analyzer.ownership || !prover.analyzer.evaluationChanges(class) {
		return
	}

	prover.obligateBorrowedDuring(class, "the class "+functionName(class), nil)
	prover.nextEpoch()
}

func (analyzer *Analyzer) evaluationChanges(class *shimast.Node) bool {
	base := extendedBy(class)

	return hasDecorator(class) || base != nil && analyzer.projectClass(base) == nil && !analyzer.namesLibrary(base) ||
		slices.ContainsFunc(class.Members(), analyzer.memberChanges)
}

// memberChanges reports whether the part of a member that runs with the class
// can change something: its computed name, the value of a static field, or a
// static block.
func (analyzer *Analyzer) memberChanges(member *shimast.Node) bool {
	if name := member.Name(); name != nil && name.Kind == shimast.KindComputedPropertyName && analyzer.canChange(name) {
		return true
	}

	switch member.Kind {
	case shimast.KindClassStaticBlockDeclaration:
		return analyzer.canChange(member)
	case shimast.KindPropertyDeclaration:
		return isStatic(member) && member.Initializer() != nil && analyzer.canChange(member.Initializer())
	default:
		return false
	}
}
