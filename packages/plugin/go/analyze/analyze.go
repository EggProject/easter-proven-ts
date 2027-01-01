// Package analyze runs the rules over a loaded Program: explicit signatures
// (rule 1), contracts only from the library (rule 2), z3 proofs (rule 4) and
// the runtime entry/exit checks (rule 5), honouring the exclude list (rule 6).
package analyze

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"
	shimscanner "github.com/microsoft/typescript-go/shim/scanner"
	shimstringutil "github.com/microsoft/typescript-go/shim/stringutil"
	"github.com/samchon/ttsc/packages/ttsc/driver"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/configuration"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/diagnostic"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// The lengths, positions and signs the analysis compares with and indexes by.
const (
	singleArgument  = 1
	singleStatement = 1
	// A for...of declares one variable, and values.map is tracked for a
	// callback of at most one parameter.
	singleDeclaration = 1
	singleParameter   = 1
	// incrementStep is what ++ adds and -- subtracts.
	incrementStep = 1
	noVariables   = 0
	// noPosition is the place of what has none: it orders before every other.
	noPosition = -1
	// noFlags is a flag set with none of the flags tested.
	noFlags = 0
	// firstLineNumber is the number of the first line in messages; the
	// scanner counts lines from zero.
	firstLineNumber = 1
	noneProved      = 0
)

// The other JavaScript arithmetic operators, as the smt package spells them.
const (
	addition       = "+"
	multiplication = "*"
	division       = "/"
	remainder      = "%"
	power          = "**"
)

// undefinedText is the JavaScript text of undefined.
const undefinedText = "undefined"

// The texts of obligations: what a value is stored in, and the path of an
// arbitrary element.
const (
	storesText     = "stores "
	equalsText     = " ="
	anyElementPath = "[]"
)

// newline is the line break of the generated code and of messages.
const newline = "\n"

// moduleTopLevel stands in a message in place of a function: for the code
// outside every function, and for a byte that checkEncodings finds, because that
// check is about a file and not about a function.
const moduleTopLevel = "module top level"

// Result is the outcome of analysing a Program.
type Result struct {
	Rewritten map[string]string
	// PackageFiles are the SHA-256 digests of the files of installed packages that the
	// proofs rest on, by their paths. A file that must stay absent has an empty digest.
	PackageFiles map[string]string
	// PackagesError is why the program of the packages could not be closed, or nil. No proof
	// rests on it, because the program only reads files.
	PackagesError error
	// Files are the analysed files.
	Files       []*shimast.SourceFile
	Diagnostics []driver.Diagnostic
	Proved      int
}

// strangerAnswers is what is known about functions that nobody can name.
type strangerAnswers struct {
	// untypedSetters is whether a set with a condition stands in an object literal or is static,
	// or nil until somebody asks (hasUntypedSetters).
	untypedSetters *bool
	// writtenNames are the names under which the project writes fields, or nil until somebody
	// asks (writesName).
	writtenNames map[string]bool
	// getterReads remembers what the getters under a name read (readsOfGetters).
	getterReads map[string]*getterReads
	// everyGetterReads is what all getters read, or nil until somebody asks (isReadByGetter).
	everyGetterReads *getterReads
	// fieldVariables are the variables that the project writes as fields, or nil until somebody
	// asks for them.
	fieldVariables *fieldVariables
	// strangeParameters are the parameters of the functions that a function value
	// can be, nil until they are asked for, and strangeWrites remembers what they
	// can do to a value (strangers).
	strangeParameters map[lentParameter]bool
	strangeWrites     map[strangeWrite]bool
	// libraryStores remembers which types an object of the library can stand behind
	// (isLibraryStore), and refused which objects TypeScript refuses as a receiver.
	libraryStores map[foreignKey]bool
	refused       map[refusedOwner]bool
}

