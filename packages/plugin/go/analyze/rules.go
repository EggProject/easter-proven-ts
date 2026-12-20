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

// isRuleFunction reports whether rule 1 applies: every function, method,
// accessor and constructor, including function and arrow expressions passed
// inline as callbacks. Type-only signatures (in interfaces and function
// types) are types, not functions.
func isRuleFunction(n *shimast.Node) bool {
	switch n.Kind {
	case shimast.KindFunctionDeclaration, shimast.KindMethodDeclaration, shimast.KindConstructor,
		shimast.KindGetAccessor, shimast.KindSetAccessor, shimast.KindArrowFunction, shimast.KindFunctionExpression:
		return true
	}
	return false
}

// checkSignature applies rule 1 and reports whether the signature is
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
		}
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
	return len(a.diags) == before
}

// checkForeignContracts reports every use of the library's Contract helper
// outside the library package (rule 2).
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
