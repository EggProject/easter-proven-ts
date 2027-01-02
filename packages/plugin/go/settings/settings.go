// Package settings holds the settings of the plugin and of its Go tests, and
// the constants that more than one of their packages needs. A project that uses
// the plugin can change none of them. The settings of the scripts stand in
// scripts/settings.mjs. tests/settings.test.mjs finds a repeated name or text;
// a repeated number under a new name is found only by the review.
package settings

// The names and the version of the packages.
const (
	// ProjectName is the name of the repository: the npm scope, the temporary
	// files and the messages of the emitted checks start with it.
	ProjectName = "easter-proven-ts"
	// NpmScope is the npm scope of every package of the repository.
	NpmScope = "@" + ProjectName
	// PluginPackage is the package of the plugin. plugin.cjs, which cannot
	// read this file, reports the same name to ttsc.
	PluginPackage = NpmScope + "/plugin"
	// LibraryPackage is the package of the library: only a contract declared
	// in it is accepted.
	LibraryPackage = NpmScope + "/types"
	// PluginVersion is the version that "plugin version" prints. It is a
	// placeholder, the same as in every package.json in packages/: no file
	// states the version of a release after 0.2.3, its tag and its GitHub
	// release do.
	PluginVersion = "0.0.0-development"
)

// The SHA-256 digests of the files of the library. The plugin knows the library
// by its content, because a project can write a file with any name and any
// package.json beside it. A change of packages/types changes them too;
// TestLibraryDigests in package analyze prints the new ones.
const (
	LibraryIndexDigest    = "a101b9220cf046b5e1cf4ca2bbd03b4eaa3435e400923b79fcc626181d2e3286"
	LibraryInternalDigest = "0cd8e7fdb1c1412bc27647410d046fcdd824abc1397d216bdc8a4cd47c537e21"
)

// IndexCondition is the condition of an index that the standard library passes to a callback: the
// length of an array is at most 2^53 - 1 (https://tc39.es/ecma262/#sec-tolength).
const IndexCondition = "Number.isInteger(value) && value >= 0 && value <= 9007199254740991"

