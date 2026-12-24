package analyze

import (
	"cmp"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/predicate"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// Contract is the condition a declared type puts on a value: a library
// contract (a primitive base plus a predicate) or a bare primitive type
// (number, string or boolean), whose only condition is its typeof.
type Contract struct {
	DefinitionError error
	Predicate       *predicate.Predicate
	Name            string
	Primitive       string
}

// primitiveBoolean is the JavaScript typeof name of the boolean base type.
const primitiveBoolean = "boolean"

// primitiveCondition returns the condition of a bare primitive type keyword,
// whose only condition is its typeof.
func primitiveCondition(kind shimast.Kind) (*Contract, bool) {
	primitives := map[shimast.Kind]string{
		shimast.KindNumberKeyword:  settings.NumberName,
		shimast.KindStringKeyword:  settings.StringName,
		shimast.KindBooleanKeyword: primitiveBoolean,
	}

	primitive, found := primitives[kind]
	if !found {
		return nil, false
	}

	return &Contract{Name: primitive, Primitive: primitive, Predicate: nil, DefinitionError: nil}, true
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
	if strings.HasPrefix(fileName, bundledPrefix) {
		return ""
	}

	return resolver.nameIn(filepath.Dir(fileName))
}

// nameIn returns the package name of a directory, remembered for every
// directory it looks at: the name its package.json declares, or else the
// name of its parent directory, or "" above the root.
func (resolver *packages) nameIn(directory string) string {
	if name, found := resolver.byDirectory[directory]; found {
		return name
	}

	name := declaredPackageName(directory)
	if parent := filepath.Dir(directory); name == "" && parent != directory {
		name = resolver.nameIn(parent)
	}

	resolver.byDirectory[directory] = name

	return name
}

// declaredPackageName returns the name in the package.json of directory, or
// "" when there is none.
func declaredPackageName(directory string) string {
	data, readError := fs.ReadFile(os.DirFS(directory), settings.PackageFile)
	if readError != nil {
		return ""
	}

	var manifest struct {
		Name string `json:"name"`
	}

	decodeError := json.Unmarshal(data, &manifest)
	if decodeError != nil {
		return ""
	}

	return manifest.Name
}

// dependencyPackage returns the package of a file under node_modules, or the
// name in the nearest package.json of any other file, so that symlinked
// workspace packages are recognised.
func (resolver *packages) dependencyPackage(fileName string) string {
	if name, installed := installedPackage(fileName); installed {
		return name
	}

	return resolver.nameOf(fileName)
}

// installedPackage returns the package of a file under node_modules: the path
// after the last node_modules names it. It reports false for any other file.
func installedPackage(fileName string) (string, bool) {
	const separator = "/"

	const modulesDirectory = separator + settings.NodeModules + separator

	slash := filepath.ToSlash(fileName)

	index := strings.LastIndex(slash, modulesDirectory)
	if index == notFound {
		return "", false
	}

	first, rest, nested := strings.Cut(slash[index+len(modulesDirectory):], separator)
	if !strings.HasPrefix(first, "@") || !nested {
		return first, true
	}

	name, _, _ := strings.Cut(rest, separator)

	return first + separator + name, true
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

	if symbol.Flags()&shimast.SymbolFlagsAlias != noFlags {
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

// The helper of the library that ties a condition to a type:
// type Contract<Base, Condition> = Base.
const (
	contractHelperName       = "Contract"
	contractHelperParameters = 2
)

// isContractHelper reports whether a type reference names the library's
// internal Contract helper.
func (analyzer *Analyzer) isContractHelper(reference *shimast.Node) bool {
	if reference == nil || reference.Kind != shimast.KindTypeReference {
		return false
	}

	declaration := typeAliasDeclaration(resolveTypeSymbol(analyzer.checker, reference.AsTypeReferenceNode().TypeName))

	return declaration != nil && declaration.Name() != nil && declaration.Name().Text() == contractHelperName &&
		analyzer.isLibraryFile(sourceFileOf(declaration))
}

// isCopiedHelper reports whether a type reference names a copy of the Contract
// helper: a type alias with its name that stands for its first type parameter
// and does nothing with the text in the second. A changed copy of the library
// can bring one, and the plugin knows no condition written with it.
func (analyzer *Analyzer) isCopiedHelper(reference *shimast.Node) bool {
	declaration := typeAliasDeclaration(resolveTypeSymbol(analyzer.checker, reference.AsTypeReferenceNode().TypeName))
	if declaration == nil || declaration.Name().Text() != contractHelperName ||
		len(declaration.TypeParameters()) != contractHelperParameters ||
		declaration.Type().Kind != shimast.KindTypeReference {
		return false
	}

	base := declaration.TypeParameters()[settings.FirstElement]
	named := analyzer.checker.GetSymbolAtLocation(declaration.Type().AsTypeReferenceNode().TypeName)

	return named != nil && named == base.Symbol()
}

// contractOf resolves a type annotation to a library contract, following
// user type aliases (type Price = PositiveOrZeroNumber). It returns nil when the
// annotation is not a contract.
func (analyzer *Analyzer) contractOf(typeNode *shimast.Node) *Contract {
	return analyzer.contractThrough(typeNode, map[*shimast.Node]bool{})
}

// contractThrough is contractOf for a type annotation reached through the
// type aliases in seen.
func (analyzer *Analyzer) contractThrough(typeNode *shimast.Node, seen map[*shimast.Node]bool) *Contract {
	if typeNode == nil {
		return nil
	}

	switch typeNode.Kind {
	case shimast.KindParenthesizedType:
		return analyzer.contractThrough(typeNode.AsParenthesizedTypeNode().Type, seen)
	case shimast.KindTypeReference:
		if inner := analyzer.ownedInner(typeNode); inner != nil {
			return analyzer.contractThrough(inner, seen)
		}

		return analyzer.referencedContract(typeNode, seen)
	default:
		return nil
	}
}

// ownedName is the name of the library's ownership marker, Owned<Value>.
const ownedName = "Owned"

// ownedInner returns the type an Owned<Value> annotation wraps, or nil when
// the annotation is not the library's ownership marker. Owned is a plain
// identity alias, which the checker drops, so the marker is read from the
// annotation itself.
func (analyzer *Analyzer) ownedInner(typeNode *shimast.Node) *shimast.Node {
	if typeNode == nil || typeNode.Kind != shimast.KindTypeReference {
		return nil
	}

	reference := typeNode.AsTypeReferenceNode()
	if reference.TypeArguments == nil || len(reference.TypeArguments.Nodes) != singleArgument {
		return nil
	}

	declaration := typeAliasDeclaration(resolveTypeSymbol(analyzer.checker, reference.TypeName))
	if declaration == nil || declaration.Name() == nil || declaration.Name().Text() != ownedName ||
		!analyzer.isLibraryFile(sourceFileOf(declaration)) {
		return nil
	}

	return reference.TypeArguments.Nodes[settings.FirstElement]
}

// withoutOwned is the type Owned wraps, or the type itself.
func (analyzer *Analyzer) withoutOwned(typeNode *shimast.Node) *shimast.Node {
	if inner := analyzer.ownedInner(typeNode); inner != nil {
		return inner
	}

	return typeNode
}

// isOwnedMarker reports whether a parameter's type annotation is Owned<Value>:
// the function takes ownership of its argument.
func (analyzer *Analyzer) isOwnedMarker(typeNode *shimast.Node) bool {
	return analyzer.ownedInner(typeNode) != nil
}

// referencedContract is the library contract a type reference names,
// directly or through user type aliases, or nil.
func (analyzer *Analyzer) referencedContract(reference *shimast.Node, seen map[*shimast.Node]bool) *Contract {
	declaration := typeAliasDeclaration(resolveTypeSymbol(analyzer.checker, reference.AsTypeReferenceNode().TypeName))
	if declaration == nil || seen[declaration] {
		return nil
	}

	seen[declaration] = true

	body := declaration.Type()
	if !analyzer.isContractHelper(body) {
		return analyzer.contractThrough(body, seen)
	}

	if analyzer.isLibraryFile(sourceFileOf(declaration)) {
		return analyzer.libraryContract(declaration, body)
	}

	// A contract declared outside the library: reported as CP020 by the rules
	// pass; it is not a contract for the prover.
	return nil
}

func (analyzer *Analyzer) libraryContract(declaration, helperReference *shimast.Node) *Contract {
	if contract, found := analyzer.contracts[declaration]; found {
		return contract
	}

	contract := &Contract{
		Name:            declaration.Name().Text(),
		Primitive:       settings.NumberName,
		Predicate:       nil,
		DefinitionError: nil,
	}
	contract.Primitive, contract.Predicate, contract.DefinitionError = parseDefinition(
		helperReference.AsTypeReferenceNode().TypeArguments,
	)
	analyzer.contracts[declaration] = contract

	return contract
}

// definitionError is the error of a contract definition that is not
// Contract<number | string, "condition">.
func definitionError(message string) error { return &ContractDefinitionError{Message: message} }

// parseDefinition reads the type arguments of Contract<Base, Condition>: the
// primitive base and the parsed condition. A primitive is returned even with
// an error.
func parseDefinition(arguments *shimast.NodeList) (string, *predicate.Predicate, error) {
	// Contract<Base, Condition> has two type arguments, in this order.
	const typeArguments, baseArgument, conditionArgument = 2, 0, 1

	if arguments == nil || len(arguments.Nodes) != typeArguments {
		return settings.NumberName, nil, definitionError("Contract<Base, Condition> needs exactly two type arguments")
	}

	bases := map[shimast.Kind]predicate.Base{
		shimast.KindNumberKeyword: predicate.BaseNumber,
		shimast.KindStringKeyword: predicate.BaseString,
	}

	base, found := bases[arguments.Nodes[baseArgument].Kind]
	if !found {
		return settings.NumberName, nil, definitionError("the base type of a contract must be number or string")
	}

	literal := arguments.Nodes[conditionArgument]
	if literal.Kind != shimast.KindLiteralType ||
		literal.AsLiteralTypeNode().Literal.Kind != shimast.KindStringLiteral {
		return base.String(), nil, definitionError("the condition of a contract must be a string literal type")
	}

	parsed, parseError := predicate.Parse(literal.AsLiteralTypeNode().Literal.Text(), base)

	return base.String(), parsed, parseError
}

// libraryContracts returns every contract the library declares, ordered by
// name: the conditions loop invariants are searched among.
func (analyzer *Analyzer) libraryContracts() []*Contract {
	if analyzer.library != nil {
		return analyzer.library
	}

	analyzer.library = []*Contract{}

	// The declaration files of the program, which SourceFiles leaves out.
	for _, file := range analyzer.program.TSProgram.SourceFiles() {
		if analyzer.isLibraryFile(file) {
			analyzer.library = append(analyzer.library, analyzer.fileContracts(file)...)
		}
	}

	slices.SortFunc(analyzer.library, func(left, right *Contract) int { return cmp.Compare(left.Name, right.Name) })

	return analyzer.library
}

// fileContracts are the valid contracts a file of the library declares.
func (analyzer *Analyzer) fileContracts(file *shimast.SourceFile) []*Contract {
	var contracts []*Contract

	for _, statement := range file.Statements.Nodes {
		if contract := analyzer.declaredContract(statement); contract != nil {
			contracts = append(contracts, contract)
		}
	}

	return contracts
}

// declaredContract is the valid contract a statement of the library declares,
// or nil.
func (analyzer *Analyzer) declaredContract(statement *shimast.Node) *Contract {
	if statement.Kind != shimast.KindTypeAliasDeclaration || !analyzer.isContractHelper(statement.Type()) {
		return nil
	}

	contract := analyzer.libraryContract(statement, statement.Type())
	if contract.DefinitionError != nil || contract.Predicate == nil {
		return nil
	}

	return contract
}
