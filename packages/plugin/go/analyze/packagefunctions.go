package analyze

import (
	"cmp"
	"context"
	"maps"
	"math"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// packageReturn is a value that a function of a package gives, and what holds there.
type packageReturn struct {
	value packageValue
	node  *shimast.Node
	path  []smt.Term
	// doubts are those of the evaluator before it.
	doubts []smt.Term
}

// packageDoubt says where the proof of a function ends, and why.
type packageDoubt struct{ location, reason string }

// or is the first of two doubts that has a reason.
func (doubt packageDoubt) or(next packageDoubt) packageDoubt {
	if doubt.reason == "" {
		return next
	}

	return doubt
}

// provePackageFunction proves the result of a function in every file that can run. A
// result that breaks the declared type is CP100 at the place in the package. One that
// stays undecided is CP200 at each of its uses (reportUses). A proven one also
// gets the conditions of the library that its type does not state.
func (analyzer *Analyzer) provePackageFunction(packaged *Analyzer, function *packageFunction) {
	unread, others := function.unread, otherFiles{unread: "", replaced: ""}

	if unread == "" {
		others = analyzer.whyOtherFilesRun(packaged, function.folder)
		unread = others.unread
	}

	if unread != "" {
		function.undecided = packageDoubt{location: "", reason: unread}

		return
	}

	evaluators, undecided := analyzer.proveRunningFiles(packaged, function, others.replaced)
	if undecided.reason == "" && len(packaged.diagnostics) == settings.EmptyLength &&
		packaged.runsCommonModule(function) {
		undecided.reason = analyzer.whyExportsChange(function)
	}

	packaged.reportFailuresOf(evaluators)
	analyzer.diagnostics = append(analyzer.diagnostics, packaged.diagnostics...)

	switch {
	case undecided.reason != "":
		function.undecided = undecided
	case len(packaged.diagnostics) == settings.EmptyLength:
		function.unstated = analyzer.unstatedConditions(packaged, function, evaluators)
	default:
	}
}

// reportFailuresOf reports every question that the solver did not answer. Another run can get
// an answer, so a failure is never taken for one that stays undecided.
func (analyzer *Analyzer) reportFailuresOf(evaluators []*packageEvaluator) {
	for _, evaluator := range evaluators {
		for _, failed := range evaluator.failures {
			analyzer.reportSolverFailure(evaluator.prover, failed.obligation, failed.solveError)
		}

		evaluator.failures = nil
	}
}

// packageProof is what the code of one file, or of all that can run, says about a function.
type packageProof struct {
	undecided  packageDoubt
	evaluators []*packageEvaluator
	// isWrong reports whether every function that the name can stand for breaks the type.
	isWrong bool
}

// proveRunningFiles proves the declared result of a function in every file that can run,
// and returns the first place that stays undecided. A wrong result is a violation only when
// every one of them gives one, and replaced names no other file: a project runs in one place,
// such as Node.js or a browser, and the right file can be the one that it takes there.
func (analyzer *Analyzer) proveRunningFiles(
	packaged *Analyzer, function *packageFunction, replaced string,
) ([]*packageEvaluator, packageDoubt) {
	var (
		evaluators []*packageEvaluator
		wrong      []string
		undecided  packageDoubt
	)

	packaged.diagnostics = nil
	reported := maps.Clone(packaged.reported)

	for _, file := range function.running {
		proof := analyzer.proveFile(packaged, function, file)
		evaluators = append(evaluators, proof.evaluators...)

		if proof.isWrong {
			wrong = append(wrong, file)
		}

		undecided = undecided.or(proof.undecided)
	}

	canBeRight := len(wrong) < len(function.running) || function.hasUnread || replaced != ""
	if len(wrong) > settings.EmptyLength && canBeRight {
		packaged.diagnostics, packaged.reported = nil, reported

		return evaluators, packageDoubt{
			location: analyzer.relativePath(wrong[settings.FirstElement]),
			reason:   "it breaks the declared type, and not every file that can run in its place does",
		}
	}

	return evaluators, undecided.or(packageDoubt{
		location: "", reason: cmp.Or(function.missing, replaced),
	})
}

// proveFile proves the result of every function that an exported name of a file can stand
// for. One that breaks the declared type is a violation only when all of them do, because a
// later assignment or the environment can put another one in its place.
func (analyzer *Analyzer) proveFile(packaged *Analyzer, function *packageFunction, name string) packageProof {
	code := analyzer.packageBodies(packaged, function, name)
	proof := packageProof{undecided: code.unread, evaluators: nil, isWrong: false}

	if code.unread.reason != "" {
		return proof
	}

	before, reported, broken := len(packaged.diagnostics), maps.Clone(packaged.reported), settings.EmptyLength

	for _, body := range code.functions {
		evaluator := newPackageEvaluator(packaged, body, function)
		evaluator.run(function.declaration, analyzer)

		doubt, isBroken := evaluator.prove(function.returns)
		if isBroken {
			broken++
		}

		proof.evaluators, proof.undecided = append(proof.evaluators, evaluator), proof.undecided.or(doubt)
	}

	proof.isWrong = broken > settings.EmptyLength && broken == len(code.functions)

	if broken > settings.EmptyLength && !proof.isWrong {
		packaged.diagnostics, packaged.reported = packaged.diagnostics[:before], reported
		proof.undecided = packageDoubt{
			location: analyzer.relativePath(name),
			reason:   "the export has several values, and not all of them break the declared type",
		}
	}

	return proof
}

// packageBodies finds the code that a file runs for a function.
func (analyzer *Analyzer) packageBodies(packaged *Analyzer, function *packageFunction, name string) exportedCode {
	file := packaged.program.SourceFile(name)

	switch {
	case file == nil:
		return exportedCode{functions: nil, unread: packageDoubt{
			location: analyzer.relativePath(name), reason: "TypeScript cannot read the file",
		}}
	case isCommonModule(file):
		return packaged.commonFunctions(file, function.name, function.member)
	case function.member != "":
		return exportedCode{functions: nil, unread: packageDoubt{
			location: analyzer.relativePath(name), reason: "the default export is an object that is not read",
		}}
	default:
		body, unread := packaged.exportedFunction(file, function.name)

		return exportedCode{functions: []*shimast.Node{body}, unread: unread}
	}
}

// exportedFunction finds the code of a function that an ES module exports. A name with
// more than one value has no single code.
func (analyzer *Analyzer) exportedFunction(file *shimast.SourceFile, name string) (*shimast.Node, packageDoubt) {
	doubt := func(reason string) (*shimast.Node, packageDoubt) {
		return nil, packageDoubt{location: analyzer.relativeName(file), reason: reason}
	}

	if !isEcmaScriptModule(file) || file.AsNode().Symbol() == nil {
		return doubt(noEcmaScriptModule)
	}

	exports := analyzer.checker.GetExportsOfModule(file.AsNode().Symbol())

	index := slices.IndexFunc(exports, func(exported *shimast.Symbol) bool { return exported.Name() == name })
	if index == notFound {
		return doubt("no export " + name + " is found")
	}

	exported := exports[index]
	if between := analyzer.commonModuleBetween(exported); between != nil {
		return nil, packageDoubt{location: analyzer.relativeName(between), reason: noEcmaScriptModule}
	}

	symbol := analyzer.withoutAlias(exported)
	if symbol == nil || len(symbol.Declarations()) != singleDeclaration {
		return doubt("the export " + name + " has no single declaration")
	}

	declaration := symbol.Declarations()[settings.FirstElement]

	// A CommonJS file can give the name another value later.
	if declaring := sourceFileOf(declaration); !isEcmaScriptModule(declaring) {
		return nil, packageDoubt{location: analyzer.relativeName(declaring), reason: noEcmaScriptModule}
	}

	return analyzer.functionOf(declaration)
}

// commonModuleBetween is the first file that is no ES module and through which a name leads to
// its declaration, or nil. TypeScript follows module.exports = require("./price.mjs") to the
// other file, and a later line can give the exports another value.
func (analyzer *Analyzer) commonModuleBetween(symbol *shimast.Symbol) *shimast.SourceFile {
	for alias := range analyzer.aliasesFrom(symbol) {
		for _, declaration := range alias.Declarations() {
			if between := analyzer.commonModuleOf(declaration); between != nil {
				return between
			}
		}
	}

	return nil
}

// commonModuleOf is the file of an import or an export, or the one that it takes the name
// from, when it is no ES module, or nil.
func (analyzer *Analyzer) commonModuleOf(declaration *shimast.Node) *shimast.SourceFile {
	files := []*shimast.SourceFile{sourceFileOf(declaration)}

	statement := declaration
	for statement != nil && statement.Kind != shimast.KindImportDeclaration &&
		statement.Kind != shimast.KindExportDeclaration {
		statement = statement.Parent
	}

	if statement != nil && statement.ModuleSpecifier() != nil {
		files = append(files, analyzer.filesOfModule(statement.ModuleSpecifier())...)
	}

	index := slices.IndexFunc(files, func(file *shimast.SourceFile) bool { return !isEcmaScriptModule(file) })
	if index == notFound {
		return nil
	}

	return files[index]
}

// filesOfModule are the files that declare what a specifier names.
func (analyzer *Analyzer) filesOfModule(specifier *shimast.Node) []*shimast.SourceFile {
	module := analyzer.checker.GetSymbolAtLocation(specifier)
	if module == nil {
		return nil
	}

	files := make([]*shimast.SourceFile, settings.EmptyLength, len(module.Declarations()))
	for _, declaration := range module.Declarations() {
		files = append(files, sourceFileOf(declaration))
	}

	return files
}

// noEcmaScriptModule is the reason for a file whose exports are not known.
const noEcmaScriptModule = "the file is no ES module"

// isEcmaScriptModule reports whether a file imports or exports with the syntax of
// ECMAScript. TypeScript also names the file itself as the sign of a module, for
// CommonJS.
func isEcmaScriptModule(file *shimast.SourceFile) bool {
	sign := file.ExternalModuleIndicator

	return sign != nil && sign != file.AsNode() && path.Ext(string(file.FileName())) != commonExtension
}

// functionOf is the function that a declaration in a package makes.
func (analyzer *Analyzer) functionOf(declaration *shimast.Node) (*shimast.Node, packageDoubt) {
	file := sourceFileOf(declaration)
	function := declaration

	switch declaration.Kind {
	case shimast.KindVariableDeclaration:
		function = declaration.Initializer()
	case shimast.KindExportAssignment:
		function = declaration.Expression()
	default:
	}

	if function != nil {
		function = skipOuter(function)
	}

	reason := analyzer.whyFileIsNotRead(file)
	if reason == "" {
		reason = analyzer.whyFunctionIsNotRead(function, declaration)
	}

	return function, packageDoubt{location: analyzer.location(file, declaration), reason: reason}
}

// whyFileIsNotRead is the reason for which the code of a file does not show what its
// functions do, or "". Each file is asked once.
func (analyzer *Analyzer) whyFileIsNotRead(file *shimast.SourceFile) string {
	known, isKnown := analyzer.common.unread[file]
	if !isKnown {
		known = analyzer.readWhyFileIsNotRead(file)
		analyzer.common.unread[file] = known
	}

	return known
}

func (analyzer *Analyzer) readWhyFileIsNotRead(file *shimast.SourceFile) string {
	if len(analyzer.program.TSProgram.GetSyntacticDiagnostics(context.Background(), file)) > settings.EmptyLength {
		return "the file has a syntax error"
	}

	if !isEcmaScriptModule(file) && hasCommentOfHTML(file.Text()) {
		return "the file has the mark of an HTML comment"
	}

	if len(analyzer.usesIn(file).written[evalFunction]) > settings.EmptyLength {
		return "the file uses " + evalFunction
	}

	return ""
}

// hasCommentOfHTML reports whether a text can have a comment that TypeScript does not know
// and that starts outside of an ES module with <!--, or with --> where only white space
// and comments stand before it in the line (ECMAScript, HTML-like Comments).
func hasCommentOfHTML(text string) bool {
	const end = "-->"

	if strings.Contains(text, "<!--") {
		return true
	}

	isLineTerminator := func(character rune) bool { return strings.ContainsRune("\n\r\u2028\u2029", character) }

	return slices.ContainsFunc(strings.FieldsFunc(text, isLineTerminator), func(line string) bool {
		last := strings.LastIndex(line, end)

		return last != notFound &&
			(strings.HasPrefix(strings.TrimSpace(line), end) || strings.Contains(line[:last], "*/"))
	})
}

// whyFunctionIsNotRead is the reason for which a declaration does not show the code of a
// function, or "".
func (analyzer *Analyzer) whyFunctionIsNotRead(function, declaration *shimast.Node) string {
	name := declaration.Name()

	switch {
	case function == nil || !isCodeOfFunction(function) || function.Body() == nil:
		return "the export is no function that is written there"
	case !isPlainFunction(function):
		return "the function is async or a generator"
	case name != nil && analyzer.common.assignedIn(sourceFileOf(declaration))[name.Text()]:
		return "the file assigns " + name.Text() + " again"
	default:
		return analyzer.whyNamesAreNotKnown(function)
	}
}

// whyNamesAreNotKnown is the reason for which a name in a function can stand for another
// value than the one that its declaration shows, or "".
func (analyzer *Analyzer) whyNamesAreNotKnown(function *shimast.Node) string {
	switch {
	case usesWith(function):
		return "the function uses with"
	case analyzer.declaresFunctionOfVariable(function):
		return "a function in the body has the name of a variable"
	case namesItself(function, argumentsName):
		return "the function uses arguments"
	default:
		return ""
	}
}

// isCodeOfFunction reports whether a node is the code of a function with parameters of
// its own, and no method.
func isCodeOfFunction(node *shimast.Node) bool {
	return node.Kind == shimast.KindFunctionDeclaration || node.Kind == shimast.KindFunctionExpression ||
		node.Kind == shimast.KindArrowFunction
}

// usesWith reports whether code has a with statement, in which every name can be another
// variable.
func usesWith(node *shimast.Node) bool {
	return node.Kind == shimast.KindWithStatement || node.ForEachChild(usesWith)
}

// declaresFunctionOfVariable reports whether the body of a function declares another one
// with the name of a parameter or of a variable, which then holds that function.
func (analyzer *Analyzer) declaresFunctionOfVariable(function *shimast.Node) bool {
	body := function.Body()
	if body.Kind != shimast.KindBlock {
		return false
	}

	return slices.ContainsFunc(body.AsBlock().Statements.Nodes, func(statement *shimast.Node) bool {
		return statement.Kind == shimast.KindFunctionDeclaration && slices.ContainsFunc(
			analyzer.usesInside(function, statement.Name().Text()),
			func(name *shimast.Node) bool { return isVariableOf(function, name) })
	})
}

// isVariableOf reports whether an identifier declares a parameter or a variable of a
// function.
func isVariableOf(function, name *shimast.Node) bool {
	switch name.Parent.Kind {
	case shimast.KindParameter, shimast.KindVariableDeclaration, shimast.KindBindingElement:
		return name.Parent.Name() == name && enclosingFunction(name) == function
	default:
		return false
	}
}

// namesItself reports whether a node contains an identifier with a text.
func namesItself(node *shimast.Node, name string) bool {
	return node.Kind == shimast.KindIdentifier && node.Text() == name ||
		node.ForEachChild(func(child *shimast.Node) bool { return namesItself(child, name) })
}

// prove asks the solver whether every value that the function gives is one of the
// declared shape. It reports the first one that is not, and returns the first place that
// stays undecided, and whether a value breaks the shape.
func (evaluator *packageEvaluator) prove(declared *shape) (packageDoubt, bool) {
	undecided := packageDoubt{location: "", reason: ""}
	asked := evaluator.goalsOf(declared.goal)

	for index := range evaluator.returns {
		returned := &evaluator.returns[index]

		decided := evaluator.decideGoal(asked.goals[index], asked.known, shapeLabel(declared), returned)
		if decided.status == smt.Disproved {
			evaluator.analyzer.reportDisproved(evaluator.prover, decided.obligation, decided.model)

			return packageDoubt{location: "", reason: ""}, true
		}

		undecided = undecided.or(evaluator.doubtOf(decided, returned))
	}

	return undecided, false
}

// doubtOf is the reason why a value is undecided, or none.
func (evaluator *packageEvaluator) doubtOf(decided *decidedReturn, returned *packageReturn) packageDoubt {
	if decided.status != smt.Unknown {
		return packageDoubt{location: "", reason: ""}
	}

	return packageDoubt{
		location: evaluator.analyzer.location(evaluator.prover.file, returned.node), reason: decided.reason,
	}
}

// decidedReturn is what the solver says about one value: proved, disproved with a
// counterexample that can happen, or unknown with the reason.
type decidedReturn struct {
	// solveError is why the solver gave no answer at all.
	solveError error
	obligation *obligation
	reason     string
	model      []smt.Value
	status     smt.Status
	// isRefuted reports whether the solver found an example against the goal, also one
	// that depends on an unknown value: no proof of the goal exists then.
	isRefuted bool
}

// valuesNotAnalysed starts the reason that names the values without a proof.
const valuesNotAnalysed = "the proof depends on values the prover does not analyse: "

// returnGoals are the goals about the values that a function gives, and the texts of those
// that need no question of their own.
type returnGoals struct {
	known map[string]bool
	goals []smt.Term
}

func (evaluator *packageEvaluator) goalsOf(
	goalOf func(given packageValue) smt.Term,
) returnGoals {
	goals := make([]smt.Term, len(evaluator.returns))
	for index := range evaluator.returns {
		goals[index] = goalOf(evaluator.returns[index].value)
	}

	return returnGoals{known: evaluator.analyzer.knownGoals(evaluator.prover, goals), goals: goals}
}

// decideGoal asks the solver for a goal about one value, unless it is known. condition names
// the goal in a message.
func (evaluator *packageEvaluator) decideGoal(
	goal smt.Term, known map[string]bool, condition string, returned *packageReturn,
) *decidedReturn {
	decided := &decidedReturn{
		status: smt.Proved, reason: "", solveError: nil, obligation: nil, model: nil, isRefuted: false,
	}

	if returned.value.isUnknown() {
		// No solver can prove a value of which nothing is known, nor show one that breaks it.
		decided.status, decided.reason = smt.Unknown, valuesNotAnalysed+returned.value.what

		return decided
	}

	if known[goal.Text] {
		return decided
	}

	prover := evaluator.prover
	hidden := !returned.value.isScalar()
	decided.obligation = &obligation{
		node: returned.node, goal: goal, term: returned.value.term, absent: returned.value.absent, hidden: hidden,
		condition: condition, what: "return value" + returned.value.described(), shows: "returns",
		stored: "return value", part: returned.value.described(),
		path: slices.Concat(returned.doubts, returned.path), observed: settings.EmptyLength,
	}

	asked := prover.questionOf(decided.obligation)

	result, solveError := prover.decide(asked)

	switch {
	case solveError != nil:
		decided.status, decided.reason, decided.solveError = smt.Unknown, "the solver failed", solveError
	case result.Status == smt.Unknown:
		decided.status, decided.reason = smt.Unknown, "z3 answered unknown: "+result.Reason
	case result.Status == smt.Disproved:
		unknown := prover.unknownValues(asked)
		decided.status, decided.isRefuted = smt.Disproved, true

		isConfirmed, model, confirmError := prover.confirmed(asked, unknown, result.Model)
		decided.solveError = confirmError

		if decided.model = model; !isConfirmed {
			decided.status = smt.Unknown
			decided.reason = valuesNotAnalysed +
				strings.Join(slices.Compact(descriptions(unknown)), ", ")
		}
	default:
	}

	if decided.solveError != nil {
		evaluator.failures = append(evaluator.failures, decided)
	}

	return decided
}

// isDecidable reports whether goal can say which numbers, texts and booleans a declared type
// allows: those of a type such as number, PositiveNumber, "open" or null, and of a union of them.
func (current *shape) isDecidable() bool {
	switch current.kind {
	case shapeScalar:
		return true
	case shapeUnion:
		return all(current.members, (*shape).isDecidable)
	case shapeLiteral:
		_, isKnown := current.literalValue()

		return isKnown || isNullish(current)
	default:
		return false
	}
}

// literalValue is the value of a literal type, such as "open", -1 and true. Half of a surrogate
// pair is written as utf8.RuneError here, so a text with that character can stand for another one.
func (current *shape) literalValue() (smt.Term, bool) {
	text, isTextOrNumber := literalText(current)

	switch {
	case current.literal == settings.TrueText || current.literal == settings.FalseText:
		return smt.BooleanLiteral(current.literal == settings.TrueText), true
	case !isTextOrNumber || strings.ContainsRune(text, utf8.RuneError):
		return smt.BooleanLiteral(false), false
	case isStringLiteralText(current.literal):
		return smt.StringLiteral(text), true
	default:
		number, parseError := strconv.ParseFloat(text, settings.DoubleBits)

		return smt.Number(number), parseError == nil
	}
}

// goal is the condition under which a value is one of the declared shape: a number,
// text or boolean with its condition, or undefined or null where the type allows it.
func (current *shape) goal(given packageValue) smt.Term {
	isRight, optional := current.accepts(given), acceptsUndefined(current)

	switch {
	case !given.mayBeAbsent():
		return isRight
	case optional && isRight.Text == settings.TrueText:
		return isRight
	case optional:
		return smt.Or(*given.absent, isRight)
	default:
		return smt.And(smt.Not(*given.absent), isRight)
	}
}

// accepts is the condition under which a value that is not undefined has a declared shape.
func (current *shape) accepts(given packageValue) smt.Term {
	switch {
	case current.kind == shapeUnion:
		return current.acceptsOne(given)
	case current.kind == shapeLiteral:
		return current.acceptsLiteral(given)
	case !given.isScalar():
		return smt.BooleanLiteral(false)
	case given.term.Sort != sortOfPrimitive(current.contract.Primitive):
		return smt.BooleanLiteral(false)
	case current.contract.Predicate == nil:
		return smt.BooleanLiteral(true)
	default:
		return smt.ApplyPredicate(current.contract.Predicate, given.term)
	}
}

// acceptsLiteral is accepts for a literal type, such as "open", null and undefined.
func (current *shape) acceptsLiteral(given packageValue) smt.Term {
	switch {
	case current.literal == nullText:
		return smt.BooleanLiteral(given.kind == nullKind)
	case !given.isScalar() || isNullish(current):
		return smt.BooleanLiteral(false)
	default:
		written, _ := current.literalValue()

		return strictEqual(given.term, written)
	}
}

// acceptsOne is accepts for a union.
func (current *shape) acceptsOne(given packageValue) smt.Term {
	var conditions []smt.Term

	for _, member := range current.members {
		switch condition := member.accepts(given); condition.Text {
		case settings.TrueText:
			return condition
		case settings.FalseText:
		default:
			conditions = append(conditions, condition)
		}
	}

	return smt.Or(conditions...)
}

// unstatedConditions are the conditions of the library that every value of a function
// has in every file, for a function whose declared type states none. A CommonJS file
// gives none: every file of the program, also of another package that nobody reads here,
// can put another function in the place of its export. The solver answers only when the
// conditions are asked for, because most calls need none.
func (analyzer *Analyzer) unstatedConditions(
	packaged *Analyzer, function *packageFunction, evaluators []*packageEvaluator,
) func() []*Contract {
	if function.returns.kind != shapeScalar || function.returns.contract.Predicate != nil ||
		packaged.runsCommonModule(function) || analyzer.canBeChanged(packaged, function.folder) {
		return nil
	}

	return sync.OnceValue(func() []*Contract {
		proven := provenOfLibrary(analyzer.libraryContracts(), function.returns.contract.Primitive, evaluators)

		packaged.diagnostics = nil
		packaged.reportFailuresOf(evaluators)
		analyzer.diagnostics = append(analyzer.diagnostics, packaged.diagnostics...)

		return proven
	})
}

// provenOfLibrary are the conditions of the library for a number, a text or a boolean that
// every value of a function has in every file.
func provenOfLibrary(library []*Contract, primitive string, evaluators []*packageEvaluator) []*Contract {
	candidates := slices.DeleteFunc(slices.Clone(library), func(contract *Contract) bool {
		return contract.Primitive != primitive || contract.Predicate == nil
	})

	if slices.ContainsFunc(evaluators, func(evaluator *packageEvaluator) bool {
		return evaluator.breaksEachWithoutNumbers(candidates)
	}) {
		return nil
	}

	proven := provenByAll(candidates, evaluators)

	// Every condition holds for the values of a function that never returns, also two that
	// exclude each other.
	if len(proven) == settings.EmptyLength || !slices.ContainsFunc(evaluators, (*packageEvaluator).canReturn) {
		return nil
	}

	return proven
}

// canBeChanged reports whether other code can get an object of JavaScript itself from a file
// of a package: the file loads another package, whose code nobody reads, or hands on a member
// that can be a prototype or a function that writes one. The ways to give Math to another
// package have no end, so the import decides, and not what the file does with it.
func (analyzer *Analyzer) canBeChanged(packaged *Analyzer, folder string) bool {
	known, isKnown := analyzer.packages.changeable[folder]
	if isKnown {
		return known
	}

	known = slices.ContainsFunc(analyzer.packages.files[folder], func(file *shimast.SourceFile) bool {
		return loadsOtherPackage(file) || firstNode(file.AsNode(), packaged.handsOnMember) != nil
	})
	analyzer.packages.changeable[folder] = known

	return known
}

// runsCommonModule reports whether a file that can run for a function is no ES module.
func (analyzer *Analyzer) runsCommonModule(function *packageFunction) bool {
	return slices.ContainsFunc(function.running, func(name string) bool {
		return !isEcmaScriptModule(analyzer.program.SourceFile(name))
	})
}

// provenByAll are the conditions that every value of a function keeps in every file. One
// value that breaks several conditions at once answers for all of them, so each half is
// asked together before its parts: the names bring the conditions of one sign together, and
// a value of the other sign breaks them.
func provenByAll(candidates []*Contract, evaluators []*packageEvaluator) []*Contract {
	half := len(candidates) / settings.Halves
	isOpen := func(evaluator *packageEvaluator) bool { return !evaluator.keepsOne(candidates) }

	switch {
	case half == settings.EmptyLength:
		return provenAlone(candidates, evaluators)
	case slices.ContainsFunc(evaluators, isOpen):
		return nil
	default:
		return slices.Concat(provenByAll(candidates[:half], evaluators), provenByAll(candidates[half:], evaluators))
	}
}

// provenAlone are the conditions that every value of a function keeps in every file, with
// a question for each of them.
func provenAlone(candidates []*Contract, evaluators []*packageEvaluator) []*Contract {
	return slices.DeleteFunc(slices.Clone(candidates), func(contract *Contract) bool {
		return slices.ContainsFunc(evaluators, func(evaluator *packageEvaluator) bool {
			return !evaluator.provesAll(contract)
		})
	})
}

// canReturn reports whether the solver finds an example in which the function gives a
// value. The value of the example keeps every condition that the function is proven to
// keep, so these conditions do not contradict each other.
func (evaluator *packageEvaluator) canReturn() bool {
	return slices.ContainsFunc(evaluator.returns, func(returned packageReturn) bool {
		return evaluator.decideGoal(smt.BooleanLiteral(false), nil, "no value at all", &returned).isRefuted
	})
}

// breaksEachWithoutNumbers reports whether the parameters NaN alone break all conditions at
// once. A calculation with NaN gives NaN, which no condition of the library allows, and the
// solver sees it without calculating: a question about every number takes seconds for a % b or
// a * b / c.
func (evaluator *packageEvaluator) breaksEachWithoutNumbers(contracts []*Contract) bool {
	if len(evaluator.numbers) == settings.EmptyLength {
		return false
	}

	others := make([]smt.Term, settings.EmptyLength, len(evaluator.numbers))
	for _, number := range evaluator.numbers {
		others = append(others, smt.Not(smt.Equal(number, smt.Number(math.NaN()))))
	}

	return !evaluator.every(oneOf(contracts, others), conditionsOfLibrary, func(decided *decidedReturn) bool {
		return !decided.isRefuted
	})
}

// keepsOne reports whether every value of the function is proven to keep one of the
// conditions. Without this proof none of them alone gets a question, because each is harder
// to prove. Most functions end with one such question.
func (evaluator *packageEvaluator) keepsOne(contracts []*Contract) bool {
	return evaluator.every(oneOf(contracts, nil), conditionsOfLibrary, (*decidedReturn).isProved)
}

// conditionsOfLibrary names several conditions at once in a question.
const conditionsOfLibrary = "one of the conditions of the library"

// oneOf is the goal that a value keeps one of the conditions, or is one of the cases that are
// left out.
func oneOf(contracts []*Contract, except []smt.Term) func(given packageValue) smt.Term {
	return func(given packageValue) smt.Term {
		conditions := slices.Clone(except)
		for _, contract := range contracts {
			conditions = append(conditions, shapeOfContract(contract).goal(given))
		}

		return smt.Or(conditions...)
	}
}

// every asks for a goal about each value of the function until the answer to one does not hold.
func (evaluator *packageEvaluator) every(
	goalOf func(given packageValue) smt.Term, condition string, holds func(decided *decidedReturn) bool,
) bool {
	asked := evaluator.goalsOf(goalOf)

	for index := range evaluator.returns {
		if !holds(evaluator.decideGoal(asked.goals[index], asked.known, condition, &evaluator.returns[index])) {
			return false
		}
	}

	return true
}

func (decided *decidedReturn) isProved() bool { return decided.status == smt.Proved }

func shapeOfContract(contract *Contract) *shape {
	declared := newShape(shapeScalar, contract.Name)
	declared.contract = contract

	return declared
}

// provesAll reports whether every value of the function keeps a condition.
func (evaluator *packageEvaluator) provesAll(contract *Contract) bool {
	return evaluator.every(shapeOfContract(contract).goal, contract.Name, (*decidedReturn).isProved)
}