// The limits of the proofs. They are deterministic: none of them depends on
// the time or on the load of the machine.
const (
	// DirectProofLimit, InvariantLimit, SpacerLimit and UnrolledLimit are z3's deterministic
	// resource limits (rlimit) for the questions of one kind each. They are constants of the
	// plugin source: no option of a project changes them. No source recommends a value for a
	// kind, so the measured steps of tests/fixtures with z3 5.5.0 give it: the most that a
	// decided question takes, a proof in several variants too (internal/brittleness), stays
	// below LargestShareOfLimit (docs/performance.md).
	//
	// DirectProofLimit is for a question about one place of the program, and for the search
	// for a counterexample there. The most is 46,200,000.
	DirectProofLimit = 70_000_000
	// InvariantLimit is for a question whether a candidate stays true in a loop (Houdini).
	// The most is 22,000,000. None of these questions of the fixtures stays undecided, so a
	// lower limit would save nothing there and could lose the proof of a larger loop.
	InvariantLimit = 70_000_000
	// StrongerInvariantLimit is for the same question in the search for more candidates. The
	// most is 7,500,000. None of these questions of the fixtures stays undecided, so a lower
	// limit would save nothing there.
	StrongerInvariantLimit = 35_000_000
	// WithoutSumsLimit is for a question in which constants stand for the sums. It is asked
	// before the question with the sums, and only a proof of it counts. The most is 3,500,000,
	// and a proof whose variants differ much needs the rest (LargestVariation).
	WithoutSumsLimit = 10_000_000
	// MaximumUndecidedCandidates is how many of these questions of one function can stay
	// undecided before the search gives up. Each costs the whole limit, and loops in each other
	// ask them again in every round. The fixtures need three.
	MaximumUndecidedCandidates = 4
	// SpacerLimit is for the search of Spacer for an invariant. The most is 49,900,000. A
	// search that stays undecided, as some of the fixtures do, uses all of the limit, so it is
	// as low as LargestShareOfLimit allows.
	SpacerLimit = 65_000_000
	// UnrolledLimit is for the search for a counterexample in the first iterations of a loop.
	// The most is 11,300,000, and 20,400,000 in more variants of the same questions.
	UnrolledLimit = 30_000_000
	// ResourceLimit is the most steps that any question gets: the largest of these limits.
	ResourceLimit = max(DirectProofLimit, InvariantLimit, SpacerLimit, UnrolledLimit)
	// UnstatedConditionLimit is the same limit for a query about a condition that the types
	// of a package do not state. Without an answer the caller knows only the type, so it is
	// smaller. Of 50 made-up functions, 18 gave conditions with it and 13 with 3,000,000
	// (docs/performance.md).
	UnstatedConditionLimit = 10_000_000
	// TypeRecursionLimit is how often a generic type can stand inside of itself
	// with other type arguments each time, before the plugin gives up. A type
	// with two such parts doubles the work with each step: 8 steps take
	// less than 0.1 s of processor time and 12 take 2 s (docs/performance.md).
	TypeRecursionLimit = 8
	// TypeUseLimit is how often a generic type can stand inside of one use of it with other
	// type arguments, before the plugin gives up. TypeRecursionLimit alone lets a type with
	// two such parts stand there 510 times, and one with four of them 87,380 times, which
	// takes 57 s (docs/performance.md).
	TypeUseLimit = 1_000
	// TypeMemberLimit is how many texts a template literal type, or how many
	// members the unions inside of an intersection together, can stand for. More of
	// them are not listed. A check with 1000 members of a union takes 4.2 s (docs/performance.md).
	TypeMemberLimit = 1000
	// MemoryLimit is the most memory of z3 per query, in megabytes. z3 counts
	// the resources of ResourceLimit only in some places, so a query can take
	// gigabytes long before it reaches that limit. z3 counts the memory it
	// allocates itself, so this limit does not depend on the machine either. Of
	// the queries of tests/fixtures z3 5.5.0 decides, the largest needs 278
	// (docs/performance.md).
	MemoryLimit = 512
	// FirstUnrolledIterations is how many iterations of each loop are written out first, to
	// look for a run that breaks an obligation. The fixtures with loops and folds need two.
	FirstUnrolledIterations = 3
	// UnrolledGrowth is how many times more iterations are written out next, when those
	// before decide nothing. The steps of z3 end it (UnrolledLimit), or the program does,
	// when it has no more iterations.
	UnrolledGrowth = 4
	// MaximumUnrolledIterations ends it for a program about which every question is easy.
	MaximumUnrolledIterations = 48
	// MaximumLoopNumbers is how many of the numbers in the code of a loop are compared with
	// what the loop changes, to find an invariant.
	MaximumLoopNumbers = 8
	// MaximumComparedTexts is how many texts of a question are compared with each other, every
	// two and every three of them, so that z3 needs no theory of texts.
	MaximumComparedTexts = 8
	// MaximumRunIterations is how many iterations one run of a function has in all its
	// loops together: loops in loops multiply.
	MaximumRunIterations = 256
	// MaximumJoinedPaths is how many paths are compared where they meet, to leave out the
	// conditions that one of them always fulfils. With more paths every condition stays.
	MaximumJoinedPaths = 64
	// MaximumComparedElements is how many elements read of one array are compared with one
	// another, because two reads of one place give the same element. A disproof does not rely on
	// an element read after that. Every two of them make a fact.
	MaximumComparedElements = 16
	// MaximumToldApart is how many parts of an array literal are told apart for an index that is
	// not known.
	MaximumToldApart = 64
	// MaximumFollowedChanges is how many writes and conditions one read of a field goes
	// back through. Behind them, the field has only its type.
	MaximumFollowedChanges = 1000
	// CommonQuestions is how often the goals without a constant are proven in one
	// question: once for all, and once more without those that are false. Every
	// goal it does not prove gets a question of its own.
	CommonQuestions = 2
	// MaximumSearchedTypes ends a search in a type that makes a new type at every
	// step. An ended search counts as the strict answer: no fact is kept. A type of
	// a real project has to stay below it: two calls of react give 544 types with
	// 29,005 parts, one of effect 513 types.
	MaximumSearchedTypes = 10_000
	// MaximumSearchedParts ends the same search. It counts the type arguments, the
	// types of a union and the length of a text, because a tuple that is longer at
	// every step took 4 GB before it was in the 10,000th type, and takes 132 MB
	// with this limit.
	MaximumSearchedParts = 300_000
	// MaximumTypeDepth ends the same search at a type whose type arguments go
	// further into one another, as in Box<Box<Box<string>>>. TypeScript stops at the
	// same number of instantiations in one another (TS2589).
	MaximumTypeDepth = 100
	// CharactersOfAPart is how many characters of a text count as one part: they
	// take about as much memory as one entry in a list of types.
	CharactersOfAPart = 10
	// LongestPackageText is how many characters a text can have that a file of a package
	// puts together from others, before it counts as unknown. No name is as long.
	LongestPackageText = 100_000
	// SharedMapBits is how many bits of the number of a key choose the branch at one
	// level of a map whose copies share their parts, and SharedMapBranches the
	// number of branches. A change copies one part of this size at every level.
	SharedMapBits     = 4
	SharedMapBranches = 1 << SharedMapBits
	// MaximumPathSteps is how deep inside a new object the ownership rules
	// follow where a value is. A value deeper inside can be anywhere in it.
	MaximumPathSteps = 8
	// MaximumWrittenPlaces is how many objects inside an argument the ownership rules tell
	// apart when a function writes them. A function that writes more can write every one.
	MaximumWrittenPlaces = 16
	// MaximumSumFacts is how many sums of one query get the fact that integers have an integral
	// one. With more of them only those of the goal count, up to the same number. Each fact
	// repeats its sum, so the facts of a long sum grow with the square of its length. Measured
	// with z3 5.5.0: six different integers, which make five sums, take 34,175,422 steps with
	// the facts and 128,291,806 without. Seven take more than DirectProofLimit with and without
	// them, and eleven additions of one integer 73,506,115 with and 39,845,426 without. No
	// query of tests/fixtures has more than three.
	MaximumSumFacts = 5
	// MaximumSumParts is how many parts a sum can have that is read as one of integers, and
	// MaximumSumReadings in how many ways one can be read: each choice inside of it doubles them.
	MaximumSumParts    = 16
	MaximumSumReadings = 4
	// MaximumMonotoneDepth is how deep in two compared sums the order of their parts is stated.
	// Each level can double the facts.
	MaximumMonotoneDepth = 3
	// MaximumRelatedComparisons is with how many others each comparison of the same parts is
	// related. They are sorted by their limits, so those with the nearest limits count.
	MaximumRelatedComparisons = 8
	// LongestScriptWithoutNames is the length of the formulas of one query from which
	// on they share the names of their parts. The longest query of tests/fixtures has
	// 269,184 characters, so all of them keep the steps they have without names. A
	// function with 40 early returns has 1.31 MB and needs fewer steps without names.
	// One with 60 has 2.94 MB, which names make 0.18 MB, and needs fewer steps with them.
	LongestScriptWithoutNames = 2_000_000
	// LongestQuery is the most characters that the parts of a query have, each once. A longer one
	// stays undecided and is not written. z3 decides a list of statements about operators with
	// more than 6,000,000, and runs out of its memory on functions with many branches and array
	// writes from 3,300,000 on. One of those had 424,000,000 and took several gigabytes here.
	LongestQuery = 12_000_000
	// LongestPartWithoutName is the length up to which a part of such a query is written wherever
	// it stands: its name and the word :named are about as long.
	LongestPartWithoutName = 64
	// LongestPadding is the length from which on the result of padStart is
	// described by its length instead of its text: the filler is written out in the
	// query as often as the length says.
	LongestPadding = 128
	// LongestSplit is the number of parts of a split text whose content is known:
	// each one adds a text to the query.
	LongestSplit = 4
	// DeepestPackageImport is how many files of an installed package can follow one
	// another through imports: TypeScript reads no JavaScript of a package behind it. A
	// function behind it counts as one that nobody read.
	DeepestPackageImport = 100
)

