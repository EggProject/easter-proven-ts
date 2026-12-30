package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"
)

// TypeScript takes the code behind some statements for one that never runs, only because a type
// says so: behind a call of a function that is declared to give never or that asserts, and behind
// a switch without default whose cases name every value of a type. What it narrows there is as
// certain as that type.

// endsByType reports whether such a statement stands where a name can be tested: in the function
// around its declaration, or in the whole file of the name when no function is around it or when
// the name is imported.
func (analyzer *Analyzer) endsByType(declaration, name *shimast.Node) bool {
	file := sourceFileOf(name)
	around := enclosingFunction(declaration)

	return slices.ContainsFunc(analyzer.believedEndsIn(file), func(end *shimast.Node) bool {
		return around == nil || sourceFileOf(declaration) != file || isInside(end, around)
	})
}

// believedEndsIn are these statements of a file, looked up once.
func (analyzer *Analyzer) believedEndsIn(file *shimast.SourceFile) []*shimast.Node {
	if known, found := analyzer.believedEnds[file]; found {
		return known
	}

	var ends []*shimast.Node

	var read func(node *shimast.Node) bool

	read = func(node *shimast.Node) bool {
		if analyzer.isBelievedEnd(node) {
			ends = append(ends, node)
		}

		node.ForEachChild(read)

		return false
	}
	file.AsNode().ForEachChild(read)

	analyzer.believedEnds[file] = ends

	return ends
}

func (analyzer *Analyzer) isBelievedEnd(node *shimast.Node) bool {
	switch node.Kind {
	case shimast.KindSwitchStatement:
		return !slices.ContainsFunc(switchClauses(node), func(clause *shimast.Node) bool {
			return clause.Kind == shimast.KindDefaultClause
		})
	case shimast.KindCallExpression:
		return standsAlone(node) && analyzer.endsOrAsserts(node)
	default:
		return false
	}
}

// standsAlone reports whether nothing takes the result of a call.
func standsAlone(call *shimast.Node) bool {
	parent := outerParent(call).parent

	return parent.Kind == shimast.KindExpressionStatement || parent.Kind == shimast.KindBinaryExpression &&
		parent.AsBinaryExpression().OperatorToken.Kind == shimast.KindCommaToken
}

func (analyzer *Analyzer) endsOrAsserts(call *shimast.Node) bool {
	if analyzer.checker.GetTypeAtLocation(call).Flags()&shimchecker.TypeFlagsNever != noFlags {
		return true
	}

	signature := analyzer.checker.GetResolvedSignature(call)

	return signature != nil && signature.Declaration() != nil && predicateOf(signature.Declaration()) != nil
}

func switchClauses(statement *shimast.Node) []*shimast.Node {
	return statement.AsSwitchStatement().CaseBlock.AsCaseBlock().Clauses.Nodes
}
