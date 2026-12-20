// Package analyze runs the rules over a loaded Program: explicit signatures
// (rule 1), contracts only from the library (rule 2), z3 proofs (rule 4) and
// the runtime entry/exit checks (rule 5), honouring the exclude list (rule 6).
package analyze

import (
	"fmt"
	"path/filepath"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"
	shimscanner "github.com/microsoft/typescript-go/shim/scanner"
	"github.com/samchon/ttsc/packages/ttsc/driver"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/configuration"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/diagnostic"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// The lengths, positions and signs the analysis compares with and indexes by.
const (
	emptyLength    = 0
	firstElement   = 0
	singleArgument = 1
	// A for...of declares one variable, and values.map is tracked for a
	// callback of at most one parameter.
	singleDeclaration = 1
	singleParameter   = 1
	// unknownLength is the length of an array whose elements are not known.
	unknownLength = -1
	// incrementStep is what ++ adds and -- subtracts.
	incrementStep = 1
	noVariables   = 0
	// noPosition orders a binding without a declaration before every other.
	noPosition = -1
	// positiveSign selects +Infinity in math.Inf.
	positiveSign = 1
	// noFlags is a flag set with none of the flags tested.
	noFlags = 0
	// firstLineNumber is the number of the first line in messages; the
	// scanner counts lines from zero.
	firstLineNumber = 1
	noneProved      = 0
)

// The JavaScript arithmetic operators, as the smt package spells them.
const (
	addition       = "+"
	subtraction    = "-"
	multiplication = "*"
	division       = "/"
)

// The parentheses and line breaks of the generated code and of messages.
const (
	openParenthesis  = "("
	closeParenthesis = ")"
	newline          = "\n"
)

// Result is the outcome of analysing a Program.
type Result struct {
	Rewritten   map[string]string
	Diagnostics []driver.Diagnostic
	Proved      int
}

// Analyzer holds per-run state.
type Analyzer struct {
	program          *driver.Program
	checker          *shimchecker.Checker
	solver           *smt.Solver
	packageResolver  *packages
	contracts        map[*shimast.Node]*Contract
	shapes           map[*shimast.Node]*shape
	declaredShapes   map[*shimast.Node]*shape
	scalarShapes     map[string]*shape
	reported         map[string]bool
	workingDirectory string
	diagnostics      []driver.Diagnostic
	options          configuration.Options
	proved           int
}

// New creates an analyzer for program.
func New(
	program *driver.Program,
	workingDirectory string,
	options configuration.Options,
	solver *smt.Solver,
) *Analyzer {
	return &Analyzer{
		program:          program,
		checker:          program.Checker,
		workingDirectory: workingDirectory,
		options:          options,
		solver:           solver,
		packageResolver:  newPackages(),
		contracts:        map[*shimast.Node]*Contract{},
		shapes:           map[*shimast.Node]*shape{},
		declaredShapes:   map[*shimast.Node]*shape{},
		scalarShapes:     map[string]*shape{},
		reported:         map[string]bool{},
		diagnostics:      nil,
		proved:           noneProved,
	}
}

// Run analyses every project file.
func (analyzer *Analyzer) Run() *Result {
	result := &Result{Rewritten: map[string]string{}, Diagnostics: nil, Proved: noneProved}

	for _, file := range analyzer.program.SourceFiles() {
		if !analyzer.isProjectFile(file) {
			continue
		}

		edits := newFileEdits(file)
		analyzer.checkForeignContracts(file)
		analyzer.proveStatements(file, "module top level", file.AsNode(), file.Statements.Nodes)
		analyzer.visit(edits, file, file.AsNode())

		if len(edits.edits) > emptyLength {
			result.Rewritten[string(file.FileName())] = edits.render()
		}
	}

	result.Diagnostics = analyzer.diagnostics
	result.Proved = analyzer.proved

	return result
}

// visit analyses every function, class static block and field initializer
// in node and below it.
func (analyzer *Analyzer) visit(edits *fileEdits, file *shimast.SourceFile, node *shimast.Node) {
	switch {
	case shimast.IsFunctionLike(node) && node.Body() != nil || isRuleFunction(node):
		analyzer.function(edits, file, node)
	case node.Kind == shimast.KindClassStaticBlockDeclaration:
		analyzer.proveStatements(file, "class static block", node, node.Body().AsBlock().Statements.Nodes)
	case node.Kind == shimast.KindPropertyDeclaration && node.Initializer() != nil:
		analyzer.proveInitializer(file, node)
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
		driver.NewLintDiagnostic(file, start, end, int32(code), driver.SeverityError, message),
	)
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
			LibraryPackage,
			contract.DefinitionError,
		),
	)
}

func (analyzer *Analyzer) location(file *shimast.SourceFile, node *shimast.Node) string {
	line, _ := shimscanner.GetECMALineAndByteOffsetOfPosition(file, skipTrivia(file.Text(), node.Pos()))
	// Always relative to the project directory: the site string ends up in
	// bundles, which must not carry absolute paths of the build machine.
	name := string(file.FileName())

	relative, relativeError := filepath.Rel(analyzer.workingDirectory, name)
	if relativeError == nil {
		name = filepath.ToSlash(relative)
	}

	return fmt.Sprintf("%s:%d", name, line+firstLineNumber)
}

