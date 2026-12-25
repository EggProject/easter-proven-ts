package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// calleeOf is the function a call, a new expression or a tagged template
// runs.
func calleeOf(node *shimast.Node) *shimast.Node {
	if node.Kind == shimast.KindTaggedTemplateExpression {
		return skipOuter(node.AsTaggedTemplateExpression().Tag)
	}

	return skipOuter(node.Expression())
}

// accessed applies what reading or writing a member runs when a getter or a
// setter of the project can be behind its name. stored is the value a setter
// gets, or nil.
func (walker *ownershipWalker) accessed(node *shimast.Node, kind memberKind, stored *shimast.Node) {
	if walker.summary == nil && stored == nil {
		return
	}

	name, known := walker.analyzer.accessedName(node)
	if !known {
		walker.unnamedAccess(node.Expression(), kind)

		return
	}

	if effects := walker.analyzer.accessorEffects(node, name, kind); effects != nil {
		walker.accessorRuns(node, effects, stored)
	}
}

// unnamedAccess handles a member whose name is not written there: every
// accessor of the project can be behind it.
func (walker *ownershipWalker) unnamedAccess(object *shimast.Node, kind memberKind) {
	if walker.analyzer.unnamedRuns(object, kind) {
		walker.unanalysedCall()
	}
}

// unnamedRuns reports whether reading or writing a member of a value under a
// name that is not known can run an accessor that changes something. An array
// has one only where the project defines it for an element.
func (analyzer *Analyzer) unnamedRuns(object *shimast.Node, kind memberKind) bool {
	if analyzer.isArrayLikeNode(object) {
		return analyzer.overriddenRuns([]string{anyName})
	}

	return analyzer.accessorsChange(kind)
}

// accessorRuns applies what the accessors behind a member do.
func (walker *ownershipWalker) accessorRuns(node *shimast.Node, effects *functionEffects, stored *shimast.Node) {
	walker.runs(effects)

	object := node.Expression()

	if effects.receiver.changed {
		walker.writtenThrough(object)
	}

	if effects.receiver.kept != nil {
		walker.keep(walker.containerHolders(object), effects.receiver.kept, nil)
	}

	if stored != nil && effects.at(settings.FirstElement).kept != nil {
		walker.givenToSetter(node, stored, effects.at(settings.FirstElement).kept)
	}
}

// givenToSetter moves a value into a setter that stores it.
func (walker *ownershipWalker) givenToSetter(node, stored *shimast.Node, place *keptPlace) {
	holders := walker.holdersOf(stored)
	walker.keep(holders, place, walker.analyzer.writtenType(node))

	record := moveRecord{
		at: stored, into: "the setter " + nodeText(walker.file, node),
		location: walker.analyzer.location(walker.file, stored), stores: walker.storesAt(place), later: false,
		declared: walker.analyzer.writtenType(node), element: nil,
	}

	mutable := slices.DeleteFunc(holders, func(current *holder) bool { return !current.mutable })
	walker.moveInto(stored, mutable, &record, "pass a new object with the same fields")
}

func (analyzer *Analyzer) isArrayLikeNode(node *shimast.Node) bool {
	current := analyzer.checker.GetTypeAtLocation(node)

	return current != nil && analyzer.isArrayLike(current)
}

// converted records in a summary that values are converted to a number or a
// string, which runs valueOf, toString or Symbol.toPrimitive of an object.
func (walker *ownershipWalker) converted(values ...*shimast.Node) {
	if walker.summary != nil && walker.analyzer.conversionRuns(values...) {
		walker.unanalysedCall()
	}
}

// conversionRuns reports whether converting one of the values to a number or
// a string can run code of the project.
func (analyzer *Analyzer) conversionRuns(values ...*shimast.Node) bool {
	return slices.ContainsFunc(values, func(value *shimast.Node) bool {
		current := analyzer.checker.GetTypeAtLocation(value)
		isObject := analyzer.isReferenceType(current) || analyzer.hidesObject(value)

		return !analyzer.foreignType(current) || isObject && analyzer.overriddenRuns(conversionMembers())
	})
}

// convertsOperands reports whether an operator converts objects to numbers
// or strings. A comparison with null or undefined converts nothing
// (ECMAScript, IsLooselyEqual).
func (analyzer *Analyzer) convertsOperands(expression *shimast.BinaryExpression) bool {
	switch operator := expression.OperatorToken.Kind; operator {
	case shimast.KindEqualsEqualsToken, shimast.KindExclamationEqualsToken:
		return !analyzer.isWrittenNullish(expression.Left) && !analyzer.isWrittenNullish(expression.Right)
	case shimast.KindEqualsEqualsEqualsToken, shimast.KindExclamationEqualsEqualsToken, shimast.KindInKeyword,
		shimast.KindInstanceOfKeyword:
		return false
	default:
		return !givesRight(operator) && !givesEither(operator)
	}
}