// PackageCodeConfiguration is the name of the configuration of the program with the
// JavaScript of installed packages. The file is only in memory.
const PackageCodeConfiguration = ProjectName + "-packages.tsconfig.json"

// CompilationSnapshot is the environment variable with the document in which ttsc keeps
// what one build read of the files, for its later steps.
const CompilationSnapshot = "TTSC_COMPILATION_SNAPSHOT"

// The options of z3.
const (
	// StringEncodingOption makes a character of z3 exactly 16 bits wide, a UTF-16
	// code unit of JavaScript. The default, unicode, has characters up to U+2FFFF,
	// so that a counterexample could hold one that JavaScript counts as two
	// (https://microsoft.github.io/z3guide/docs/theories/Characters and
	// string_encoding in src/util/zstring.h of z3 5.5.0). It is a parameter of the
	// whole process and is read for each literal, so it stands before all of them.
	// z3 ignores a wrong value without an error:
	// TestCharactersOfTheSolverAreCodeUnits holds the effect.
	StringEncodingOption = "(set-option :encoding bmp)\n"
	// RandomSeedOptions pins the seeds of the SMT core (smt.random_seed) and of
	// the SAT solver the floating-point theory is bit-blasted into
	// (sat.random_seed). Both default to 0 (z3 parameter reference,
	// https://microsoft.github.io/z3guide/programming/Parameters, and z3 -pm:smt,
	// z3 -pm:sat of the pinned binary); the script states them so that the answer
	// never depends on a default.
	RandomSeedOptions = "(set-option :smt.random_seed 0)\n(set-option :sat.random_seed 0)\n"
	// HornOptions selects Spacer, the CHC engine of z3 (the engine parameter of
	// the fp module, z3 -pm:fp of the pinned binary), and pins its seed
	// (fp.spacer.random_seed, default 0) next to the seeds of the SMT core and
	// the SAT solver it uses.
	HornOptions = "(set-option :fp.engine spacer)\n(set-option :fp.spacer.random_seed 0)\n"
	// StringTactic decides a query whose formulas mention a string constant: the
	// floating-point terms are bit-blasted first (fpa2bv), then the SMT core solves
	// the bit-vector and string constraints. z3 5.5.0 made theory_nseq its only
	// string solver (its RELEASE_NOTES.md, "Version 5.5.0"), and its default tactic,
	// which leaves floating point to theory_fpa beside theory_nseq, answered
	// unknown ("incomplete (theory nseq)") on goals z3 4.13.4 decided
	// (TestStringAndFloatingPointQueryIsDecided). A query without a string keeps
	// the default tactic.
	StringTactic = "(then simplify fpa2bv smt)"
)