// objectAnswers is what is known about the objects of the project, and about each two of
// their types.
type objectAnswers struct {
	// entities gives the entities of the call graph their numbers.
	entities *entityNumbers
	// madeObjects has the fields of every object that the project shows, nil until they are
	// asked for, and madeWritten the lists of names in it. waitingObjects has the fields that
	// the types can have which are not read yet, and waitingTypes these types, nil after that.
	madeObjects *namedObjects
	madeWritten map[string]bool
	// objectsTyped are the types of these objects, nil until they are asked for (typesOfObjects).
	objectsTyped   []*shimchecker.Type
	waitingObjects *namedObjects
	// typeObjects remembers objectsIn, and objectPairs what two object types have to do with
	// each other.
	typeObjects map[*shape][]*shape
	objectPairs *objectPairs
	// preserved remembers the answers of preservesShown.
	preserved     map[shapePair]bool
	importCircles importCircles
	// openBreaks are the questions of the breaksUnseen that is being answered.
	openBreaks   map[objectPair]bool
	waitingTypes []*shimchecker.Type
}

// concealedAnswers is what is known about the members that the shape of a type leaves out.
type concealedAnswers struct {
	// conditionBound says which declarations a condition is reached from, concealed which
	// types hide one (concealsCondition), annotations has the names in the annotation of a
	// type, and referred the symbol that its reference names.
	conditionBound map[*shimast.Symbol]bool
	concealed      map[*shape]bool
	annotations    map[*shape]*annotatedNames
	referred       map[*shape]*shimast.Symbol
	// unseen are the members that the shape of a type leaves out, and completedShapes the
	// types with them, as far as they were asked for.
	unseen          map[*shape]*unseenMembers
	completedShapes map[*shape]*shape
}

// occurrenceAnswers is what is known about where types come from and which ones hold others.
type occurrenceAnswers struct {
	// foreignTypes remembers foreignType, occurring typeOccursIn, and fitting
	// holdsFitting.
	foreignTypes       map[*shimchecker.Type]bool
	occurring, fitting map[typePair]bool
	// enumTypes remembers holdsEnum, enumPairs isNumberIn, and enumerations hasEnumerations.
	enumTypes    map[*shimchecker.Type]bool
	enumPairs    map[typePair]bool
	enumerations *bool
	// conditioned remembers functionsWithConditions.
	conditioned map[*shimast.Node]bool
}

// resolvedTypes is what is known about the types that are resolved from annotations.
type resolvedTypes struct {
	// shownTypes says of an expression whether its inferred type keeps every condition.
	shownTypes map[*shimast.Node]bool
	// inferredUses holds the answers of inferredTypeShape.
	inferredUses map[inferredUse]*shape
	// givenInstances holds the answers of givesInstanceAway.
	givenInstances map[*shimast.Node]bool
	// fulfilledClasses holds the answers of fulfilsItself.
	fulfilledClasses map[*shimast.Node]bool
	// conditions remembers hasConditions.
	conditions map[*shape]bool
	// analysed holds the answers of isAnalysed.
	analysed map[*shape]bool
	// onlyGets remembers the answers of asksOnlyGets.
	onlyGets map[*shape]bool
	// searched are the types that mayHaveConditions has looked at, or nil outside of it.
	searched map[*shape]bool
	// nestedUses counts how often each generic type stands inside of its outermost use.
	nestedUses map[*shimast.Node]int
	// endless are the generic types that were met at that limit inside of their outermost use.
	endless map[*shimast.Node]bool
	// scope is what the type parameters stand for in the generic declaration
	// that is being resolved, or nil outside of one.
	scope *typeScope
	// usedShapes are the generic types by their type arguments, and identities
	// numbers the shapes in those.
	usedShapes map[typeUse]*shape
	identities map[*shape]int
	// typeNumbers identify the types of the checker that the plugin does not read.
	typeNumbers map[*shimchecker.Type]int
	// intersections are the intersections by the identities of their members, so
	// that the field next of two recursive types has the same shape every time.
	intersections map[string]*shape
	// incomplete are the shapes that are being resolved, and waiting those that
	// are filled after them.
	incomplete map[*shape]bool
	waiting    []waitingShape
	// agreements remember which shapes the types of the checker confirm, and
	// confirming are the positions of the shapes that are being compared.
	agreements map[comparedType]agreement
	confirming map[*shape]int
	// assumed are the comparisons whose agreement holds only when a shape that is
	// still being compared agrees too.
	assumed []comparedType
	// comparing are the types that are being compared with each other, and
	// identifying those whose identity is being built.
	comparing   map[shapePair]bool
	identifying map[*shape]bool
	// contractDeclarations remembers for each declaration whether a library
	// contract is in it (declaresContract).
	contractDeclarations map[*shimast.Node]bool
	// unmerged are the intersections that mergeObjects has not looked at yet.
	unmerged []*shape
}

