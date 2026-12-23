package analyze

import (
	shimast "github.com/microsoft/typescript-go/shim/ast"
)

// containsContract reports whether a type annotation mentions a library
// contract anywhere other than at its top level.
func (analyzer *Analyzer) containsContract(node *shimast.Node) bool {
	found := false

	var visit func(node *shimast.Node)

	visit = func(node *shimast.Node) {
		if found {
			return
		}

		if node.Kind == shimast.KindTypeReference && analyzer.contractOf(node) != nil {
			found = true

			return
		}

		node.ForEachChild(func(node *shimast.Node) bool {
			visit(node)

			return false
		})
	}
	visit(node)

	return found
}
