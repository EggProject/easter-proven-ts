package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// A part that only an index signature gives is there when the code found its key, also without a read of it:
// name in names, Object.hasOwn(names, name), and each key that a loop or a callback gets from
// Object.keys(names).

// believeKey assumes that the part of an object under a key is there when answer holds.
func (prover *prover) believeKey(object, key *shimast.Node, answer smt.Term) {
	name, isNameKnown := prover.nameIn(key)
	if !isNameKnown || !prover.analyzer.indexesPresent(object) {
		return
	}

	part, isSteady := prover.partKeyUnder(object, name)
	if !isSteady {
		return
	}

	label := nodeText(prover.file, object) + "[" + nodeText(prover.file, key) + "]"

	read, found := prover.partIn(part, unknownValue)
	if !found {
		read = unknownValue()
		read = read.withAbsent(prover.opaqueValue(smt.Boolean, label+absentSuffix+uncheckedReason).term)
		prover.partReads[part] = read
	}

	if read.mayBeAbsent() {
		prover.assume([]smt.Term{implies(answer, smt.Not(*read.absent))}, label+": its key was found")
	}
}

// indexesPresent reports whether an object has an index signature, and none of its signatures allows undefined
// under a key that is there.
func (analyzer *Analyzer) indexesPresent(object *shimast.Node) bool {
	var types []*shimchecker.Type

	for _, part := range typeParts(analyzer.checker.GetTypeAtLocation(object)) {
		for _, signature := range shimchecker.Checker_getIndexInfosOfType(analyzer.checker, part) {
			types = append(types, signature.ValueType())
		}
	}

	return len(types) > settings.EmptyLength &&
		!slices.ContainsFunc(types, func(held *shimchecker.Type) bool {
			return held.Flags()&shimchecker.TypeFlagsAnyOrUnknown != noFlags || analyzer.mayBeUndefined(held)
		})
}

// believeFoundKey is believeKey for name in names.
func (prover *prover) believeFoundKey(expression *shimast.BinaryExpression, answer value) {
	if expression.OperatorToken.Kind == shimast.KindInKeyword {
		prover.believeKey(expression.Right, expression.Left, answer.term)
	}
}

// believeOwnKey is believeKey for Object.hasOwn(names, name) and names.hasOwnProperty(name).
func (prover *prover) believeOwnKey(call, callee, declaration *shimast.Node, answer value) {
	if !answer.isScalar() || answer.term.Sort != smt.Boolean || !isStandardDeclaration(declaration) {
		return
	}

	if asked := askedKeyOf(call, callee, standardFunctionOf(declaration)); asked != nil {
		prover.believeKey(asked.object, asked.key, answer.term)
	}
}

// askedKey is an object and the key for which a call asks it.
type askedKey struct {
	object, key *shimast.Node
}

// askedKeyOf is the askedKey of a call of a function of the library, or nil.
func askedKeyOf(call, callee *shimast.Node, function standardFunction) *askedKey {
	const objectAndKey = 2

	arguments := call.Arguments()

	switch function {
	case standardFunction{owner: objectConstructor, name: "hasOwn"}:
		if len(arguments) == objectAndKey {
			return &askedKey{object: arguments[settings.FirstElement], key: arguments[singleArgument]}
		}
	case standardFunction{owner: objectTypeName, name: "hasOwnProperty"}:
		if len(arguments) == singleArgument && isMemberAccess(callee) {
			return &askedKey{object: callee.Expression(), key: arguments[settings.FirstElement]}
		}
	default:
	}

	return nil
}

// believeLoopKey is believeKey for the variable of a loop over the keys of an object, in each round of it.
func (prover *prover) believeLoopKey(statement *shimast.Node) {
	if !isKeyLoop(statement) {
		return
	}

	loop := statement.AsForInOrOfStatement()

	listed := loop.Expression
	if statement.Kind == shimast.KindForOfStatement {
		listed = prover.analyzer.listedByKeys(loop.Expression)
	}

	name := loopVariable(loop.Initializer)
	if name == nil || listed == nil || prover.analyzer.canChange(statement) ||
		namesOneOf(listed, prover.analyzer.assignedNames(statement)) {
		return
	}

	if symbol := prover.symbolOf(name); symbol != nil && !prover.state.has(symbol) {
		prover.state.set(symbol, prover.opaqueOf(name, name.Text()))
	}

	prover.believeKey(listed, name, smt.BooleanLiteral(true))
}

// isKeyLoop reports whether a statement is a loop that can go over the keys of an object.
func isKeyLoop(statement *shimast.Node) bool {
	return statement.Kind == shimast.KindForInStatement ||
		statement.Kind == shimast.KindForOfStatement && !isForAwait(statement)
}

// believeCallbackKey is believeKey for the first parameter of a callback that Object.keys(names).map(...)
// and the other methods of an array run with each key.
func (prover *prover) believeCallbackKey(callback *shimast.Node) {
	parameters := callback.Parameters()

	listed := prover.analyzer.listedForCallback(callback)
	if listed == nil || len(parameters) == settings.EmptyLength ||
		parameters[settings.FirstElement].Name().Kind != shimast.KindIdentifier ||
		prover.analyzer.canChange(callback) || namesOneOf(listed, prover.analyzer.assignedAnywhere(callback)) {
		return
	}

	prover.believeKey(listed, parameters[settings.FirstElement].Name(), smt.BooleanLiteral(true))
}

// listedForCallback is the object whose keys a method of an array gives to a callback, or nil.
func (analyzer *Analyzer) listedForCallback(callback *shimast.Node) *shimast.Node {
	argument := outside(callback)

	call := argument.Parent
	if !isFunctionExpression(callback) || call == nil || call.Kind != shimast.KindCallExpression ||
		slices.Index(call.Arguments(), argument) != settings.FirstElement || !analyzer.callsStandardLibrary(call) {
		return nil
	}

	callee := skipOuter(call.Expression())
	methods := []string{
		mapMethod, filterMethod, flatMapMethod, findMethod, findLastMethod, forEachMethod, everyMethod,
		someMethod, "findIndex", "findLastIndex",
	}

	if callee.Kind != shimast.KindPropertyAccessExpression || !slices.Contains(methods, callee.Name().Text()) {
		return nil
	}

	return analyzer.listedByKeys(callee.Expression())
}

// listedByKeys is the object whose keys Object.keys(names) lists, or nil for any other expression.
func (analyzer *Analyzer) listedByKeys(list *shimast.Node) *shimast.Node {
	call := skipOuter(list)
	if call.Kind != shimast.KindCallExpression || len(call.Arguments()) != singleArgument ||
		isSpread(call.Arguments()[settings.FirstElement]) {
		return nil
	}

	signature := analyzer.checker.GetResolvedSignature(call)
	if signature == nil || signature.Declaration() == nil || !isStandardDeclaration(signature.Declaration()) ||
		standardFunctionOf(signature.Declaration()) != (standardFunction{owner: objectConstructor, name: keysMethod}) {
		return nil
	}

	return call.Arguments()[settings.FirstElement]
}

// namesOneOf reports whether an expression names one of the variables.
func namesOneOf(expression *shimast.Node, names map[string]bool) bool {
	return expression.Kind == shimast.KindIdentifier && names[expression.Text()] ||
		expression.ForEachChild(func(child *shimast.Node) bool { return namesOneOf(child, names) })
}
