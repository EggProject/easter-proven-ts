package analyze

import (
	"maps"
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// A function that is called as a member of the exports, as in prices.start(), gets the
// exports as this, and can give each of their names another value. A function that only
// names members of this shows what it writes. This file looks for the others.

// exportedMethods is what was read about the functions that get the exports as this.
type exportedMethods struct {
	// ofFile is what the names of the exports of a file stand for.
	ofFile map[*shimast.SourceFile]exportedMethod
	// changing are the answers of methodThatChanges.
	changing map[*shimast.SourceFile]*shimast.Node
	// handing is, for each function of a file, a place where it hands its this on.
	handing map[*shimast.SourceFile]map[*shimast.Node]*shimast.Node
	// added are, for each function, the values that it gives to members of its this.
	added map[*shimast.Node][]*shimast.Node
	// anywhere is one of those places in any function, for a value that is not known.
	anywhere    *shimast.Node
	hasAnywhere bool
}

// exportedMethod is a place where a function of the exports of a file hands this on, or
// nil, and the files whose exports the names of this one also stand for.
type exportedMethod struct {
	hands *shimast.Node
	files []*shimast.SourceFile
}

func newExportedMethods() *exportedMethods {
	return &exportedMethods{
		ofFile: map[*shimast.SourceFile]exportedMethod{}, changing: map[*shimast.SourceFile]*shimast.Node{},
		handing: map[*shimast.SourceFile]map[*shimast.Node]*shimast.Node{},
		added:   map[*shimast.Node][]*shimast.Node{}, anywhere: nil, hasAnywhere: false,
	}
}

// methodThatChanges is a place where a function that a file exports, itself or from
// another file, hands on the exports that it gets as this, or nil.
func (analyzer *Analyzer) methodThatChanges(file *shimast.SourceFile) *shimast.Node {
	changing := analyzer.common.changes.methods.changing

	change, isKnown := changing[file]
	if !isKnown {
		change = analyzer.firstMethodThatChanges(file)
		changing[file] = change
	}

	return change
}

func (analyzer *Analyzer) firstMethodThatChanges(file *shimast.SourceFile) *shimast.Node {
	files := []*shimast.SourceFile{file}
	read := map[*shimast.SourceFile]bool{}

	for index := settings.FirstElement; index < len(files); index++ {
		if read[files[index]] {
			continue
		}

		read[files[index]] = true

		method := analyzer.exportedMethodsOf(files[index])
		if method.hands != nil {
			return method.hands
		}

		files = append(files, method.files...)
	}

	return nil
}

// methodReader collects what the values of the exports of one file stand for.
type methodReader struct {
	analyzer *Analyzer
	// seen are the names whose value was read.
	seen map[*shimast.Node]bool
	// followed are the functions that were read.
	followed map[*shimast.Node]bool
	method   exportedMethod
}

func (analyzer *Analyzer) exportedMethodsOf(file *shimast.SourceFile) exportedMethod {
	methods := analyzer.common.changes.methods
	if known, isKnown := methods.ofFile[file]; isKnown {
		return known
	}

	reader := &methodReader{
		analyzer: analyzer, seen: map[*shimast.Node]bool{}, followed: map[*shimast.Node]bool{},
		method: exportedMethod{hands: nil, files: nil},
	}

	if exported := analyzer.commonExportsOf(file); !isCommonModule(file) || exported.unread.reason != "" {
		reader.unknown()
	} else {
		reader.read(exported)
	}

	methods.ofFile[file] = reader.method

	return reader.method
}

func (reader *methodReader) read(exported *commonExports) {
	for _, name := range slices.Sorted(maps.Keys(exported.members)) {
		for _, value := range exported.members[name] {
			reader.value(value)
		}
	}

	for _, whole := range exported.wholes {
		reader.whole(assignedLast(whole))
	}

	for _, star := range exported.stars {
		reader.module(star)
	}
}

// hand notes a place where a function hands its this on.
func (reader *methodReader) hand(place *shimast.Node) {
	if reader.method.hands == nil {
		reader.method.hands = place
	}
}

// unknown takes in a value that can be any function of the program.
func (reader *methodReader) unknown() { reader.hand(reader.analyzer.anyHandingOn()) }

// module takes in the exports of the file that an expression gives. The code of another
// package is not there to read.
func (reader *methodReader) module(expression *shimast.Node) {
	file := reader.analyzer.requiredFile(expression)

	switch {
	case file == nil:
		reader.hand(expression)
	case !slices.Contains(reader.method.files, file):
		reader.method.files = append(reader.method.files, file)
	default:
	}
}

// whole takes in the object or the function that stands in the place of all exports.
func (reader *methodReader) whole(value *shimast.Node) {
	if copied := reader.analyzer.common.copiedExports(value); copied != nil {
		value = copied
	}

	if value.Kind == shimast.KindObjectLiteralExpression {
		reader.object(value)

		return
	}

	reader.value(value)

	for _, use := range reader.analyzer.usesOfFunction(value) {
		if added := givenToMember(uncastPlace(use).parent); added != nil {
			reader.value(added)
		}
	}
}

// object takes in the members of an object that is written there.
func (reader *methodReader) object(value *shimast.Node) {
	for _, property := range value.Properties() {
		switch property.Kind {
		case shimast.KindPropertyAssignment:
			reader.value(gottenByHelper(property))
		case shimast.KindShorthandPropertyAssignment:
			reader.symbol(reader.analyzer.checker.GetShorthandAssignmentValueSymbol(property), property)
		case shimast.KindMethodDeclaration, shimast.KindGetAccessor, shimast.KindSetAccessor:
			reader.function(property)
		default:
			reader.unknown()
		}
	}
}

// function takes in a function of the exports, and those that it adds to them.
func (reader *methodReader) function(function *shimast.Node) {
	if reader.followed[function] {
		return
	}

	reader.followed[function] = true
	reader.hand(reader.analyzer.handingOnIn(sourceFileOf(function))[function])

	for _, added := range reader.analyzer.common.changes.methods.added[function] {
		reader.value(added)
	}
}

// value takes in a value of the exports. A class cannot be called without new, and an
// arrow function has no this of its own. An operation gives one of its operands, or a
// value that nobody can call.
func (reader *methodReader) value(value *shimast.Node) {
	value = assignedLast(value)

	switch value.Kind {
	case shimast.KindVoidExpression, shimast.KindNullKeyword, shimast.KindNumericLiteral, shimast.KindStringLiteral,
		shimast.KindTrueKeyword, shimast.KindFalseKeyword, shimast.KindObjectLiteralExpression,
		shimast.KindArrayLiteralExpression, shimast.KindNoSubstitutionTemplateLiteral,
		shimast.KindTemplateExpression, shimast.KindRegularExpressionLiteral, shimast.KindPrefixUnaryExpression,
		shimast.KindArrowFunction, shimast.KindClassExpression:
	case shimast.KindFunctionExpression:
		reader.function(value)
	case shimast.KindConditionalExpression:
		reader.value(value.AsConditionalExpression().WhenTrue)
		reader.value(value.AsConditionalExpression().WhenFalse)
	case shimast.KindBinaryExpression:
		reader.value(value.AsBinaryExpression().Left)
		reader.value(value.AsBinaryExpression().Right)
	case shimast.KindIdentifier:
		reader.symbol(reader.analyzer.checker.GetSymbolAtLocation(value), value)
	case shimast.KindPropertyAccessExpression:
		reader.member(value)
	case shimast.KindCallExpression:
		if requiredName(value) != "" {
			reader.module(value)
		} else {
			reader.unknown()
		}
	default:
		reader.unknown()
	}
}

// member takes in a member of the exports of another file, or of another object. No
// function of JavaScript itself writes a name of its this that it does not get, but for
// those that wayToEveryFile finds.
func (reader *methodReader) member(member *shimast.Node) {
	object := member.Expression()

	switch {
	case isExternal(object) || reader.analyzer.requiredFile(object) != nil:
		reader.module(object)
	case object.Kind == shimast.KindIdentifier && reader.analyzer.isGlobalLibrary(object):
	default:
		reader.unknown()
	}
}

func isExternal(expression *shimast.Node) bool { return requiredName(skipOuter(expression)) != "" }

// symbol takes in the value of a name of the file.
func (reader *methodReader) symbol(symbol *shimast.Symbol, use *shimast.Node) {
	declaration := onlyDeclarationIn(sourceFileOf(use), symbol)

	switch {
	case declaration == nil:
		reader.unknown()
	case reader.seen[declaration]:
	default:
		reader.seen[declaration] = true
		reader.declaration(declaration)
	}
}

func (reader *methodReader) declaration(declaration *shimast.Node) {
	switch {
	case reader.analyzer.common.isAssignedAgain(declaration):
		reader.unknown()
	case declaration.Kind == shimast.KindFunctionDeclaration:
		reader.function(declaration)
	case declaration.Kind == shimast.KindClassDeclaration:
	case declaration.Kind == shimast.KindVariableDeclaration && declaration.Initializer() != nil:
		reader.value(declaration.Initializer())
	case isTakenByName(declaration):
		reader.module(declaration.Parent.Parent.Initializer())
	default:
		reader.unknown()
	}
}

// anyHandingOn is a place in the program where a function hands its this on, or nil. The
// constructor of a class only gets a new object.
func (analyzer *Analyzer) anyHandingOn() *shimast.Node {
	methods := analyzer.common.changes.methods
	if methods.hasAnywhere {
		return methods.anywhere
	}

	methods.hasAnywhere = true

	for _, file := range analyzer.program.SourceFiles() {
		if methods.anywhere == nil && !isStandardLibraryFile(file) {
			methods.anywhere = analyzer.firstHandingOn(file)
		}
	}

	return methods.anywhere
}

// firstHandingOn is the first place of a file where a function, and no constructor of a
// class, hands its this on, or nil.
func (analyzer *Analyzer) firstHandingOn(file *shimast.SourceFile) *shimast.Node {
	var places []*shimast.Node

	for owner, place := range analyzer.handingOnIn(file) {
		if owner.Kind != shimast.KindConstructor {
			places = append(places, place)
		}
	}

	if len(places) == settings.EmptyLength {
		return nil
	}

	return slices.MinFunc(places, func(left, right *shimast.Node) int { return left.End() - right.End() })
}

// handingOnIn is, for each function of a file, the first place where it hands its this on.
func (analyzer *Analyzer) handingOnIn(file *shimast.SourceFile) map[*shimast.Node]*shimast.Node {
	methods := analyzer.common.changes.methods

	places, isKnown := methods.handing[file]
	if !isKnown {
		places = map[*shimast.Node]*shimast.Node{}
		methods.handing[file] = places
		methods.addHandingOn(places, file.AsNode())
	}

	return places
}

// addHandingOn adds the places in a node.
func (methods *exportedMethods) addHandingOn(places map[*shimast.Node]*shimast.Node, node *shimast.Node) {
	if node.Kind == shimast.KindThisKeyword || node.Kind == shimast.KindSuperKeyword {
		methods.addThis(places, node)
	}

	node.ForEachChild(func(child *shimast.Node) bool {
		methods.addHandingOn(places, child)

		return false
	})
}

// addThis adds a use of this to what is known about its function.
func (methods *exportedMethods) addThis(places map[*shimast.Node]*shimast.Node, node *shimast.Node) {
	owner := ownerOfThis(node)
	if owner == nil {
		return
	}

	if added := givenToMember(uncastPlace(node).parent); added != nil {
		methods.added[owner] = append(methods.added[owner], added)
	}

	if places[owner] == nil && handsOn(node) {
		places[owner] = node
	}
}

// givenToMember is the value that an assignment gives to a member, or nil.
func givenToMember(member *shimast.Node) *shimast.Node {
	if member.Kind != shimast.KindPropertyAccessExpression {
		return nil
	}

	placed := uncastPlace(member)
	if placed.parent.Kind != shimast.KindBinaryExpression {
		return nil
	}

	assignment := placed.parent.AsBinaryExpression()
	if assignment.Left != placed.child || !isAssignmentOperator(assignment.OperatorToken.Kind) {
		return nil
	}

	return assignment.Right
}

// handsOn reports whether a use of this does more than name a member of it, or ask what
// it is. A write of a member with a computed name can write every one.
func handsOn(node *shimast.Node) bool {
	placed := uncastPlace(node)

	switch parent := placed.parent; parent.Kind {
	case shimast.KindPropertyAccessExpression:
		return inAssignmentPattern(parent)
	case shimast.KindTypeOfExpression, shimast.KindExpressionStatement:
		return false
	case shimast.KindElementAccessExpression:
		return parent.Expression() != placed.child || isWritten(parent) || isCallee(parent)
	case shimast.KindBinaryExpression:
		return !isAsked(parent.AsBinaryExpression(), placed.child)
	default:
		return node.Kind == shimast.KindThisKeyword
	}
}

// isAsked reports whether an operator only asks what a part of it is.
func isAsked(expression *shimast.BinaryExpression, part *shimast.Node) bool {
	operator := expression.OperatorToken.Kind

	return isComparison(operator) || operator == shimast.KindInstanceOfKeyword ||
		operator == shimast.KindAmpersandAmpersandToken && expression.Left == part
}