// The private copy of the solver: only the user who runs the plugin can open
// the directory and the files, and only the executable can be run.
const (
	PrivateDirectoryMode  = 0o700
	PrivateFileMode       = 0o600
	PrivateExecutableMode = 0o700
	// PrivateDirectoryPrefix starts the name of the private directory in the
	// temporary directory of the system.
	PrivateDirectoryPrefix = ProjectName + "-solver-"
)

// The names in the emitted JavaScript.
const (
	// GeneratedNamePrefix starts the name of every generated function, so that
	// it meets no name of the checked code.
	GeneratedNamePrefix = "__easterProvenTs_"
	// GeneratedNameHashBytes is how many bytes of the hash of the path in the
	// project and of the text of a file follow the prefix, so that two files
	// that a bundler joins get different names. Four bytes have 4,294,967,296
	// values: two of 1,000 files share one with a probability of about 1 in
	// 8,600.
	GeneratedNameHashBytes = 4
	// ViolationPrefix starts the message of a violated contract, so that the
	// reader sees where it comes from.
	ViolationPrefix = "[" + ProjectName + "] "
)

// The codes of the errors in a declaration file that make no proof false: right
// code can write openly all that a declaration with such an error does. Tools
// write declarations with these errors in every project, right ones too, and
// hide them. An error that a right project does not have is not here, such as a
// name that nothing declares: its cause can be repaired.
const (
	// UnknownNamespace and MisspelledNamespace: nothing declares the namespace of
	// a type. The type is any, or is left out of an "extends". Next.js writes
	// JSX.Element, and the types of React 19 have no global JSX.
	UnknownNamespace    = 2503
	MisspelledNamespace = 2833
	// ExportInAugmentation is an export that names something in "declare global"
	// or in an addition to a module. It adds a name, as a declaration there does;
	// a name that exists outside of this block keeps its type. unimport writes it.
	// Only an "export type" is harmless: "export =" takes the place of the whole
	// module.
	ExportInAugmentation = 2666
	// StatementInDeclarations is a statement where only declarations can stand.
	// It declares no type and nothing runs it. unimport writes import('vue').
	StatementInDeclarations = 1036
	// UnprovenKey is a key that TypeScript cannot know a type to have, because one
	// of the two is a type parameter. Where the type has the key, the result is
	// the type of its value, as with "infer", and unknown where not. Vue Router
	// writes it.
	UnprovenKey = 2536
)