// Analyzer holds per-run state.
type Analyzer struct {
	// endAnswers is what the proof that everything ends remembers.
	endAnswers
	strangerAnswers
	objectAnswers
	concealedAnswers
	functionAnswers
	occurrenceAnswers
	resolvedTypes

	program *driver.Program
	checker *shimchecker.Checker
	solver  *smt.Solver
	// libraryFiles remembers for each file with the name of a library file
	// whether it is one (isLibraryFile).
	libraryFiles map[*shimast.SourceFile]bool
	// libraryScripts remembers for each path of a script whether its text is the
	// JavaScript of the library (changedScript).
	libraryScripts map[string]bool
	// projectFiles are the files that belong to the project itself.
	projectFiles   *projectFiles
	contracts      map[*shimast.Node]*Contract
	shapes         map[*shimast.Node]*shape
	declaredShapes map[*shimast.Node]*shape
	scalarShapes   map[string]*shape
	reported       map[string]bool
	// classShapes are the types of this in the classes of the project, and
	// writtenTypes those through which variables, parameters and fields are
	// written.
	classShapes  map[*shimast.Node]*shape
	writtenTypes *typeAnswers
	// madeShapes are the types of the expressions that no annotation shows.
	madeShapes map[*shimast.Node]*shape
	// detachedReceivers is the answer of detachedOwners.
	detachedReceivers *receiverTypes
	// everyValue is the type of a value whose declared type shows nothing (holder.retyped),
	// and plainValue the one of such a value that no condition can stand on.
	everyValue *shape
	plainValue *shape
	// assignedIn are the names that a function assigns, as far as they were asked for.
	assignedIn map[*shimast.Node]map[string]bool
	// typeTrusts are what is known of the values of names without an assertion.
	typeTrusts map[*shimast.Symbol]typeTrust
	// eitherShapes are the unions made for a value that is one of several, by
	// their first member.
	eitherShapes map[*shape][]*shape
	// readonlyTypes remembers readonlyThroughout.
	readonlyTypes map[*shimchecker.Type]bool
	// implicit are the forms that run code without a call (implicitForms).
	implicit map[shimast.Kind]func(node *shimast.Node) []implicitRun
	// underKeys is asksUnderKeys for the shapes asked about so far.
	underKeys map[*shape]bool
	// effects finds what a call of each function does with its arguments.
	effects *effectsInference
	forms   map[shimast.Kind]bool
	// nameUses remembers for each file what its names are used for (usesIn), and
	// objectNames the answers of givesObject.
	nameUses map[*shimast.SourceFile]*nameUses
	// believedEnds has for each file what ends the code before it only by a type (endsByType).
	believedEnds map[*shimast.SourceFile][]*shimast.Node
	// errorMakers remembers which expressions always give an Error (makesError).
	errorMakers map[*shimast.Node]bool
	// errorFunctions remembers which functions return only errors that are made there.
	errorFunctions map[*shimast.Node]bool
	// symbols are the answers of valueSymbol.
	symbols map[*shimast.Node]*shimast.Symbol
	// noVariables is the empty set that the sets of written variables come from
	// (writtenVariables).
	noVariables *sharedMap[*shimast.Symbol, bool]
	// changeOwners are the types through which methods change their receiver.
	changeOwners *changeOwners
	objectNames  map[objectName]bool
	// leavingBlocks are the answers of leavesEarly for the blocks behind a try.
	leavingBlocks map[*shimast.Node]bool
	// trusted remembers for each variable whether its declared type always holds in
	// other functions than its own (trustedVariable).
	trusted map[*shimast.Symbol]bool
	// variableUses are the places that name a variable that can be trusted, collected
	// when the first one is asked for.
	variableUses *variableUses
	// reportedPlaces remembers for a function what placesReported found.
	reportedPlaces map[*shimast.Node]map[*shimast.Node]bool
	// common is what was read of the CommonJS files of installed packages.
	common *commonFiles
	// mentions are the places of a file that write a name, by the variable it names.
	mentions map[writtenName]map[*shimast.Symbol][]*shimast.Node
	// namedVariables is what is known about the variables that keys come from.
	namedVariables map[askedVariable]namedVariable
	// unchanged remembers for each constant whether nothing in its module can
	// change its object (isUnchanged).
	unchanged map[*shimast.Symbol]bool
	// packages are the functions of installed packages that the project calls.
	packages         *packageCode
	workingDirectory string
	options          configuration.Options
	// library is every contract of the library, ordered by name, once read.
	library     []*Contract
	diagnostics []driver.Diagnostic
	proved      int
	// depth is how many annotations are being resolved inside of one another.
	depth int
	// assumedFrom is the position of the outermost shape whose agreement the
	// comparison that runs assumes.
	assumedFrom int
	// ownership applies the ownership rules and lets the prover rely on them.
	ownership bool
	// runtimeChecks makes the run return the files with the runtime checks inserted.
	runtimeChecks bool
	// asksInSetters is set when a type of the project has a set that asks for more than its
	// field shows (askingSetters).
	asksInSetters bool
}

