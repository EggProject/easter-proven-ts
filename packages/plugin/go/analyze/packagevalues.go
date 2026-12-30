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
	// numbers are the parameters of the type number.
	numbers []smt.Term
	state   *sharedMap[*shimast.Symbol, packageValue]
	// stored are the variables that were ever in the state, by their names.
	stored map[string][]*shimast.Symbol
	// returns are the values that the function gives, in the order of the code.
	returns []packageReturn
	// failures are the questions that the solver did not answer and that no message has yet.
	failures []*decidedReturn
	// doubts has an unknown boolean behind the first form that can throw, never end or leave
	// in a way that is not followed. The code behind it can be out of reach, so nothing
	// is disproved there. What is proven there holds in every run that gets there. A second
	// one would say nothing more.
	doubts []smt.Term
	// repeated is above 0 in code that can have run before or stopped at any point: a
	// loop, a labelled statement, a switch and a try statement.
	repeated int
}

// newPackageEvaluator makes the evaluator of a function of a package.
func newPackageEvaluator(packaged *Analyzer, code *shimast.Node, function *packageFunction) *packageEvaluator {
	evaluator := &packageEvaluator{
		analyzer: packaged, function: code, nested: map[string]bool{}, numbers: nil, returns: nil, doubts: nil,
		failures: nil,
		repeated: notRepeated, stored: map[string][]*shimast.Symbol{},
		prover: packaged.newProver(
			sourceFileOf(code), cmp.Or(function.member, function.name)+" of the package "+function.packageName, code,
		),
		state: newSharedMap[*shimast.Symbol, packageValue](),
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
	if len(evaluator.doubts) > settings.EmptyLength {
		return
	}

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

// skip forgets what a form assigns that the evaluator does not follow, and gives an
// unknown value. The form can throw.
func (evaluator *packageEvaluator) skip(node *shimast.Node) packageValue {
	evaluator.forget(node)
	evaluator.doubt()

	return evaluator.unknown(node)
}

// skipArguments gives an unknown value for a call whose callee was followed already.
func (evaluator *packageEvaluator) skipArguments(call *shimast.Node) packageValue {
	for _, argument := range call.Arguments() {
		evaluator.forget(argument)
	}

	evaluator.doubt()

	return evaluator.unknown(call)
}

// forget makes every variable that a node assigns or declares unknown.
func (evaluator *packageEvaluator) forget(node *shimast.Node) {
	for name := range evaluator.analyzer.assignedNames(node) {
		for _, symbol := range evaluator.stored[name] {
			evaluator.state.remove(symbol)
		}
	}

	evaluator.forgetDeclared(node)
}

// forgetDeclared makes the variables that a node declares unknown. JavaScript can use a
// variable of var in front of its only declaration, which then writes it again.
func (evaluator *packageEvaluator) forgetDeclared(node *shimast.Node) {
	switch node.Kind {
	case shimast.KindVariableDeclaration, shimast.KindBindingElement:
		if name := node.Name(); name != nil && name.Kind == shimast.KindIdentifier {
			evaluator.state.remove(evaluator.analyzer.checker.GetSymbolAtLocation(name))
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

	if name := symbol.Name(); !slices.Contains(evaluator.stored[name], symbol) {
		evaluator.stored[name] = append(evaluator.stored[name], symbol)
	}

	evaluator.state.set(symbol, stored)
}

// isLocal reports whether every declaration of a variable is inside of the function.
func (evaluator *packageEvaluator) isLocal(symbol *shimast.Symbol) bool {
	return len(symbol.Declarations()) > settings.EmptyLength &&
		!slices.ContainsFunc(symbol.Declarations(), func(declaration *shimast.Node) bool {
			return !isInside(declaration.Parent, evaluator.function)
		})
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

// branches runs one of two pieces of code by a condition and joins what they leave. A piece
// that a constant condition excludes does not run.
func (evaluator *packageEvaluator) branches(
	node *shimast.Node, condition smt.Term, whenTrue, whenFalse func() packageValue,
) packageValue {
	switch condition.Text {
	case settings.TrueText:
		return whenTrue()
	case settings.FalseText:
		return whenFalse()
	default:
	}

	before := evaluator.state.copied()
	left := whenTrue()
	afterLeft := evaluator.state

	evaluator.state = before
	right := whenFalse()

	evaluator.state = evaluator.mergedState(node, condition, afterLeft, evaluator.state)

	return evaluator.merged(node, condition, left, right)
}

// mergedState joins the variables after two branches. One that is unknown after a branch
// is unknown. Only those that a branch has changed are visited.
func (evaluator *packageEvaluator) mergedState(
	node *shimast.Node, condition smt.Term, whenTrue, whenFalse *sharedMap[*shimast.Symbol, packageValue],
) *sharedMap[*shimast.Symbol, packageValue] {
	joined := whenTrue.copied()

	for symbol, values := range whenTrue.differences(whenFalse) {
		if values.left != nil && values.right != nil {
			joined.set(symbol, evaluator.merged(node, condition, *values.left, *values.right))
		} else {
			joined.remove(symbol)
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
