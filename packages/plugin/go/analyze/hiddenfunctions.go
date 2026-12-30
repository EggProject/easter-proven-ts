package analyze

import (
	"slices"
	"sync"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// A member whose value has a type that cannot be called runs no function,
// unless a function of the project got such a type somewhere. hidesFunctions
// follows the functions and not the types, because a type can lose a member
// and get it back in many legal ways. A function can only be hidden when
//   - it goes to a place that does not say that it is one, such as any,
//   - one name of a member holds a function here and an object there,
//   - one type is that of a function and of an object, so a test decides,
//   - a value of the type any becomes an object, or
//   - it is the this of a function.

const (
	getPrototypeMethod = "getPrototypeOf"
	parseMethod        = "parse"
	bindMethod         = "bind"
	applyMethod        = "apply"
)

// wholeContext asks for the type a place expects as the compiler sees it.
const wholeContext = 0

// hiddenFunctionSearch is the state of hidesFunctions.
type hiddenFunctionSearch struct {
	analyzer *Analyzer
	// own remembers ownForm, known the forms of a type and together those of
	// more types in one place, by their numbers. searched are the types whose
	// members are collected.
	own      map[*shimchecker.Type]valueForm
	known    map[*shimchecker.Type]*typeForms
	together map[string]*typeForms
	searched map[*shimchecker.Type]bool
	// lost remembers loses, and mixes mixed.
	lost  map[formsPair]bool
	mixes map[mixedForms]bool
	// silent are the forms below a type that says nothing.
	silent  *typeForms
	members map[string]namedMembers
	// conflict is whether a member can hold a function in one type of an object
	// and an object in another type of it. unrelated is the same for two types
	// that no assignment gives to one object, and asserts whether something
	// else in the project can do it (assertsType, loosens).
	conflict, unrelated, asserts bool
}

// hidesFunctions reports whether a function of the project can have a type
// that cannot be called.
func (analyzer *Analyzer) hidesFunctions() bool {
	search := &hiddenFunctionSearch{
		analyzer: analyzer, own: map[*shimchecker.Type]valueForm{}, known: map[*shimchecker.Type]*typeForms{},
		together: map[string]*typeForms{}, searched: map[*shimchecker.Type]bool{},
		lost: map[formsPair]bool{}, mixes: map[mixedForms]bool{}, silent: newTypeForms(),
		members:  map[string]namedMembers{},
		conflict: false, unrelated: false, asserts: false,
	}
	search.silent.own = unknownForm

	return slices.ContainsFunc(analyzer.program.SourceFiles(), func(file *shimast.SourceFile) bool {
		return analyzer.isProjectFile(file) && search.hides(file.AsNode())
	})
}

func (search *hiddenFunctionSearch) hides(node *shimast.Node) bool {
	return search.hidesHere(node) || search.conflict || search.unrelated && search.asserts ||
		node.ForEachChild(search.hides)
}

func (search *hiddenFunctionSearch) hidesHere(node *shimast.Node) bool {
	if node.Kind == shimast.KindExpressionWithTypeArguments || isClass(node) {
		// A class gets the members of its base class with these types, and an
		// object of it can be made without an expression that names its type.
		search.formsOf(node)
	}

	if isTypeNode(node) {
		return false
	}

	if search.loosens(node) {
		search.asserts = true
	}

	return search.hidesInForm(node) || search.hidesOverload(node) ||
		shimast.IsExpressionNode(node) && search.hidesValue(node)
}

// hidesInForm looks at the constructs that give a function another type
// without an expression that has it.
func (search *hiddenFunctionSearch) hidesInForm(node *shimast.Node) bool {
	switch node.Kind {
	case shimast.KindParameter:
		return search.hidesReceiver(node)
	case shimast.KindThrowStatement:
		return search.formsOf(node.Expression()).own&functionForm != noForm
	case shimast.KindForOfStatement:
		return search.hidesInLoop(node.AsForInOrOfStatement())
	case shimast.KindCallExpression, shimast.KindNewExpression:
		return search.hidesArgument(node)
	case shimast.KindBinaryExpression:
		return search.hidesInstance(node) || search.extendsFunction(node.AsBinaryExpression())
	default:
		return false
	}
}

// hidesValue reports whether an expression loses that it is a function where
// it stands.
func (search *hiddenFunctionSearch) hidesValue(node *shimast.Node) bool {
	own := search.formsOf(node)
	if search.mixed(own, functionForm, objectForm|parameterForm) && !search.isLibraryFunction(node) {
		return true
	}

	if search.assertsType(node) {
		search.asserts = true
	}

	return assertedType(node) != nil && search.loses(search.formsOf(skipOuter(node)), own) ||
		search.hidesInPlace(node, own)
}

// hidesInPlace compares an expression with the type that its place expects. A
// pattern without a type expects nothing.
func (search *hiddenFunctionSearch) hidesInPlace(node *shimast.Node, own *typeForms) bool {
	if node.Parent.Kind == shimast.KindVariableDeclaration && node.Parent.Type() == nil {
		return false
	}

	expected := search.analyzer.checker.GetContextualType(node, wholeContext)
	if expected == nil || search.analyzer.parsesText(node) {
		return false
	}

	wanted := search.forms(expected)
	if search.becomesObject(own, wanted) || search.becomesObject(wanted, own) {
		search.asserts = true
	}

	return search.loses(own, wanted)
}

// isLibraryFunction reports whether an expression has the type of a function
// that is declared outside of the project.
func (search *hiddenFunctionSearch) isLibraryFunction(node *shimast.Node) bool {
	signatures := search.analyzer.callSignatures(search.analyzer.checker.GetTypeAtLocation(node))

	return len(signatures) > settings.EmptyLength && all(signatures, func(signature *shimchecker.Signature) bool {
		declaration := signature.Declaration()

		return declaration != nil && !search.analyzer.isProjectFile(sourceFileOf(declaration))
	})
}

// hidesReceiver reports whether a function says of its this that it is an
// object: a call can give it a function.
func (search *hiddenFunctionSearch) hidesReceiver(parameter *shimast.Node) bool {
	return parameter.Name().Kind == shimast.KindIdentifier && parameter.Name().Text() == thisKeyword &&
		parameter.Type() != nil && parameter.Type().Kind != shimast.KindVoidKeyword &&
		search.formsOf(parameter).own&functionForm == noForm
}

// hidesInLoop reports whether a loop gives a function to a target that was
// declared before. A variable of the loop has the type of the elements.
func (search *hiddenFunctionSearch) hidesInLoop(loop *shimast.ForInOrOfStatement) bool {
	if loop.Initializer.Kind == shimast.KindVariableDeclarationList {
		return false
	}

	elements := search.formsOf(loop.Expression)

	return search.formsOf(loop.Initializer).own&functionForm == noForm &&
		(search.hasForm(elements, functionForm) ||
			search.at(search.belowSilent(elements), elementStep).form()&(openForm|unknownForm) != noForm)
}

// extendsFunction reports whether an assignment writes a function into a
// member of a function, which is then the this of its call.
func (search *hiddenFunctionSearch) extendsFunction(assignment *shimast.BinaryExpression) bool {
	return isAssignmentOperator(assignment.OperatorToken.Kind) && isMemberAccess(assignment.Left) &&
		search.formsOf(assignment.Left.Expression()).own&functionForm != noForm &&
		search.formsOf(assignment.Right).own&functionForm != noForm
}

// hidesOverload reports whether an overload says something else of a value
// than the function that runs.
func (search *hiddenFunctionSearch) hidesOverload(node *shimast.Node) bool {
	if !shimast.IsFunctionLike(node) || node.Body() == nil || node.Symbol() == nil {
		return false
	}

	return slices.ContainsFunc(node.Symbol().Declarations(), func(overload *shimast.Node) bool {
		if overload == node || !shimast.IsFunctionLike(overload) {
			return false
		}

		declared, runs := search.signatureForms(overload), search.signatureForms(node)

		return search.loses(declared, runs) || search.loses(runs, declared)
	})
}

func (search *hiddenFunctionSearch) signatureForms(function *shimast.Node) *typeForms {
	forms := newTypeForms()
	search.collectSignature(forms, search.analyzer.checker.GetSignatureFromDeclaration(function))

	return forms
}

// hidesInstance reports whether instanceof can say of a function that it is an
// object: a function of the project answers it, or the prototype of a function
// can be another one.
func (search *hiddenFunctionSearch) hidesInstance(node *shimast.Node) bool {
	return node.AsBinaryExpression().OperatorToken.Kind == shimast.KindInstanceOfKeyword &&
		(search.analyzer.memberIndex().moves ||
			search.analyzer.hasMember(memberKey{name: hasInstanceSymbol, kind: calledMember}))
}

// hidesArgument reports whether a call hides a function that it gets: in a
// parameter whose type is a type parameter, in a list of arguments, or because
// it writes members into a function, whose this is then a function.
func (search *hiddenFunctionSearch) hidesArgument(call *shimast.Node) bool {
	parameters := search.projectParameters(call)

	for index, argument := range call.Arguments() {
		if isSpread(argument) {
			return search.exactly(search.formsOf(argument.Expression()), elementStep).form()&functionForm != noForm
		}

		if index < len(parameters) &&
			search.loses(search.formsOf(argument), search.expectedForms(parameters[index])) {
			return true
		}
	}

	return search.writesFunction(call)
}

// projectParameters are the parameters of the function of the project a call
// names.
func (search *hiddenFunctionSearch) projectParameters(call *shimast.Node) []*shimast.Node {
	declaration := search.analyzer.checker.GetResolvedSignature(call).Declaration()
	if declaration == nil || !search.analyzer.isProjectFile(sourceFileOf(declaration)) {
		return nil
	}

	return declaration.Parameters()
}

// expectedForms are the forms of an argument for a parameter.
func (search *hiddenFunctionSearch) expectedForms(parameter *shimast.Node) *typeForms {
	declared := search.formsOf(parameter)
	if !isRestParameter(parameter) {
		return declared
	}

	if held := search.exactly(declared, elementStep).forms; held != nil {
		return held
	}

	return newTypeForms()
}

func (search *hiddenFunctionSearch) writesFunction(call *shimast.Node) bool {
	callee, arguments := calleeOf(call), call.Arguments()
	if len(arguments) == settings.EmptyLength || !isMemberAccess(skipOuter(callee)) {
		return false
	}

	return slices.Contains(
		[]string{assignMethod, setPrototypeMethod, bindMethod, callMethod, applyMethod}, writerName(callee)) &&
		search.formsOf(arguments[settings.FirstElement]).own&functionForm != noForm
}

// parsesText reports whether an expression is the value JSON.parse makes of a
// text, which is never a function, although its type is any. The names decide
// here without callable, because callable waits for the answer of this search.
func (analyzer *Analyzer) parsesText(node *shimast.Node) bool {
	return analyzer.callsParse(node) && !analyzer.memberIndex().parseReplaced()
}

// callsParse reports whether an expression is a call of JSON.parse with a text alone.
func (analyzer *Analyzer) callsParse(node *shimast.Node) bool {
	if node.Kind != shimast.KindCallExpression || len(node.Arguments()) != singleArgument ||
		!isMemberAccess(skipOuter(calleeOf(node))) || !analyzer.namesLibrary(calleeOf(node)) {
		return false
	}

	function := standardFunctionOf(analyzer.checker.GetResolvedSignature(node).Declaration())

	return function.owner == jsonObject && function.name == parseMethod
}

// isParseReplaced reports whether the project can put a function of its own in the place of
// JSON.parse. What JSON.parse itself gives is left out of the values of the type any that
// can lead to the object JSON: before the first function stands there, it gives only what
// it made of a text. Without this order the answer would wait for itself.
func (analyzer *Analyzer) isParseReplaced() bool {
	index := analyzer.memberIndex()

	given := sync.OnceValue(func() []*shimchecker.Type {
		return slices.Concat(index.promised, analyzer.collectUntyped(analyzer.callsParse))
	})

	return slices.ContainsFunc(
		index.under(memberKey{name: parseMethod, kind: calledMember}), func(member memberFunction) bool {
			if member.placed || index.moves || !member.written || member.into == nil {
				return member.placed || index.moves || member.written
			}

			return analyzer.canBeLibraryObject(member.into) || analyzer.isGivenAs(given(), member.into)
		},
	)
}
