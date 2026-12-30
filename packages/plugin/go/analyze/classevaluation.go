package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
)

// evaluatedClass evaluates the expressions that run where a class is written, in the
// order of ECMAScript (ClassDefinitionEvaluation): the decorators of the class, what it
// extends, and the decorators and the computed name of each member. The values of its
// static fields and its static blocks have a proof of their own; what these assign counts
// as assigned by a nested function (scopeNames). A new epoch starts when the class can
// change something.
func (prover *prover) evaluatedClass(class *shimast.Node) {
	prover.decorators(class)

	if base := extendedBy(class); base != nil {
		prover.value(base)
	}

	for _, member := range class.Members() {
		prover.decorators(member)

		if name := member.Name(); name != nil {
			prover.implicitName(name)
		}
	}

	if !prover.analyzer.ownership || !prover.analyzer.evaluationChanges(class) {
		return
	}

	prover.obligateBorrowedDuring(class, "the class "+functionName(class), nil)
	prover.runsElsewhere(unseenRun())
}

// decorators evaluates the expressions of the decorators of a class, of a member or of its
// parameters.
func (prover *prover) decorators(decorated *shimast.Node) {
	for _, decorator := range decorated.Decorators() {
		prover.value(decorator.Expression())
	}

	if shimast.IsFunctionLike(decorated) {
		for _, parameter := range decorated.Parameters() {
			prover.decorators(parameter)
		}
	}
}

func (analyzer *Analyzer) evaluationChanges(class *shimast.Node) bool {
	base := extendedBy(class)

	return hasDecorator(class) || base != nil && !analyzer.extendsSeen(base) ||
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

// extendsSeen reports whether an expression after extends only names a class. Making the
// class that extends it reads the prototype of the base, and runs no other code of it.
func (analyzer *Analyzer) extendsSeen(base *shimast.Node) bool {
	return analyzer.projectClass(base) != nil || analyzer.namesClass(base) || analyzer.namesLibrary(base)
}