// New creates an analyzer for program.
func New(
	program *driver.Program,
	workingDirectory string,
	options configuration.Options,
	solver *smt.Solver,
) *Analyzer {
	analyzer := &Analyzer{
		strangerAnswers:   newStrangerAnswers(),
		objectAnswers:     newObjectAnswers(),
		concealedAnswers:  newConcealedAnswers(),
		functionAnswers:   newFunctionAnswers(),
		occurrenceAnswers: newOccurrenceAnswers(),
		resolvedTypes:     newResolvedTypes(),
		program:           program,
		checker:           program.Checker,
		workingDirectory:  workingDirectory,
		options:           options,
		solver:            solver,
		libraryFiles:      map[*shimast.SourceFile]bool{},
		libraryScripts:    map[string]bool{},
		projectFiles:      findProjectFiles(program, options),
		contracts:         map[*shimast.Node]*Contract{},
		shapes:            map[*shimast.Node]*shape{},
		declaredShapes:    map[*shimast.Node]*shape{},
		scalarShapes:      map[string]*shape{},
		classShapes:       map[*shimast.Node]*shape{},
		writtenTypes:      newTypeAnswers(),
		madeShapes:        map[*shimast.Node]*shape{},
		typeTrusts:        map[*shimast.Symbol]typeTrust{},
		eitherShapes:      map[*shape][]*shape{},
		readonlyTypes:     map[*shimchecker.Type]bool{},
		underKeys:         map[*shape]bool{},
		reported:          map[string]bool{},
		forms:             nil, implicit: nil,
		effects:        newEffectsInference(),
		mentions:       map[writtenName]map[*shimast.Symbol][]*shimast.Node{},
		namedVariables: map[askedVariable]namedVariable{},
		nameUses:       map[*shimast.SourceFile]*nameUses{},
		believedEnds:   map[*shimast.SourceFile][]*shimast.Node{},
		symbols:        map[*shimast.Node]*shimast.Symbol{},
		noVariables:    newSharedMap[*shimast.Symbol, bool](),
		changeOwners:   newChangeOwners(),
		objectNames:    map[objectName]bool{},
		leavingBlocks:  map[*shimast.Node]bool{},
		trusted:        map[*shimast.Symbol]bool{},
		variableUses:   nil, common: nil, unchanged: map[*shimast.Symbol]bool{},
		errorMakers: map[*shimast.Node]bool{}, errorFunctions: map[*shimast.Node]bool{},
		reportedPlaces: map[*shimast.Node]map[*shimast.Node]bool{},
		endAnswers:     newEndAnswers(),
		ownership:      true, runtimeChecks: true, asksInSetters: false,
		library: nil, packages: newPackageCode(),
		diagnostics: nil,
		proved:      noneProved,
		depth:       settings.EmptyLength,
		assumedFrom: nothingAssumed, detachedReceivers: nil,
		everyValue: anythingShape(), plainValue: anythingShape(),
		assignedIn: map[*shimast.Node]map[string]bool{},
	}
	analyzer.common = newCommonFiles(analyzer)

	return analyzer
}

