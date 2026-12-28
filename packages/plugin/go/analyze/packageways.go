package analyze

import (
	"cmp"
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// A CommonJS file can reach the exports of every other file, for example through the list
// of the loaded files, and code in a text can do the same. This file finds such a way: a
// use of what the runner gives to a file, or of a name that leads to code in a text, that
// is not one of the forms that lead to nothing.

// namesOfWays are the members that give the object before the point, define a member of it,
// or give the function that makes a function of a text.
func namesOfWays() []string {
	return []string{
		constructorMember, functionObject, evalFunction, "__proto__", valueOfMethod,
		"__defineGetter__", "__defineSetter__",
	}
}

// processName is the global object process of Node.js, and the module that gives it.
const processName = "process"

// wayToEveryFile is the first place of a file from which code can reach the exports of
// any other file, or nil.
func (analyzer *Analyzer) wayToEveryFile(file *shimast.SourceFile) *shimast.Node {
	way := cmp.Or(
		analyzer.firstUse(file, processName, readsHarmlessMember),
		analyzer.firstUse(file, "globalThis", namesHarmlessMember),
		analyzer.firstUse(file, "global", namesHarmlessMember),
		unknownModule(file),
		wayInText(file.AsNode()),
	)

	for _, name := range namesOfWays() {
		way = cmp.Or(way, analyzer.firstUse(file, name, analyzer.isHarmlessUseOfWay))
	}

	if way != nil || isEcmaScriptModule(file) {
		return way
	}

	return analyzer.wayOutOfModule(file)
}

// wayInText is the first text in a node that is one of the names above, which a pattern
// or brackets can take, or the first import of a file whose name no text shows, or nil.
func wayInText(node *shimast.Node) *shimast.Node {
	if isWayInText(node) {
		return node
	}

	var way *shimast.Node

	node.ForEachChild(func(child *shimast.Node) bool {
		way = wayInText(child)

		return way != nil
	})

	return way
}

func isWayInText(node *shimast.Node) bool {
	switch node.Kind {
	case shimast.KindStringLiteral, shimast.KindNoSubstitutionTemplateLiteral:
		return node.Text() == processName || slices.Contains(namesOfWays(), node.Text())
	case shimast.KindCallExpression:
		return node.Expression().Kind == shimast.KindImportKeyword && !hasTextArgument(node)
	default:
		return false
	}
}

func hasTextArgument(call *shimast.Node) bool {
	return len(call.Arguments()) > settings.EmptyLength &&
		call.Arguments()[settings.FirstElement].Kind == shimast.KindStringLiteral
}

// firstUse is the first place of a file that names a value, or a member with its name, in
// another way than a harmless one, or nil.
func (analyzer *Analyzer) firstUse(
	file *shimast.SourceFile, name string, isHarmless func(use *shimast.Node) bool,
) *shimast.Node {
	uses := analyzer.identifiersOf(file)[name]

	found := slices.IndexFunc(uses, func(use *shimast.Node) bool {
		if !isNameOfMember(use) {
			return !isHarmless(use)
		}

		return use.Parent.Kind == shimast.KindPropertyAccessExpression && !isHarmless(use.Parent)
	})
	if found == notFound {
		return nil
	}

	return uses[found]
}

// isQuestionAboutType reports whether an operation only asks what a value is.
func isQuestionAboutType(use *shimast.Node) bool {
	parent := outerParent(use).parent

	switch parent.Kind {
	case shimast.KindTypeOfExpression, shimast.KindExpressionStatement, shimast.KindIfStatement:
		return true
	case shimast.KindBinaryExpression:
		operator := parent.AsBinaryExpression().OperatorToken.Kind

		return isComparison(operator) || operator == shimast.KindInstanceOfKeyword
	case shimast.KindPropertyAccessExpression:
		return slices.Contains([]string{nameMember, prototypeMember, lengthProperty}, parent.Name().Text())
	default:
		return false
	}
}

// isHarmlessUseOfWay reports whether a use of one of namesOfWays asks what a value is, or
// makes an object like the one before the point, as in new date.constructor(value). An
// object in the place of a function there would make code of a text, but nobody then calls
// it in the same expression. The value of a parameter is no exports: what gives them to a
// function is a change of them already. A variable of the file with one of the names is none,
// unless a pattern takes the member with it.
func (analyzer *Analyzer) isHarmlessUseOfWay(use *shimast.Node) bool {
	placed := outerParent(use)
	if placed.parent.Kind == shimast.KindNewExpression && placed.parent.Expression() == placed.child &&
		use.Kind == shimast.KindPropertyAccessExpression && use.Expression().Kind == shimast.KindIdentifier {
		return outerParent(placed.parent).parent.Kind == shimast.KindReturnStatement
	}

	if use.Kind == shimast.KindIdentifier && use.Parent.Kind != shimast.KindBindingElement &&
		!analyzer.isUseOfGlobal(use) {
		return true
	}

	return isQuestionAboutType(use) || analyzer.isValueOfParameter(use)
}

func (analyzer *Analyzer) isValueOfParameter(use *shimast.Node) bool {
	if use.Kind != shimast.KindPropertyAccessExpression || use.Name().Text() != valueOfMethod {
		return false
	}

	receiver := analyzer.checker.GetSymbolAtLocation(use.Expression())

	return receiver != nil && isParameter(receiver)
}

// namesHarmlessMember reports whether a use of the global object names a member that this
// file looks for by its own name, or asks what the object is.
func namesHarmlessMember(use *shimast.Node) bool {
	return outerParent(use).parent.Kind == shimast.KindPropertyAccessExpression || isQuestionAboutType(use)
}

// readsHarmlessMember reports whether a use of the global object process reads a member
// that leads to no loaded file. The other members of Node.js, such as mainModule and
// getBuiltinModule, do.
func readsHarmlessMember(use *shimast.Node) bool {
	placed := outerParent(use)

	switch parent := placed.parent; parent.Kind {
	case shimast.KindPropertyAccessExpression:
		return slices.Contains(harmlessMembersOfProcess(), parent.Name().Text())
	case shimast.KindBinaryExpression:
		return parent.AsBinaryExpression().Left == placed.child &&
			parent.AsBinaryExpression().OperatorToken.Kind == shimast.KindAmpersandAmpersandToken ||
			isQuestionAboutType(use)
	case shimast.KindPrefixUnaryExpression:
		return true
	default:
		return isQuestionAboutType(use)
	}
}

// harmlessMembersOfProcess are members of the global object process of Node.js that give
// texts, numbers, streams and events (https://nodejs.org/api/process.html).
func harmlessMembersOfProcess() []string {
	return []string{
		"abort", "arch", "argv", "browser", "cpuUsage", "cwd", "emit", "emitWarning", "env", "execArgv", "execPath",
		"exit", "exitCode", "hrtime", "listeners", "memoryUsage", "nextTick", "off", "on", "once", "pid", "platform",
		"release", "removeListener", "stderr", "stdin", "stdout", "title", "type", "uptime", "version", "versions",
	}
}

// wayOutOfModule is the first place of a CommonJS file that uses what its runner gives
// it to reach another file, or nil.
func (analyzer *Analyzer) wayOutOfModule(file *shimast.SourceFile) *shimast.Node {
	named := analyzer.identifiersOf(file)

	if found := slices.IndexFunc(named[argumentsName], isOfFile); found != notFound {
		return named[argumentsName][found]
	}

	for _, use := range slices.Concat(named[moduleName], named[requireName]) {
		if !isNameOfMember(use) && analyzer.isOfRunner(use) && !analyzer.reachesNoFile(use) {
			return use
		}
	}

	return nil
}

// isOfRunner reports whether exports, module or require is, or can be, the variable that the
// runner gives to a CommonJS file. A var of the file itself has its value, and only a variable
// of a function or of an ES module is another one.
func (analyzer *Analyzer) isOfRunner(name *shimast.Node) bool {
	symbol := analyzer.symbolOfUse(name)

	return symbol == nil || len(symbol.Declarations()) == settings.EmptyLength ||
		slices.ContainsFunc(symbol.Declarations(), func(declaration *shimast.Node) bool {
			return enclosingFunction(declaration) == nil && !isEcmaScriptModule(sourceFileOf(declaration))
		})
}

// isOfFile reports whether arguments belongs to the file, and to no function.
func isOfFile(node *shimast.Node) bool { return ownerOfThis(node) == nil && !isNameOfMember(node) }

// reachesNoFile reports whether a use of module or require asks what it is, reads a member
// that is no way to another file, or is a call such as require("./price"), whose use
// readRequiredExports reads.
func (*Analyzer) reachesNoFile(use *shimast.Node) bool {
	placed := outerParent(use)

	switch parent := placed.parent; parent.Kind {
	case shimast.KindPropertyAccessExpression:
		return memberReachesNoFile(parent)
	case shimast.KindBinaryExpression:
		expression := parent.AsBinaryExpression()

		return isComparison(expression.OperatorToken.Kind) ||
			expression.OperatorToken.Kind == shimast.KindAmpersandAmpersandToken && expression.Left == placed.child
	case shimast.KindCallExpression:
		return use.Text() == requireName && loadsKnownFile(parent)
	case shimast.KindPrefixUnaryExpression:
		return true
	default:
		return isQuestionAboutType(use)
	}
}

// memberReachesNoFile reports whether a member of module or require leads to no other
// file.
func memberReachesNoFile(member *shimast.Node) bool {
	switch member.Name().Text() {
	case exportsName, "id", "filename", "loaded", "path", "resolve":
		return true
	case "main":
		return isQuestionAboutType(member) && member.Parent.Kind == shimast.KindBinaryExpression
	default:
		return false
	}
}

// isComparison reports whether an operator asks whether two values are the same, also
// after a conversion.
func isComparison(operator shimast.Kind) bool {
	return isEquality(operator) || operator == shimast.KindEqualsEqualsToken ||
		operator == shimast.KindExclamationEqualsToken
}

// loadsKnownFile reports whether a call of require names a file by its path, or another
// package. Of a file of the package under its own name nobody knows here which one it is.
func loadsKnownFile(call *shimast.Node) bool {
	name := requiredName(call)

	return isRelative(name) || name != "" && !isWithinPackage(sourceFileOf(call), name)
}

func isRelative(specifier string) bool { return strings.HasPrefix(specifier, ".") }

// isWithinPackage reports whether a specifier names a file of the package in which it
// stands: a path, a name of "imports" in the package.json, or the package itself.
func isWithinPackage(file *shimast.SourceFile, specifier string) bool {
	own, _ := installedPackage(string(file.FileName()))

	return isRelative(specifier) || strings.HasPrefix(specifier, "/") ||
		strings.HasPrefix(specifier, "#") || specifier == own || strings.HasPrefix(specifier, own+"/")
}
