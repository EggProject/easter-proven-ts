package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// The word readonly forbids only the write through one name. The object can have another
// name, of a type that allows it: the caller holds the object that a parameter gets. So a
// readonly part has another value after code that can have such a name, and stays the same
// where no such name can exist:
//
//   - The function made the object, and gave it to nobody who can write it (identity.made).
//   - The code that ran is seen, and nothing in the project writes a field with that name.
//   - The field is private, and nothing in the project writes a field with that name.

// codeRun is what some code can have done to the objects that the function did not make.
type codeRun struct {
	// isSeen is set when the analysis sees every step: what it writes under a name is written
	// somewhere in the project (writtenNames).
	isSeen bool
	// lists is set when an array can have changed.
	lists bool
	// isDoubtful is set when nobody knows whether the only code that is not seen runs at all:
	// an iterator of the project behind the type of an array, or an accessor of the project
	// behind the name of a field. A disproof does not rely on what it changes.
	isDoubtful bool
	// isAlone is set when only the code that is not seen can change an array: when it does not
	// run, every array is as it was.
	isAlone bool
	// isElsewhere is set when no statement of the function that is read can have changed an
	// object that only its variables name (identity.isLocal).
	isElsewhere bool
}

// unseenRun is what code can do that the analysis does not see.
func unseenRun() codeRun {
	return codeRun{isSeen: false, lists: true, isDoubtful: false, isElsewhere: false, isAlone: false}
}

// unknownMemberRun is what a function of the project does that stands perhaps behind a member of
// an array. Nobody knows whether it does.
func unknownMemberRun() codeRun {
	return codeRun{isSeen: false, lists: true, isDoubtful: true, isElsewhere: false, isAlone: true}
}

// joined is what one run or the other can do.
func (run codeRun) joined(other codeRun) codeRun {
	return codeRun{
		isSeen: run.isSeen && other.isSeen, lists: run.lists || other.lists,
		isDoubtful:  run.leavesDoubt(other) || other.leavesDoubt(run),
		isElsewhere: run.isElsewhere && other.isElsewhere,
		isAlone:     run.staysAlone(other) || other.staysAlone(run),
	}
}

// leavesDoubt reports whether a run is doubtful, and the other one is doubtful or seen.
func (run codeRun) leavesDoubt(other codeRun) bool {
	return run.isDoubtful && (other.isDoubtful || other.isSeen)
}

// staysAlone reports whether only code of a run that is not seen can change an array, also when
// the other one runs, too.
func (run codeRun) staysAlone(other codeRun) bool {
	return run.isAlone && (other.isAlone || !other.lists)
}

// startsRun starts a new epoch after code that ran since another one.
func (prover *prover) startsRun(before int, run codeRun) {
	prover.nextEpoch()
	prover.changes[prover.epoch] = &epochChange{
		carried: nil,
		write:   nil,
		list:    nil,
		joined:  nil,
		run:     &run,
		before:  before,
	}
}

// runsElsewhere starts a new epoch after code of other functions.
func (prover *prover) runsElsewhere(run codeRun) {
	run.isElsewhere = true
	prover.startsRun(prover.epoch, run)
}

// runSince is what the code did that started the epochs after the newest one given.
func (prover *prover) runSince(newest int) codeRun {
	run := codeRun{isSeen: true, lists: false, isDoubtful: false, isElsewhere: true, isAlone: false}

	for epoch := newest + followingEpoch; epoch <= prover.newestEpoch; epoch++ {
		change := prover.changes[epoch]
		if change == nil {
			return unseenRun()
		}

		run = run.joined(change.asRun())
	}

	return run
}

// asRun is what a change is as a part of code that ran.
func (change *epochChange) asRun() codeRun {
	if change.run != nil {
		return *change.run
	}

	return codeRun{
		isSeen: true, isDoubtful: false,
		lists: change.list != nil || change.write != nil && change.write.canBeList(),
		// The end of two branches and a write of a variable change no object.
		isElsewhere: change.joined != nil || change.write != nil && change.write.object == nil,
		isAlone:     false,
	}
}

