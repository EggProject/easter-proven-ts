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
	Name string
	// Primitive is the typeof name of the base: "number", "string" or "boolean".
	Primitive string
	// Pred is the library condition; nil for a bare primitive.
	Pred *predicate.Predicate
	// Err is set when the library condition is outside the grammar.
	Err error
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
func (a *Analyzer) conditionOf(typeNode *shimast.Node) *Contract {
	if c := a.contractOf(typeNode); c != nil {
		return c
	}
	seen := map[*shimast.Node]bool{}
	for typeNode != nil {
		if c, ok := primitiveConditions[typeNode.Kind]; ok {
			return c
		}
		switch typeNode.Kind {
		case shimast.KindParenthesizedType:
			typeNode = typeNode.AsParenthesizedTypeNode().Type
		case shimast.KindTypeReference:
			declaration := typeAliasDecl(resolveTypeSymbol(a.checker, typeNode.AsTypeReferenceNode().TypeName))
			if declaration == nil || seen[declaration] || a.isLibraryFile(sourceFileOf(declaration)) {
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
func (c *Contract) Label() string {
	if c.Pred == nil {
		return c.Name
	}
	return c.Name + " (" + c.Pred.Format() + ")"
}

// packages resolves the npm package that owns a file.
type packages struct {
	byDir map[string]string
}

func newPackages() *packages { return &packages{byDir: map[string]string{}} }

// nameOf returns the name in the nearest package.json above fileName, or "".
func (p *packages) nameOf(fileName string) string {
	if strings.HasPrefix(fileName, "bundled:") {
		return ""
	}
	dir := filepath.Dir(fileName)
	var visited []string
	name := ""
	for {
		if n, ok := p.byDir[dir]; ok {
			name = n
			break
		}
		visited = append(visited, dir)
		if data, err := os.ReadFile(filepath.Join(dir, "package.json")); err == nil {
			var pkg struct {
				Name string `json:"name"`
			}
			if json.Unmarshal(data, &pkg) == nil && pkg.Name != "" {
				name = pkg.Name
				break
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	for _, d := range visited {
		p.byDir[d] = name
	}
	return name
}

// dependencyPackage returns the package of a file under node_modules, or ""
// for a project file. The path segment after the last node_modules decides,
// so symlinked workspace packages are recognised by their package.json.
func (p *packages) dependencyPackage(fileName string) string {
	slash := filepath.ToSlash(fileName)
	if i := strings.LastIndex(slash, "/node_modules/"); i >= 0 {
		rest := strings.Split(slash[i+len("/node_modules/"):], "/")
		if strings.HasPrefix(rest[0], "@") && len(rest) > 1 {
			return rest[0] + "/" + rest[1]
		}
		return rest[0]
	}
	return p.nameOf(fileName)
}

func (a *Analyzer) isLibraryFile(file *shimast.SourceFile) bool {
	return file != nil && a.pkgs.nameOf(string(file.FileName())) == LibraryPackage
}

func sourceFileOf(n *shimast.Node) *shimast.SourceFile {
	for n != nil && n.Kind != shimast.KindSourceFile {
		n = n.Parent
	}
	if n == nil {
		return nil
	}
	return n.AsSourceFile()
}

// resolveTypeSymbol returns the declaration a type reference names, through
// import aliases.
func resolveTypeSymbol(c *shimchecker.Checker, typeName *shimast.Node) *shimast.Symbol {
	sym := c.GetSymbolAtLocation(typeName)
	if sym == nil {
		return nil
	}
	if sym.Flags()&shimast.SymbolFlagsAlias != 0 {
		sym = c.SkipAlias(sym)
	}
	return sym
}

func typeAliasDecl(sym *shimast.Symbol) *shimast.Node {
	if sym == nil {
		return nil
	}
	for _, d := range sym.Declarations() {
		if d.Kind == shimast.KindTypeAliasDeclaration {
			return d
		}
	}
	return nil
}

// isContractHelper reports whether a type reference names the library's
// internal Contract helper.
func (a *Analyzer) isContractHelper(ref *shimast.Node) bool {
	if ref == nil || ref.Kind != shimast.KindTypeReference {
		return false
	}
	decl := typeAliasDecl(resolveTypeSymbol(a.checker, ref.AsTypeReferenceNode().TypeName))
	return decl != nil && decl.Name() != nil && decl.Name().Text() == "Contract" && a.isLibraryFile(sourceFileOf(decl))
}

// contractOf resolves a type annotation to a library contract, following
// user type aliases (type Price = NonNegative). It returns nil when the
// annotation is not a contract.
func (a *Analyzer) contractOf(typeNode *shimast.Node) *Contract {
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
		decl := typeAliasDecl(resolveTypeSymbol(a.checker, typeNode.AsTypeReferenceNode().TypeName))
		if decl == nil || seen[decl] {
			return nil
		}
		seen[decl] = true
		body := decl.Type()
		if a.isLibraryFile(sourceFileOf(decl)) && a.isContractHelper(body) {
			return a.libraryContract(decl, body)
		}
		if a.isContractHelper(body) {
			// A contract declared outside the library: reported as CP020 by
			// the rules pass; it is not a contract for the prover.
			return nil
		}
		typeNode = body
	}
	return nil
}

func (a *Analyzer) libraryContract(decl, helperRef *shimast.Node) *Contract {
	if c, ok := a.contracts[decl]; ok {
		return c
	}
	c := &Contract{Name: decl.Name().Text(), Primitive: "number"}
	args := helperRef.AsTypeReferenceNode().TypeArguments
	if args == nil || len(args.Nodes) != 2 {
		c.Err = errorf("Contract<Base, Condition> needs exactly two type arguments")
	} else {
		base := predicate.BaseNumber
		switch args.Nodes[0].Kind {
		case shimast.KindNumberKeyword:
		case shimast.KindStringKeyword:
			base = predicate.BaseString
			c.Primitive = "string"
		default:
			c.Err = errorf("the base type of a contract must be number or string")
		}
		lit := args.Nodes[1]
		if c.Err == nil {
			if lit.Kind != shimast.KindLiteralType || lit.AsLiteralTypeNode().Literal.Kind != shimast.KindStringLiteral {
				c.Err = errorf("the condition of a contract must be a string literal type")
			} else {
				c.Pred, c.Err = predicate.Parse(lit.AsLiteralTypeNode().Literal.Text(), base)
			}
		}
	}
	a.contracts[decl] = c
	return c
}