func newResolvedTypes() resolvedTypes {
	return resolvedTypes{
		shownTypes: map[*shimast.Node]bool{}, givenInstances: map[*shimast.Node]bool{},
		fulfilledClasses: map[*shimast.Node]bool{}, inferredUses: map[inferredUse]*shape{},
		conditions: map[*shape]bool{}, analysed: map[*shape]bool{}, onlyGets: map[*shape]bool{},
		contractDeclarations: map[*shimast.Node]bool{}, scope: nil, waiting: nil, unmerged: nil, searched: nil,
		agreements: map[comparedType]agreement{}, comparing: map[shapePair]bool{},
		incomplete: map[*shape]bool{}, confirming: map[*shape]int{},
		identities: map[*shape]int{}, typeNumbers: map[*shimchecker.Type]int{}, identifying: map[*shape]bool{},
		usedShapes: map[typeUse]*shape{}, intersections: map[string]*shape{},
		nestedUses: map[*shimast.Node]int{}, endless: map[*shimast.Node]bool{},
		assumed: nil,
	}
}

func newStrangerAnswers() strangerAnswers {
	return strangerAnswers{
		untypedSetters:    nil,
		writtenNames:      nil,
		getterReads:       map[string]*getterReads{},
		everyGetterReads:  nil,
		fieldVariables:    nil,
		strangeParameters: nil,
		strangeWrites:     map[strangeWrite]bool{},
		libraryStores:     map[foreignKey]bool{},
		refused:           map[refusedOwner]bool{},
	}
}

func newObjectAnswers() objectAnswers {
	return objectAnswers{
		madeObjects:    nil,
		objectsTyped:   nil,
		madeWritten:    map[string]bool{},
		waitingObjects: nil,
		waitingTypes:   nil,
		typeObjects:    map[*shape][]*shape{},
		objectPairs:    newObjectPairs(),
		preserved:      map[shapePair]bool{},
		importCircles:  importCircles{},
		openBreaks:     map[objectPair]bool{},
		entities:       &entityNumbers{last: map[entityKind]int{}},
	}
}

func newConcealedAnswers() concealedAnswers {
	return concealedAnswers{
		conditionBound:  map[*shimast.Symbol]bool{},
		concealed:       map[*shape]bool{},
		annotations:     map[*shape]*annotatedNames{},
		referred:        map[*shape]*shimast.Symbol{},
		unseen:          map[*shape]*unseenMembers{},
		completedShapes: map[*shape]*shape{},
	}
}

func newOccurrenceAnswers() occurrenceAnswers {
	return occurrenceAnswers{
		foreignTypes: map[*shimchecker.Type]bool{},
		occurring:    map[typePair]bool{},
		fitting:      map[typePair]bool{},
		enumTypes:    map[*shimchecker.Type]bool{},
		enumPairs:    map[typePair]bool{},
		enumerations: nil,
		conditioned:  nil,
	}
}

// WithoutOwnership turns the ownership rules off: no CP401, CP402 or CP403,
// and no proof relies on them. Tests use it to show what a proof owes to
// ownership.
func (analyzer *Analyzer) WithoutOwnership() *Analyzer {
	analyzer.ownership = false

	return analyzer
}

// WithoutRuntimeChecks makes the run return no rewritten files, for a command that
// writes nothing: the text of the runtime checks would only be thrown away.
func (analyzer *Analyzer) WithoutRuntimeChecks() *Analyzer {
	analyzer.runtimeChecks = false

	return analyzer
}

// Run analyses every project file.
func (analyzer *Analyzer) Run() *Result {
	result := &Result{
		Rewritten: map[string]string{}, Files: nil, Diagnostics: nil, Proved: noneProved, PackageFiles: nil,
		PackagesError: nil,
	}

	analyzer.checkSources()
	analyzer.checkCompilerOptions()
	analyzer.checkLibrary()
	analyzer.checkDeclaredContracts()
	analyzer.checkMergedPackages()
	analyzer.checkEncodings()
	analyzer.checkFieldNames()
	result.PackagesError = analyzer.provePackageCode()

	analyzer.recursion = newRecursionProof(analyzer)
	analyzer.structures = newStructures(analyzer)

	// The proof of the loops says which checks the emitted code needs, so it is written
	// when every loop has been judged.
	var changes []*fileEdits

	written := analyzer.namesLikeGenerated()

	for _, file := range analyzer.program.SourceFiles() {
		if !analyzer.isProjectFile(file) {
			continue
		}

		result.Files = append(result.Files, file)

		analyzer.checkJavaScript(file)
		analyzer.checkImports(file)
		analyzer.checkGlobalObject(file)

		edits := analyzer.editsOf(file, written)
		analyzer.checkForeignContracts(file)
		analyzer.checkModuleOwnership(file)
		analyzer.proveStatements(file, moduleTopLevel, file.AsNode(), file.Statements.Nodes)
		analyzer.visit(edits, file, file.AsNode())
		analyzer.warnAwaits(file)

		changes = append(changes, edits)
	}

	for _, file := range result.Files {
		analyzer.checkTraversals(file)
	}

	// Which functions check that a value has no cycle depends on the proofs of the
	// recursions too.
	analyzer.recursion.prove()
	analyzer.structures.settle()

	if analyzer.runtimeChecks {
		analyzer.writeRewritten(result, changes)
	}

	analyzer.restsOnResolution()

	result.Diagnostics = analyzer.diagnostics
	result.Proved = analyzer.proved
	result.PackageFiles = analyzer.packages.digests

	return result
}

