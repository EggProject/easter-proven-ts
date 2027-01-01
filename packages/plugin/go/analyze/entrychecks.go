package analyze

import (
	"math"
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimcore "github.com/microsoft/typescript-go/shim/core"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// entryWalk goes through the parameters of a function in the order in which a call gives them their
// values, and collects their checks.
type entryWalk struct {
	edits *fileEdits
	// ofNames are the checks of the names that the current parameter declares.
	ofNames map[*shimast.Node]string
	// checks are those of the names that have their value.
	checks []string
	// isOutermost says that the checks run in front of all others that stand before the same value.
	isOutermost bool
}

// entryChecks renders the check of every parameter whose declared type has a condition. A default
// value runs before the body of the function, so the checks of what stands before it are also
// written into it.
func (analyzer *Analyzer) entryChecks(edits *fileEdits, functionNode *shimast.Node, name string) []string {
	walk := &entryWalk{edits: edits, ofNames: nil, checks: nil, isOutermost: false}

	for _, parameter := range functionNode.Parameters() {
		walk.ofNames = analyzer.parameterChecks(edits, parameter, name)
		walk.bind(parameter)
	}

	analyzer.checkBeforeFields(edits, functionNode, name)

	return walk.checks
}

// parameterChecks renders the checks of the names that a parameter declares.
func (analyzer *Analyzer) parameterChecks(
	edits *fileEdits,
	parameter *shimast.Node,
	functionText string,
) map[*shimast.Node]string {
	if isPattern(parameter.Name()) {
		if parameter.Type() == nil {
			return nil
		}

		return analyzer.patternChecks(edits, parameter, functionText)
	}

	if call, checked := analyzer.entryCheck(edits, parameter, parameter.Name().Text(), functionText); checked {
		return map[*shimast.Node]string{parameter.Name(): call}
	}

	return nil
}

// bind follows a parameter or an element of a pattern: first the computed key, then the
// default value, then what the pattern takes apart.
func (walk *entryWalk) bind(declaration *shimast.Node) {
	name := declaration.Name()
	if name == nil {
		return
	}

	walk.checkBefore(declaration)

	if call, checked := walk.ofNames[name]; checked {
		walk.checks = append(walk.checks, call)
	}

	if isPattern(name) {
		for _, element := range name.Elements() {
			walk.bind(element)
		}
	}
}

// checkBefore lets the checks so far run before the computed key and the default value of a declaration.
// The start of the body repeats them, because a default value runs only when its argument is missing.
func (walk *entryWalk) checkBefore(declaration *shimast.Node) {
	key := declaration.PropertyNameOrName()
	if key.Kind == shimast.KindComputedPropertyName && !walk.edits.analyzer.canRunLater(key.Expression()) {
		walk.edits.runBefore(key.Expression(), walk.checks)
		walk.putOutermost()
	}

	if value := declaration.Initializer(); value != nil && !walk.edits.analyzer.canRunLater(value) {
		walk.edits.runBeforeValue(declaration, walk.checks)
		walk.putOutermost()
	}
}

// putOutermost puts the two texts that were written last, which stand before and behind a value, around
// those of every other check of the value.
func (walk *entryWalk) putOutermost() {
	if !walk.isOutermost || len(walk.checks) == settings.EmptyLength {
		return
	}

	written := walk.edits.edits
	written[len(written)-singleMember-singleMember].start = -singleMember
	written[len(written)-singleMember].sequence = math.MaxInt
}

// runBefore puts checks before an expression, in a comma expression that has its value.
func (edits *fileEdits) runBefore(expression *shimast.Node, checks []string) {
	if len(checks) == settings.EmptyLength {
		return
	}

	edits.insert(
		skipTrivia(edits.file.Text(), expression.Pos()),
		settings.OpenParenthesis+strings.Join(checks, argumentSeparator)+argumentSeparator+settings.OpenParenthesis,
	)
	edits.insertClosing(expression, "))")
}

// runBeforeValue puts checks before the default value or the initial value of a declaration. A class or a
// function without a name takes the name of the declaration, but not in a comma expression
// (https://tc39.es/ecma262/#sec-runtime-semantics-namedevaluation), so there it is the value of a
// property with this name.
func (edits *fileEdits) runBeforeValue(declaration *shimast.Node, checks []string) {
	value := declaration.Initializer()

	if len(checks) == settings.EmptyLength || isPattern(declaration.Name()) || !takesName(skipOuter(value)) {
		edits.runBefore(value, checks)

		return
	}

	key := nodeText(edits.file, declaration.Name())
	if declaration.Name().Kind != shimast.KindComputedPropertyName {
		key = "[" + javaScriptString(declaration.Name().Text()) + "]"
	}

	edits.insert(
		skipTrivia(edits.file.Text(), value.Pos()),
		settings.OpenParenthesis+strings.Join(checks, argumentSeparator)+argumentSeparator+"{ "+key+": ",
	)
	edits.insertClosing(value, " }"+key+settings.CloseParenthesis)
}

// takesName reports whether an expression is a class or a function without a name of its own.
func takesName(expression *shimast.Node) bool {
	switch expression.Kind {
	case shimast.KindArrowFunction:
		return true
	case shimast.KindClassExpression, shimast.KindFunctionExpression:
		return expression.Name() == nil
	default:
		return false
	}
}

// entryCheck renders the check of the value expression text of a parameter whose declared type has a
// condition, or reports false.
func (analyzer *Analyzer) entryCheck(
	edits *fileEdits,
	parameter *shimast.Node,
	text, functionText string,
) (string, bool) {
	parameterDeclaration := parameter.AsParameterDeclaration()
	if parameterDeclaration.Type == nil || parameter.Name().Kind != shimast.KindIdentifier ||
		analyzer.isUnusedReceiver(parameter) {
		return "", false
	}

	parameterShape := analyzer.shapeOf(parameterDeclaration.Type)
	if parameterShape.kind == shapeScalar && parameterShape.contract.DefinitionError != nil {
		return "", false
	}

	call := edits.checkCall(
		parameterShape,
		text,
		functionText+" parameter "+parameter.Name().Text(),
		analyzer.location(edits.file, parameter),
	)
	if call == "" {
		return "", false
	}

	if parameterDeclaration.QuestionToken != nil {
		return settings.OpenParenthesis + text + " === " + missingValue + orElse + call +
			settings.CloseParenthesis, true
	}

	return call, true
}

// checkBeforeFields writes the checks of the parameter properties of a constructor before the first
// field that runs code. In a derived class the fields come after super(...), and the checks before it.
func (analyzer *Analyzer) checkBeforeFields(edits *fileEdits, functionNode *shimast.Node, name string) {
	if functionNode.Kind != shimast.KindConstructor || extendedBy(functionNode.Parent) != nil {
		return
	}

	fields := analyzer.movedFields(functionNode.Parent)

	first := slices.IndexFunc(fields, func(field *shimast.Node) bool {
		// The function that a decorator returns runs with the initial value, and gets the object.
		return analyzer.hasStandardDecorator(field) || !runsNoCode(field.Initializer())
	})
	if first == notFound {
		return
	}

	field, checks := fields[first], analyzer.propertyChecks(edits, functionNode, name)

	switch {
	case field.Initializer() == nil:
		edits.runAsValue(field, checks)
	case analyzer.targetHasFields() || analyzer.hasStandardDecorator(field):
		// Here TypeScript itself moves a class without a name to a place that gives it none.
		edits.runBefore(field.Initializer(), checks)
	default:
		edits.runBeforeValue(field, checks)
	}
}

// targetHasFields reports whether the JavaScript of the target has fields of its own: the default of
// useDefineForClassFields says it.
func (analyzer *Analyzer) targetHasFields() bool {
	var target shimcore.CompilerOptions

	target.Target = analyzer.program.TSProgram.Options().Target

	return target.GetUseDefineForClassFields()
}

// runAsValue puts checks into the initial value of a field without one. The function of a decorator gets
// undefined for such a field, which stays its value.
func (edits *fileEdits) runAsValue(field *shimast.Node, checks []string) {
	if len(checks) == settings.EmptyLength {
		return
	}

	end := field.Name().End()

	if postfix := field.PostfixToken(); postfix != nil {
		// A field with an exclamation mark cannot have an initial value.
		if postfix.Kind == shimast.KindExclamationToken {
			edits.insert(postfix.End()-len("!"), "/*")
			edits.insert(postfix.End(), "*/")
		}

		end = postfix.End()
	}

	if field.Type() != nil {
		end = field.Type().End()
	}

	edits.insert(
		end, " = "+settings.OpenParenthesis+strings.Join(checks, argumentSeparator)+argumentSeparator+"void 0)",
	)
}

// propertyChecks renders the checks of the parameter properties of a constructor, on the fields.
func (analyzer *Analyzer) propertyChecks(edits *fileEdits, constructor *shimast.Node, name string) []string {
	var checks []string

	for _, parameter := range constructor.Parameters() {
		if !isParameterProperty(parameter) {
			continue
		}

		// The access by a text is allowed also where TypeScript refuses this.name in a field.
		text := "this[" + javaScriptString(parameter.Name().Text()) + "]"
		if call, checked := analyzer.entryCheck(edits, parameter, text, name); checked {
			checks = append(checks, call)
		}
	}

	return checks
}

// movedFields returns the fields with an initial value or a decorator that TypeScript moves into the constructor of a
// class, behind the parameter properties. From the first target with fields of its own on, the fields
// leave the class only together with a public one, and otherwise run before these properties have their
// values (https://github.com/microsoft/TypeScript/issues/54206).
func (analyzer *Analyzer) movedFields(class *shimast.Node) []*shimast.Node {
	if analyzer.program.TSProgram.Options().GetEmitStandardClassFields() {
		return nil
	}

	fields := slices.DeleteFunc(slices.Clone(class.Members()), func(member *shimast.Node) bool {
		return member.Kind != shimast.KindPropertyDeclaration ||
			member.ModifierFlags()&modifiersWithoutObject != noFlags ||
			member.Initializer() == nil && !analyzer.hasStandardDecorator(member)
	})

	if analyzer.targetHasFields() && !analyzer.givesPublicValue(class) {
		return nil
	}

	return fields
}

// modifiersWithoutObject are those of the members that an emitted object does not hold.
const modifiersWithoutObject = shimast.ModifierFlagsStatic | shimast.ModifierFlagsAmbient |
	shimast.ModifierFlagsAbstract

// givesPublicValue reports whether the emitted class with a parameter property has a public field with
// an initial value. TypeScript writes what a decorator of the standard asked for into the initial value
// of the next field, also of one that is written without a value: what the decorators of the methods
// asked for into the first field, the parameter property, and that of a field into the one after it
// (https://github.com/microsoft/typescript-go/blob/main/internal/transformers/estransforms/esdecorator.go).
func (analyzer *Analyzer) givesPublicValue(class *shimast.Node) bool {
	members := slices.DeleteFunc(slices.Clone(class.Members()), func(member *shimast.Node) bool {
		return member.ModifierFlags()&modifiersWithoutObject != noFlags
	})
	fields := slices.DeleteFunc(slices.Clone(members), func(member *shimast.Node) bool {
		return member.Kind != shimast.KindPropertyDeclaration
	})

	isMethodRewritten := slices.ContainsFunc(members, func(member *shimast.Node) bool {
		return member.Kind != shimast.KindPropertyDeclaration && analyzer.hasStandardDecorator(member)
	})
	if isMethodRewritten {
		return true
	}

	isWaiting := false

	return slices.ContainsFunc(fields, func(field *shimast.Node) bool {
		isRewritten := analyzer.hasStandardDecorator(field)
		hasValue := field.Initializer() != nil || isRewritten || isWaiting
		isWaiting = isRewritten

		return hasValue && isPublicField(field)
	})
}

// hasStandardDecorator reports whether a decorator of the standard stands on a member itself, and not only
// on its class. With experimentalDecorators the decorators run when the class is made, before any object.
func (analyzer *Analyzer) hasStandardDecorator(member *shimast.Node) bool {
	return member.ModifierFlags()&shimast.ModifierFlagsDecorator != noFlags &&
		!analyzer.program.TSProgram.Options().ExperimentalDecorators.IsTrue()
}

// isPublicField reports whether a field is neither one with a #name nor an accessor.
func isPublicField(field *shimast.Node) bool {
	return field.Name().Kind != shimast.KindPrivateIdentifier &&
		field.ModifierFlags()&shimast.ModifierFlagsAccessor == noFlags
}

// runsNoCode reports whether an expression only makes a value: nothing can see that it ran, so a check
// can follow it. Only the forms that are known to run nothing are named.
func runsNoCode(expression *shimast.Node) bool {
	switch expression.Kind {
	case shimast.KindStringLiteral, shimast.KindNoSubstitutionTemplateLiteral, shimast.KindNumericLiteral,
		shimast.KindBigIntLiteral, shimast.KindTrueKeyword, shimast.KindFalseKeyword, shimast.KindNullKeyword,
		shimast.KindRegularExpressionLiteral, shimast.KindIdentifier, shimast.KindArrowFunction,
		shimast.KindFunctionExpression:
		return true
	case shimast.KindPrefixUnaryExpression:
		operand := expression.AsPrefixUnaryExpression().Operand

		return operand.Kind == shimast.KindNumericLiteral || operand.Kind == shimast.KindBigIntLiteral
	case shimast.KindParenthesizedExpression, shimast.KindAsExpression, shimast.KindSatisfiesExpression,
		shimast.KindNonNullExpression, shimast.KindTypeAssertionExpression:
		return runsNoCode(expression.Expression())
	case shimast.KindArrayLiteralExpression:
		return !slices.ContainsFunc(expression.Elements(), func(element *shimast.Node) bool {
			return element.Kind != shimast.KindOmittedExpression && !runsNoCode(element)
		})
	case shimast.KindObjectLiteralExpression:
		return !slices.ContainsFunc(expression.Properties(), propertyRunsCode)
	default:
		return false
	}
}

// canRunLater reports whether nothing can see when an expression runs: it runs no other code and assigns
// nothing. A pattern whose elements are counted can move behind such a value, so no check of its
// names may stand in front of it.
func (analyzer *Analyzer) canRunLater(expression *shimast.Node) bool {
	return runsNoCode(expression) || analyzer.runsNoOtherCode(expression) &&
		!holdsOutsideFunctions(expression, isAssignment)
}

// isAssignment reports whether a node gives a variable a new value.
func isAssignment(node *shimast.Node) bool {
	return node.Kind == shimast.KindBinaryExpression &&
		isAssignmentOperator(node.AsBinaryExpression().OperatorToken.Kind)
}

// propertyRunsCode reports whether a property of an object literal does more than hold a value.
func propertyRunsCode(property *shimast.Node) bool {
	return property.Kind != shimast.KindShorthandPropertyAssignment &&
		(property.Kind != shimast.KindPropertyAssignment ||
			property.Name().Kind == shimast.KindComputedPropertyName ||
			!runsNoCode(property.Initializer()))
}
