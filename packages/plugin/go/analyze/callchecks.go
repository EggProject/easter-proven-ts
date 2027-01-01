package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// A function that comes from outside, or that only a declaration describes, has no check of its own. The
// proofs believe its type, so what it gives is checked where the project calls it. A function around the
// given one would check it too, but it would be another value: removeEventListener would not find it.
// This is the transient semantics of gradual typing (https://dl.acm.org/doi/10.1145/3009837.3009849).

// checkGivenResult checks the result of a call of such a function.
func (analyzer *Analyzer) checkGivenResult(edits *fileEdits, call *shimast.Node) {
	result := analyzer.givenResult(call)
	if result == nil || analyzer.isCheckedReturn(call, result) {
		return
	}

	checks := edits.checksOfGiven(result)
	if checks == nil {
		return
	}

	arguments := checks.passed + argumentSeparator +
		javaScriptString("result of "+nodeText(edits.file, functionNamed(call))) + argumentSeparator +
		javaScriptString(analyzer.location(edits.file, call))

	if isInChain(call) {
		arguments += argumentSeparator + settings.TrueText

		edits.continueChain(call)
	}

	edits.insertOpening(call, edits.prefix+checks.helper+"((")
	edits.insertClosing(call, "), "+arguments+settings.CloseParenthesis)
}

// resultChecks are the helper that checks a result, and the checks that it gets.
type resultChecks struct {
	helper string
	passed string
}

// checksOfGiven is nil when the type of a result asks for no check.
func (edits *fileEdits) checksOfGiven(result *returnTypeContracts) *resultChecks {
	parts := edits.splitPromises(result)
	whenLater, whenDirect := edits.checkOfPart(parts.later), edits.checkOfPart(parts.direct)

	if whenLater == "" && whenDirect == "" {
		return nil
	}

	edits.checksGiven = true
	edits.checksResolved = edits.checksResolved || parts.later.kind != shapeNever

	switch {
	case parts.later.kind == shapeNever:
		return &resultChecks{helper: givenHelper, passed: whenDirect}
	case parts.direct.kind == shapeNever:
		return &resultChecks{helper: givenLaterHelper, passed: whenLater}
	default:
		edits.checksEither = true

		return &resultChecks{
			helper: givenEitherHelper,
			passed: checkOrNone(whenLater) + argumentSeparator + checkOrNone(whenDirect),
		}
	}
}

// checkOfPart is the check of a part of a result, or "" when there is no such part or its type asks for none.
func (edits *fileEdits) checkOfPart(part *shape) string {
	if part.kind == shapeNever {
		return ""
	}

	if checker := edits.checkerName(part); checker != "" {
		return edits.prefix + checker
	}

	return ""
}

func checkOrNone(check string) string {
	if check == "" {
		return "() => \"\""
	}

	return check
}

// resultParts are what the promises among the members of a result resolve to, and its other members:
// Promise<number> | number. The type never stands for none of them.
type resultParts struct {
	later  *shape
	direct *shape
}

// splitPromises finds the parts of a result.
func (edits *fileEdits) splitPromises(result *returnTypeContracts) resultParts {
	analyzer := edits.analyzer
	never := analyzer.unionOf(nil)

	switch {
	case result.resolves:
		return resultParts{later: result.shape, direct: never}
	case result.shape.promised != nil:
		return resultParts{later: result.shape.promised, direct: never}
	}

	if split, found := edits.splits[result.shape]; found {
		return split
	}

	var later, direct []*shape

	for _, member := range result.shape.either {
		if member.promised != nil {
			later = append(later, member.promised)
		} else {
			direct = append(direct, member)
		}
	}

	split := resultParts{later: never, direct: result.shape}
	if len(later) > settings.EmptyLength && !slices.ContainsFunc(direct, hasThen) {
		split = resultParts{later: analyzer.unionOf(later), direct: analyzer.unionOf(direct)}
	}

	edits.splits[result.shape] = split

	return split
}

// hasThen reports whether the objects of a type have a method then, as a promise does.
func hasThen(member *shape) bool {
	_, found := member.field(thenName)

	return found
}

// givenResult is what a call gives by the type of a function without a body that the plugin proves, or
// nil.
func (analyzer *Analyzer) givenResult(call *shimast.Node) *returnTypeContracts {
	switch call.Kind {
	case shimast.KindCallExpression, shimast.KindNewExpression, shimast.KindTaggedTemplateExpression:
	default:
		return nil
	}

	declaration := analyzer.functionCalled(call)
	if declaration == nil || !isGiven(declaration) || isStandardDeclaration(declaration) ||
		analyzer.givesVoid(call) || isUnused(call, declaration) {
		return nil
	}

	return analyzer.writtenResult(declaration)
}

// functionNamed is the function that a call, a new expression or a tagged template names.
func functionNamed(call *shimast.Node) *shimast.Node {
	if call.Kind == shimast.KindTaggedTemplateExpression {
		return call.AsTaggedTemplateExpression().Tag
	}

	return call.Expression()
}

