package analyze

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/ts-contracts/plugin/predicate"
)

// LibraryPackage is the only package allowed to declare contracts.
const LibraryPackage = "@ts-contracts/types"

// Contract is the condition a declared type puts on a value: a library
// contract (a primitive base plus a predicate) or a bare primitive type
// (number, string or boolean), whose only condition is its typeof.
type Contract struct {
	DefinitionError error
	Predicate       *predicate.Predicate
	Name            string
	Primitive       string
}

// primitiveConditions are the conditions of the bare primitive types.
var primitiveConditions = map[shimast.Kind]*Contract{
	shimast.KindNumberKeyword:  {Name: "number", Primitive: "number"},
	shimast.KindStringKeyword:  {Name: "string", Primitive: "string"},
	shimast.KindBooleanKeyword: {Name: "boolean", Primitive: "boolean"},
}

// conditionOf resolves a type annotation to its condition: a library
// contract, or a bare number, string or boolean (also through user type
// aliases such as type Amount = number). It returns nil for every other type.
func (analyzer *Analyzer) conditionOf(typeNode *shimast.Node) *Contract {
	if contract := analyzer.contractOf(typeNode); contract != nil {
		return contract
	}

	seen := map[*shimast.Node]bool{}

	for typeNode != nil {
		if contract, found := primitiveConditions[typeNode.Kind]; found {
			return contract
		}

		switch typeNode.Kind {
		case shimast.KindParenthesizedType:
			typeNode = typeNode.AsParenthesizedTypeNode().Type
		case shimast.KindTypeReference:
			declaration := typeAliasDeclaration(
				resolveTypeSymbol(analyzer.checker, typeNode.AsTypeReferenceNode().TypeName),
			)
			if declaration == nil || seen[declaration] || analyzer.isLibraryFile(sourceFileOf(declaration)) {
				return nil
			}

			seen[declaration] = true
			typeNode = declaration.Type()
		default:
			return nil
		}
	}

	return nil
}

// Label renders "Name (condition)" from the parsed AST.
func (contract *Contract) Label() string {
	if contract.Predicate == nil {
		return contract.Name
	}

	return contract.Name + " (" + contract.Predicate.Format() + ")"
}

// packages resolves the npm package that owns a file.
type packages struct {
	byDirectory map[string]string
}

func newPackages() *packages { return &packages{byDirectory: map[string]string{}} }

// nameOf returns the name in the nearest package.json above fileName, or "".
func (resolver *packages) nameOf(fileName string) string {
	if strings.HasPrefix(fileName, "bundled:") {
		return ""
	}

	directory := filepath.Dir(fileName)

	var visited []string

	name := ""

	for {
		if text, found := resolver.byDirectory[directory]; found {
			name = text

			break
		}

		visited = append(visited, directory)
		if data, nameOfError := os.ReadFile(filepath.Join(directory, "package.json")); nameOfError == nil {
			var packageName struct {
				Name string `json:"name"`
			}
			if json.Unmarshal(data, &packageName) == nil && packageName.Name != "" {
				name = packageName.Name

				break
			}
		}

		parent := filepath.Dir(directory)
		if parent == directory {
			break
		}

		directory = parent
	}

	for _, declaration := range visited {
		resolver.byDirectory[declaration] = name
	}

	return name
}

// dependencyPackage returns the package of a file under node_modules, or ""
// for a project file. The path segment after the last node_modules decides,
// so symlinked workspace packages are recognised by their package.json.
func (resolver *packages) dependencyPackage(fileName string) string {
	slash := filepath.ToSlash(fileName)
	if index := strings.LastIndex(slash, "/node_modules/"); index >= 0 {
		rest := strings.Split(slash[index+len("/node_modules/"):], "/")
		if strings.HasPrefix(rest[0], "@") && len(rest) > 1 {
			return rest[0] + "/" + rest[1]
		}

		return rest[0]
	}

	return resolver.nameOf(fileName)
}

func (analyzer *Analyzer) isLibraryFile(file *shimast.SourceFile) bool {
	return file != nil && analyzer.packageResolver.nameOf(string(file.FileName())) == LibraryPackage
}

