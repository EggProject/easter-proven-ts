package analyze

import (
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

	checker := edits.checkerName(result.shape)
	if checker == "" {
		return
	}

	helper := givenHelper
	if result.resolves {
		helper = givenLaterHelper
		edits.checksResolved = true
	}

	edits.checksGiven = true
	arguments := edits.prefix + checker + argumentSeparator +
		javaScriptString("result of "+nodeText(edits.file, call.Expression())) + argumentSeparator +
		javaScriptString(analyzer.location(edits.file, call))

	if isInChain(call) {
		arguments += argumentSeparator + "true"

		edits.continueChain(call)
	}

	edits.insertOpening(call, edits.prefix+helper+"((")
	edits.insertClosing(call, "), "+arguments+settings.CloseParenthesis)
}

// givenResult is what a call gives by the type of a function without a body that the plugin proves, or
// nil.
func (analyzer *Analyzer) givenResult(call *shimast.Node) *returnTypeContracts {
	if call.Kind != shimast.KindCallExpression && call.Kind != shimast.KindNewExpression {
		return nil
	}

	declaration := analyzer.functionCalled(call)
	if declaration == nil || !isGiven(declaration) || isStandardDeclaration(declaration) ||
		analyzer.givesVoid(call) || isUnused(call, declaration) {
		return nil
	}

	return analyzer.writtenResult(declaration)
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

	if run := analyzer.functionBehind(call, signature.Declaration()); run != nil {
		return run.signature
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

	return returns.shape == result.shape && (returns.resolves || !result.resolves)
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

	return source + functionKeyword + edits.prefix + givenLaterHelper + "<Type>(value: Type, " + arguments +
		edits.prefix + resolvedHelper + "(value, check, path, location) as any; } "
}