// keepsList reports whether an array has the elements it had before the code ran.
func (run codeRun) keepsList(handle *arrayHandle) bool {
	return run.isElsewhere && handle.identity.isLocal || !handle.mutable && !run.lists
}

// outlasts reports whether a field is the same after code of other functions that cannot
// name the object, after code that is seen, or, when it is private, after any code.
func (prover *prover) outlasts(object *objectValue, name string, run codeRun) bool {
	if object.identity.isLocal && (run.isElsewhere || !prover.analyzer.writesNameIn(object.identity.madeIn, name)) {
		return true
	}

	return object.keepsField(name, run) && !object.identity.isLoose() && !prover.analyzer.writesName(name)
}

// keepsField reports whether the type of an object shows that code does not write a field of it,
// when nothing in the project writes one with that name.
func (object *objectValue) keepsField(name string, run codeRun) bool {
	if object.shape == nil {
		// A literal without a type has only the fields that are written in it.
		return run.isSeen && isPlainLiteral(object)
	}

	declared, found := object.shape.field(name)

	return found && (run.isSeen || declared.readonly && declared.private)
}

// writesName reports whether the project writes a field with a name after its object was made.
func (analyzer *Analyzer) writesName(name string) bool { return analyzer.writesNameIn(nil, name) }

// writesNameIn is writesName for the code of one function, or of the project.
func (analyzer *Analyzer) writesNameIn(function *shimast.Node, name string) bool {
	written := analyzer.namesWritten(function)

	return written[name] || written[anyName] || isPositionName(name)
}

// changesAccessors reports whether the project can give an object that was made another
// prototype or an accessor of its own.
func (analyzer *Analyzer) changesAccessors() bool {
	return analyzer.namesWritten(nil)[prototypeName]
}

// namesWritten are the names that writesNameIn and changesAccessors ask for, of one function or
// of the project.
func (analyzer *Analyzer) namesWritten(function *shimast.Node) map[string]bool {
	if written, found := analyzer.writtenNames[function]; found {
		return written
	}

	written := map[string]bool{}
	analyzer.writtenNames[function] = written
	add := func(node *shimast.Node) { analyzer.addWrittenName(node, written) }

	if function != nil {
		visitAll(function, add)

		return written
	}

	for _, file := range analyzer.program.SourceFiles() {
		if analyzer.isProjectFile(file) {
			visitAll(file.AsNode(), add)
		}
	}

	return written
}

func (analyzer *Analyzer) addWrittenName(node *shimast.Node, written map[string]bool) {
	switch {
	case isMemberAccess(node) && isWrittenPlace(node):
		analyzer.addWrittenPlace(node, written)
	case isMemberAccess(node) && takesWriterOfNames(node), analyzer.makesCode(node):
		written[anyName] = true
		written[prototypeName] = true
	case isPrototypeName(node):
		written[prototypeName] = true
	default:
	}
}

// addWrittenPlace records the name of a member that is written.
func (analyzer *Analyzer) addWrittenPlace(access *shimast.Node, written map[string]bool) {
	if access.Expression().Kind == shimast.KindThisKeyword && isMadeObject(access.Expression()) ||
		analyzer.isPosition(access) {
		return
	}

	name, known := analyzer.accessedName(access)
	if !known {
		name = anyName
		value, _ := writtenValue(access)
		// Only an object can be a prototype.
		written[prototypeName] = written[prototypeName] ||
			value == nil || analyzer.canBeObject(value)
	}

	written[name] = true
}

// makesCode reports whether a node names a function of the library that runs a text as code.
func (analyzer *Analyzer) makesCode(node *shimast.Node) bool {
	return node.Kind == shimast.KindIdentifier && slices.Contains(codeMakers(), node.Text()) &&
		analyzer.isLibraryName(node)
}

// isPrototypeName reports whether a node names what changes the prototype of an object.
func isPrototypeName(node *shimast.Node) bool {
	return (node.Kind == shimast.KindIdentifier || node.Kind == shimast.KindStringLiteral ||
		node.Kind == shimast.KindNoSubstitutionTemplateLiteral) &&
		slices.Contains([]string{setPrototypeMethod, prototypeName}, nameText(node))
}

