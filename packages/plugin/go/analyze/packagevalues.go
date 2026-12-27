package analyze

import (
	"cmp"
	"maps"
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// packageKind says what is known of a value in the code of a package beside its number,
// text or boolean.
type packageKind int

const (
	// unknownKind is a value that is a number, text or boolean, undefined, or not known.
	unknownKind packageKind = iota
	nullKind
	// objectKind is an object, an array or a function: true in a condition, and equal to
	// no number, text or boolean.
	objectKind
)

// packageValue is a value in the code of a package. No type says what it is: only the
// form of the code that made it does.
type packageValue struct {
	*value

	// what describes a value that is not known.
	what string
	kind packageKind
}

func known(current value) packageValue {
	return packageValue{value: &current, kind: unknownKind, what: ""}
}

func knownTerm(term smt.Term) packageValue { return known(scalarValue(term)) }

func ofKind(kind packageKind) packageValue {
	nothing := unknownValue()

	return packageValue{value: &nothing, kind: kind, what: ""}
}

// isUnknown reports whether nothing is known of a value.
func (current *packageValue) isUnknown() bool {
	return current.kind == unknownKind && !current.isScalar() && !current.mayBeAbsent()
}

// isPresent reports whether a value is a number, text or boolean and never undefined.
func (current *packageValue) isPresent() bool { return current.isScalar() && !current.mayBeAbsent() }

// described names a value that no number, text or boolean shows, for a message.
func (current *packageValue) described() string {
	switch current.kind {
	case nullKind:
		return " null"
	case objectKind:
		return " (an object, an array or a function)"
	default:
		return ""
	}
}

// packageEvaluator follows the code of one function of a package and collects what it
// gives. It knows nothing but the forms it names: every other form makes an unknown
// value, and everything that the form assigns is unknown afterwards.
type packageEvaluator struct {
	analyzer *Analyzer
	// prover makes the variables of the solver and keeps the facts about them.
	prover   *prover
	function *shimast.Node
	// nested are the names that a function inside of the function assigns: it can run
	// at any time, so they are never known.
	nested map[string]bool
	state  map[*shimast.Symbol]packageValue
	// returns are the values that the function gives, in the order of the code.
	returns []packageReturn
	// doubts are unknown booleans, one for each form that can throw, never end or leave
	// in a way that is not followed. The code behind it can be out of reach, so nothing
	// is disproved there. What is proven there holds in every run that gets there.
	doubts []smt.Term
	// repeated is above 0 in code that can have run before or stopped at any point: a
	// loop, a labelled statement, a switch and a try statement.
	repeated int
}

// newPackageEvaluator makes the evaluator of a function of a package.
func newPackageEvaluator(packaged *Analyzer, code *shimast.Node, function *packageFunction) *packageEvaluator {
	evaluator := &packageEvaluator{
		analyzer: packaged, function: code, nested: map[string]bool{}, returns: nil, doubts: nil,
		repeated: notRepeated,
		prover: packaged.newProver(
			sourceFileOf(code), cmp.Or(function.member, function.name)+" of the package "+function.packageName, code,
		),
		state: map[*shimast.Symbol]packageValue{},
	}

	var visit func(node *shimast.Node) bool

	visit = func(node *shimast.Node) bool {
		if shimast.IsFunctionLike(node) || isClass(node) {
			maps.Copy(evaluator.nested, namesAssignedAnywhere([]*shimast.Node{node}))
		} else {
			node.ForEachChild(visit)
		}

		return false
	}
	code.ForEachChild(visit)

	return evaluator
}

// doubt notes that the code behind this place can be out of reach.
func (evaluator *packageEvaluator) doubt() {
	reached := evaluator.prover.opaqueValue(smt.Boolean, "whether the code before runs to its end").term
	evaluator.doubts = append(evaluator.doubts, reached)
}

// unknown is a value of which nothing is known.
func (evaluator *packageEvaluator) unknown(node *shimast.Node) packageValue {
	given := ofKind(unknownKind)
	given.what = nodeText(evaluator.prover.file, node)

	return given
}

// opaque is an unknown value of a sort that the form of the code guarantees.
func (evaluator *packageEvaluator) opaque(node *shimast.Node, sort smt.Sort) packageValue {
	return known(evaluator.prover.opaqueValue(sort, nodeText(evaluator.prover.file, node)))
}

// bounded is a value, or an unknown one of the same sort when its formula is long. A
// formula holds the ones that it is made of, so each if statement that changes a variable
// can double it, and each operator of a chain such as a || b || c.
// SHORTCUT: the long value is forgotten; when a function of a real package gets there, give
// the value a variable of the solver with an equation (Flanagan, Saxe, POPL 2001).
func (evaluator *packageEvaluator) bounded(node *shimast.Node, made packageValue) packageValue {
	switch {
	case len(made.term.Text)+len(absentTerm(*made.value).Text) <= settings.LongestPackageFormula:
		return made
	case made.isPresent():
		return evaluator.opaque(node, made.term.Sort)
	default:
		return evaluator.unknown(node)
	}
}

// skip forgets what a form assigns that the evaluator does not follow, and gives an
// unknown value. The form can throw.
func (evaluator *packageEvaluator) skip(node *shimast.Node) packageValue {
	evaluator.forget(node)
	evaluator.doubt()

	return evaluator.unknown(node)
}

// forget makes every variable that a node assigns or declares unknown.
func (evaluator *packageEvaluator) forget(node *shimast.Node) {
	assigned := evaluator.analyzer.assignedNames(node)
	maps.DeleteFunc(evaluator.state, func(symbol *shimast.Symbol, _ packageValue) bool {
		return assigned[symbol.Name()]
	})
	evaluator.forgetDeclared(node)
}

// forgetDeclared makes the variables that a node declares unknown. JavaScript can use a
// variable of var in front of its only declaration, which then writes it again.
func (evaluator *packageEvaluator) forgetDeclared(node *shimast.Node) {
	switch node.Kind {
	case shimast.KindVariableDeclaration, shimast.KindBindingElement:
		if name := node.Name(); name != nil && name.Kind == shimast.KindIdentifier {
			delete(evaluator.state, evaluator.analyzer.checker.GetSymbolAtLocation(name))
		}
	default:
	}

	node.ForEachChild(func(child *shimast.Node) bool {
		evaluator.forgetDeclared(child)

		return false
	})
}

// store gives a variable of the function a value. A variable of the module can be
// changed by every call, so it stays unknown.
func (evaluator *packageEvaluator) store(name *shimast.Node, stored packageValue) {
	symbol := evaluator.analyzer.checker.GetSymbolAtLocation(name)
	if symbol == nil || evaluator.nested[name.Text()] || !evaluator.isLocal(symbol) {
		return
	}

	evaluator.state[symbol] = stored
}

// isLocal reports whether every declaration of a variable is inside of the function.
func (evaluator *packageEvaluator) isLocal(symbol *shimast.Symbol) bool {
	return len(symbol.Declarations()) > settings.EmptyLength &&
		!slices.ContainsFunc(symbol.Declarations(), func(declaration *shimast.Node) bool {
			return !isInside(declaration, evaluator.function)
		})
}

// isInside reports whether a node stands in another one.
func isInside(node, around *shimast.Node) bool {
	for node = node.Parent; node != nil; node = node.Parent {
		if node == around {
			return true
		}
	}

	return false
}

// merged is whenTrue when a condition holds, and whenFalse otherwise.
func (evaluator *packageEvaluator) merged(
	node *shimast.Node, condition smt.Term, whenTrue, whenFalse packageValue,
) packageValue {
	switch condition.Text {
	case settings.TrueText:
		return whenTrue
	case settings.FalseText:
		return whenFalse
	default:
	}

	switch {
	case whenTrue.kind != unknownKind && whenTrue.kind == whenFalse.kind:
		return whenTrue
	case whenTrue.kind != unknownKind || whenFalse.kind != unknownKind:
		return evaluator.unknown(node)
	default:
		return evaluator.mergedParts(node, condition, whenTrue, whenFalse)
	}
}

// mergedParts is merged for two numbers, texts or booleans, or undefined.
func (evaluator *packageEvaluator) mergedParts(
	node *shimast.Node, condition smt.Term, left, right packageValue,
) packageValue {
	switch {
	case left.isUnknown() || right.isUnknown():
		return evaluator.unknown(node)
	case isUndefined(*left.value) && isUndefined(*right.value):
		return left
	case isUndefined(*left.value):
		return known(right.withAbsent(condition))
	case isUndefined(*right.value):
		return known(left.withAbsent(smt.Not(condition)))
	case left.term.Sort != right.term.Sort:
		return evaluator.unknown(node)
	default:
		return known(mergeOfTruth(condition, *left.value, *right.value))
	}
}

// mergeOfTruth is mergeValue, with a shorter formula for a || b and a && b of two booleans,
// where one of the two values is the condition: a long chain of them stays short.
func mergeOfTruth(condition smt.Term, left, right value) value {
	if left.term.Sort != smt.Boolean || left.mayBeAbsent() || right.mayBeAbsent() {
		return mergeValue(condition, left, right)
	}

	switch condition.Text {
	case left.term.Text:
		return scalarValue(smt.Or(left.term, right.term))
	case smt.Not(left.term).Text:
		return scalarValue(smt.And(left.term, right.term))
	default:
		return mergeValue(condition, left, right)
	}
}

// branches runs one of two pieces of code by a condition and joins what they leave.
func (evaluator *packageEvaluator) branches(
	node *shimast.Node, condition smt.Term, whenTrue, whenFalse func() packageValue,
) packageValue {
	before := maps.Clone(evaluator.state)
	left := whenTrue()
	afterLeft := evaluator.state

	evaluator.state = before
	right := whenFalse()

	evaluator.state = evaluator.mergedState(node, condition, afterLeft, evaluator.state)

	return evaluator.merged(node, condition, left, right)
}

// firstComesBefore is what a comparison gives for two values in their order.
const firstComesBefore = -1

// mergedState joins the variables after two branches. One that is unknown after a branch
// is unknown.
func (evaluator *packageEvaluator) mergedState(
	node *shimast.Node, condition smt.Term, whenTrue, whenFalse map[*shimast.Symbol]packageValue,
) map[*shimast.Symbol]packageValue {
	joined := map[*shimast.Symbol]packageValue{}

	// A new variable of the solver gets its name by its order.
	symbols := slices.SortedFunc(maps.Keys(whenTrue), func(one, other *shimast.Symbol) int {
		if comesBefore(one.ValueDeclaration(), other.ValueDeclaration()) {
			return firstComesBefore
		}

		return -firstComesBefore
	})

	for _, symbol := range symbols {
		if right, found := whenFalse[symbol]; found {
			joined[symbol] = evaluator.bounded(node, evaluator.merged(node, condition, whenTrue[symbol], right))
		}
	}

	return joined
}

// truth is what a value is as a condition (ECMAScript, ToBoolean).
func (evaluator *packageEvaluator) truth(node *shimast.Node, current packageValue) smt.Term {
	switch {
	case current.kind != unknownKind:
		return smt.BooleanLiteral(current.kind == objectKind)
	case isUndefined(*current.value):
		return smt.BooleanLiteral(false)
	case !current.isScalar():
		return evaluator.opaque(node, smt.Boolean).term
	default:
	}

	isTrue := current.term

	switch current.term.Sort {
	case smt.Float:
		isTrue = smt.And(
			smt.Not(smt.IsNaN(current.term)),
			smt.Not(smt.Compare("===", current.term, smt.Number(settings.Zero))),
		)
	case smt.String:
		isTrue = smt.IsNotEmpty(current.term)
	default:
	}

	if current.mayBeAbsent() {
		return smt.And(smt.Not(*current.absent), isTrue)
	}

	return isTrue
}