// writeRewritten writes the runtime checks that the proofs ask for, and the text of each
// file that has one. It reports nothing: what a check needs is known before.
func (analyzer *Analyzer) writeRewritten(result *Result, changes []*fileEdits) {
	analyzer.structures.writeChecks(changes)

	for _, edits := range changes {
		analyzer.guardSizes(edits, edits.file.AsNode())

		if len(edits.edits) > settings.EmptyLength {
			result.Rewritten[string(edits.file.FileName())] = edits.render()
		}
	}
}

// visit analyses every function, class static block and field initializer
// in node and below it.
func (analyzer *Analyzer) visit(edits *fileEdits, file *shimast.SourceFile, node *shimast.Node) {
	analyzer.checkForm(file, node)
	analyzer.checkEnumNumber(file, node)
	analyzer.checkInferredPlaces(file, node)

	switch {
	case shimast.IsFunctionLike(node) && node.Body() != nil || isRuleFunction(node):
		analyzer.function(edits, file, node)
	case node.Kind == shimast.KindClassStaticBlockDeclaration:
		block := node.AsClassStaticBlockDeclaration().Body
		analyzer.proveStatements(file, "class static block", block, block.AsBlock().Statements.Nodes)
	case node.Kind == shimast.KindPropertyDeclaration && node.Initializer() != nil:
		analyzer.proveInitializer(file, node)
	case isClass(node):
		analyzer.checkFieldOwnership(file, node)
		analyzer.proveHeritage(file, node)
	default:
	}

	node.ForEachChild(func(child *shimast.Node) bool {
		analyzer.visit(edits, file, child)

		return false
	})
}

func skipTrivia(text string, position int) int { return shimscanner.SkipTrivia(text, position) }

func (analyzer *Analyzer) report(file *shimast.SourceFile, node *shimast.Node, code diagnostic.Code, message string) {
	start := skipTrivia(file.Text(), node.Pos())

	end := max(node.End(), start)

	message = escapeLoneSurrogates(message)

	key := fmt.Sprintf("%s:%d:%d:%s", file.FileName(), start, code, message)
	if analyzer.reported[key] {
		return
	}

	analyzer.reported[key] = true

	if !strings.HasPrefix(message, "[CP") {
		message = diagnostic.Message(code, message)
	}

	analyzer.diagnostics = append(
		analyzer.diagnostics,
		driver.NewLintDiagnostic(file, start, end, int32(code), code.Severity(), message),
	)
}

// escapeLoneSurrogates writes a lone surrogate, which the name of a field can
// hold, as its escape, because UTF-8, the encoding of a message, has no bytes
// for it.
func escapeLoneSurrogates(text string) string {
	var builder strings.Builder

	for rest := text; rest != ""; {
		character, size := shimstringutil.DecodeJSStringRune(rest)
		if shimstringutil.IsSurrogate(character) {
			fmt.Fprintf(&builder, `\u%04x`, character)
		} else {
			builder.WriteString(rest[:size])
		}

		rest = rest[size:]
	}

	return builder.String()
}

// reportUnproven reports a CP200 diagnostic.
func (analyzer *Analyzer) reportUnproven(
	file *shimast.SourceFile,
	node *shimast.Node,
	report *diagnostic.UnprovenReport,
) {
	analyzer.report(file, node, diagnostic.Unproven, report.Format())
}