// The settings of the Go tests.
const (
	// TestResourceLimit is the limit of the queries of the smt tests: the limit
	// the plugin had when they were written. z3 5.5.0 decides each of them
	// within 3,718,220 steps, so a wrong encoding that it cannot decide fails
	// sooner than with ResourceLimit.
	TestResourceLimit = 10_000_000
	// HornTestResourceLimit is the limit of a system of clauses whose relation
	// holds no floating-point number, in the tests: the limit the plugin had
	// when they were written. Spacer of z3 5.5.0 needs at most 9,343 steps.
	HornTestResourceLimit = 50_000_000
	// FloatingHornTestResourceLimit is the limit of a system of clauses whose
	// relation holds a floating-point number, in the test that expects no
	// answer. z3 5.5.0 uses all of it, and with 70,000,000 it gives no answer
	// either and takes at least ten times as long.
	FloatingHornTestResourceLimit = 5_000_000
	// ExhaustedResourceLimit is a limit that no query keeps, for the tests of
	// an undecided query.
	ExhaustedResourceLimit = 1
	// BrittlenessVariants is how often the check of the brittleness asks z3 a proof again, each
	// time with other seeds, another order and other names.
	BrittlenessVariants = 5
	// LargestShareOfLimit is the part of its limit that a proof may take.
	LargestShareOfLimit = 0.8
	// LargestVariation is how much the steps of a proof may vary, as the standard deviation
	// divided by the mean, when DeviationsBelowLimit deviations above the mean are more than
	// LargestShareOfLimit. The number is the recommendation of Dafny. A variation alone is no
	// defect here: of the 107 proofs of the fixtures with more than 500,000 steps, 35 vary
	// by more, far below their limit.
	LargestVariation = 0.2
	// DeviationsBelowLimit is how many standard deviations have to fit between the mean and
	// LargestShareOfLimit.
	DeviationsBelowLimit = 3
	// BytesInKilobyte and BytesInMegabyte convert the peak memory that the system gives.
	BytesInKilobyte = 1 << 10
	BytesInMegabyte = 1 << 20
	// DeterminismRuns is how often the determinism test analyses a module again.
	// Go randomizes the order of a map on every range statement. Measured with
	// 200,000 maps of each size, five more runs all kept the order of the first
	// one for 45 percent of the maps with two entries, for 1.6 percent of those
	// with five and for about 0.003 percent of those with eight. Each run costs a
	// whole analysis.
	DeterminismRuns = 5
	// TestDirectoryMode is the permission of the directories the tests make. npm
	// gives a directory 0755, but the linter gosec (G301) allows at most 0750,
	// which is enough for the user who runs the tests.
	TestDirectoryMode = 0o750
	// TestFileMode and TestExecutableMode are the permissions that npm gives the
	// files of a package under the usual umask of 022
	// (https://docs.npmjs.com/cli/using-npm/config#umask).
	TestFileMode       = 0o644
	TestExecutableMode = 0o755
	// LargestTestGrowth is how many times more memory a program with two more steps
	// can need. A walk that doubles at every step needs four times as much.
	LargestTestGrowth = 1.5
	// LargestTestGrowthPerDoubling is how many times more memory a program needs
	// that is twice as large. Four times is the square.
	LargestTestGrowthPerDoubling = 3
	// LargestTestFormulaGrowth is how many times longer the largest query of a
	// program can be when the program has twice as many conditions.
	LargestTestFormulaGrowth = 3
	// LongestTestText ends a round with random terms whose text without names grew
	// too long to be compared.
	LongestTestText = 50_000
	// FewTestRows and ManyTestRows are the numbers of rows of a table for which
	// the number of queries must be the same.
	FewTestRows  = 4
	ManyTestRows = 40
	// MostMemoryOfOneEndlessType is how many bytes the analysis of a program with
	// a type that has no end can allocate, and MostMemoryOfEndlessTypeCalls is
	// that of 100 calls with such a type.
	MostMemoryOfOneEndlessType   = 40_000_000
	MostMemoryOfEndlessTypeCalls = 150_000_000
	// MostMemoryOfAGrowingType is the same for a type whose text grows at every
	// step, MostMemoryOfOneComparison for two types without an end that are
	// compared, and MostMemoryOfSmallTypes for a few lines with other types.
	MostMemoryOfAGrowingType  = 1_000_000_000
	MostMemoryOfOneComparison = 600_000_000
	MostMemoryOfSmallTypes    = 400_000_000
	// FewDoublingSteps and ManyDoublingSteps are the numbers of steps after which
	// a walk that doubles at every step needs more memory than the rest of the
	// analysis. FurtherDoublingSteps make such a walk four times as long.
	FewDoublingSteps     = 14
	ManyDoublingSteps    = 18
	FurtherDoublingSteps = 2
	// EndlessDoublingSteps is for a walk that takes time and no memory: when each
	// step doubles it, the test does not end before the time limit of the tests.
	EndlessDoublingSteps = 40
	// DistanceOfBounds makes the second bound of a step larger than the first one.
	DistanceOfBounds = 100
	// GrowthStepsOfCostlyPrograms and the three after it are the numbers of steps
	// after which work that grows with the square needs more memory than the rest
	// of the analysis. The cheaper one step is, the more of them it takes.
	GrowthStepsOfCostlyPrograms   = 100
	GrowthStepsOfUsualPrograms    = 400
	GrowthStepsOfCheapPrograms    = 1000
	GrowthStepsOfCheapestPrograms = 3000
	// TypesInARow is how many types stand in a row in the tests of the search in a
	// type: far less than MaximumSearchedTypes.
	TypesInARow = 200
	// PathsOfAScript is how many paths the smaller query of a test has. With twice as
	// many the script is longer than LongestScriptWithoutNames.
	PathsOfAScript = 340
	// LevelsOfQuantifiers is how many quantifiers stand inside one another in the
	// smaller program of a test, and MoreLevelsOfQuantifiers in the larger one.
	LevelsOfQuantifiers     = 3
	MoreLevelsOfQuantifiers = 4
	// ConditionsInARow, ConditionsInALoop and LoopsInARow are the sizes of the smaller programs
	// whose formulas are measured. ConditionsWithAnUnknownValue and
	// ConditionsWithNamedParts make a term so long that parts of it get a name.
	ConditionsInARow             = 20
	ConditionsInALoop            = 6
	LoopsInARow                  = 8
	ConditionsWithAnUnknownValue = 14
	ConditionsWithNamedParts     = 12
	// PartsOfALargeType is more than the 100 types after which the search for the
	// parts of a type once ended.
	PartsOfALargeType = 150
	// CallsWithAnEndlessType, InterfacesOfSmallTypes and AliasesInsideOfOneAnother
	// are the sizes of the programs whose types are searched.
	CallsWithAnEndlessType    = 100
	InterfacesOfSmallTypes    = 22
	AliasesInsideOfOneAnother = 60
	// FunctionTypesInsideOfOneAnother give more than 4,000 ways into the last one.
	FunctionTypesInsideOfOneAnother = 12
	// ReadsOfOneObject is how often a function of a test reads one object, and
	// LengthOfAChain how many constants a chain of hypotheses connects.
	ReadsOfOneObject = 50
	LengthOfAChain   = 40
	// GraphsOfVariables are the random graphs in which variables have each other as values,
	// VariablesOfGraph the most variables of one, and ValuesOfVariable a number above the
	// most values of one variable.
	GraphsOfVariables = 20000
	VariablesOfGraph  = 9
	ValuesOfVariable  = 4
	// SeedOfGraphs makes every run of the test ask the same graphs.
	SeedOfGraphs = 47
	// KeysOfASharedMap are more than 256: from there on three levels of a map with
	// sixteen branches are used. ChangesOfASharedMap is how often a test changes it.
	KeysOfASharedMap    = 600
	ChangesOfASharedMap = 4_000
	// RoundsOfRandomTerms with OperationsOfARound each make terms of which at least
	// LeastTermsWithNames are so long that a part gets a name.
	RoundsOfRandomTerms = 100
	OperationsOfARound  = 60
	LeastTermsWithNames = 500
)