// takesWriterOfNames reports whether an expression names a function of the library that writes
// fields. Object.assign that fills an object literal writes none that has another name.
func takesWriterOfNames(access *shimast.Node) bool {
	owner, name := access.Expression(), access.Name()
	if name == nil || owner.Kind != shimast.KindIdentifier ||
		!slices.Contains(writerOwners(), owner.Text()) || !slices.Contains(writersOfNames(), name.Text()) {
		return false
	}

	call := access.Parent
	if call == nil || call.Kind != shimast.KindCallExpression || call.Expression() != access ||
		len(call.Arguments()) == settings.EmptyLength {
		return true
	}

	return skipOuter(call.Arguments()[settings.FirstElement]).Kind != shimast.KindObjectLiteralExpression
}

// writersOfNames are the functions of Object and Reflect that write fields of an object.
func writersOfNames() []string {
	return []string{assignMethod, definePropertyMethod, definePropertiesMethod, setMethod, deletePropertyMethod}
}

// isWrittenPlace reports whether code writes or deletes what an access names.
func isWrittenPlace(access *shimast.Node) bool {
	if _, written := writtenValue(access); written {
		return true
	}

	child := outside(access)

	parent := child.Parent
	if parent == nil {
		return false
	}

	switch parent.Kind {
	case shimast.KindDeleteExpression, shimast.KindPostfixUnaryExpression:
		return true
	case shimast.KindPrefixUnaryExpression:
		operator := parent.AsPrefixUnaryExpression().Operator

		return operator == shimast.KindPlusPlusToken || operator == shimast.KindMinusMinusToken
	default:
		return isLoopTarget(child)
	}
}

// runOf is what running a part of the code can do.
func (prover *prover) runOf(code *shimast.Node) codeRun {
	isElsewhere := !prover.changesLocal(code)

	if !prover.analyzer.ownership || waits(code) {
		run := unseenRun()
		run.isElsewhere = isElsewhere

		return run
	}

	run := codeRun{isSeen: true, lists: false, isDoubtful: false, isElsewhere: false, isAlone: false}

	var visit func(node *shimast.Node) bool

	visit = func(node *shimast.Node) bool {
		if isTypeNode(node) {
			return false
		}

		run = run.joined(prover.runOfNode(node))

		return !run.isSeen && !run.isDoubtful || node.ForEachChild(visit)
	}
	visit(code)

	run.isElsewhere = isElsewhere

	return run
}

// changesLocal reports whether a part of the code writes an object that only variables of the
// function name, or gives one to a method that writes it.
func (prover *prover) changesLocal(code *shimast.Node) bool {
	var accesses []*shimast.Node

	visitAll(code, func(node *shimast.Node) {
		switch {
		case node.Kind == shimast.KindObjectLiteralExpression, node.Kind == shimast.KindArrayLiteralExpression:
			// What this part of the code makes can stand under the names that it writes.
			prover.isLocallyMade(node)
		case isMemberAccess(node):
			accesses = append(accesses, node)
		default:
		}
	})

	return slices.ContainsFunc(accesses, func(access *shimast.Node) bool {
		return (isWrittenPlace(access) || isCalled(access)) && prover.namesLocal(access.Expression())
	})
}

// runOfNode is what one node does by itself.
func (prover *prover) runOfNode(node *shimast.Node) codeRun {
	if !isSimple(node) {
		return unseenRun()
	}

	run := prover.runOfForm(node)
	for _, implicit := range prover.analyzer.implicitRuns(node) {
		if disturbed := prover.analyzer.disturbedByRun(implicit); !disturbed.changesNothing() {
			run = run.joined(prover.runOfImplicit(implicit))
		}
	}

	return run
}

// runOfImplicit is what code that runs without a call, and that can change an object, can do.
func (prover *prover) runOfImplicit(implicit implicitRun) codeRun {
	run := unseenRun()
	run.isAlone = true
	run.isDoubtful = implicit.act == stepsThrough && prover.analyzer.hasOutsideIterator(implicit.value) ||
		implicit.act == readsMember && !prover.analyzer.readsAccessor(implicit.value)

	return run
}

