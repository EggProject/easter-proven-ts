package analyze

import (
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
}

// entryChecks renders the check of every parameter whose declared type has a condition. A default
// value runs before the body of the function, so the checks of what stands before it are also
// written into it.
func (analyzer *Analyzer) entryChecks(edits *fileEdits, functionNode *shimast.Node, name string) []string {
	walk := &entryWalk{edits: edits, ofNames: nil, checks: nil}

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

	walk.checkBefore(calledKey(declaration.PropertyNameOrName()))
	walk.checkBefore(declaration.Initializer())

	if call, checked := walk.ofNames[name]; checked {
		walk.checks = append(walk.checks, call)
	}

	if isPattern(name) {
		for _, element := range name.Elements() {
			walk.bind(element)
		}
	}
}

// checkBefore lets the checks so far run before an expression among the parameters. The start of the
// body repeats them, because a default value runs only when its argument is missing.
func (walk *entryWalk) checkBefore(expression *shimast.Node) {
	if expression != nil && !runsNoCode(expression) {
		walk.edits.runBefore(expression, walk.checks)
	}
}

// calledKey returns the expression of a computed key, and nil for a key that is a name or a member such
// as Keys.price. Such a key hands on no value of a parameter, and a declaration file repeats it, where a
// check would name an unknown function.
func calledKey(key *shimast.Node) *shimast.Node {
	if key.Kind != shimast.KindComputedPropertyName {
		return nil
	}

	owner := key.Expression()
	for owner.Kind == shimast.KindPropertyAccessExpression {
		owner = owner.Expression()
	}

	if owner.Kind == shimast.KindIdentifier {
		return nil
	}

	return key.Expression()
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
	edits.insertClosing(expression.End(), "))")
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
		return settings.OpenParenthesis + text + " === undefined || " + call + settings.CloseParenthesis, true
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

	first := slices.IndexFunc(fields, func(field *shimast.Node) bool { return !runsNoCode(field.Initializer()) })
	if first == notFound {
		return
	}

	edits.runBefore(fields[first].Initializer(), analyzer.propertyChecks(edits, functionNode, name))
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

// movedFields returns the fields with an initial value that TypeScript moves into the constructor of a
// class, behind the parameter properties. From the first target with fields of its own on, the fields
// leave the class only together with a public one, and otherwise run before these properties have their
// values (https://github.com/microsoft/TypeScript/issues/54206).
func (analyzer *Analyzer) movedFields(class *shimast.Node) []*shimast.Node {
	options := analyzer.program.TSProgram.Options()
	if options.GetEmitStandardClassFields() {
		return nil
	}

	fields := slices.DeleteFunc(slices.Clone(class.Members()), func(member *shimast.Node) bool {
		return member.Kind != shimast.KindPropertyDeclaration || isStatic(member) || member.Initializer() == nil
	})

	// The default of useDefineForClassFields says whether the target has fields of its own.
	var target shimcore.CompilerOptions

	target.Target = options.Target
	if target.GetUseDefineForClassFields() && !slices.ContainsFunc(fields, isPublicField) {
		return nil
	}

	return fields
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

// propertyRunsCode reports whether a property of an object literal does more than hold a value.
func propertyRunsCode(property *shimast.Node) bool {
	return property.Kind != shimast.KindShorthandPropertyAssignment &&
		(property.Kind != shimast.KindPropertyAssignment ||
			property.Name().Kind == shimast.KindComputedPropertyName ||
			!runsNoCode(property.Initializer()))
}