// Shared constants: no settings, but constants that more than one package of the
// plugin or of its tests needs. A constant that only one package needs stands in
// that package, and one that belongs to a package, such as an error code of
// package diagnostic, stands there also when other packages read it.
const (
	// EmptyLength is the length of an empty text or list.
	EmptyLength = 0
	// StartOfText and FirstElement are the first positions in a text and in a list.
	StartOfText  = 0
	FirstElement = 0
	// FirstArgument and SecondArgument are positions in a list of arguments.
	FirstArgument  = 0
	SecondArgument = 1
	// EveryMatch asks package regexp for every match, not a limited number of them.
	EveryMatch = -1
	// PositiveSign and NegativeSign select an infinity in math.IsInf and
	// math.Inf, or the sign of math.Copysign; EitherSign accepts both
	// infinities in math.IsInf.
	PositiveSign = 1
	NegativeSign = -1
	EitherSign   = 0
	// NumberOfTrue is the number that JavaScript makes of true.
	NumberOfTrue = 1
	// Zero is the number 0.
	Zero = 0
	// NoNumber stands where a number is asked for and there is none.
	NoNumber = 0
	// LowestBit is a word in which only the bit with the number 0 is set.
	LowestBit = 1
	// DoubleBits is the size of a JavaScript number in bits.
	DoubleBits = 64
	// Halves is the number of parts of something that is cut in the middle.
	Halves = 2
	// BinaryBase, DecimalBase and HexadecimalBase are the bases numbers are
	// read and printed in.
	BinaryBase      = 2
	DecimalBase     = 10
	HexadecimalBase = 16
	// OpenParenthesis, CloseParenthesis and Space are the same in JavaScript, in
	// SMT-LIB2 and in the messages.
	OpenParenthesis  = "("
	CloseParenthesis = ")"
	Space            = " "
	// QuotationMark starts and ends a text in JavaScript and in SMT-LIB2.
	QuotationMark = "\""
	// Subtraction, LessThan, LessOrEqual, GreaterThan and GreaterOrEqual are the
	// JavaScript operators, as the smt package spells them too.
	Subtraction    = "-"
	LessThan       = "<"
	LessOrEqual    = "<="
	GreaterThan    = ">"
	GreaterOrEqual = ">="
	// TrueText and FalseText are the JavaScript texts of true and false,
	// NumberName and StringName the TypeScript names of the base types of the
	// conditions.
	TrueText   = "true"
	FalseText  = "false"
	NumberName = "number"
	StringName = "string"
	// NodeModules is the directory npm installs packages in, and PackageFile the
	// file that describes a package.
	NodeModules = "node_modules"
	PackageFile = "package.json"
	// ConfigurationFile is the configuration of a TypeScript project.
	ConfigurationFile = "tsconfig.json"
)