// readsAccessor reports whether the type of an object shows that a member of it is an accessor.
func (analyzer *Analyzer) readsAccessor(access *shimast.Node) bool {
	name := access
	if access.Kind == shimast.KindElementAccessExpression {
		name = access.AsElementAccessExpression().ArgumentExpression
	}

	member := analyzer.checker.GetSymbolAtLocation(name)

	return member != nil && member.Flags()&shimast.SymbolFlagsAccessor != noFlags
}

// hasOutsideIterator reports whether a value has the type of an array or of a collection of the
// library. Nobody knows then whether an iterator of the project stands behind it.
func (analyzer *Analyzer) hasOutsideIterator(value *shimast.Node) bool {
	return !analyzer.hidesType(value) && analyzer.iteratesOutside(analyzer.checker.GetTypeAtLocation(value))
}

// runOfForm is what a node does that a reader of the code sees.
func (prover *prover) runOfForm(node *shimast.Node) codeRun {
	switch {
	case node.Kind == shimast.KindCallExpression, node.Kind == shimast.KindNewExpression:
		return prover.runOfCall(node)
	case isMemberAccess(node) && isWrittenPlace(node):
		name, known := prover.analyzer.accessedName(node)
		lists := (!known || isListPart(name)) && !prover.madeHere(node.Expression())

		return codeRun{isSeen: true, lists: lists, isDoubtful: false, isElsewhere: false, isAlone: false}
	default:
		return codeRun{isSeen: true, lists: false, isDoubtful: false, isElsewhere: false, isAlone: false}
	}
}

// isSimple reports whether a node runs no code that only its declaration shows.
func isSimple(node *shimast.Node) bool {
	return node.Kind != shimast.KindTaggedTemplateExpression && !isClass(node) &&
		(node.Kind != shimast.KindVariableDeclarationList || node.Flags&shimast.NodeFlagsUsing == noFlags)
}

// runOfCallbacks is what a call can do with the functions that are written in its arguments.
func (prover *prover) runOfCallbacks(call *shimast.Node) codeRun {
	run := prover.runOfCall(call)

	for _, argument := range call.Arguments() {
		if callback := skipOuter(argument); isFunctionExpression(callback) {
			run = run.joined(prover.runOf(callback.Body()))
		}
	}

	return run
}

// runOfCall is what a call can do, without the functions that are written in its arguments.
func (prover *prover) runOfCall(call *shimast.Node) codeRun {
	signature := prover.analyzer.checker.GetResolvedSignature(call)
	if signature == nil || signature.Declaration() == nil {
		return unseenRun()
	}

	if declaration := signature.Declaration(); isStandardDeclaration(declaration) {
		return prover.runOfLibrary(call, standardFunctionOf(declaration))
	} else if !prover.analyzer.isProjectFile(sourceFileOf(declaration)) {
		return unseenRun()
	}

	effects := prover.analyzer.calledEffects(call, signature.Declaration())
	if effects.unknown || effects.callsBack || effects.disturbed.hands {
		return unseenRun()
	}

	return codeRun{
		isSeen: true, lists: prover.changesForeignList(call, &effects.disturbed), isDoubtful: false,
		isElsewhere: false, isAlone: false,
	}
}

// changesForeignList reports whether a call can change an array that the function did not make.
func (prover *prover) changesForeignList(call *shimast.Node, disturbed *disturbance) bool {
	callee := calleeOf(call)
	changes := disturbed.others || disturbed.receiver.changed && call.Kind == shimast.KindCallExpression &&
		isMemberAccess(callee) && prover.hasForeignList(callee.Expression())

	for index, argument := range call.Arguments() {
		given := disturbed.at(index)
		if isSpread(argument) {
			given = disturbed.from(index)
		}

		changes = changes || given.changed && prover.hasForeignList(argument)
	}

	return changes
}

