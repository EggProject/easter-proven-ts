package analyze

import (
	"fmt"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/diagnostic"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// ContractDefinitionError reports a contract in the library whose
// definition is not a valid Contract<Base, Condition>.
type ContractDefinitionError struct {
	Message string
}

func (definitionError *ContractDefinitionError) Error() string { return definitionError.Message }

// functionName names a function-like node for messages.
func functionName(functionNode *shimast.Node) string {
	parent := functionNode.Parent

	if functionNode.Kind == shimast.KindConstructor {
		return memberName(parent, constructorMember)
	}

	if name := functionNode.Name(); name != nil && name.Kind == shimast.KindIdentifier {
		return memberName(parent, name.Text())
	}

	if name := assignedName(parent); name != "" {
		return name
	}

	return "(anonymous function)"
}

// memberName names a member of a class after its class ("Cart.total"), and a
// function outside a class by its own name.
func memberName(parent *shimast.Node, name string) string {
	if isClass(parent) && parent.Name() != nil {
		return parent.Name().Text() + "." + name
	}

	return name
}

func isClass(node *shimast.Node) bool {
	return node != nil && (node.Kind == shimast.KindClassDeclaration || node.Kind == shimast.KindClassExpression)
}

// assignedName is the identifier a function expression is stored in, or "".
func assignedName(parent *shimast.Node) string {
	if parent == nil {
		return ""
	}

	switch parent.Kind {
	case shimast.KindVariableDeclaration, shimast.KindPropertyDeclaration, shimast.KindPropertyAssignment:
		if name := parent.Name(); name != nil && name.Kind == shimast.KindIdentifier {
			return name.Text()
		}
	default:
	}

	return ""
}

// isRuleFunction reports whether rule 1 applies: every function, method,
// accessor and constructor, including function and arrow expressions passed
// inline as callbacks. Type-only signatures (in interfaces and function
// types) are types, not functions.
func isRuleFunction(node *shimast.Node) bool {
	switch node.Kind {
	case shimast.KindFunctionDeclaration, shimast.KindMethodDeclaration, shimast.KindConstructor,
		shimast.KindGetAccessor, shimast.KindSetAccessor, shimast.KindArrowFunction, shimast.KindFunctionExpression:
		return true
	default:
		return false
	}
}

// checkSignature applies rule 1 and reports whether the signature is
// valid. A function with an invalid signature is not proven: its errors
// already fail the build and a proof attempt would only add noise.
func (analyzer *Analyzer) checkSignature(file *shimast.SourceFile, functionNode *shimast.Node) bool {
	before := len(analyzer.diagnostics)

	name := functionName(functionNode)
	analyzer.checkParameterTypes(file, functionNode, name)

	// A constructor and a set accessor have no return type.
	if functionNode.Kind != shimast.KindConstructor && functionNode.Kind != shimast.KindSetAccessor &&
		!analyzer.checkReturnType(file, functionNode, name) {
		return false
	}

	return len(analyzer.diagnostics) == before
}

// checkParameterTypes reports every parameter without a type annotation.
func (analyzer *Analyzer) checkParameterTypes(file *shimast.SourceFile, functionNode *shimast.Node, name string) {
	for _, parameter := range functionNode.Parameters() {
		if parameter.AsParameterDeclaration().Type != nil || isThisParameter(parameter) {
			continue
		}

		analyzer.report(
			file,
			parameter,
			diagnostic.MissingParameterType,
			fmt.Sprintf(
				"Parameter %s of %s needs an explicit type annotation.",
				nodeText(file, parameter.Name()),
				name,
			),
		)
	}
}

// checkReturnType reports a function without a return type annotation and
// reports whether it has one.
func (analyzer *Analyzer) checkReturnType(file *shimast.SourceFile, functionNode *shimast.Node, name string) bool {
	if functionNode.Type() != nil {
		return true
	}

	reported := functionNode.Name()
	if reported == nil {
		reported = functionNode
	}

	analyzer.report(file, reported, diagnostic.MissingReturnType, name+" needs an explicit return type annotation.")

	return false
}

// isThisParameter reports whether a parameter declares the type of this.
func isThisParameter(parameter *shimast.Node) bool {
	name := parameter.Name()

	return name != nil && name.Kind == shimast.KindIdentifier && name.Text() == "this"
}

// libraryContractNames are the condition types an application can choose from,
// in the order the library declares them. A program that uses only the internal
// helper does not load their declarations, so the names cannot be read from it.
const libraryContractNames = "PositiveInteger, PositiveOrZeroInteger, NegativeInteger, NegativeOrZeroInteger, " +
	"PositiveNumber, PositiveOrZeroNumber, NegativeNumber, NegativeOrZeroNumber, NonEmptyString, Percent"

// checkDeclaredContracts reports the conditions in the declaration files of the
// project, such as a changed copy of the library: no proof would know them.
func (analyzer *Analyzer) checkDeclaredContracts() {
	for _, file := range analyzer.program.TSProgram.SourceFiles() {
		if analyzer.projectFiles.declarations[file] && !analyzer.isLibraryFile(file) {
			analyzer.checkForeignContracts(file)
		}
	}
}

// checkForeignContracts reports every use of the library's Contract helper, or
// of a copy of it, outside the library package (rule 2).
func (analyzer *Analyzer) checkForeignContracts(file *shimast.SourceFile) {
	var visit func(node *shimast.Node)

	visit = func(node *shimast.Node) {
		if node.Kind == shimast.KindTypeReference &&
			(analyzer.isContractHelper(node) || analyzer.isCopiedHelper(node)) {
			analyzer.report(
				file,
				node,
				diagnostic.ForeignContract,
				fmt.Sprintf(
					"Contract types can only be declared in %s. Use one of its contracts (%s) or add a new contract "+
						"to the library.",
					settings.LibraryPackage, libraryContractNames,
				),
			)
		}

		node.ForEachChild(func(node *shimast.Node) bool {
			visit(node)

			return false
		})
	}
	visit(file.AsNode())
}

// checkOwnedPlacement reports every Owned written anywhere other than the
// type annotation of a parameter: the marker belongs only in the signature
// of the function that takes ownership.
func (analyzer *Analyzer) checkOwnedPlacement(file *shimast.SourceFile) {
	var visit func(node *shimast.Node)

	visit = func(node *shimast.Node) {
		if node.Kind == shimast.KindTypeReference && analyzer.isOwnedMarker(node) &&
			(node.Parent == nil || node.Parent.Kind != shimast.KindParameter || node.Parent.Type() != node) {
			analyzer.report(file, node, diagnostic.MisplacedOwned,
				nodeText(file, node)+" is written outside the type annotation of a parameter: Owned marks only a "+
					"parameter, in the signature of the function that takes ownership. Remove it here, and write "+
					"it on the parameter that takes the value.")
		}

		node.ForEachChild(func(child *shimast.Node) bool {
			visit(child)

			return false
		})
	}
	visit(file.AsNode())
}

func nodeText(file *shimast.SourceFile, node *shimast.Node) string {
	if node == nil {
		return "?"
	}

	text := file.Text()

	start := skipTrivia(text, node.Pos())
	if start > node.End() {
		return "?"
	}

	return text[start:node.End()]
}