// givesVoid reports whether the type of a call is void: a function with another result can stand there
// (https://www.typescriptlang.org/docs/handbook/2/functions.html#return-type-void).
func (analyzer *Analyzer) givesVoid(call *shimast.Node) bool {
	return analyzer.checker.GetTypeAtLocation(call).Flags()&shimchecker.TypeFlagsVoid != noFlags
}

// functionCalled is the declaration of the function that a call runs, also through bind, call, apply and
// Reflect, or nil.
func (analyzer *Analyzer) functionCalled(call *shimast.Node) *shimast.Node {
	signature := analyzer.checker.GetResolvedSignature(call)
	if signature == nil || signature.Declaration() == nil {
		return nil
	}

	if call.Kind != shimast.KindTaggedTemplateExpression {
		if run := analyzer.functionBehind(call, signature.Declaration()); run != nil {
			return run.signature
		}
	}

	return signature.Declaration()
}

// writtenResult is the return type that a function states, or what its promise resolves to.
func (analyzer *Analyzer) writtenResult(declaration *shimast.Node) *returnTypeContracts {
	returned := declaration.Type()
	if returned == nil {
		return nil
	}

	if resolved := analyzer.promisedType(returned); resolved != nil {
		return &returnTypeContracts{shape: analyzer.shapeOf(resolved), resolves: true}
	}

	return &returnTypeContracts{shape: analyzer.shapeOf(returned), resolves: false}
}

// isGiven reports whether a declaration is a type of a function, or stands for a body that is not seen.
func isGiven(declaration *shimast.Node) bool {
	switch declaration.Kind {
	case shimast.KindFunctionType, shimast.KindConstructorType, shimast.KindMethodSignature,
		shimast.KindCallSignature, shimast.KindConstructSignature:
		return true
	case shimast.KindFunctionDeclaration, shimast.KindMethodDeclaration:
		return declaration.Flags&shimast.NodeFlagsAmbient != noFlags ||
			declaration.ModifierFlags()&shimast.ModifierFlagsAbstract != noFlags
	default:
		return false
	}
}

// isUnused reports whether nothing relies on what a call gives, also after it is awaited.
func isUnused(call, declaration *shimast.Node) bool {
	if call.Parent.Kind == shimast.KindAwaitExpression {
		call = call.Parent
	}

	return isDisbelieved(call, declaration)
}

// isCheckedReturn reports whether a call is returned as it is, and the check of the return value asks for
// the same.
func (analyzer *Analyzer) isCheckedReturn(call *shimast.Node, result *returnTypeContracts) bool {
	function := call.Parent
	if function.Kind == shimast.KindReturnStatement {
		function = functionAround(function)
	} else if function.Kind != shimast.KindArrowFunction || function.Body() != call {
		return false
	}

	if function == nil {
		return false
	}

	written := analyzer.writtenResult(function)
	if written == nil {
		return false
	}

	returns := checkedReturns(function, *written)

	return returns.shape == result.shape && returns.shape.kind != shapeAnything &&
		(returns.resolves || !result.resolves)
}

// continueChain writes ?. behind a call of an optional chain that goes on: the check around the call ends
// the chain, and what follows must not run either when the call did not.
func (edits *fileEdits) continueChain(call *shimast.Node) {
	checked := call
	for checked.Parent.Kind == shimast.KindNonNullExpression {
		checked = checked.Parent
	}

	next := checked.Parent
	if !isInChain(next) || isChainStart(next) || next.Expression() != checked {
		return
	}

	position := skipTrivia(edits.file.Text(), checked.End())
	if next.Kind == shimast.KindPropertyAccessExpression {
		edits.insert(position, "?")

		return
	}

	edits.insert(position, "?.")
}

// givenHelpersSource generates the two helpers that keep the type of a checked call. The last argument
// is set in an optional chain, where the call may not have run.
func (edits *fileEdits) givenHelpersSource() string {
	const arguments = "check: (value: unknown, path: string, location: string) => string, " +
		"path: string, location: string, optional?: boolean): Type { return optional && value === undefined ? value : "

	source := functionKeyword + edits.prefix + givenHelper + "<Type>(value: Type, " + arguments +
		edits.prefix + checkHelper + "(value, check, path, location); } "
	if !edits.checksResolved {
		return source
	}

	source += functionKeyword + edits.prefix + givenLaterHelper + "<Type>(value: Type, " + arguments +
		edits.prefix + resolvedHelper + "(value, check, path, location) as any; } "
	if !edits.checksEither {
		return source
	}

	const check = "(value: unknown, path: string, location: string) => string, "

	return source + functionKeyword + edits.prefix + givenEitherHelper + "<Type>(value: Type, later: " + check +
		"direct: " + check + "path: string, location: string, optional?: boolean): Type { const given: any = value; " +
		"return given !== undefined && given !== null && typeof given.then === \"function\" ? " +
		edits.prefix + givenLaterHelper + "(value, later, path, location) : " +
		edits.prefix + givenHelper + "(value, direct, path, location, optional); } "
}
