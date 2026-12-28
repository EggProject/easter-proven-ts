package analyze

import (
	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// A list that starts as [] without an annotation has no written type. TypeScript takes the
// types of its elements from what is put into it, and so does the plugin, with their
// conditions. An element can come out of the list itself, or out of another one that this one
// is put into, so these types are worked out as those of a variable with several values.

// elementsPut are the expressions put into a list as values of its declaration.
func (prover *prover) elementsPut(declaration *shimast.Node) []storedValue {
	added := prover.putInto(declaration)
	values := make([]storedValue, settings.EmptyLength, len(added))

	for _, expression := range added {
		values = append(values, storedValue{expression: expression, target: nil, isInitial: false, isElement: true})
	}

	return values
}

// putInto are the expressions that the places naming a list put into it.
func (prover *prover) putInto(list *shimast.Node) []*shimast.Node {
	mentions := prover.analyzer.mentionsOf(list.Symbol(), list.Name())
	added := make([]*shimast.Node, settings.EmptyLength, len(mentions))

	for _, mention := range mentions {
		added = append(added, addedToList(mention)...)
	}

	return added
}

// evolvingList is the declaration of such a list that an expression names, or nil.
func (prover *prover) evolvingList(expression *shimast.Node) *shimast.Node {
	name := skipOuter(expression)
	if name.Kind != shimast.KindIdentifier {
		return nil
	}

	symbol := prover.symbolOf(name)
	if symbol == nil || len(symbol.Declarations()) != singleDeclaration {
		return nil
	}

	declaration := symbol.Declarations()[settings.FirstElement]
	if !startsEmpty(declaration) {
		return nil
	}

	return declaration
}

// startsEmpty reports whether a declaration is that of such a constant list.
func startsEmpty(declaration *shimast.Node) bool {
	return declaration.Kind == shimast.KindVariableDeclaration && declaration.Type() == nil &&
		isConstantDeclaration(declaration) && declaration.Initializer() != nil &&
		declaration.Name().Kind == shimast.KindIdentifier && isEmptyLiteral(declaration.Initializer())
}

// addedToList are the expressions that a place naming a list puts into it: the arguments of push
// and unshift, and what is stored under a key.
func addedToList(mention *shimast.Node) []*shimast.Node {
	access := outerParent(mention).parent

	switch access.Kind {
	case shimast.KindPropertyAccessExpression:
		return addedByMethod(access)
	case shimast.KindElementAccessExpression:
		if stored, written := writtenValue(access); written && stored != nil {
			return []*shimast.Node{stored}
		}
	default:
	}

	return nil
}

// addedByMethod are the arguments of a call of push or unshift.
func addedByMethod(access *shimast.Node) []*shimast.Node {
	call := outerParent(access)
	if call.parent.Kind != shimast.KindCallExpression || call.parent.Expression() != call.child {
		return nil
	}

	switch access.Name().Text() {
	case pushMethod, unshiftMethod:
		return call.parent.Arguments()
	default:
		return nil
	}
}