// runOfLibrary is what a function of the library can do. One that writes an object under a
// name that it gets is not seen.
func (prover *prover) runOfLibrary(call *shimast.Node, function standardFunction) codeRun {
	analyzer, callee := prover.analyzer, calleeOf(call)

	if writesUnderAnyName(function) {
		return unseenRun()
	}

	run := codeRun{isSeen: true, lists: false, isDoubtful: false, isElsewhere: false, isAlone: false}

	if isMemberAccess(callee) && call.Kind == shimast.KindCallExpression {
		run = prover.runOfMethod(callee, function.name)
	}

	for _, argument := range call.Arguments() {
		passed := analyzer.runOfPassed(argument)
		run.isSeen, run.lists = run.isSeen && passed.isSeen, run.lists || passed.lists
	}

	if !run.isSeen {
		return unseenRun()
	}

	return run
}

// writesUnderAnyName reports whether a function of the library writes an object under a name
// that it gets, or runs a text as code.
func writesUnderAnyName(function standardFunction) bool {
	return slices.Contains(append(memberWriters(), assignMethod, deletePropertyMethod), function.name) &&
		!isMemberOfCollection(function) || slices.Contains(codeMakers(), function.name)
}

// runOfMethod is what a method of the library does to the object it is called on.
func (prover *prover) runOfMethod(callee *shimast.Node, name string) codeRun {
	disturbed := prover.analyzer.disturbedByMethod(callee, name)
	if !disturbed.changesNothing() {
		return unseenRun()
	}

	lists := slices.Contains(arrayWriters(), name) && !prover.madeHere(callee.Expression())

	return codeRun{
		// Nobody knows whether an unknown array is one that is read later.
		isSeen: true, lists: lists, isDoubtful: lists && prover.value(callee.Expression()).array == nil,
		isElsewhere: false, isAlone: false,
	}
}

// runOfPassed is what a function can do that a function of the library gets, without one that
// is written in the call.
func (analyzer *Analyzer) runOfPassed(argument *shimast.Node) codeRun {
	run := codeRun{isSeen: true, lists: false, isDoubtful: false, isElsewhere: false, isAlone: false}
	if isFunctionExpression(skipOuter(argument)) || !analyzer.isCallable(argument) ||
		analyzer.isLibraryName(skipOuter(argument)) {
		return run
	}

	written := analyzer.functionValue(argument)
	if written == nil {
		return unseenRun()
	}

	effects := analyzer.effectsOf(written)
	if effects.unknown || effects.callsBack {
		return unseenRun()
	}

	run.lists = !effects.disturbed.changesNothing()

	return run
}

// isMemberOfCollection reports whether a function belongs to a Map, a Set, a WeakMap or a
// WeakSet, whose entries are no fields.
func isMemberOfCollection(function standardFunction) bool {
	return slices.Contains([]string{mapTypeName, setTypeName, weakMapTypeName, weakSetTypeName}, function.owner)
}

// hasForeignList reports whether an object that the current function did not make can be an
// array or have one in it.
func (prover *prover) hasForeignList(expression *shimast.Node) bool {
	if prover.madeHere(expression) {
		return false
	}

	analyzer := prover.analyzer
	current := analyzer.checker.GetTypeAtLocation(expression)

	return analyzer.isReferenceType(current) && (analyzer.isArrayLikeNode(expression) ||
		slices.ContainsFunc(shimchecker.Checker_getPropertiesOfType(analyzer.checker, current),
			func(property *shimast.Symbol) bool {
				held := shimchecker.Checker_getTypeOfSymbol(analyzer.checker, property)

				return analyzer.isReferenceType(held) && !analyzer.canTypeBeCalled(held)
			}))
}

