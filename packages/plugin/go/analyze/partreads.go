package analyze

import (
	"strconv"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"
)

// An index signature says nothing about a key that is not there, so nobody knows whether such a part is
// there. But two reads of it give the same value while nothing was written between them:
// if (names[key] !== undefined) { use(names[key]); }.

// partKey names a part that is read: the object or the variable at its start, the names and the values of
// the keys that lead to it, and the epoch of the read, in which no object changed.
type partKey struct {
	object   *identity
	variable *shimast.Symbol
	path     string
	// isDeep is set when other objects stand between the start and the part.
	isDeep bool
	epoch  int
}

// readAgain is a read of a part that may not be there, or the value of an earlier read of the same one.
func (prover *prover) readAgain(node *shimast.Node, fresh func() value) value {
	key, isSteady := prover.partKeyOf(node)
	if !isSteady {
		return fresh()
	}

	earlier, found := prover.partIn(key, fresh)
	if !found {
		earlier = fresh()
		prover.partReads[key] = earlier

		return earlier
	}

	// A test between the two reads can have shown more of the type. Where it shows never, the value that is
	// not there reaches the place.
	sort, isScalar := prover.analyzer.sortOfType(node)
	if !prover.hasNoValue(node) && (isScalar != earlier.isScalar() || isScalar && earlier.term.Sort != sort) {
		return prover.shownAgain(key, earlier, fresh())
	}

	return earlier
}

// shownAgain is a part that was read before, as a later read of it shows it.
func (prover *prover) shownAgain(key partKey, earlier, shown value) value {
	shown.absent = earlier.absent

	if !earlier.isScalar() {
		// Nothing but its absence was known: each read after this one gives the same value.
		prover.partReads[key] = shown
	}

	return shown
}

// in is the key of the same part in another epoch.
func (key partKey) in(epoch int) partKey {
	key.epoch = epoch

	return key
}

// writePart notes that a part is there after a write. It claims nothing else of the value: an accessor can
// give another one than it got.
func (prover *prover) writePart(assigned *shimast.Node, stored value) {
	if !isMemberAccess(assigned) || isDeleted(assigned) || stored.mayBeAbsent() || stored.isUnchecked() {
		return
	}

	if key, isSteady := prover.partKeyOf(assigned); isSteady {
		prover.partReads[key] = prover.opaqueOf(assigned, nodeText(prover.file, assigned))
	}
}

// hasNoValue reports whether TypeScript shows the type never for an expression.
func (prover *prover) hasNoValue(node *shimast.Node) bool {
	return prover.analyzer.checker.GetTypeAtLocation(node).Flags()&shimchecker.TypeFlagsNever != noFlags
}

// partKeyOf is the key of a read, or false when it is not known which object or which name it reads.
func (prover *prover) partKeyOf(node *shimast.Node) (partKey, bool) {
	node = skipOuter(node)
	if !isMemberAccess(node) {
		return prover.partKeyUnder(node, "")
	}

	name, known := prover.nameRead(node)
	if !known {
		return noPartKey(), false
	}

	return prover.partKeyUnder(node.Expression(), name)
}

func noPartKey() partKey {
	return partKey{object: nil, variable: nil, path: "", isDeep: false, epoch: noEpoch}
}

// partKeyUnder is the key of the part with a name in the object that an expression gives.
func (prover *prover) partKeyUnder(object *shimast.Node, name string) (partKey, bool) {
	var path strings.Builder

	path.WriteString(name)

	key := noPartKey()
	node := skipOuter(object)

	for ; isMemberAccess(node); node = skipOuter(node.Expression()) {
		around, known := prover.nameRead(node)
		if !known {
			return key, false
		}

		path.WriteString(around)

		key.isDeep = true
	}

	key.path, key.epoch = path.String(), prover.unchangedSince(prover.epoch)

	if node.Kind != shimast.KindIdentifier && node.Kind != shimast.KindThisKeyword {
		return key, false
	}

	if key.object = identityOf(prover.value(node)); key.object == nil {
		key.variable = prover.steadyVariable(node)
	}

	return key, key.object != nil || key.variable != nil
}

// nameRead is the name that an access reads, or the value of the variable that holds it.
func (prover *prover) nameRead(access *shimast.Node) (string, bool) {
	if access.Kind == shimast.KindPropertyAccessExpression {
		return strconv.Quote(access.Name().Text()), true
	}

	return prover.nameIn(access.AsElementAccessExpression().ArgumentExpression)
}

// nameIn is nameRead for the expression of a key.
func (prover *prover) nameIn(key *shimast.Node) (string, bool) {
	key = skipOuter(key)

	switch key.Kind {
	case shimast.KindStringLiteral, shimast.KindNumericLiteral, shimast.KindNoSubstitutionTemplateLiteral:
		return strconv.Quote(nameText(key)), true
	case shimast.KindIdentifier:
		if held := prover.value(key); held.isScalar() && !held.mayBeAbsent() {
			return "[" + held.term.Text + "]", true
		}
	default:
	}

	return "", false
}

// steadyVariable is the variable that an expression names when it has one value wherever the scope reads
// it, or nil: the variable of a loop or of a function that the scope calls has another one each time.
func (prover *prover) steadyVariable(node *shimast.Node) *shimast.Symbol {
	if node.Kind == shimast.KindThisKeyword {
		if functionAround(node) != prover.scope {
			return nil
		}

		return prover.symbolOf(node)
	}

	symbol := prover.analyzer.valueSymbol(node)
	if symbol == nil || symbol.ValueDeclaration() == nil || !prover.getsOneValue(symbol, node.Text()) ||
		!prover.runsOnce(symbol.ValueDeclaration()) {
		return nil
	}

	return symbol
}

// getsOneValue reports whether a variable is a constant, or a parameter that nothing assigns.
func (prover *prover) getsOneValue(symbol *shimast.Symbol, name string) bool {
	declaration := symbol.ValueDeclaration()
	isParameter := declaration.Kind == shimast.KindParameter && declaration.Parent.Body() != nil

	return isConstant(symbol) || isParameter && !prover.analyzer.assignedAnywhere(declaration.Parent)[name]
}

// runsOnce reports whether a declaration runs at most once while the scope runs.
func (prover *prover) runsOnce(declaration *shimast.Node) bool {
	for around := declaration.Parent; around != nil; around = around.Parent {
		if around == prover.scope {
			return true
		}

		if isLoop(around) || shimast.IsFunctionLike(around) {
			return isInside(prover.scope, around)
		}
	}

	return true
}

// unchangedSince is the epoch since which no object changed when a branch came to an epoch: one that begins
// where another one began has the values of that start.
func (prover *prover) unchangedSince(epoch int) int {
	for {
		change := prover.changes[epoch]
		if change == nil || change.joined == nil || change.joined.whenTrue != change.joined.whenFalse {
			return epoch
		}

		epoch = change.joined.whenTrue
	}
}
