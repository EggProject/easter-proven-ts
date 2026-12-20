package analyze

import (
	"fmt"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/ts-contracts/plugin/diag"
)

func errorf(format string, args ...any) error { return fmt.Errorf(format, args...) }

// functionName names a function-like node for messages.
func functionName(fn *shimast.Node) string {
	if fn.Kind == shimast.KindConstructor {
		if cls := fn.Parent; cls != nil && cls.Name() != nil {
			return cls.Name().Text() + ".constructor"
		}
		return "constructor"
	}
	if name := fn.Name(); name != nil && name.Kind == shimast.KindIdentifier {
		if fn.Parent != nil && (fn.Parent.Kind == shimast.KindClassDeclaration || fn.Parent.Kind == shimast.KindClassExpression) && fn.Parent.Name() != nil {
			return fn.Parent.Name().Text() + "." + name.Text()
		}
		return name.Text()
	}
	if p := fn.Parent; p != nil {
		switch p.Kind {
		case shimast.KindVariableDeclaration, shimast.KindPropertyDeclaration, shimast.KindPropertyAssignment:
			if n := p.Name(); n != nil && n.Kind == shimast.KindIdentifier {
				return n.Text()
			}
		}
	}
	return "(anonymous function)"
}

// isRuleFunction reports whether rule 1 and rule 2 apply: declarations,
// methods, accessors, constructors, and function or arrow expressions
// assigned to a variable, class field or object property. Inline callbacks
// passed as arguments are not covered in phase 1.
func isRuleFunction(n *shimast.Node) bool {
	switch n.Kind {
	case shimast.KindFunctionDeclaration, shimast.KindMethodDeclaration, shimast.KindConstructor,
		shimast.KindGetAccessor, shimast.KindSetAccessor:
		return true
	case shimast.KindArrowFunction, shimast.KindFunctionExpression:
		p := n.Parent
		for p != nil && (p.Kind == shimast.KindParenthesizedExpression || p.Kind == shimast.KindAsExpression || p.Kind == shimast.KindSatisfiesExpression) {
			p = p.Parent
		}
		if p == nil {
			return false
		}
		switch p.Kind {
		case shimast.KindVariableDeclaration, shimast.KindPropertyDeclaration, shimast.KindPropertyAssignment:
			return true
		}
	}
	return false
}

// checkSignature applies rules 1 and 2 and reports whether the signature is
// valid. A function with an invalid signature is not proven: its errors
// already fail the build and a proof attempt would only add noise.
func (a *Analyzer) checkSignature(file *shimast.SourceFile, fn *shimast.Node) bool {
	before := len(a.diags)
	name := functionName(fn)
	for _, p := range fn.Parameters() {
		pd := p.AsParameterDeclaration()
		if pd.Type == nil {
			if p.Name() != nil && p.Name().Kind == shimast.KindIdentifier && p.Name().Text() == "this" {
				continue
			}
			a.report(file, p, diag.MissingParamType, fmt.Sprintf("Parameter %s of %s needs an explicit type annotation.", nodeText(file, p.Name()), name))
			continue
		}
		a.checkBare(file, pd.Type, fmt.Sprintf("parameter %s of %s", nodeText(file, p.Name()), name), map[*shimast.Node]bool{})
	}
	switch fn.Kind {
	case shimast.KindConstructor, shimast.KindSetAccessor:
		return len(a.diags) == before
	}
	if fn.Type() == nil {
		at := fn.Name()
		if at == nil {
			at = fn
		}
		a.report(file, at, diag.MissingReturnType, fmt.Sprintf("%s needs an explicit return type annotation.", name))
		return false
	}
	a.checkBare(file, fn.Type(), "return type of "+name, map[*shimast.Node]bool{})
	return len(a.diags) == before
}

// checkBare reports bare number and string keywords in a signature type,
// following type aliases declared in project files. Object type literals and
// interfaces are structural (phase 2) and not inspected.
func (a *Analyzer) checkBare(file *shimast.SourceFile, t *shimast.Node, where string, seen map[*shimast.Node]bool) {
	a.walkBare(file, t, t, where, seen)
}

func (a *Analyzer) walkBare(file *shimast.SourceFile, at, t *shimast.Node, where string, seen map[*shimast.Node]bool) {
	if t == nil {
		return
	}
	switch t.Kind {
	case shimast.KindNumberKeyword, shimast.KindStringKeyword:
		kw := "number"
		if t.Kind == shimast.KindStringKeyword {
			kw = "string"
		}
		a.report(file, at, diag.BarePrimitive, fmt.Sprintf("Bare `%s` is not allowed in the %s; use a contract type from %s (for example %s).", kw, where, LibraryPackage, map[string]string{"number": "NonNegative, PositiveInt or Percent", "string": "NonEmptyString"}[kw]))
		return
	case shimast.KindTypeLiteral, shimast.KindFunctionType, shimast.KindConstructorType, shimast.KindMappedType, shimast.KindTypeQuery:
		return
	case shimast.KindTypeReference:
		ref := t.AsTypeReferenceNode()
		if a.contractOf(t) != nil || a.isContractHelper(t) {
			// A library contract, or a foreign contract (reported as CP020).
			return
		}
		if args := ref.TypeArguments; args != nil {
			for _, arg := range args.Nodes {
				a.walkBare(file, arg, arg, where, seen)
			}
		}
		decl := typeAliasDecl(resolveTypeSymbol(a.checker, ref.TypeName))
		if decl == nil || seen[decl] || !a.isProjectFile(sourceFileOf(decl)) {
			return
		}
		seen[decl] = true
		// Report at the reference in the signature, which is what the user wrote.
		a.walkBare(file, at, decl.Type(), where+" (through type alias "+decl.Name().Text()+")", seen)
		return
	}
	t.ForEachChild(func(child *shimast.Node) bool {
		target := at
		if at == t {
			target = child
		}
		a.walkBare(file, target, child, where, seen)
		return false
	})
}

// checkForeignContracts reports every use of the library's Contract helper
// outside the library package (rule 3).
func (a *Analyzer) checkForeignContracts(file *shimast.SourceFile) {
	var visit func(n *shimast.Node)
	visit = func(n *shimast.Node) {
		if n.Kind == shimast.KindTypeReference && a.isContractHelper(n) {
			a.report(file, n, diag.ForeignContract, fmt.Sprintf("Contract types can only be declared in %s. Use one of its contracts (NonNegative, PositiveInt, NonEmptyString, Percent) or add a new contract to the library.", LibraryPackage))
		}
		n.ForEachChild(func(c *shimast.Node) bool { visit(c); return false })
	}
	visit(file.AsNode())
}

func nodeText(file *shimast.SourceFile, n *shimast.Node) string {
	if n == nil {
		return "?"
	}
	text := file.Text()
	start := skipTrivia(text, n.Pos())
	if start > n.End() {
		return "?"
	}
	return text[start:n.End()]
}
