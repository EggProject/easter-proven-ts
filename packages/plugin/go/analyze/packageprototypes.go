package analyze

import (
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// A prototype of JavaScript that leaves the place where a file reads it can reach a function
// that writes it, such as one of another package, whose code nobody reads. This file lists
// what a file can do with a prototype that it does not make itself. Everything else gives it
// away.

// givesAwayPrototype reports whether a node reads such a prototype, or takes the function that
// does, and more follows than a question or the use of a member.
func (analyzer *Analyzer) givesAwayPrototype(node *shimast.Node) bool {
	switch node.Kind {
	case shimast.KindStringLiteral, shimast.KindNoSubstitutionTemplateLiteral:
		return node.Text() == prototypeName && !isOnlyKey(node)
	default:
		return isAccess(node) && analyzer.isPrototypeGivenAway(node) || takesPrototype(node) ||
			readsPrototype(node) && !analyzer.keepsPrototype(node)
	}
}

// takesPrototype reports whether a node takes a prototype, or a function that gives one or that
// writes members, by a pattern.
func takesPrototype(node *shimast.Node) bool {
	switch node.Kind {
	case shimast.KindBindingElement:
		return node.Parent.Kind == shimast.KindObjectBindingPattern && namesPrototype(takenName(node))
	case shimast.KindPropertyAssignment, shimast.KindShorthandPropertyAssignment:
		return isInWrittenPattern(node) && takesHidden(node.Name())
	default:
		return false
	}
}

// namesPrototype reports whether a member with a name is a prototype, or gives one.
func namesPrototype(name string) bool {
	return slices.Contains([]string{prototypeName, prototypeMember, getPrototypeMethod}, name)
}

// isInWrittenPattern reports whether a property stands in a pattern that takes values, as in
// ({ price } = prices), and not in a new object.
func isInWrittenPattern(property *shimast.Node) bool {
	target := property.Name()
	if property.Kind == shimast.KindPropertyAssignment {
		target = skipOuter(property.Initializer())
	}

	return inAssignmentPattern(target)
}

// takesHidden reports whether the name of a property in such a pattern is one of a prototype
// or of a function that writes members, or one that the program computes.
func takesHidden(name *shimast.Node) bool {
	return name.Kind == shimast.KindComputedPropertyName || namesPrototype(name.Text()) ||
		slices.Contains(writersByCall(), name.Text())
}

// isPrototypeGivenAway does the same for a member.
func (analyzer *Analyzer) isPrototypeGivenAway(member *shimast.Node) bool {
	switch analyzer.writtenKey(keyOfAccess(member)) {
	case getPrototypeMethod:
		return !isCalled(member)
	case prototypeName:
		return !isWritten(member) && !analyzer.keepsPrototype(member)
	case prototypeMember:
		return !isWritten(member) && !analyzer.isPrototypeOfFile(member) && !analyzer.keepsPrototype(member)
	default:
		return false
	}
}

func (analyzer *Analyzer) isPrototypeOfFile(member *shimast.Node) bool {
	return member.Kind == shimast.KindPropertyAccessExpression && analyzer.isOwnPrototype(member)
}

// readsPrototype reports whether a node is a call of Object.getPrototypeOf or of the function of
// Reflect with this name.
func readsPrototype(call *shimast.Node) bool {
	if call.Kind != shimast.KindCallExpression {
		return false
	}

	callee := skipOuter(call.Expression())

	return isAccess(callee) && textOfKey(keyOfAccess(callee)) == getPrototypeMethod
}

// isOnlyKey reports whether a text is the name of a member after an object or in a new one, or
// one side of a comparison.
func isOnlyKey(text *shimast.Node) bool {
	switch parent := text.Parent; parent.Kind {
	case shimast.KindElementAccessExpression, shimast.KindCaseClause:
		return true
	case shimast.KindPropertyAssignment:
		return parent.Name() == text
	default:
		return isQuestionAboutType(text)
	}
}

// keptPrototype follows a value that is a prototype, or can be one, to the places that get it.
type keptPrototype struct {
	analyzer *Analyzer
	// asked are the variables on the way, because two of them can have each other as a value.
	asked map[*shimast.Symbol]bool
	// mayLeave says that only a call of the value counts, and not that another function, a
	// member or the caller gets it.
	mayLeave bool
}

// keepsPrototype reports whether a prototype stays where a file reads it: the file asks what
// it is, uses a member of it, or gives it to a function of JavaScript that writes nothing.
func (analyzer *Analyzer) keepsPrototype(node *shimast.Node) bool {
	kept := &keptPrototype{analyzer: analyzer, mayLeave: false, asked: map[*shimast.Symbol]bool{}}

	return kept.stays(node)
}

func (kept *keptPrototype) stays(node *shimast.Node) bool {
	placed := uncastPlace(node)

	switch parent := placed.parent; parent.Kind {
	case shimast.KindPropertyAccessExpression, shimast.KindElementAccessExpression:
		return parent.Expression() != placed.child || kept.staysInOwner(parent)
	case shimast.KindVariableDeclaration:
		return kept.staysInDeclaration(parent)
	case shimast.KindCallExpression, shimast.KindNewExpression, shimast.KindTaggedTemplateExpression:
		return kept.staysInCall(placed)
	case shimast.KindBinaryExpression, shimast.KindConditionalExpression:
		return kept.staysInOperator(node)
	case shimast.KindWhileStatement, shimast.KindPrefixUnaryExpression:
		return true
	default:
		return kept.mayLeave || isQuestionAboutType(node)
	}
}

// staysInOwner reports whether a member of the value neither calls it nor gives it itself.
func (kept *keptPrototype) staysInOwner(member *shimast.Node) bool {
	return !isCaller(member) &&
		(kept.mayLeave || kept.analyzer.writtenKey(keyOfAccess(member)) != valueOfMethod)
}

func (kept *keptPrototype) staysInOperator(node *shimast.Node) bool {
	return !kept.isAskedOfClass(node) && (isQuestionAboutType(node) || kept.staysInResult(uncastPlace(node)))
}

// isAskedOfClass reports whether a class that is none of JavaScript gets the value by an
// instanceof.
func (kept *keptPrototype) isAskedOfClass(node *shimast.Node) bool {
	asked := classThatIsAsked(node)

	return asked != nil && !kept.mayLeave &&
		(asked.Kind != shimast.KindIdentifier || !kept.analyzer.isUseOfGlobal(asked))
}

func (kept *keptPrototype) staysInDeclaration(declaration *shimast.Node) bool {
	if pattern := declaration.Name(); pattern.Kind != shimast.KindIdentifier {
		return kept.mayLeave || takesOnlyFunctions(pattern)
	}

	return (kept.mayLeave || !isExportedVariable(declaration)) && kept.staysInVariable(declaration.Name())
}

// staysInCall reports whether a call is not one of the value, and gets it only when it may
// leave, or writes nothing. A function of Reflect can call a value that it gets.
func (kept *keptPrototype) staysInCall(placed placement) bool {
	callee := calleeOf(placed.parent)

	switch {
	case callee == skipOuter(placed.child):
		return false
	case readsPrototype(placed.parent):
		return true
	case kept.mayLeave:
		return !isMemberOfReflect(callee)
	default:
		return isCallOfCreate(placed.parent)
	}
}

// isMemberOfReflect reports whether a callee is a function of Reflect, which can call another
// one, such as Reflect.apply.
func isMemberOfReflect(callee *shimast.Node) bool {
	return isAccess(callee) && isNamed(skipOuter(callee.Expression()), reflectNamespace)
}

// staysInResult reports whether the prototype stays with the result of an operator or of a
// choice.
func (kept *keptPrototype) staysInResult(placed placement) bool {
	if placed.parent.Kind == shimast.KindConditionalExpression {
		return !givesOperand(placed) || kept.stays(placed.parent)
	}

	if !givesOperand(placed) {
		// The target of ||= gives the value that it has.
		return !isAssignmentOperator(placed.parent.AsBinaryExpression().OperatorToken.Kind) ||
			kept.mayLeave && kept.stays(placed.parent)
	}

	return kept.stays(placed.parent) && kept.staysInTarget(placed.parent)
}

// staysInTarget reports whether an operator writes nothing, or writes a variable that keeps
// the prototype, or gives it to a member that is a prototype again.
func (kept *keptPrototype) staysInTarget(operation *shimast.Node) bool {
	expression := operation.AsBinaryExpression()
	if !isAssignmentOperator(expression.OperatorToken.Kind) {
		return true
	}

	target := skipOuter(expression.Left)
	if isAccess(target) {
		return kept.mayLeave ||
			slices.Contains([]string{prototypeName, prototypeMember}, textOfKey(keyOfAccess(target)))
	}

	return kept.staysInVariable(target)
}

// staysInVariable reports whether every use of a variable of the file keeps the prototype
// that the variable has.
func (kept *keptPrototype) staysInVariable(name *shimast.Node) bool {
	if name.Kind != shimast.KindIdentifier {
		return kept.mayLeave
	}

	symbol := kept.analyzer.checker.GetSymbolAtLocation(name)
	if symbol == nil {
		return false
	}

	if kept.asked[symbol] {
		return true
	}

	kept.asked[symbol] = true
	uses := kept.analyzer.usesIn(sourceFileOf(name)).written[name.Text()]

	return !slices.ContainsFunc(uses, func(use *shimast.Node) bool {
		if use.Parent.Kind == shimast.KindExportSpecifier {
			return !kept.mayLeave
		}

		isDeclared := use.Parent.Kind == shimast.KindVariableDeclaration && use.Parent.Name() == use

		return kept.analyzer.symbolOfUse(use) == symbol && !isDeclared && !isWritten(use) && !kept.stays(use)
	})
}

// isCallOfCreate reports whether a call is Object.create, which reads the prototype only.
func isCallOfCreate(call *shimast.Node) bool {
	callee := skipOuter(call.Expression())

	return isAccess(callee) && isNamed(skipOuter(callee.Expression()), objectTypeName) &&
		textOfKey(keyOfAccess(callee)) == createMethod
}

// givesOperand reports whether the result of an operator, or of a choice, can be the operand
// that stands in the given place.
func givesOperand(placed placement) bool {
	if placed.parent.Kind == shimast.KindConditionalExpression {
		return placed.parent.AsConditionalExpression().Condition != placed.child
	}

	expression := placed.parent.AsBinaryExpression()

	switch expression.OperatorToken.Kind {
	case shimast.KindBarBarToken, shimast.KindQuestionQuestionToken, shimast.KindAmpersandAmpersandToken:
		return true
	case shimast.KindCommaToken:
		return expression.Right == placed.child
	default:
		return isAssignmentOperator(expression.OperatorToken.Kind) && expression.Right == placed.child
	}
}

// writtenKey is the name that a key shows, also one that the file puts together from texts, or
// "".
func (analyzer *Analyzer) writtenKey(key *shimast.Node) string {
	if text := textOfKey(key); text != "" {
		return text
	}

	texts := &writtenTexts{analyzer: analyzer, known: map[*shimast.Node]*string{}}
	if text := texts.textOf(key); text != nil {
		return *text
	}

	return ""
}

// writtenTexts reads the texts that a file puts together from others.
type writtenTexts struct {
	analyzer *Analyzer
	// known has each expression once, with nil for one that shows no text and for one that is
	// still being read. A value that uses an earlier one twice, over and over, would be read
	// a billion times after thirty lines without it.
	known map[*shimast.Node]*string
}

// textOf is the text that an expression of texts gives, or nil. No name of JavaScript is as long
// as the longest text that is put together.
func (texts *writtenTexts) textOf(node *shimast.Node) *string {
	node = texts.analyzer.originOf(node)
	if text, isKnown := texts.known[node]; isKnown {
		return text
	}

	texts.known[node] = nil

	if text := texts.read(node); text != nil && len(*text) <= settings.LongestPackageFormula {
		texts.known[node] = text
	}

	return texts.known[node]
}

func (texts *writtenTexts) read(node *shimast.Node) *string {
	switch node.Kind {
	case shimast.KindStringLiteral, shimast.KindNoSubstitutionTemplateLiteral:
		text := node.Text()

		return &text
	case shimast.KindBinaryExpression:
		expression := node.AsBinaryExpression()
		if expression.OperatorToken.Kind != shimast.KindPlusToken {
			return nil
		}

		first, second := texts.textOf(expression.Left), texts.textOf(expression.Right)
		if first == nil || second == nil {
			return nil
		}

		both := *first + *second

		return &both
	case shimast.KindTemplateExpression:
		return texts.readTemplate(node.AsTemplateExpression())
	default:
		return nil
	}
}

func (texts *writtenTexts) readTemplate(template *shimast.TemplateExpression) *string {
	parts := []string{template.Head.Text()}

	for _, span := range template.TemplateSpans.Nodes {
		part := texts.textOf(span.Expression())
		if part == nil {
			return nil
		}

		parts = append(parts, *part, span.AsTemplateSpan().Literal.Text())
	}

	whole := strings.Join(parts, "")

	return &whole
}
