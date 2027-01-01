package analyze

import (
	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// executeSwitch runs a switch statement: the values of the cases are compared with the tested
// value in their order, with ===, until one is equal, and the default clause is entered when
// none is, wherever it stands. From the clause entered, the clauses run until a path leaves
// them (ECMAScript, CaseBlockEvaluation).
func (prover *prover) executeSwitch(statement *shimast.Node) bool {
	switched := statement.AsSwitchStatement()
	tested := prover.value(switched.Expression)
	base, first := prover.path, len(prover.leaving)
	clauses := switched.CaseBlock.AsCaseBlock().Clauses.Nodes
	entries := prover.clauseEntries(switched, clauses, tested)

	var (
		fallen  []leftPath
		exposed []exposure
	)

	for index, clause := range clauses {
		start := len(prover.exposures)
		prover.goOnWith(base, append([]leftPath{entries.clauses[index]}, fallen...))

		fallen = nil
		if !prover.executeStatements(clause.Statements()) {
			fallen = []leftPath{prover.pathHere(nil)}
		}

		if fallen == nil {
			exposed = append(exposed, prover.takeExposuresBack(start)...)
		}
	}

	exposeAgain(exposed)

	ends := append(prover.takenTo(statement, first), fallen...)
	if entries.none != nil {
		ends = append(ends, *entries.none)
	}

	if len(ends) == settings.EmptyLength {
		prover.path = base

		return true
	}

	prover.goOnWith(base, ends)

	return false
}

// switchEntries are the paths that enter each clause of a switch statement, and the one that
// enters none, or nil when there is a default clause.
type switchEntries struct {
	none    *leftPath
	clauses []leftPath
}

func (prover *prover) clauseEntries(
	switched *shimast.SwitchStatement, clauses []*shimast.Node, tested value,
) switchEntries {
	entries, standard := make([]leftPath, len(clauses)), notFound

	for index, clause := range clauses {
		if clause.Kind == shimast.KindDefaultClause {
			standard = index

			continue
		}

		label := clause.Expression()
		equals := prover.strictlyEquals(switched.Expression, label, tested, prover.value(label))
		path := prover.path
		prover.path = appendTerm(path, equals)
		entries[index] = prover.pathHere(nil)
		prover.path = appendTerm(path, smt.Not(equals))
	}

	none := prover.pathHere(nil)
	if standard == notFound {
		return switchEntries{clauses: entries, none: &none}
	}

	entries[standard] = none

	return switchEntries{clauses: entries, none: nil}
}

// strictlyEquals is whether the value of an expression is === that of another one.
func (prover *prover) strictlyEquals(left, right *shimast.Node, first, second value) smt.Term {
	if comparison, found := undefinedComparison(shimast.KindEqualsEqualsEqualsToken, first, second); found {
		return comparison
	}

	if !first.isScalar() || !second.isScalar() {
		return prover.opaqueValue(smt.Boolean,
			"whether "+nodeText(prover.file, left)+" is "+nodeText(prover.file, right)).term
	}

	prover.compareLengths(first.term, second.term)

	return strictEqualValues(first, second)
}

// executeLabeled runs a statement with a label, which a break can leave.
func (prover *prover) executeLabeled(statement *shimast.Node) bool {
	base, first := prover.path, len(prover.leaving)
	ended := prover.endOf(func() bool { return prover.executeStatement(statement.AsLabeledStatement().Statement) })

	return prover.goOnAfter(statement, base, first, ended)
}