// isProjectFile reports whether file is application source: not a
// declaration file, not under node_modules and not the contract library.
func (analyzer *Analyzer) isProjectFile(file *shimast.SourceFile) bool {
	if file == nil || file.IsDeclarationFile {
		return false
	}

	name := filepath.ToSlash(string(file.FileName()))
	if strings.Contains(name, "/node_modules/") || strings.HasPrefix(name, "bundled:") {
		return false
	}

	return !analyzer.isLibraryFile(file)
}

// isGlobalLibrary reports whether an identifier resolves to the TypeScript
// standard library (for example the global Math object).
func (analyzer *Analyzer) isGlobalLibrary(identifier *shimast.Node) bool {
	symbol := analyzer.checker.GetSymbolAtLocation(identifier)
	if symbol == nil {
		return false
	}

	for _, declaration := range symbol.Declarations() {
		file := sourceFileOf(declaration)
		if file == nil || !file.IsDeclarationFile {
			return false
		}

		base := filepath.Base(string(file.FileName()))
		if !strings.HasPrefix(base, "lib.") {
			return false
		}
	}

	return len(symbol.Declarations()) > emptyLength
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

	if functionNode.ModifierFlags()&shimast.ModifierFlagsAsync != noFlags ||
		(functionNode.BodyData() != nil && functionNode.BodyData().AsteriskToken != nil) {
		// The declared return type of an async function or a generator is not
		// the type of the returned expressions.
		returns = returnTypeContracts{shape: anythingShape(), contract: nil}
	}

	if validSignature {
		analyzer.proveFunction(file, functionNode, returns.contract)
	}

	analyzer.instrument(edits, functionNode, returns.shape)
}

// returnTypeContracts is what the declared return type of a function asks
// for: its shape, checked at runtime, and its library contract, proven.
type returnTypeContracts struct {
	shape    *shape
	contract *Contract
}

// checkParameterContract reports a parameter whose contract is invalid,
// nested in another type or on a rest parameter.
func (analyzer *Analyzer) checkParameterContract(file *shimast.SourceFile, name string, parameter *shimast.Node) {
	parameterDeclaration := parameter.AsParameterDeclaration()
	if parameterDeclaration.Type == nil {
		return
	}

	contract := analyzer.contractOf(parameterDeclaration.Type)
	if contract != nil && contract.DefinitionError != nil {
		analyzer.reportInvalidDefinition(file, parameterDeclaration.Type, contract)
	}

	if contract == nil && analyzer.containsContract(parameterDeclaration.Type) {
		analyzer.reportUnproven(file, parameterDeclaration.Type, &diagnostic.UnprovenReport{
			Location:   analyzer.location(file, parameter),
			Function:   name,
			Obligation: "parameter " + nodeText(file, parameter.Name()),
			Condition:  "contract nested in " + nodeText(file, parameterDeclaration.Type),
			Reason: "unsupported construct: contracts inside arrays, unions, objects or generics " +
				"are checked in phase 2",
			Suggestion: "use the contract type directly as the parameter type",
			Candidate:  "",
			Hypotheses: nil,
		})
	}

	if contract != nil && parameterDeclaration.DotDotDotToken != nil {
		analyzer.reportUnproven(file, parameter, &diagnostic.UnprovenReport{
			Location:   analyzer.location(file, parameter),
			Function:   name,
			Obligation: "parameter " + nodeText(file, parameter.Name()),
			Condition:  contract.Label(),
			Reason:     "unsupported construct: rest parameters are arrays (phase 2)",
			Suggestion: "",
			Candidate:  "",
			Hypotheses: nil,
		})
	}
}

// returnContracts returns what the declared return type of a function asks
// for, and reports a return contract that is invalid or nested in another
// type.
func (analyzer *Analyzer) returnContracts(
	file *shimast.SourceFile,
	name string,
	functionNode *shimast.Node,
) returnTypeContracts {
	node := functionNode.Type()
	if node == nil {
		return returnTypeContracts{shape: anythingShape(), contract: nil}
	}

	returnShape := analyzer.shapeOf(node)
	if returnShape.kind == shapeScalar && returnShape.contract.DefinitionError != nil {
		returnShape = anythingShape()
	}

	returnContract := analyzer.contractOf(node)
	if returnContract != nil && returnContract.DefinitionError != nil {
		analyzer.reportInvalidDefinition(file, node, returnContract)

		returnContract = nil
	}

	if returnContract == nil && analyzer.containsContract(node) && functionNode.Body() != nil {
		analyzer.reportUnproven(file, node, &diagnostic.UnprovenReport{
			Location:   analyzer.location(file, node),
			Function:   name,
			Obligation: "return value",
			Condition:  "contract nested in " + nodeText(file, node),
			Reason: "unsupported construct: contracts inside Promise, arrays, unions, objects or generics " +
				"are checked in later phases",
			Suggestion: "return the contract type directly",
			Candidate:  "",
			Hypotheses: nil,
		})
	}

	return returnTypeContracts{shape: returnShape, contract: returnContract}
}

// containsContract reports whether a type annotation mentions a library
// contract anywhere other than at its top level.
func (analyzer *Analyzer) containsContract(node *shimast.Node) bool {
	found := false

	var visit func(node *shimast.Node)

	visit = func(node *shimast.Node) {
		if found {
			return
		}

		if node.Kind == shimast.KindTypeReference && analyzer.contractOf(node) != nil {
			found = true

			return
		}

		node.ForEachChild(func(node *shimast.Node) bool {
			visit(node)

			return false
		})
	}
	visit(node)

	return found
}
