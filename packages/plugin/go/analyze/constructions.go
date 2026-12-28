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
}

// constructionOf is the construction of a new expression whose class has a
// name, or of super(...); nil for another call. TypeScript resolves the call to
// the constructor that is written, and shows neither the fields of the classes
// before it nor those of a class without any.
func (analyzer *Analyzer) constructionOf(node *shimast.Node) *construction {
	class := analyzer.constructedBy(node)
	if class == nil {
		return nil
	}

	result := &construction{runs: nil, library: nil, unseen: false}
	seen := map[*shimast.Node]bool{}

	for class != nil && !seen[class] {
		seen[class] = true
		class = analyzer.constructs(result, class)
	}

	return result
}

// constructs adds what one class runs, and returns the class whose constructor
// runs next, or nil when a constructor written in the project says that or
// none is left.
func (analyzer *Analyzer) constructs(made *construction, class *shimast.Node) *shimast.Node {
	if hasDecorator(class) {
		made.unseen = true

		return nil
	}

	if constructor := constructorOf(class); constructor != nil {
		made.runs = append(made.runs, constructor)

		return nil
	}

	if hasFieldValues(class) {
		made.runs = append(made.runs, class)
	}

	base := extendedBy(class)
	next := analyzer.projectClass(base)

	if base != nil && next == nil {
		made.library = base
		made.unseen = !analyzer.namesLibrary(base)
	}

	return next
}

// constructedBy is the class of the project a call makes an object of, or nil.
func (analyzer *Analyzer) constructedBy(node *shimast.Node) *shimast.Node {
	callee := calleeOf(node)

	switch {
	case callee.Kind == shimast.KindSuperKeyword:
		return analyzer.projectClass(extendedBy(classAround(node)))
	case node.Kind == shimast.KindNewExpression:
		return analyzer.projectClass(callee)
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

// projectClass is the class declaration of the project an expression names, or
// nil. One that is only declared hides what it runs.
func (analyzer *Analyzer) projectClass(name *shimast.Node) *shimast.Node {
	if name == nil || !analyzer.namesClass(name) {
		return nil
	}

	class := analyzer.valueSymbol(name).ValueDeclaration()
	if !analyzer.isProjectFile(sourceFileOf(class)) || isAmbient(class) {
		return nil
	}

	return class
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
	if made.unseen {
		return analyzer.invisibleEffects(declaration)
	}

	// Without a constructor the only effects are those of the fields.
	result := noEffects(nil)
	for _, run := range slices.Backward(made.runs) {
		result = analyzer.included(result, run)
	}

	key := memberKey{name: superName, kind: calledMember}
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

	return hasDecorator(class) || base != nil && !analyzer.namesClass(base) && !analyzer.namesLibrary(base) ||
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
