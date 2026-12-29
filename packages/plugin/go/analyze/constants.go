package analyze

import (
	"math"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// builtInObject is the expression that makes the object a node names: the node
// itself, or the initial value of a constant whose object nothing can change.
// An object of a built-in class can get methods of its own, so a constant that
// is used for more than calling the methods of the class is not followed.
func (analyzer *Analyzer) builtInObject(node *shimast.Node) *shimast.Node {
	node = skipOuter(node)
	if node.Kind != shimast.KindIdentifier {
		return node
	}

	symbol := analyzer.checker.GetSymbolAtLocation(node)
	if symbol == nil || !isConstant(symbol) || symbol.ValueDeclaration().Initializer() == nil {
		return node
	}

	unchanged, known := analyzer.unchanged[symbol]
	if !known {
		unchanged = analyzer.isUnchanged(symbol)
		analyzer.unchanged[symbol] = unchanged
	}

	if !unchanged {
		return node
	}

	return skipOuter(symbol.ValueDeclaration().Initializer())
}

// isUnchanged reports whether every mention of a constant in its module only
// calls a method of its object or gives it to a method of a text. Code that is
// no module shares its constants with other files.
func (analyzer *Analyzer) isUnchanged(symbol *shimast.Symbol) bool {
	file := sourceFileOf(symbol.ValueDeclaration())
	if file == nil || !analyzer.isProjectFile(file) || analyzer.checker.GetSymbolAtLocation(file.AsNode()) == nil {
		return false
	}

	places, isKnown := analyzer.placesNaming(symbol)

	return isKnown && all(places, analyzer.keepsObject)
}

// keepsObject reports whether a mention of a constant cannot change its object:
// its declaration without export, the receiver of a call of a method that
// changes nothing, or an argument of a method of a text.
func (analyzer *Analyzer) keepsObject(identifier *shimast.Node) bool {
	parent := identifier.Parent

	switch parent.Kind {
	case shimast.KindVariableDeclaration:
		return parent.Name() == identifier && !analyzer.isVisibleOutside(parent)
	case shimast.KindPropertyAccessExpression:
		return parent.Expression() == identifier && isCallee(parent) && analyzer.isPureMethod(parent)
	case shimast.KindCallExpression:
		return parent.Expression() != identifier && analyzer.isTextMethod(parent.Expression())
	default:
		return false
	}
}

// isPureMethod reports whether a property access names a method of a regular
// expression or of an Intl.NumberFormat of the standard library that leaves the
// methods and the pattern of its object as they are.
func (analyzer *Analyzer) isPureMethod(access *shimast.Node) bool {
	name := access.AsPropertyAccessExpression().Name()

	switch name.Text() {
	case "exec", "test", formatMethod:
		return analyzer.isGlobalLibrary(name)
	default:
		return false
	}
}

// isTextMethod reports whether a callee is a method of the standard library
// that is called on a text.
func (analyzer *Analyzer) isTextMethod(callee *shimast.Node) bool {
	if callee.Kind != shimast.KindPropertyAccessExpression ||
		!analyzer.isGlobalLibrary(callee.AsPropertyAccessExpression().Name()) {
		return false
	}

	sort, found := analyzer.sortOfType(callee.Expression())

	return found && sort == smt.String
}

// finiteNumber is the number that an expression of constants has, in the arithmetic of the
// language: a literal, a constant with such a value under every name, a sign, or +, -, *, / and %
// of two of them. False means that the value is not known, or that it is no finite number: 1e999 is
// a literal and Infinity.
func (analyzer *Analyzer) finiteNumber(expression *shimast.Node) (float64, bool) {
	number := analyzer.constantNumber(expression, map[*shimast.Symbol]float64{})

	return number, !math.IsNaN(number) && !math.IsInf(number, settings.EmptyLength)
}

// constantNumber is finiteNumber with NaN for a value that is not known. Each constant is read
// once, and one that needs its own value has none.
func (analyzer *Analyzer) constantNumber(expression *shimast.Node, known map[*shimast.Symbol]float64) float64 {
	expression = skipOuter(expression)

	switch expression.Kind {
	case shimast.KindNumericLiteral:
		if number, isNumber := literalNumber(expression); isNumber {
			return number
		}
	case shimast.KindIdentifier:
		return analyzer.numberOfConstant(expression, known)
	case shimast.KindPrefixUnaryExpression:
		operand := analyzer.constantNumber(expression.AsPrefixUnaryExpression().Operand, known)

		switch expression.AsPrefixUnaryExpression().Operator {
		case shimast.KindMinusToken:
			return -operand
		case shimast.KindPlusToken:
			return operand
		default:
		}
	case shimast.KindBinaryExpression:
		operation := expression.AsBinaryExpression()

		return calculated(
			operation.OperatorToken.Kind,
			analyzer.constantNumber(operation.Left, known), analyzer.constantNumber(operation.Right, known),
		)
	default:
	}

	return math.NaN()
}

func (analyzer *Analyzer) numberOfConstant(name *shimast.Node, known map[*shimast.Symbol]float64) float64 {
	symbol := analyzer.valueSymbol(name)
	if symbol == nil || !isNamedConstant(symbol.ValueDeclaration()) {
		return math.NaN()
	}

	if number, found := known[symbol]; found {
		return number
	}

	known[symbol] = math.NaN()
	known[symbol] = analyzer.constantNumber(symbol.ValueDeclaration().Initializer(), known)

	return known[symbol]
}

// calculated is what an operator gives for two numbers, or NaN for one that is not read.
func calculated(operator shimast.Kind, left, right float64) float64 {
	switch operator {
	case shimast.KindPlusToken:
		return left + right
	case shimast.KindMinusToken:
		return left - right
	case shimast.KindAsteriskToken:
		return left * right
	case shimast.KindSlashToken:
		return left / right
	case shimast.KindPercentToken:
		return math.Mod(left, right)
	default:
		return math.NaN()
	}
}

// assignedAnywhere are the names that a function assigns, also in a nested one.
func (analyzer *Analyzer) assignedAnywhere(function *shimast.Node) map[string]bool {
	known, found := analyzer.assignedIn[function]
	if !found {
		known = namesAssignedAnywhere([]*shimast.Node{function})
		analyzer.assignedIn[function] = known
	}

	return known
}

// namesAssignedAnywhere are the names of every variable a scope assigns, also in
// a nested function and through a pattern such as [first] = values.
func namesAssignedAnywhere(scope []*shimast.Node) map[string]bool {
	names := map[string]bool{}

	var visit func(node *shimast.Node) bool

	visit = func(node *shimast.Node) bool {
		addAssignedNames(names, node)
		node.ForEachChild(visit)

		return false
	}

	for _, node := range scope {
		if node != nil {
			visit(node)
		}
	}

	return names
}