// LongestRepeatedText is the length in bytes up to which a part of a formula
// is written wherever it is used. A longer part gets a name and is written
// once.
const LongestRepeatedText = 4096

// The names in a formula. No prefix starts with another one, so two kinds of
// names never meet.
const (
	// ConstantNamePrefix starts the name of a constant.
	ConstantNamePrefix = "variable"
	// InvariantRelation is the name of the relation of the Horn clauses that
	// Spacer gets for a loop.
	InvariantRelation = "Invariant"
	// PredicateNamePrefix starts the name of the unknown invariant of a loop.
	PredicateNamePrefix = "predicate"
	// NextNameSuffix ends the name of a constant in the next iteration of a loop.
	NextNameSuffix = "_next"
	// SharedNamePrefix starts the name of a part that is written once.
	SharedNamePrefix = "shared"
	// SharedNameHashBytes is the length of the hash in the name of such a part.
	SharedNameHashBytes = 16
	// PriorNamePrefix starts the name of a part that stands before a part with a
	// name.
	PriorNamePrefix = "prior"
	// ProductNamePrefix starts the name of the constant that stands for a product.
	ProductNamePrefix = "product"
	// SumNamePrefix starts the name of the constant that stands for a sum or a difference.
	SumNamePrefix = "sum"
	// WholeNamePrefix starts the name of the constant that says whether a number is an integer.
	WholeNamePrefix = "whole"
	// ComparisonNamePrefix starts the name of the constant that stands for a comparison of texts.
	ComparisonNamePrefix = "comparison"
)