// isWrittenNullish reports whether an expression is written as null or
// undefined. A type is no proof of it: an assertion gives any type.
func (analyzer *Analyzer) isWrittenNullish(node *shimast.Node) bool {
	node = skipOuter(node)
	if node.Kind != shimast.KindIdentifier || node.Text() != undefinedText {
		return node.Kind == shimast.KindNullKeyword
	}

	symbol := analyzer.checker.GetSymbolAtLocation(node)

	return symbol == nil || symbol.ValueDeclaration() == nil
}

func templateValues(template *shimast.Node) []*shimast.Node {
	spans := template.AsTemplateExpression().TemplateSpans.Nodes
	values := make([]*shimast.Node, settings.EmptyLength, len(spans))

	for _, span := range spans {
		values = append(values, span.Expression())
	}

	return values
}

// iterated records in a summary that a value is iterated, which runs its
// Symbol.iterator: code of the project unless the type comes from outside it.
func (walker *ownershipWalker) iterated(value *shimast.Node) {
	if walker.summary != nil && walker.analyzer.iterationRuns(value) {
		walker.unanalysedCall()
	}
}

// iterationRuns reports whether iterating a value can run code of the
// project.
func (analyzer *Analyzer) iterationRuns(value *shimast.Node) bool {
	current := analyzer.checker.GetTypeAtLocation(value)

	return !analyzer.iteratesOutside(current) ||
		analyzer.isReferenceType(current) && analyzer.overriddenRuns(iterationMembers())
}

func (analyzer *Analyzer) iteratesOutside(current *shimchecker.Type) bool {
	switch {
	case current == nil:
		return false
	case current.Flags()&shimchecker.TypeFlagsUnionOrIntersection != noFlags:
		return !slices.ContainsFunc(current.Types(), func(member *shimchecker.Type) bool {
			return !analyzer.iteratesOutside(member)
		})
	case current.Flags()&referenceFlags == noFlags:
		return true
	case current.Flags()&shimchecker.TypeFlagsObject == noFlags:
		return false
	default:
		return analyzer.isArrayLike(current) || analyzer.declaredOutside(current.Symbol()) &&
			slices.Contains(standardIterables(), current.Symbol().Name())
	}
}

// standardIterables are the types of the standard library whose iterator runs
// no code of the project. The iterator of any other type can be a generator of
// the project.
func standardIterables() []string {
	return []string{
		mapTypeName, setTypeName, readonlyMapTypeName, readonlySetTypeName, stringTypeName,
		"ArrayIterator", "MapIterator", "SetIterator", "StringIterator", "RegExpStringIterator",
		"Int8Array", "Uint8Array", "Uint8ClampedArray", "Int16Array", "Uint16Array", "Int32Array", "Uint32Array",
		"Float16Array", "Float32Array", "Float64Array", "BigInt64Array", "BigUint64Array",
	}
}

// destructured records in a summary that a pattern reads a value: an array
// pattern iterates it, an object pattern can run a getter.
func (walker *ownershipWalker) destructured(pattern *shimast.Node) {
	if walker.summary != nil && walker.analyzer.patternRuns(pattern) {
		walker.unanalysedCall()
	}
}

// patternRuns reports whether reading a value into a pattern can run code of
// the project.
func (analyzer *Analyzer) patternRuns(pattern *shimast.Node) bool {
	switch pattern.Kind {
	case shimast.KindArrayLiteralExpression:
		return analyzer.iterationRuns(pattern)
	case shimast.KindObjectLiteralExpression:
		return analyzer.fieldsRun(pattern)
	case shimast.KindArrayBindingPattern:
		return analyzer.iterationRuns(pattern) || analyzer.nestedPatternRuns(pattern)
	case shimast.KindObjectBindingPattern:
		return analyzer.fieldsRun(pattern) || analyzer.nestedPatternRuns(pattern)
	default:
		return false
	}
}

func (analyzer *Analyzer) nestedPatternRuns(pattern *shimast.Node) bool {
	return slices.ContainsFunc(pattern.Elements(), func(element *shimast.Node) bool {
		return element.Name() != nil && analyzer.patternRuns(element.Name())
	})
}

// readFields records in a summary that every field of a value is read.
func (walker *ownershipWalker) readFields(value *shimast.Node) {
	if walker.summary != nil && walker.analyzer.fieldsRun(value) {
		walker.unanalysedCall()
	}
}

// fieldsRun reports whether reading the fields of a value can run a getter of
// the project that changes something. The type does not show every field, so
// every such getter counts, unless the value is an array.
func (analyzer *Analyzer) fieldsRun(value *shimast.Node) bool {
	return analyzer.unnamedRuns(value, getterMember)
}

