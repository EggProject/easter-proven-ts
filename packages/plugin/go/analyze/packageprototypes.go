package analyze

import (
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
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

// keptPrototype follows the variables that keep a prototype.
type keptPrototype struct {
	analyzer *Analyzer
	// asked are the variables on the way, because two of them can have each other as a value.
	asked map[*shimast.Symbol]bool
}

// keepsPrototype reports whether a prototype stays where a file reads it: the file asks what
// it is, uses a member of it, or gives it to a function of JavaScript that writes nothing.
func (analyzer *Analyzer) keepsPrototype(node *shimast.Node) bool {
	kept := &keptPrototype{analyzer: analyzer, asked: map[*shimast.Symbol]bool{}}

	return kept.stays(node)
}

func (kept *keptPrototype) stays(node *shimast.Node) bool {
	placed := outerParent(node)

	switch parent := placed.parent; parent.Kind {
	case shimast.KindPropertyAccessExpression, shimast.KindElementAccessExpression:
		return parent.Expression() == placed.child
	case shimast.KindVariableDeclaration:
		return !isExportedVariable(parent) && kept.staysInVariable(parent.Name())
	case shimast.KindCallExpression:
		return readsPrototype(parent) || isCallOfCreate(parent)
	case shimast.KindBinaryExpression, shimast.KindConditionalExpression:
		return isQuestionAboutType(node) || kept.staysInResult(placed)
	case shimast.KindWhileStatement, shimast.KindPrefixUnaryExpression:
		return true
	default:
		return isQuestionAboutType(node)
	}
}

// staysInResult reports whether the prototype stays with the result of an operator or of a
// choice.
func (kept *keptPrototype) staysInResult(placed placement) bool {
	if placed.parent.Kind == shimast.KindConditionalExpression {
		return !givesOperand(placed) || kept.stays(placed.parent)
	}

	return givesOperand(placed) && kept.stays(placed.parent) && kept.staysInTarget(placed.parent)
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
		return slices.Contains([]string{prototypeName, prototypeMember}, textOfKey(keyOfAccess(target)))
	}

	return kept.staysInVariable(target)
}

// staysInVariable reports whether every use of a variable of the file keeps the prototype
// that the variable has.
func (kept *keptPrototype) staysInVariable(name *shimast.Node) bool {
	if name.Kind != shimast.KindIdentifier {
		return false
	}

	symbol := kept.analyzer.checker.GetSymbolAtLocation(name)
	if symbol == nil {
		return false
	}

	if kept.asked[symbol] {
		return true
	}

	kept.asked[symbol] = true
	uses := kept.analyzer.identifiersOf(sourceFileOf(name))[name.Text()]

	return !slices.ContainsFunc(uses, func(use *shimast.Node) bool {
		if use.Parent.Kind == shimast.KindExportSpecifier {
			return true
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
	default:
		return expression.Right == placed.child
	}
}

// writtenKey is the name that a key shows, also one that the file puts together from texts, or
// "".
func (analyzer *Analyzer) writtenKey(key *shimast.Node) string {
	if text := textOfKey(key); text != "" {
		return text
	}

	text, isText := analyzer.writtenText(key, map[*shimast.Node]bool{})
	if !isText {
		return ""
	}

	return text
}

// writtenText is the text that an expression of texts in the file gives.
func (analyzer *Analyzer) writtenText(node *shimast.Node, followed map[*shimast.Node]bool) (string, bool) {
	node = analyzer.originOf(node)
	if followed[node] {
		return "", false
	}

	followed[node] = true
	defer delete(followed, node)

	switch node.Kind {
	case shimast.KindStringLiteral, shimast.KindNoSubstitutionTemplateLiteral:
		return node.Text(), true
	case shimast.KindBinaryExpression:
		expression := node.AsBinaryExpression()
		if expression.OperatorToken.Kind != shimast.KindPlusToken {
			return "", false
		}

		first, isFirst := analyzer.writtenText(expression.Left, followed)
		second, isSecond := analyzer.writtenText(expression.Right, followed)

		return first + second, isFirst && isSecond
	case shimast.KindTemplateExpression:
		return analyzer.textOfTemplate(node.AsTemplateExpression(), followed)
	default:
		return "", false
	}
}

func (analyzer *Analyzer) textOfTemplate(
	template *shimast.TemplateExpression, followed map[*shimast.Node]bool,
) (string, bool) {
	parts := []string{template.Head.Text()}

	for _, span := range template.TemplateSpans.Nodes {
		part, isText := analyzer.writtenText(span.Expression(), followed)
		if !isText {
			return "", false
		}

		parts = append(parts, part, span.AsTemplateSpan().Literal.Text())
	}

	return strings.Join(parts, ""), true
}