// madeHere reports whether an expression names an array or an object literal that the current
// function made and that has no other name: nothing else in the project can be it.
func (prover *prover) madeHere(expression *shimast.Node) bool {
	expression = skipOuter(expression)
	if expression.Kind != shimast.KindIdentifier {
		return false
	}

	symbol := prover.analyzer.checker.GetSymbolAtLocation(expression)
	if known, found := prover.madeNames[symbol]; found {
		return known
	}

	made := symbol != nil && symbol.ValueDeclaration() != nil &&
		symbol.ValueDeclaration().Kind == shimast.KindVariableDeclaration &&
		functionAround(symbol.ValueDeclaration()) != nil &&
		isMadeInitializer(symbol.ValueDeclaration().Initializer()) &&
		all(prover.analyzer.usesIn(sourceFileOf(symbol.ValueDeclaration())).places[symbol], prover.analyzer.givesNoName)
	prover.madeNames[symbol] = made

	return made
}

// isMadeInitializer reports whether a variable begins with an array or an object literal.
func isMadeInitializer(initializer *shimast.Node) bool {
	if initializer == nil {
		return false
	}

	made := skipOuter(initializer).Kind

	return made == shimast.KindArrayLiteralExpression || made == shimast.KindObjectLiteralExpression
}

// givesNoName reports whether a use of an object gives nobody another name for it before the
// function ends: a member is read or written, a method runs, or it is stepped through.
func (analyzer *Analyzer) givesNoName(use *shimast.Node) bool {
	child := outside(use)

	parent := child.Parent

	switch {
	case parent == nil:
		return false
	case parent.Kind == shimast.KindReturnStatement, parent.Kind == shimast.KindSpreadElement:
		return true
	case parent.Kind == shimast.KindForOfStatement:
		return parent.Expression() == child
	default:
		return isMemberAccess(parent) && parent.Expression() == child && analyzer.memberGivesNoName(parent)
	}
}

// memberGivesNoName is givesNoName for the member of the object that a use names.
func (analyzer *Analyzer) memberGivesNoName(member *shimast.Node) bool {
	// itself has the methods whose result is the array.
	itself := []string{sortMethod, reverseMethod, fillMethod, copyWithinMethod}

	call := callOf(member)

	switch {
	case call == nil || call.Kind == shimast.KindNewExpression:
		return true
	case call.Kind == shimast.KindTaggedTemplateExpression:
		// The tag gets the object as its this: item.tag`text`.
		return false
	default:
	}

	name, known := analyzer.accessedName(member)

	return known && (!slices.Contains(itself, name) || call.Parent.Kind == shimast.KindExpressionStatement) &&
		analyzer.declaredInStandardLibrary(call) && analyzer.keepsReceiver(call, member, name) &&
		all(call.Arguments(), analyzer.takesNoList)
}

// keepsReceiver reports whether a method of the library gives its object, or a part of it, to no
// function of the project. A method of Object can be hidden by one that a field holds, and
// valueOf gives back the object. The text of a list comes from the toString of its elements.
func (analyzer *Analyzer) keepsReceiver(call, member *shimast.Node, name string) bool {
	declaration := analyzer.checker.GetResolvedSignature(call).Declaration()
	disturbed := analyzer.disturbedByMethod(member, name)

	return standardFunctionOf(declaration).owner != objectTypeName && disturbed.changesNothing() &&
		(!slices.Contains(textMakers(), name) ||
			!analyzer.libraryRuns([]*shimast.Node{member.Expression()}, convertedMember))
}

// textMakers are the methods of an array that make a text of its elements, sorting without a
// function to compare them, too (ECMAScript, SortCompare).
func textMakers() []string {
	return []string{joinMethod, convertMethod, localeTextMethod, sortMethod, toSortedMethod}
}

// takesNoList reports whether an argument of a method of an array is no function that can get
// the array, which is what follows the element and its position.
func (analyzer *Analyzer) takesNoList(argument *shimast.Node) bool {
	const withoutList = 2

	written := skipOuter(argument)

	return !analyzer.isCallable(argument) ||
		written.Kind == shimast.KindArrowFunction && len(written.Parameters()) <= withoutList &&
			!getsAllArguments(written)
}

// outside is the outermost form of an expression that only gives its value on: what stands
// around it does more.
func outside(expression *shimast.Node) *shimast.Node {
	for expression.Parent != nil && skipOuter(expression.Parent) != expression.Parent {
		expression = expression.Parent
	}

	return expression
}