// reportInvalidDefinition reports a CP300 diagnostic for a contract whose
// definition in the library is invalid.
func (analyzer *Analyzer) reportInvalidDefinition(file *shimast.SourceFile, node *shimast.Node, contract *Contract) {
	analyzer.report(
		file,
		node,
		diagnostic.InvalidContractDefinition,
		fmt.Sprintf(
			"Contract %s in %s has an invalid condition: %v",
			contract.Name,
			settings.LibraryPackage,
			contract.DefinitionError,
		),
	)
}

func (analyzer *Analyzer) location(file *shimast.SourceFile, node *shimast.Node) string {
	return analyzer.locationAt(file, skipTrivia(file.Text(), node.Pos()))
}

// locationAt is the file and line of a position, "src/main.ts:4".
func (analyzer *Analyzer) locationAt(file *shimast.SourceFile, position int) string {
	line, _ := shimscanner.GetECMALineAndByteOffsetOfPosition(file, position)

	return fmt.Sprintf("%s:%d", analyzer.relativeName(file), line+firstLineNumber)
}

// relativeName is the name of a file relative to the project directory, always:
// the site string ends up in bundles, which must not carry absolute paths of
// the build machine.
func (analyzer *Analyzer) relativeName(file *shimast.SourceFile) string {
	return analyzer.relativePath(string(file.FileName()))
}

// relativePath is relativeName for a file that is not in the program.
func (analyzer *Analyzer) relativePath(name string) string {
	relative, relativeError := filepath.Rel(analyzer.workingDirectory, name)
	if relativeError == nil {
		return filepath.ToSlash(relative)
	}

	return name
}

// isGlobalLibrary reports whether an identifier resolves to the TypeScript
// standard library (for example the global Math object).
func (analyzer *Analyzer) isGlobalLibrary(identifier *shimast.Node) bool {
	symbol := analyzer.checker.GetSymbolAtLocation(identifier)
	if symbol == nil {
		return false
	}

	for _, declaration := range symbol.Declarations() {
		if !isStandardLibraryFile(sourceFileOf(declaration)) {
			return false
		}
	}

	return len(symbol.Declarations()) > settings.EmptyLength
}

func (analyzer *Analyzer) function(edits *fileEdits, file *shimast.SourceFile, functionNode *shimast.Node) {
	validSignature := true
	if isRuleFunction(functionNode) {
		validSignature = analyzer.checkSignature(file, functionNode)
	}

	name := functionName(functionNode)
	for _, parameter := range functionNode.Parameters() {
		analyzer.checkParameterContract(file, name, parameter)
	}

	returns := analyzer.returnContracts(file, name, functionNode)

	if functionNode.Body() == nil {
		return
	}

	returns = checkedReturns(functionNode, returns)

	analyzer.checkOwnership(file, functionNode)

	if validSignature {
		analyzer.proveFunction(file, functionNode, returns)
		analyzer.proveOverloads(file, functionNode)
	}

	if analyzer.runtimeChecks {
		analyzer.instrument(edits, functionNode, returns)
	}
}

// checkedReturns is what the returns of a function are proven and checked
// against: the declared return type of a generator, or of an async function
// that does not declare Promise<Type>, is not the type of the returned
// expressions, so they ask for nothing.
func checkedReturns(functionNode *shimast.Node, returns returnTypeContracts) returnTypeContracts {
	generator := functionNode.BodyData() != nil && functionNode.BodyData().AsteriskToken != nil
	async := functionNode.ModifierFlags()&shimast.ModifierFlagsAsync != noFlags

	if generator || async && !returns.resolves {
		return returnTypeContracts{shape: anythingShape(), resolves: false}
	}

	return returns
}

// returnTypeContracts is what the declared return type of a function asks
// for: its shape, checked at runtime and proven. For Promise<Type>, resolves
// is set and the shape is that of Type: the value the promise resolves to is
// checked and proven.
type returnTypeContracts struct {
	shape    *shape
	resolves bool
}

// unsupportedReason explains a CP200 for a type the plugin cannot check.
const unsupportedReason = " cannot be checked: contracts inside Promise (other than the declared return " +
	"type of a function), other generic types of the standard library, " +
	"index signatures, call signatures and types the plugin cannot resolve are not modelled"

