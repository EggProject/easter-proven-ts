package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// evolvedType is the type of a list that starts as [] without an annotation. TypeScript takes
// the types of its elements from what is put into it, and so does the plugin, with their
// conditions. It is nil when one of them is not known, or when nothing is put into it.
func (prover *prover) evolvedType(declaration *shimast.Node) *shape {
	name := declaration.Name()
	if name.Kind != shimast.KindIdentifier || declaration.Symbol() == nil {
		return nil
	}

	var added []*shimast.Node
	for _, mention := range prover.analyzer.mentionsOf(declaration.Symbol(), name) {
		added = append(added, addedToList(mention)...)
	}

	elements := make([]*shape, settings.EmptyLength, len(added))
	for _, expression := range added {
		elements = append(elements, prover.typeOfElement(expression))
	}

	if len(elements) == settings.EmptyLength || slices.Contains(elements, nil) {
		return nil
	}

	return prover.analyzer.newList(prover.analyzer.unionOf(prover.analyzer.differentElements(elements)))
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