func sourceFileOf(node *shimast.Node) *shimast.SourceFile {
	for node != nil && node.Kind != shimast.KindSourceFile {
		node = node.Parent
	}

	if node == nil {
		return nil
	}

	return node.AsSourceFile()
}

// resolveTypeSymbol returns the declaration a type reference names, through
// import aliases.
func resolveTypeSymbol(checker *shimchecker.Checker, typeName *shimast.Node) *shimast.Symbol {
	symbol := checker.GetSymbolAtLocation(typeName)
	if symbol == nil {
		return nil
	}

	if symbol.Flags()&shimast.SymbolFlagsAlias != 0 {
		symbol = checker.SkipAlias(symbol)
	}

	return symbol
}

func typeAliasDeclaration(symbol *shimast.Symbol) *shimast.Node {
	if symbol == nil {
		return nil
	}

	for _, declaration := range symbol.Declarations() {
		if declaration.Kind == shimast.KindTypeAliasDeclaration {
			return declaration
		}
	}

	return nil
}

// isContractHelper reports whether a type reference names the library's
// internal Contract helper.
func (analyzer *Analyzer) isContractHelper(reference *shimast.Node) bool {
	if reference == nil || reference.Kind != shimast.KindTypeReference {
		return false
	}

	declaration := typeAliasDeclaration(resolveTypeSymbol(analyzer.checker, reference.AsTypeReferenceNode().TypeName))

	return declaration != nil && declaration.Name() != nil && declaration.Name().Text() == "Contract" &&
		analyzer.isLibraryFile(sourceFileOf(declaration))
}

// contractOf resolves a type annotation to a library contract, following
// user type aliases (type Price = NonNegative). It returns nil when the
// annotation is not a contract.
func (analyzer *Analyzer) contractOf(typeNode *shimast.Node) *Contract {
	seen := map[*shimast.Node]bool{}

	for typeNode != nil {
		switch typeNode.Kind {
		case shimast.KindParenthesizedType:
			typeNode = typeNode.AsParenthesizedTypeNode().Type

			continue
		case shimast.KindTypeReference:
		default:
			return nil
		}

		declaration := typeAliasDeclaration(
			resolveTypeSymbol(analyzer.checker, typeNode.AsTypeReferenceNode().TypeName),
		)
		if declaration == nil || seen[declaration] {
			return nil
		}

		seen[declaration] = true

		body := declaration.Type()
		if analyzer.isLibraryFile(sourceFileOf(declaration)) && analyzer.isContractHelper(body) {
			return analyzer.libraryContract(declaration, body)
		}

		if analyzer.isContractHelper(body) {
			// A contract declared outside the library: reported as CP020 by
			// the rules pass; it is not a contract for the prover.
			return nil
		}

		typeNode = body
	}

	return nil
}

func (analyzer *Analyzer) libraryContract(declaration, helperReference *shimast.Node) *Contract {
	if contract, found := analyzer.contracts[declaration]; found {
		return contract
	}

	contract := &Contract{Name: declaration.Name().Text(), Primitive: "number"}

	arguments := helperReference.AsTypeReferenceNode().TypeArguments
	if arguments == nil || len(arguments.Nodes) != 2 {
		contract.DefinitionError = formatError("Contract<Base, Condition> needs exactly two type arguments")
	} else {
		base := predicate.BaseNumber

		switch arguments.Nodes[0].Kind {
		case shimast.KindNumberKeyword:
		case shimast.KindStringKeyword:
			base = predicate.BaseString
			contract.Primitive = "string"
		default:
			contract.DefinitionError = formatError("the base type of a contract must be number or string")
		}

		literal := arguments.Nodes[1]
		if contract.DefinitionError == nil {
			if literal.Kind != shimast.KindLiteralType ||
				literal.AsLiteralTypeNode().Literal.Kind != shimast.KindStringLiteral {
				contract.DefinitionError = formatError("the condition of a contract must be a string literal type")
			} else {
				contract.Predicate, contract.DefinitionError = predicate.Parse(
					literal.AsLiteralTypeNode().Literal.Text(),
					base,
				)
			}
		}
	}

	analyzer.contracts[declaration] = contract

	return contract
}
