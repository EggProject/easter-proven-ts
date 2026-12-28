package analyze

import (
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// The functions of JavaScript itself stand in objects that every value leads to, and a file
// can reach them in more ways than a list can name: "".__proto__, frames, or code that puts
// the name together. This file therefore asks the other way round. Each write of a member
// is one of a function of JavaScript, unless its name is none of theirs, or its object is
// one that the file makes itself.

// writersByCall are the functions that write a member under a name that they get. set is
// also a method of Map, so it counts only behind Reflect.
func writersByCall() []string {
	return []string{
		assignMethod, definePropertyMethod, definePropertiesMethod, "deleteProperty", "__defineGetter__",
		"__defineSetter__",
	}
}

// writesBuiltIn reports whether a node can write a member of an object of JavaScript itself.
func (analyzer *Analyzer) writesBuiltIn(node *shimast.Node) bool {
	switch node.Kind {
	case shimast.KindIdentifier:
		return analyzer.givesHelperOther(node)
	case shimast.KindPropertyAccessExpression, shimast.KindElementAccessExpression:
		return analyzer.usesOtherMember(node)
	case shimast.KindBindingElement:
		return node.Parent.Kind == shimast.KindObjectBindingPattern && takesWriter(node)
	case shimast.KindPropertyDeclaration:
		// The class that another one extends can give any object as this.
		return extendedBy(node.Parent) != nil && !analyzer.isHarmlessKey(node.Name())
	case shimast.KindWithStatement:
		return true
	default:
		return false
	}
}

func (analyzer *Analyzer) usesOtherMember(member *shimast.Node) bool {
	return analyzer.writesOtherObject(member) || isWriterByCall(member) && !analyzer.writesOwnObject(member) ||
		analyzer.canReadWriter(member)
}

// writesOtherObject reports whether a member is written that can belong to an object of
// JavaScript. Under a name that the program computes, a function can also get another
// object as its prototype.
func (analyzer *Analyzer) writesOtherObject(member *shimast.Node) bool {
	if !isWritten(member) || isCounted(member) || analyzer.isHarmlessKey(keyOfAccess(member)) {
		return false
	}

	written := analyzer.ownValue(member.Expression())

	return written == nil || textOfKey(keyOfAccess(member)) == "" && isClassOrFunction(written)
}

// takesWriter reports whether a name in a pattern takes one of writersByCall, or a member
// under a name that the program computes.
func takesWriter(element *shimast.Node) bool {
	name := element.PropertyName()

	return name != nil && name.Kind == shimast.KindComputedPropertyName ||
		slices.Contains(writersByCall(), takenName(element))
}

// helpersThatWrite are the helpers of TypeScript and esbuild that write an object that they
// get, each with the place of it among the arguments.
func helpersThatWrite() map[string]int {
	return map[string]int{
		"__defProp": settings.FirstElement, "__copyProps": settings.FirstElement,
		exportOfESBuild: settings.FirstElement, starOfESBuild: settings.FirstElement,
		"__createBinding": settings.FirstElement, exportStarName: settings.SecondArgument,
	}
}

// givesHelperOther reports whether a name is the use of a helper for an object that the
// file does not make.
func (analyzer *Analyzer) givesHelperOther(name *shimast.Node) bool {
	call := name.Parent

	place, writes := helpersThatWrite()[name.Text()]
	if !writes || isNameOfMember(name) || call.Kind == shimast.KindVariableDeclaration && call.Name() == name {
		return false
	}

	if call.Kind != shimast.KindCallExpression || call.Expression() != name || len(call.Arguments()) <= place {
		return true
	}

	return !analyzer.isOwnObject(call.Arguments()[place])
}

// standsInHelper reports whether a node belongs to a helper with the text of its tool.
func standsInHelper(node *shimast.Node) bool {
	for ; node != nil; node = node.Parent {
		if node.Kind == shimast.KindVariableDeclaration && node.Name().Kind == shimast.KindIdentifier &&
			hasTextOfHelper(node) {
			return true
		}
	}

	return false
}

// isCounted reports whether ++ or -- writes a member, which gives it a number. A function
// of JavaScript that became a number gives no result.
func isCounted(member *shimast.Node) bool {
	parent := outerParent(member).parent

	return parent.Kind == shimast.KindPostfixUnaryExpression || parent.Kind == shimast.KindPrefixUnaryExpression
}

// canReadWriter reports whether a member under a name that the program computes can be one
// of writersByCall, or lead to the function that runs a text as code, and is called. An object
// of the file leads only to Object, whose own members are read in one more step.
func (analyzer *Analyzer) canReadWriter(access *shimast.Node) bool {
	if textOfKey(keyOfAccess(access)) != "" {
		return false
	}

	if name := analyzer.writtenKey(keyOfAccess(access)); name != "" {
		return slices.Contains(append(writersByCall(), constructorMember, valueOfMethod), name) &&
			!analyzer.isOwnGroup(access.Expression())
	}

	return analyzer.isOpenMember(access) && (analyzer.canWriteBuiltIn(access) || !analyzer.isNeverRun(access))
}

// handsOnMember reports whether a member under a name that nobody knows leaves the place where a
// file reads it. It can be a prototype, or a function that writes one, and what gets it can
// call it. Such a file proves no condition that the types do not state, because the project
// would believe more than it does without the plugin.
func (analyzer *Analyzer) handsOnMember(access *shimast.Node) bool {
	if access.Kind == shimast.KindIdentifier {
		return analyzer.handsOnBuiltIn(access)
	}

	if !isAccess(access) || isWritten(access) {
		return false
	}

	switch analyzer.writtenKey(keyOfAccess(access)) {
	case "":
		return analyzer.isOpenMember(access) && analyzer.leaves(access)
	case constructorMember:
		return !analyzer.keepsPrototype(access)
	case "__lookupGetter__", "__lookupSetter__":
		// The function that they give reads or changes the prototype of what it is called on.
		return true
	case readingTrap:
		return isNamed(skipOuter(access.Expression()), reflectNamespace)
	default:
		return false
	}
}

// handsOnBuiltIn reports whether a method such as map gets a function of JavaScript, as in
// prices.map(Number), and is none of an array of the file. Its object can be another one, which
// writes what it gets.
func (analyzer *Analyzer) handsOnBuiltIn(use *shimast.Node) bool {
	placed := outerParent(use)
	if placed.parent.Kind != shimast.KindCallExpression || !slices.Contains(provenBuiltIns(), use.Text()) {
		return false
	}

	callee := calleeOf(placed.parent)

	return callee != use && isAccess(callee) && !analyzer.isOwnGroup(callee.Expression()) &&
		analyzer.isUseOfGlobal(use)
}

// leaves reports whether a member under an unknown name leaves the place where a file reads it.
func (analyzer *Analyzer) leaves(access *shimast.Node) bool {
	// A member of Math that gets one argument can give Math itself, as valueOf does.
	if called := outerParent(access).parent; analyzer.isMemberOfBuiltIn(access) &&
		called.Kind == shimast.KindCallExpression && calleeOf(called) == access {
		return !analyzer.keepsPrototype(called)
	}

	return !analyzer.keepsPrototype(access)
}

// isOpenMember reports whether a member can have the name of a function that writes, by its key
// and by its object.
func (analyzer *Analyzer) isOpenMember(access *shimast.Node) bool {
	key := keyOfAccess(access)

	return !analyzer.endsWithNumber(key) && !analyzer.isOwnSymbol(key) && !analyzer.isOwnGroup(access.Expression())
}

// isMemberOfBuiltIn reports whether a member is one of an object such as Math, under a name that
// the program computes.
func (analyzer *Analyzer) isMemberOfBuiltIn(access *shimast.Node) bool {
	owner := skipOuter(access.Expression())

	return owner.Kind == shimast.KindIdentifier && isReadByKey(owner) && analyzer.isUseOfGlobal(owner) &&
		slices.Contains(provenBuiltIns(), owner.Text())
}

// canWriteBuiltIn reports whether a use such as Math[method] can write a member.
// Math["__defineGetter__"]("abs", ...) gets two arguments, Math[method](price) one. Without an
// argument, Math[method]() can give Math itself.
func (analyzer *Analyzer) canWriteBuiltIn(access *shimast.Node) bool {
	parent := outerParent(access).parent

	return analyzer.isMemberOfBuiltIn(access) && (isAccess(parent) ||
		parent.Kind == shimast.KindCallExpression && calleeOf(parent) == access &&
			(len(parent.Arguments()) != singleArgument || isSpread(parent.Arguments()[settings.FirstElement])))
}

// isNeverRun reports whether a member is not called where the file shows it. Taken out of an
// object such as Math, as in const round = Math[method], a function that writes has no object
// and throws.
func (analyzer *Analyzer) isNeverRun(access *shimast.Node) bool {
	kept := &keptPrototype{analyzer: analyzer, mayLeave: true, asked: map[*shimast.Symbol]bool{}}

	return analyzer.isMemberOfBuiltIn(access) || kept.stays(access)
}

// isOwnGroup reports whether an expression is an object or an array of the file, and no
// function.
func (analyzer *Analyzer) isOwnGroup(node *shimast.Node) bool {
	value := analyzer.ownValue(node)

	return value != nil && (value.Kind == shimast.KindObjectLiteralExpression ||
		value.Kind == shimast.KindArrayLiteralExpression || value.Kind == shimast.KindNewExpression)
}

// isHarmlessKey reports whether a key names no function of JavaScript on which a proof
// rests: another name, or a number.
func (analyzer *Analyzer) isHarmlessKey(key *shimast.Node) bool {
	if text := textOfKey(key); text != "" {
		return !analyzer.namesOfBuiltIns()[text]
	}

	return analyzer.endsWithNumber(key)
}

// namesOfBuiltIns are the names of the global functions, and of the members of the objects
// of JavaScript, whose results the proofs know. The length of a text is no member of its
// prototype, and the proof of a function of a package knows no result of String.raw.
func (analyzer *Analyzer) namesOfBuiltIns() map[string]bool {
	if analyzer.common.builtIns != nil {
		return analyzer.common.builtIns
	}

	names := map[string]bool{prototypeMember: true, matchMethod: true, reflectNamespace: true}
	analyzer.common.builtIns = names

	for _, name := range provenBuiltIns() {
		names[name] = true
	}

	for _, file := range analyzer.program.TSProgram.SourceFiles() {
		if isStandardLibraryFile(file) {
			addBuiltIns(names, file)
		}
	}

	return names
}

func addBuiltIns(names map[string]bool, library *shimast.SourceFile) {
	for _, statement := range library.Statements.Nodes {
		if statement.Kind == shimast.KindInterfaceDeclaration && isTypeOfBuiltIn(statement.Name().Text()) {
			addMembers(names, statement)
		}
	}
}

func isTypeOfBuiltIn(name string) bool {
	return name != regularExpressionName && slices.Contains(provenBuiltIns(), strings.TrimSuffix(name, "Constructor"))
}

func addMembers(names map[string]bool, declaration *shimast.Node) {
	without := []string{"", lengthProperty, constructorMember, rawTag}

	for _, member := range declaration.Members() {
		if name := nameOfMember(member); !slices.Contains(without, name) {
			names[name] = true
		}
	}
}

// isWriterByCall reports whether an access names one of writersByCall.
func isWriterByCall(access *shimast.Node) bool {
	name := textOfKey(keyOfAccess(access))
	if name != setMethod {
		return slices.Contains(writersByCall(), name)
	}

	owner := skipOuter(access.Expression())

	return isNamed(owner, reflectNamespace) || isAccess(owner) && textOfKey(keyOfAccess(owner)) == reflectNamespace
}

func isAccess(node *shimast.Node) bool {
	return node.Kind == shimast.KindPropertyAccessExpression || node.Kind == shimast.KindElementAccessExpression
}

// argumentsOfSet are the object, the name and the value that Reflect.set needs.
const argumentsOfSet = 3

// writesOwnObject reports whether a use of one of writersByCall is a call that writes an
// object of the file, or a member with another name than those of JavaScript.
func (analyzer *Analyzer) writesOwnObject(access *shimast.Node) bool {
	placed := outerParent(access)
	if placed.parent.Kind != shimast.KindCallExpression || placed.parent.Expression() != placed.child {
		return isQuestionAboutType(access)
	}

	name, given := textOfKey(keyOfAccess(access)), placed.parent.Arguments()
	if strings.HasPrefix(name, "__") {
		given = append([]*shimast.Node{access.Expression()}, given...)
	}

	// The fourth argument of Reflect.set is the object that it writes.
	if len(given) <= singleArgument || slices.ContainsFunc(given, isSpread) ||
		name == setMethod && len(given) > argumentsOfSet {
		return false
	}

	return analyzer.isOwnObject(given[settings.FirstElement]) ||
		analyzer.writesOnlyHarmless(name, given[singleArgument:])
}

// writesOnlyHarmless reports whether the arguments after the written object name only
// members that JavaScript does not have.
func (analyzer *Analyzer) writesOnlyHarmless(writer string, given []*shimast.Node) bool {
	if writer != assignMethod && writer != definePropertiesMethod {
		return analyzer.isHarmlessText(given[settings.FirstElement])
	}

	return !slices.ContainsFunc(given, func(source *shimast.Node) bool {
		return !analyzer.hasHarmlessKeys(source)
	})
}

// isHarmlessText reports whether an argument is a text that names no function of JavaScript.
func (analyzer *Analyzer) isHarmlessText(argument *shimast.Node) bool {
	return isTextLiteral(argument) && !analyzer.namesOfBuiltIns()[skipOuter(argument).Text()]
}

// hasHarmlessKeys reports whether an object shows all its names, and none is one of
// JavaScript.
func (analyzer *Analyzer) hasHarmlessKeys(source *shimast.Node) bool {
	source = skipOuter(source)

	return source.Kind == shimast.KindObjectLiteralExpression &&
		!slices.ContainsFunc(source.Properties(), func(property *shimast.Node) bool {
			return property.Name() == nil || property.Name().Kind == shimast.KindComputedPropertyName ||
				!analyzer.isHarmlessKey(property.Name())
		})
}
