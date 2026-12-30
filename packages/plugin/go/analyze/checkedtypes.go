package analyze

import (
	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// typeTrust is what is known of the written type of an expression.
type typeTrust struct {
	// checked is set when the value is proven to have the type: it was checked
	// where it was passed, stored or returned under an annotation.
	checked bool
	// absent is set when the value can be undefined although the type does not
	// say so: the ! is no proof, and without noUncheckedIndexedAccess the type of
	// an element does not show that the array can be shorter.
	absent bool
}

// or is the trust in a value that is one of two.
func (trust typeTrust) or(other typeTrust) typeTrust {
	return typeTrust{checked: trust.checked && other.checked, absent: trust.absent || other.absent}
}

func present() typeTrust   { return typeTrust{checked: true, absent: false} }
func unchecked() typeTrust { return typeTrust{checked: false, absent: true} }

// checkedType is the written type of an expression whose value the prover does
// not know, or nil when the value is not proven to have it. Only a value read
// from an annotated place has one: a parameter, a field, an element, a result,
// and a constant that got its value from one.
func (analyzer *Analyzer) checkedType(expression *shimast.Node) *shape {
	if defaulted := analyzer.partWithDefault(expression); defaulted != nil {
		return defaulted
	}

	written := analyzer.writtenType(expression)
	if written == nil {
		return nil
	}

	trust := analyzer.trustOf(expression)

	switch {
	case !trust.checked:
		return nil
	case trust.absent:
		return optionalShape(withoutUndefined(written))
	default:
		return withoutUndefined(written)
	}
}

// partWithDefault is checkedType for a constant that a pattern gives a default value, which
// stands in for undefined: one of two types, each of which was checked. It is nil for every
// other expression.
func (analyzer *Analyzer) partWithDefault(expression *shimast.Node) *shape {
	element := analyzer.elementWithDefault(expression)
	if element == nil {
		return nil
	}

	around := element.Parent.Parent
	if around.Kind != shimast.KindVariableDeclaration || !isConstantDeclaration(around) ||
		!analyzer.trustOfDeclaration(around).checked {
		return nil
	}

	part, standard := analyzer.partInPattern(element), analyzer.checkedType(element.Initializer())
	if part == nil || standard == nil {
		return nil
	}

	return analyzer.unionOf([]*shape{withoutUndefined(part), standard})
}

// elementWithDefault is the element of a pattern with a default value that an expression names,
// or nil.
func (analyzer *Analyzer) elementWithDefault(expression *shimast.Node) *shimast.Node {
	symbol := analyzer.valueSymbol(skipOuter(expression))
	if symbol == nil || symbol.ValueDeclaration() == nil {
		return nil
	}

	element := symbol.ValueDeclaration()
	if element.Kind != shimast.KindBindingElement || element.Initializer() == nil {
		return nil
	}

	return element
}

// checkedElements is the written type of the elements of a list that is
// spread, or nil when they are not proven to have it.
func (analyzer *Analyzer) checkedElements(list *shimast.Node) *shape {
	if !analyzer.trustOf(list).checked {
		return nil
	}

	return analyzer.spreadType(list)
}

// withoutUndefined is a type without the undefined that is a member of it.
func withoutUndefined(written *shape) *shape {
	if written.kind != shapeUnion {
		return written
	}

	members := make([]*shape, settings.EmptyLength, len(written.members))

	for _, member := range written.members {
		if member.kind != shapeLiteral || member.literal != undefinedText {
			members = append(members, withoutUndefined(member))
		}
	}

	if len(members) == singleMember {
		return members[settings.FirstElement]
	}

	return newShape(shapeUnion, written.name, members...)
}

func (analyzer *Analyzer) trustOf(expression *shimast.Node) typeTrust {
	if outerAssertion(expression) != nil {
		return unchecked()
	}

	expression = skipOuter(expression)

	trust := analyzer.trustOfForm(expression)
	trust.absent = trust.absent || analyzer.acceptsAbsent(analyzer.checker.GetTypeAtLocation(expression))

	return trust
}

func (analyzer *Analyzer) trustOfForm(expression *shimast.Node) typeTrust {
	switch expression.Kind {
	case shimast.KindIdentifier:
		return analyzer.trustOfName(analyzer.valueSymbol(expression))
	case shimast.KindThisKeyword:
		return present()
	case shimast.KindPropertyAccessExpression, shimast.KindElementAccessExpression:
		return analyzer.trustOfMember(expression)
	case shimast.KindArrayLiteralExpression:
		return analyzer.trustOfElements(expression.Elements())
	default:
		return analyzer.trustOfResult(expression)
	}
}

// trustOfResult is trustOf for what an operator or a call gives.
func (analyzer *Analyzer) trustOfResult(expression *shimast.Node) typeTrust {
	switch expression.Kind {
	case shimast.KindConditionalExpression:
		conditional := expression.AsConditionalExpression()

		return analyzer.trustOf(conditional.WhenTrue).or(analyzer.trustOf(conditional.WhenFalse))
	case shimast.KindBinaryExpression:
		return analyzer.trustOfOperator(expression.AsBinaryExpression())
	case shimast.KindAwaitExpression:
		return analyzer.trustOf(expression.Expression())
	case shimast.KindCallExpression:
		return analyzer.trustOfCall(expression)
	case shimast.KindNewExpression:
		return typeTrust{checked: len(expression.Arguments()) == settings.EmptyLength ||
			!analyzer.callsStandardLibrary(expression), absent: false}
	default:
		return unchecked()
	}
}

func (analyzer *Analyzer) trustOfElements(elements []*shimast.Node) typeTrust {
	trust := present()

	for _, element := range elements {
		if isSpread(element) {
			element = element.Expression()
		}

		trust = trust.or(analyzer.trustOf(element))
	}

	return trust
}

// trustOfOperator is the trust in the operands that can be the result. The left
// one of ?? and || is that only when it is present. The left one of && is that
// when it is absent, too.
func (analyzer *Analyzer) trustOfOperator(expression *shimast.BinaryExpression) typeTrust {
	right := analyzer.trustOf(expression.Right)

	switch expression.OperatorToken.Kind {
	case shimast.KindCommaToken, shimast.KindEqualsToken:
		return right
	case shimast.KindAmpersandAmpersandToken, shimast.KindAmpersandAmpersandEqualsToken:
		return analyzer.trustOf(expression.Left).or(right)
	default:
		left := analyzer.trustOf(expression.Left)

		return typeTrust{checked: left.checked && right.checked, absent: right.absent}
	}
}

// trustOfCall trusts the declared result of a function of the project, which is
// checked where it returns, and what a method of the library gives out of a
// value that is trusted.
func (analyzer *Analyzer) trustOfCall(call *shimast.Node) typeTrust {
	if analyzer.namesClone(call) {
		return analyzer.trustOf(call.Arguments()[settings.FirstElement])
	}

	callee := skipOuter(call.Expression())
	if analyzer.projectCallee(call) != nil || !isMemberAccess(callee) {
		return present()
	}

	if method, named := analyzer.accessedName(callee); named && method == mapMethod {
		// Only an annotated callback gives the elements a type (spreadType).
		return present()
	}

	return typeTrust{checked: analyzer.trustOf(callee.Expression()).checked, absent: false}
}

// trustOfMember trusts a member whose place is annotated: what is written into
// a field that has only an initial value is not checked.
func (analyzer *Analyzer) trustOfMember(access *shimast.Node) typeTrust {
	container := access.Expression()
	checked := analyzer.trustOf(container).checked

	if access.Kind == shimast.KindPropertyAccessExpression {
		if analyzer.annotatedType(analyzer.valueSymbol(access.Name())) != nil {
			return typeTrust{checked: checked, absent: false}
		}

		checked = checked && analyzer.memberType(analyzer.valueSymbol(access.Name())) == nil
	}

	return typeTrust{
		checked: checked && analyzer.writtenType(container) != nil, absent: !analyzer.showsAbsentElements(),
	}
}

// showsAbsentElements reports whether the type of an element shows that it can
// be absent.
func (analyzer *Analyzer) showsAbsentElements() bool {
	return analyzer.program.TSProgram.Options().NoUncheckedIndexedAccess.IsTrue()
}

func (analyzer *Analyzer) trustOfName(symbol *shimast.Symbol) typeTrust {
	if symbol == nil || symbol.ValueDeclaration() == nil {
		return unchecked()
	}

	if known, found := analyzer.typeTrusts[symbol]; found {
		return known
	}

	// A variable can be read from itself.
	analyzer.typeTrusts[symbol] = unchecked()

	trust := analyzer.trustOfDeclaration(symbol.ValueDeclaration())
	if analyzer.acceptsAbsent(shimchecker.Checker_getTypeOfSymbol(analyzer.checker, symbol)) {
		// The type at each place of the name shows whether a test narrowed it.
		trust.absent = false
	}

	analyzer.typeTrusts[symbol] = trust

	return trust
}

// trustOfDeclaration trusts an annotated name, and a constant as far as the
// value it is made with.
func (analyzer *Analyzer) trustOfDeclaration(declaration *shimast.Node) typeTrust {
	switch {
	case declaration.Kind == shimast.KindBindingElement:
		return analyzer.trustOfPart(declaration)
	case declaration.Kind == shimast.KindParameter:
		return present()
	case declaration.Kind != shimast.KindVariableDeclaration:
		return unchecked()
	case declaration.Type() != nil:
		// Another function can read a variable before its first value is assigned.
		return typeTrust{checked: true, absent: !isConstantDeclaration(declaration) &&
			declaration.Initializer() == nil && !isAmbient(declaration)}
	default:
		return analyzer.trustOfUntyped(declaration)
	}
}

// trustOfUntyped is trustOfDeclaration for a variable without an annotation.
func (analyzer *Analyzer) trustOfUntyped(declaration *shimast.Node) typeTrust {
	switch {
	case !isConstantDeclaration(declaration):
		return unchecked()
	case declaration.Initializer() != nil:
		return analyzer.trustOf(declaration.Initializer())
	case declaration.Parent.Parent != nil && declaration.Parent.Parent.Kind == shimast.KindForOfStatement:
		return analyzer.trustOfWalked(declaration.Parent.Parent.AsForInOrOfStatement().Expression)
	default:
		return unchecked()
	}
}

// trustOfWalked trusts the element of a loop as far as its list. A copy that a constant
// names is no proof: something else can be added to it.
func (analyzer *Analyzer) trustOfWalked(list *shimast.Node) typeTrust {
	if walked := skipOuter(list); analyzer.copyNamed(walked) != walked && analyzer.writtenType(walked) == nil {
		return unchecked()
	}

	return analyzer.trustOf(list)
}

// trustOfPart trusts a name in the pattern of a constant as far as what the
// pattern reads. The names in the pattern of a parameter get no check.
func (analyzer *Analyzer) trustOfPart(element *shimast.Node) typeTrust {
	around := element.Parent.Parent
	if around.Kind == shimast.KindParameter || element.Initializer() != nil ||
		around.Kind == shimast.KindVariableDeclaration && !isConstantDeclaration(around) ||
		analyzer.declarationType(around) == nil {
		return unchecked()
	}

	return typeTrust{
		checked: analyzer.trustOfDeclaration(around).checked,
		absent:  element.Parent.Kind == shimast.KindArrayBindingPattern && !analyzer.showsAbsentElements(),
	}
}

// acceptsAbsent reports whether null or undefined is a value of a type.
func (analyzer *Analyzer) acceptsAbsent(current *shimchecker.Type) bool {
	const absent = shimchecker.TypeFlagsUndefined | shimchecker.TypeFlagsNull | shimchecker.TypeFlagsVoid

	for _, part := range analyzer.unionParts(current) {
		if part.Flags()&absent != noFlags {
			return true
		}
	}

	return false
}