// implicitRun applies what evaluating an expression runs without a call: a
// getter, the conversion of an object to a number or a string, or the
// iterator of an object. That code can change what other references see, like
// a call.
func (prover *prover) implicitRun(node *shimast.Node) {
	if !prover.analyzer.ownership {
		return
	}

	effects, runs := prover.analyzer.implicitEffects(node)
	if !runs {
		return
	}

	prover.obligateBorrowedDuring(node, nodeText(prover.file, node), effects)
	prover.startEpoch()
}

// implicitEffects is what evaluating an expression runs without a call, nil
// when that is not known, and false when it runs nothing that changes a
// value.
func (analyzer *Analyzer) implicitEffects(node *shimast.Node) (*functionEffects, bool) {
	switch node.Kind {
	case shimast.KindPropertyAccessExpression, shimast.KindElementAccessExpression:
		return analyzer.getterEffects(node)
	case shimast.KindBinaryExpression:
		expression := node.AsBinaryExpression()

		return nil, analyzer.convertsOperands(expression) &&
			analyzer.conversionRuns(expression.Left, expression.Right)
	case shimast.KindPrefixUnaryExpression:
		unary := node.AsPrefixUnaryExpression()

		return nil, unary.Operator != shimast.KindExclamationToken && analyzer.conversionRuns(unary.Operand)
	case shimast.KindArrayLiteralExpression:
		return nil, slices.ContainsFunc(node.Elements(), analyzer.spreadRuns)
	case shimast.KindCallExpression, shimast.KindNewExpression:
		return nil, slices.ContainsFunc(node.Arguments(), analyzer.spreadRuns)
	case shimast.KindObjectLiteralExpression:
		return nil, slices.ContainsFunc(node.Properties(), analyzer.spreadFieldsRun)
	default:
		return nil, false
	}
}

func (analyzer *Analyzer) spreadRuns(element *shimast.Node) bool {
	return element.Kind == shimast.KindSpreadElement && analyzer.iterationRuns(element.Expression())
}

func (analyzer *Analyzer) spreadFieldsRun(property *shimast.Node) bool {
	return property.Kind == shimast.KindSpreadAssignment && analyzer.fieldsRun(property.Expression())
}

// getterEffects is what reading a member runs, and false when no getter of
// the project that changes something can be behind it.
func (analyzer *Analyzer) getterEffects(node *shimast.Node) (*functionEffects, bool) {
	name, known := analyzer.accessedName(node)
	if !known {
		return nil, analyzer.unnamedRuns(node.Expression(), getterMember)
	}

	effects := analyzer.accessorEffects(node, name, getterMember)

	return effects, effects != nil && !effects.disturbed.changesNothing()
}

// taggedCall applies what the function of a tagged template does with the
// values between its texts.
func (walker *ownershipWalker) taggedCall(node *shimast.Node) {
	var values []*shimast.Node

	if template := node.AsTaggedTemplateExpression().Template; template.Kind == shimast.KindTemplateExpression {
		values = templateValues(template)
	}

	declaration := walker.analyzer.projectCallee(node)
	if declaration == nil {
		walker.outsideTag(node, values)

		return
	}

	effects := walker.analyzer.calledEffects(node, declaration)
	parameters := argumentParameters(declaration)
	lent := make([]lentArgument, settings.EmptyLength, len(values))

	for index, value := range values {
		// The first parameter gets the texts.
		if parameter := parameterAt(parameters, index+singleArgument); parameter != nil {
			lent = append(lent, walker.lentTemplateValue(value, parameter, effects.at(index+singleArgument)))
		}
	}

	walker.applyCall(node, effects, lent)
}

// outsideTag gives the values of a tagged template to a function outside the
// project.
func (walker *ownershipWalker) outsideTag(node *shimast.Node, values []*shimast.Node) {
	walker.unanalysedCall()

	lent := make([]lentArgument, settings.EmptyLength, len(values))
	for _, value := range values {
		lent = append(lent, walker.lentOutside(value, nodeText(walker.file, value)))
	}

	for index := range lent {
		walker.applyEffect(node, &lent[index])
	}
}

func (walker *ownershipWalker) lentTemplateValue(
	value, parameter *shimast.Node, effect parameterEffect,
) lentArgument {
	current := lentArgument{
		node: value, declared: nil, parameter: declarationName(parameter), holders: nil, effect: effect,
		callback: false, callbackChanges: false, readonly: walker.analyzer.readonlyParameter(parameter),
	}
	walker.lentHolders(&current)

	return current
}

// yieldExpression walks yield value: the code that runs through the generator
// gets the value, like a returned one.
func (walker *ownershipWalker) yieldExpression(node *shimast.Node) {
	yielded := node.AsYieldExpression().Expression
	if yielded == nil {
		return
	}

	walker.expression(yielded)
	walker.returned(yielded)
}
