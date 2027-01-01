package analyze

import (
	"cmp"
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// The proof of a function of a package knows what the functions of JavaScript itself give.
// A file of the package can put another function in the place of one, as polyfills do. This
// file finds a use of a built-in object that can change it.

// provenBuiltIns are the objects and functions of JavaScript whose results the proofs know.
func provenBuiltIns() []string {
	return []string{
		mathObject, numberObject, "String", booleanTypeName, objectTypeName, isFiniteName, isNaNName, parseFloatName,
		parseIntegerName, regularExpressionName, reflectNamespace,
	}
}

// globalObjects are the names of the object that has them as its members.
func globalObjects() []string { return []string{"globalThis", "global", "window", "self"} }

// changeOfBuiltIns is the first place of a file that can change a function of JavaScript
// itself, or nil. It answers for what the file does. Another package can also write Math
// without getting it from here, and nobody sees that
// (https://github.com/EggProject/easter-proven-ts/issues/113).
func (analyzer *Analyzer) changeOfBuiltIns(file *shimast.SourceFile) *shimast.Node {
	if change := cmp.Or(analyzer.changeByName(file), analyzer.wayToUnseenCode(file)); change != nil {
		return change
	}

	for _, name := range append(codeMakers(), constructorMember) {
		if way := analyzer.firstUse(file, name, analyzer.isHarmlessUseOfWay); way != nil {
			return way
		}
	}

	return firstNode(file.AsNode(), func(node *shimast.Node) bool {
		return (analyzer.writesBuiltIn(node) || analyzer.givesAwayPrototype(node) || analyzer.runsText(node)) &&
			!standsInHelper(node)
	})
}

// changeByName is the first use of the name of a global object that can change it, or nil.
func (analyzer *Analyzer) changeByName(file *shimast.SourceFile) *shimast.Node {
	for _, name := range slices.Concat(provenBuiltIns(), globalObjects()) {
		uses := analyzer.usesIn(file).written[name]
		if found := slices.IndexFunc(uses, analyzer.changesBuiltIn); found != notFound {
			return uses[found]
		}
	}

	return nil
}

// changesBuiltIn reports whether a use of the name of a global object can change it.
func (analyzer *Analyzer) changesBuiltIn(use *shimast.Node) bool {
	return analyzer.isUseOfGlobal(use) && !isReadByKey(use) &&
		(givesObjectItself(use) || !keepsBuiltIn(use))
}

// runsText reports whether a node runs a text as code: under the name of the function that
// does as a text, by a timer that is a member of an object, or by the import of a file that is a text itself.
func (analyzer *Analyzer) runsText(node *shimast.Node) bool {
	switch node.Kind {
	case shimast.KindStringLiteral, shimast.KindNoSubstitutionTemplateLiteral:
		return slices.Contains(append(codeMakers(), constructorMember), node.Text()) || writesPrototype(node) ||
			isImportOfText(node)
	case shimast.KindCallExpression:
		if node.Expression().Kind == shimast.KindImportKeyword {
			return !hasTextArgument(node)
		}

		return isAccess(node.Expression()) && isNameOfTimer(textOfKey(keyOfAccess(node.Expression()))) &&
			!analyzer.runsWrittenFunction(node)
	default:
		return false
	}
}

// isImportOfText reports whether a text is the address of an import that holds the code.
func isImportOfText(text *shimast.Node) bool {
	if !strings.HasPrefix(strings.ToLower(text.Text()), "data:") {
		return false
	}

	parent := text.Parent

	return parent.Kind == shimast.KindImportDeclaration || parent.Kind == shimast.KindExportDeclaration ||
		parent.Kind == shimast.KindCallExpression && parent.Expression().Kind == shimast.KindImportKeyword
}

func textOfName(node *shimast.Node) string {
	if node.Kind != shimast.KindIdentifier {
		return ""
	}

	return node.Text()
}

// writesPrototype reports whether a text can give a function another prototype, as in
// Price["prototype"] = other.
func writesPrototype(text *shimast.Node) bool {
	return text.Text() == prototypeMember &&
		(text.Parent.Kind != shimast.KindElementAccessExpression || isWritten(text.Parent))
}

// isUseOfGlobal reports whether a name stands for a global value and for no variable of the
// file. The types of Node.js are not there, so global has no declaration.
func (analyzer *Analyzer) isUseOfGlobal(use *shimast.Node) bool {
	if isNameOfMember(use) {
		// The checker would find the types of all that stands before the member.
		return false
	}

	symbol := analyzer.symbolOfUse(use)

	return symbol == nil || len(symbol.Declarations()) == settings.EmptyLength ||
		slices.ContainsFunc(symbol.Declarations(), func(declaration *shimast.Node) bool {
			return isStandardLibraryFile(sourceFileOf(declaration))
		})
}

// symbolOfUse is the symbol of the value that a name stands for. In { price } the name also
// is that of a member.
func (analyzer *Analyzer) symbolOfUse(use *shimast.Node) *shimast.Symbol {
	if use.Parent.Kind == shimast.KindShorthandPropertyAssignment && use.Parent.Name() == use {
		return analyzer.checker.GetShorthandAssignmentValueSymbol(use.Parent)
	}

	return analyzer.checker.GetSymbolAtLocation(use)
}

// keepsBuiltIn reports whether a use of a global object reads a member of it, calls it, or
// asks what it is. Everything else, such as Object.assign(Math, ...), can change it, and so
// can what gets the object from Math.valueOf().
func keepsBuiltIn(use *shimast.Node) bool {
	member, first := outerMember(use), ""
	if member != use {
		first = uncastPlace(use).parent.Name().Text()
	}

	switch isGlobal := slices.Contains(globalObjects(), use.Text()); {
	case isWritten(member):
		return isGlobal && first != "" && !slices.Contains(provenBuiltIns(), first)
	case member != use && member.Name().Text() != prototypeMember:
		return !isGlobal || !slices.Contains(provenBuiltIns(), member.Name().Text()) || isOnlyUsed(member)
	default:
		return isOnlyUsed(member)
	}
}

// givesObjectItself reports whether a use is one of Math.valueOf(), also behind globalThis or
// a prototype. Of the functions that every object has, only this one gives the object itself
// (https://tc39.es/ecma262/#sec-properties-of-the-object-prototype-object).
func givesObjectItself(use *shimast.Node) bool {
	member := uncastPlace(use).parent
	if slices.Contains(globalObjects(), use.Text()) && isAccess(member) &&
		slices.Contains(provenBuiltIns(), textOfKey(keyOfAccess(member))) {
		member = uncastPlace(member).parent
	}

	if isAccess(member) && textOfKey(keyOfAccess(member)) == prototypeMember {
		member = uncastPlace(member).parent
	}

	return isAccess(member) && textOfKey(keyOfAccess(member)) == valueOfMethod && isCalled(member)
}

// isReadByKey reports whether a use such as Math[method] reads a member whose name the
// program computes. It gives a function of the object. A function of Object can write.
func isReadByKey(use *shimast.Node) bool {
	placed := uncastPlace(use)

	return placed.parent.Kind == shimast.KindElementAccessExpression && placed.parent.Expression() == placed.child &&
		!isWritten(placed.parent) && !givesObjectItself(use) &&
		textOfKey(keyOfAccess(placed.parent)) != prototypeMember &&
		!slices.Contains(append(globalObjects(), writerOwners()...), use.Text())
}

// outerMember is the whole expression after a name, such as Math.abs for Math.
func outerMember(use *shimast.Node) *shimast.Node {
	member := use

	for placed := uncastPlace(member); placed.parent.Kind == shimast.KindPropertyAccessExpression &&
		placed.parent.Expression() == placed.child; placed = uncastPlace(member) {
		member = placed.parent
	}

	return member
}

// isOnlyUsed reports whether a value is called, taken as the class of another one, given to
// a method such as filter(Boolean), or compared. Only a function is given to such a method,
// and instanceof hands the value on its left to the class on its right.
func isOnlyUsed(use *shimast.Node) bool {
	placed := uncastPlace(use)

	switch parent := placed.parent; parent.Kind {
	case shimast.KindCallExpression:
		callee := parent.Expression()

		return callee == placed.child || isFunctionOfJavaScript(use) &&
			callee.Kind == shimast.KindPropertyAccessExpression &&
			slices.Contains([]string{"map", "filter", someMethod, everyMethod, "find"}, callee.Name().Text())
	case shimast.KindNewExpression:
		return parent.Expression() == placed.child
	case shimast.KindExpressionWithTypeArguments:
		return true
	case shimast.KindVariableDeclaration:
		return takesOnlyFunctions(parent.Name())
	default:
		return isQuestionAboutType(use) && classThatIsAsked(use) == nil
	}
}

// takesOnlyFunctions reports whether a pattern such as const { floor, round } = Math takes
// only members that neither write nor give an object that the proofs know.
func takesOnlyFunctions(pattern *shimast.Node) bool {
	if pattern.Kind != shimast.KindObjectBindingPattern {
		return false
	}

	others := slices.Concat(namesOfWays(), writersByCall(), globalObjects(), provenBuiltIns(),
		[]string{"", prototypeMember, "__lookupGetter__", "__lookupSetter__"})

	return !slices.ContainsFunc(pattern.Elements(), func(element *shimast.Node) bool {
		return element.AsBindingElement().DotDotDotToken != nil || element.Name().Kind != shimast.KindIdentifier ||
			slices.Contains(others, takenName(element))
	})
}

// isFunctionOfJavaScript reports whether a use names a global value that is a function, as
// Boolean is and Math is not.
func isFunctionOfJavaScript(use *shimast.Node) bool {
	name := use
	if use.Kind == shimast.KindPropertyAccessExpression {
		name = use.Name()
	}

	return !slices.Contains(append(globalObjects(), mathObject, reflectNamespace), name.Text())
}

// classThatIsAsked is the right side of an instanceof with a value on its left, or nil. Its
// method Symbol.hasInstance gets the value
// (https://tc39.es/ecma262/multipage/ecmascript-language-expressions.html#sec-instanceofoperator).
func classThatIsAsked(use *shimast.Node) *shimast.Node {
	placed := uncastPlace(use)
	if placed.parent.Kind != shimast.KindBinaryExpression {
		return nil
	}

	expression := placed.parent.AsBinaryExpression()
	if expression.OperatorToken.Kind != shimast.KindInstanceOfKeyword || expression.Left != placed.child {
		return nil
	}

	return skipOuter(expression.Right)
}