// checkParameterContract reports a parameter whose contract is invalid, or
// whose type has a contract where the plugin cannot check it.
func (analyzer *Analyzer) checkParameterContract(file *shimast.SourceFile, name string, parameter *shimast.Node) {
	parameterDeclaration := parameter.AsParameterDeclaration()
	if parameterDeclaration.Type == nil {
		return
	}

	contract := analyzer.contractOf(parameterDeclaration.Type)
	if contract != nil && contract.DefinitionError != nil {
		analyzer.reportInvalidDefinition(file, parameterDeclaration.Type, contract)
	}

	if part := analyzer.unsupportedParameterPart(file, parameter); part != nil {
		analyzer.reportUnproven(file, parameterDeclaration.Type, &diagnostic.UnprovenReport{
			Location:   analyzer.location(file, parameter),
			Function:   name,
			Obligation: "parameter " + nodeText(file, parameter.Name()),
			Condition:  "contract nested in " + nodeText(file, parameterDeclaration.Type),
			Reason:     "unsupported construct: " + part.name + unsupportedReason,
			Suggestion: "use object types, arrays, unions with undefined, Map or Set of the contract types",
			Candidate:  "",
			Hypotheses: nil,
		})
	}
}

// unsupportedParameterPart is the part of the type of a parameter that has a
// contract the plugin cannot check, or nil.
func (analyzer *Analyzer) unsupportedParameterPart(file *shimast.SourceFile, parameter *shimast.Node) *shape {
	part := unsupportedPart(analyzer.shapeOf(parameter.Type()))
	if part != nil || !isPattern(parameter.Name()) {
		return part
	}

	if _, known := analyzer.patternNames(parameter.Name(), analyzer.receivedShape(parameter)); known {
		return nil
	}

	return newShape(shapeUnsupported, nodeText(file, parameter.Name()))
}

// returnContracts returns what the declared return type of a function asks
// for, and reports a return contract that is invalid, or a contract where
// the plugin cannot check it.
func (analyzer *Analyzer) returnContracts(
	file *shimast.SourceFile,
	name string,
	functionNode *shimast.Node,
) returnTypeContracts {
	node := functionNode.Type()
	if node == nil {
		return returnTypeContracts{shape: anythingShape(), resolves: false}
	}

	if analyzer.promiseOf(functionNode) != nil {
		return returnTypeContracts{shape: anythingShape(), resolves: false}
	}

	resolved := analyzer.promisedType(node)
	if resolved != nil {
		node = resolved
	}

	returnShape := analyzer.shapeOf(node)
	if returnShape.kind == shapeScalar && returnShape.contract.DefinitionError != nil {
		analyzer.reportInvalidDefinition(file, node, returnShape.contract)

		returnShape = anythingShape()
	}

	if part := unsupportedPart(returnShape); part != nil && functionNode.Body() != nil {
		analyzer.reportUnproven(file, node, &diagnostic.UnprovenReport{
			Location:   analyzer.location(file, node),
			Function:   name,
			Obligation: "return value",
			Condition:  "contract nested in " + nodeText(file, node),
			Reason:     "unsupported construct: " + part.name + unsupportedReason,
			Suggestion: "return object types, arrays, unions with undefined, Map or Set of the contract types",
			Candidate:  "",
			Hypotheses: nil,
		})
	}

	return returnTypeContracts{shape: returnShape, resolves: resolved != nil}
}

// unsupportedPart returns a part of a shape the plugin cannot check, or nil.
func unsupportedPart(declared *shape) *shape {
	return findPart(declared, func(part *shape) bool { return part.kind == shapeUnsupported }, map[*shape]bool{})
}

// findPart returns the shape or a shape inside it that accepts holds for, or nil.
func findPart(declared *shape, accepts func(part *shape) bool, seen map[*shape]bool) *shape {
	if seen[declared] {
		return nil
	}

	seen[declared] = true
	if accepts(declared) {
		return declared
	}

	parts := slices.Clone(declared.members)
	for _, declaredField := range declared.fields {
		parts = append(parts, declaredField.shape)
	}

	for _, part := range parts {
		if found := findPart(part, accepts, seen); found != nil {
			return found
		}
	}

	return nil
}