// ExtensionsOfData are those of files that no program runs, so that one of them beside
// a module is never taken for it. An extension that is missing here only leads to an
// error with the name of the file.
func ExtensionsOfData() []string {
	return []string{
		".json", ".map", ".css", ".scss", ".sass", ".less", ".svg", ".png", ".jpg", ".jpeg", ".gif", ".webp",
		".avif", ".ico", ".woff", ".woff2", ".html", ".md", ".txt", ".yaml", ".yml", ".gz", ".br", ".license",
	}
}

// SchemesOfOutsideModules are the schemes that name a module of a runtime or of a
// registry (https://nodejs.org/api/esm.html#urls, https://docs.deno.com/runtime/fundamentals/modules/).
func SchemesOfOutsideModules() []string { return []string{"node", "npm", "jsr", "bun", "cloudflare"} }

// SchemesOfCode are the schemes of an address that names a file or holds the code itself
// (https://nodejs.org/api/esm.html#urls).
func SchemesOfCode() []string { return []string{"file", "data", "blob"} }

// FieldsWithoutPlaces are the fields of a package.json whose names are packages, commands or
// entries and whose values put no file in the place of an import: versions, programs, and the
// two fields that are followed on their own
// (https://docs.npmjs.com/cli/v11/configuring-npm/package-json, https://pnpm.io/package_json,
// https://bun.com/docs/pm/catalogs).
func FieldsWithoutPlaces() []string {
	return []string{
		"imports", "exports", "scripts", "engines", "dependencies", "devDependencies", "peerDependencies",
		"optionalDependencies", "peerDependenciesMeta", "dependenciesMeta", "overrides", "resolutions",
		"typesVersions", "bin", "directories", "config", "publishConfig", "man", "devEngines", "pnpm", "workspaces",
		"catalog", "catalogs", "patchedDependencies", "allowScripts",
	}
}

// ConfigurationFiles are the names under which a bundler looks for the options of TypeScript
// (https://rolldown.rs/reference/InputOptions.tsconfig).
func ConfigurationFiles() []string { return []string{ConfigurationFile, "jsconfig.json"} }
