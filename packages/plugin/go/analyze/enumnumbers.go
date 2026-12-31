package analyze

import (
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/diagnostic"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// TypeScript takes every number for a value of a numeric enum, because |, &, ^ and
// ~ make a plain number of its members. Every other number can be none of them, so
// it is undecided here where its type is plain: a comparison with a member gives
// it the type of that member.

// checkEnumNumber reports a number that a node puts where an enum stands.
func (analyzer *Analyzer) checkEnumNumber(file *shimast.SourceFile, node *shimast.Node) {
	if !analyzer.hasEnumerations() {
		return
	}

	check := &enumCheck{Analyzer: analyzer, file: file}

	switch {
	case isStep(node):
		// What a step gives can stand where an enum is asked for, too: return count++.
		if !check.step(node) && !passesContext(node) {
			check.value(node)
		}
	case isStored(node):
		check.stored(node)
	case isValueNode(node) && !passesContext(node):
		check.value(node)
	default:
		check.listed(node)
	}

	check.members(node)
}

// enumCheck looks for numbers where an enum stands in one file.
type enumCheck struct {
	*Analyzer

	file *shimast.SourceFile
}

// number reports an expression whose type has a number where the expected one has an enum,
// and whether it did.
func (check *enumCheck) number(node *shimast.Node, expected *shimchecker.Type) bool {
	isNumber := check.newEnumSearch().isNumberIn(check.typeOf(node), expected)
	if isNumber {
		check.reportEnumNumber(node)
	}

	return isNumber
}

// list is number for each value that an expression gives when it is iterated.
func (check *enumCheck) list(node *shimast.Node, expected *shimchecker.Type) {
	if check.newEnumSearch().isInList(check.typeOf(node), expected) {
		check.reportEnumNumber(node)
	}
}

// listed reports the forms whose context is not that of the value itself.
func (check *enumCheck) listed(node *shimast.Node) {
	switch node.Kind {
	case shimast.KindForOfStatement:
		check.loop(node.AsForInOrOfStatement())
	case shimast.KindSpreadElement:
		check.list(node.Expression(), check.expectedAt(node))
	case shimast.KindShorthandPropertyAssignment:
		check.number(node.Name(), check.expectedAt(node.Name()))
	default:
	}
}

// members reports what a form has beside the value that it is.
func (check *enumCheck) members(node *shimast.Node) {
	switch node.Kind {
	case shimast.KindObjectLiteralExpression:
		check.methods(node)
	case shimast.KindYieldExpression:
		check.yielded(node)
	case shimast.KindCallExpression, shimast.KindNewExpression, shimast.KindTaggedTemplateExpression:
		check.arguments(node)
	case shimast.KindClassDeclaration, shimast.KindClassExpression:
		check.fields(node)
	default:
	}
}

// value is number for the place that an expression is written in.
func (check *enumCheck) value(node *shimast.Node) {
	expected := check.expectedAt(node)
	if expected != nil && !check.combinesMembers(node, expected) {
		check.number(node, expected)
	}
}

// step is number for ++, -- and an operator such as +=.
func (check *enumCheck) step(node *shimast.Node) bool {
	target, isCombined := check.enumStep(node)

	return !isCombined && check.number(node, target)
}

// loop is list for a variable that stands before the loop: for (level of numbers).
func (check *enumCheck) loop(loop *shimast.ForInOrOfStatement) {
	if isValueNode(loop.Initializer) {
		check.list(loop.Expression, check.typeOf(loop.Initializer))
	}
}

// methods reports the methods and getters of an object that give a number where the type
// of the object has an enum. The other parts of the object are expressions.
func (check *enumCheck) methods(object *shimast.Node) {
	expected := check.expectedAt(object)
	if expected == nil {
		return
	}

	for _, member := range object.Properties() {
		if member.Kind == shimast.KindMethodDeclaration || member.Kind == shimast.KindGetAccessor {
			check.member(member, check.checker.GetPropertyOfType(expected, member.Symbol().Name()))
		}
	}
}

func (check *enumCheck) member(member *shimast.Node, asked *shimast.Symbol) {
	if asked != nil && check.newEnumSearch().isNumberIn(
		shimchecker.Checker_getTypeOfSymbol(check.checker, member.Symbol()),
		shimchecker.Checker_getTypeOfSymbol(check.checker, asked)) {
		check.reportEnumNumber(member.Name())
	}
}

// yielded reports what yield* iterates: its context is the type of the iterator.
func (check *enumCheck) yielded(node *shimast.Node) {
	if node.AsYieldExpression().AsteriskToken == nil {
		return
	}

	signature := check.checker.GetSignatureFromDeclaration(enclosingFunction(node))
	for _, expected := range check.iterated(shimchecker.Checker_getReturnTypeOfSignature(check.checker, signature)) {
		check.list(node.Expression(), expected)
	}
}

// arguments reports what the context of an argument does not show: Object.assign writes
// the fields of its sources into its target, a type parameter that extends an enum gets
// the type number from the argument itself, and call and bind get the types of the
// parameters from the arguments.
func (check *enumCheck) arguments(call *shimast.Node) {
	check.assigned(call)

	signature := check.checker.GetResolvedSignature(call)
	if signature == nil || signature.Declaration() == nil {
		return
	}

	if receiver := signature.ThisParameter(); receiver != nil && isMemberAccess(calleeOf(call)) {
		check.number(calleeOf(call).Expression(), shimchecker.Checker_getTypeOfSymbol(check.checker, receiver))
	}

	check.constrained(argumentsOf(call), argumentParameters(signature.Declaration()))
}

// assigned reports the sources of Object.assign.
func (check *enumCheck) assigned(call *shimast.Node) {
	arguments := argumentsOf(call)
	if len(arguments) <= singleMember || writerName(calleeOf(call)) != assignMethod ||
		!check.callsStandardLibrary(call) {
		return
	}

	for _, source := range arguments[singleMember:] {
		check.number(source, check.typeOf(arguments[settings.FirstElement]))
	}
}

// constrained reports the arguments that give a number to a type parameter that extends
// an enum. A spread one can go to every parameter from its position on, and so can what
// follows it.
func (check *enumCheck) constrained(arguments, parameters []*shimast.Node) {
	for position, argument := range arguments {
		switch parameter := parameterAt(parameters, position); {
		case parameter == nil:
			return
		case argument == nil:
			// The texts of a tagged template.
		case isSpread(argument):
			check.spread(argument, parameters[min(position, len(parameters)-singleMember):])

			return
		default:
			for _, declared := range check.openTypes(parameter) {
				check.number(argument, declared)
			}
		}
	}
}

func (check *enumCheck) spread(argument *shimast.Node, parameters []*shimast.Node) {
	for _, parameter := range parameters {
		for _, declared := range check.openTypes(parameter) {
			check.list(argument.Expression(), declared)
		}
	}
}

// openTypes are the types that a parameter is declared with for one argument, where a type
// parameter is in them. The context of the argument shows every other one.
func (analyzer *Analyzer) openTypes(parameter *shimast.Node) []*shimchecker.Type {
	if parameter.Symbol() == nil || parameter.Type() == nil || !analyzer.isOpen(parameter.Type()) {
		return nil
	}

	declared := shimchecker.Checker_getTypeOfSymbol(analyzer.checker, parameter.Symbol())
	if !isRestParameter(parameter) {
		return []*shimchecker.Type{declared}
	}

	var elements []*shimchecker.Type
	for _, list := range analyzer.valuesOf(declared) {
		elements = append(elements, analyzer.iterated(list)...)
	}

	return elements
}

// fields reports a field of a class that is a number where the type the class extends or
// implements has an enum: that type reads and writes the same field.
func (check *enumCheck) fields(class *shimast.Node) {
	clauses := class.ClassLikeData().HeritageClauses
	if clauses == nil || class.Symbol() == nil {
		return
	}

	own := shimchecker.Checker_getDeclaredTypeOfSymbol(check.checker, class.Symbol())

	for _, clause := range clauses.Nodes {
		for _, base := range slices.DeleteFunc(slices.Clone(clause.AsHeritageClause().Types.Nodes),
			func(base *shimast.Node) bool { return !check.newEnumSearch().isNumberIn(own, check.typeOf(base)) }) {
			check.reportEnumNumber(base)
		}
	}
}

func (analyzer *Analyzer) typeOf(node *shimast.Node) *shimchecker.Type {
	return analyzer.checker.GetTypeAtLocation(node)
}

func (check *enumCheck) reportEnumNumber(node *shimast.Node) {
	function := moduleTopLevel
	if enclosing := enclosingFunction(node); enclosing != nil {
		function = functionName(enclosing)
	}

	check.reportUnproven(check.file, node, &diagnostic.UnprovenReport{
		Location:   check.location(check.file, node),
		Function:   function,
		Obligation: nodeText(check.file, node),
		Condition:  "a value of a numeric enum is one of its members, or made of them with |, &, ^ and ~",
		Reason:     "the type is number, which TypeScript takes for every numeric enum",
		Suggestion: "compare the number with the members of the enum (===, or a switch) before it stands here",
		Candidate:  "",
		Hypotheses: nil,
	})
}

// hasEnumerations reports whether a file outside of the standard library can declare
// an enum: without one no question about the types is asked.
func (analyzer *Analyzer) hasEnumerations() bool {
	if analyzer.enumerations == nil {
		files := analyzer.program.TSProgram.SourceFiles()
		found := slices.ContainsFunc(files, func(file *shimast.SourceFile) bool {
			return !isStandardLibraryFile(file) && strings.Contains(file.Text(), enumKeyword)
		})
		analyzer.enumerations = &found
	}

	return *analyzer.enumerations
}

const enumKeyword = "enum"

func isValueNode(node *shimast.Node) bool { return shimast.IsExpressionNode(node) && !isTypeNode(node) }

// passesContext reports whether the parts of an expression stand where the expression
// stands: they are asked instead of it.
func passesContext(node *shimast.Node) bool {
	switch node.Kind {
	case shimast.KindParenthesizedExpression, shimast.KindConditionalExpression, shimast.KindArrayLiteralExpression,
		shimast.KindNonNullExpression:
		return true
	case shimast.KindBinaryExpression:
		operator := node.AsBinaryExpression().OperatorToken.Kind

		return givesRight(operator) || givesEither(operator)
	default:
		// What await gets is asked with what it gives.
		return node.Parent.Kind == shimast.KindAwaitExpression || node.Parent.Kind == shimast.KindSatisfiesExpression
	}
}

// isStep reports whether an expression writes a number that it computes itself: ++,
// -- and an operator such as +=.
func isStep(node *shimast.Node) bool {
	switch node.Kind {
	case shimast.KindPrefixUnaryExpression:
		operator := node.AsPrefixUnaryExpression().Operator

		return operator == shimast.KindPlusPlusToken || operator == shimast.KindMinusMinusToken
	case shimast.KindPostfixUnaryExpression:
		return true
	case shimast.KindBinaryExpression:
		operator := node.AsBinaryExpression().OperatorToken.Kind

		return isAssignmentOperator(operator) && operator != shimast.KindEqualsToken && !isLogicalAssignment(operator)
	default:
		return false
	}
}

// enumStep is the type of the place that a step writes, and whether what it writes is
// made of the members of an enum there.
func (analyzer *Analyzer) enumStep(step *shimast.Node) (*shimchecker.Type, bool) {
	if step.Kind != shimast.KindBinaryExpression {
		return analyzer.typeOfPlace(unaryOperand(step)), false
	}

	expression := step.AsBinaryExpression()
	target := analyzer.typeOfPlace(expression.Left)

	return target, isBitOperator(expression.OperatorToken.Kind) && analyzer.holdsWholeEnum(target) &&
		analyzer.combinesMembers(expression.Right, target)
}

// typeOfPlace is the type a variable or a field is declared with: that of the
// expression can be narrowed to the member that stands there before the write.
func (analyzer *Analyzer) typeOfPlace(place *shimast.Node) *shimchecker.Type {
	place = skipOuter(place)

	if symbol := analyzer.checker.GetSymbolAtLocation(place); symbol != nil {
		return shimchecker.Checker_getTypeOfSymbol(analyzer.checker, symbol)
	}

	return analyzer.typeOf(place)
}

func isBitOperator(operator shimast.Kind) bool {
	switch operator {
	case shimast.KindBarToken, shimast.KindAmpersandToken, shimast.KindCaretToken,
		shimast.KindBarEqualsToken, shimast.KindAmpersandEqualsToken, shimast.KindCaretEqualsToken:
		return true
	default:
		return false
	}
}

// combinesMembers reports whether an expression is made of the members of an enum with
// the operators for bits alone. The check at run time accepts the same numbers
// (combinedValues), but for the type of one member only that member.
func (analyzer *Analyzer) combinesMembers(node *shimast.Node, expected *shimchecker.Type) bool {
	for node.Kind == shimast.KindParenthesizedExpression {
		node = node.Expression()
	}

	operands := bitOperands(node)
	if len(operands) == settings.EmptyLength {
		given := analyzer.typeOf(node)

		return all(membersOfUnion(given), isMemberOrLiteral) && analyzer.checker.IsTypeAssignableTo(given, expected)
	}

	return analyzer.holdsWholeEnum(expected) &&
		all(operands, func(operand *shimast.Node) bool { return analyzer.combinesMembers(operand, expected) })
}

// bitOperands are the values that |, &, ^ or ~ makes an expression of.
func bitOperands(node *shimast.Node) []*shimast.Node {
	switch {
	case node.Kind == shimast.KindBinaryExpression && isBitOperator(node.AsBinaryExpression().OperatorToken.Kind):
		return []*shimast.Node{node.AsBinaryExpression().Left, node.AsBinaryExpression().Right}
	case node.Kind == shimast.KindPrefixUnaryExpression &&
		node.AsPrefixUnaryExpression().Operator == shimast.KindTildeToken:
		return []*shimast.Node{node.AsPrefixUnaryExpression().Operand}
	default:
		return nil
	}
}

// holdsWholeEnum reports whether every member of the enums in a type is in it.
func (analyzer *Analyzer) holdsWholeEnum(expected *shimchecker.Type) bool {
	return all(membersOfUnion(expected), func(member *shimchecker.Type) bool {
		if !isEnumNumber(member) {
			return true
		}

		whole := member.Symbol()
		if whole.Flags()&shimast.SymbolFlagsEnumMember != noFlags {
			whole = analyzer.checker.GetSymbolAtLocation(whole.ValueDeclaration().Parent.Name())
		}

		return analyzer.checker.IsTypeAssignableTo(
			shimchecker.Checker_getDeclaredTypeOfSymbol(analyzer.checker, whole), expected)
	})
}

func isMemberOrLiteral(current *shimchecker.Type) bool {
	return current.Flags()&(shimchecker.TypeFlagsNumberLiteral|shimchecker.TypeFlagsEnum) != noFlags
}

// isEnumNumber reports whether a type is a member of an enum with a number the
// compiler computes. An enum with another member takes every number (anyNumberOf).
func isEnumNumber(current *shimchecker.Type) bool {
	const member = shimchecker.TypeFlagsEnumLiteral | shimchecker.TypeFlagsNumberLiteral

	if current.Flags()&member != member {
		return false
	}

	_, isFinite := finiteLiteral(current.AsLiteralType().String())

	return isFinite
}
