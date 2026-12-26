package analyze

import (
	"maps"
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/diagnostic"
)

// The rules of the plugin are written for the forms of TypeScript that exist
// today. A form without a rule is undecided (CP200): walking its parts and
// saying nothing would let a program pass that nobody looked at.

// linkForms only name what another module has, what this one gives, or a part
// of a type.
func linkForms() []shimast.Kind {
	return []shimast.Kind{
		shimast.KindImportDeclaration, shimast.KindImportEqualsDeclaration, shimast.KindImportClause,
		shimast.KindNamedImports, shimast.KindNamespaceImport, shimast.KindImportSpecifier,
		shimast.KindImportAttributes, shimast.KindImportAttribute, shimast.KindExternalModuleReference,
		shimast.KindExportDeclaration, shimast.KindNamedExports, shimast.KindNamespaceExport,
		shimast.KindExportSpecifier, shimast.KindNamespaceExportDeclaration, shimast.KindQualifiedName,
		shimast.KindTypeParameter, shimast.KindPropertySignature, shimast.KindMethodSignature,
		shimast.KindCallSignature, shimast.KindConstructSignature, shimast.KindNotEmittedStatement,
		// The two forms that a JSDoc comment of a JavaScript file stands for.
		shimast.KindJSImportDeclaration, shimast.KindJSTypeAliasDeclaration,
	}
}

// knownForms are the forms the analysis has a rule for, besides the tokens,
// the types and the comments for JSDoc.
func (analyzer *Analyzer) knownForms() map[shimast.Kind]bool {
	if analyzer.forms != nil {
		return analyzer.forms
	}

	analyzer.forms = map[shimast.Kind]bool{shimast.KindPrivateIdentifier: true, shimast.KindDecorator: true}

	for _, kind := range slices.Concat(
		linkForms(), evaluatedForms(), slices.Collect(maps.Keys(new(groupReader).formReaders())),
	) {
		analyzer.forms[kind] = true
	}

	return analyzer.forms
}

func (analyzer *Analyzer) knowsForm(kind shimast.Kind) bool {
	return kind <= shimast.KindLastToken ||
		kind >= shimast.KindFirstTypeNode && kind <= shimast.KindLastTypeNode ||
		kind >= shimast.KindFirstJSDocNode && kind <= shimast.KindLastJSDocNode || analyzer.knownForms()[kind]
}

// checkForm reports a form the plugin has no rule for.
func (analyzer *Analyzer) checkForm(file *shimast.SourceFile, node *shimast.Node) {
	if !analyzer.knowsForm(node.Kind) {
		function := moduleTopLevel
		if enclosing := enclosingFunction(node); enclosing != nil {
			function = functionName(enclosing)
		}

		analyzer.reportForm(file, node, function, "the plugin does not know this form ("+node.Kind.String()+")")
	}
}

func (analyzer *Analyzer) reportForm(file *shimast.SourceFile, node *shimast.Node, function, form string) {
	analyzer.reportUnproven(file, node, &diagnostic.UnprovenReport{
		Location:   analyzer.location(file, node),
		Function:   function,
		Obligation: nodeText(file, node),
		Condition:  "the ownership rules read every expression",
		Reason:     "unsupported construct: " + form,
		Suggestion: "write the same with forms from docs/coverage.md",
		Candidate:  "",
		Hypotheses: nil,
	})
}

// checkWalked reports the expressions in a scope that the ownership rules
// passed by without looking at them: a rule for a form that forgets one of its
// parts must not hide what the part does.
func (walker *ownershipWalker) checkWalked(scope *shimast.Node) {
	scope.ForEachChild(func(child *shimast.Node) bool {
		walker.checkPartWalked(child)

		return false
	})
}

// checkFunctionWalked does the same for a function: the code around it runs its
// decorators, those of its parameters too, and a computed name.
func (walker *ownershipWalker) checkFunctionWalked(function *shimast.Node) {
	for _, parameter := range function.Parameters() {
		walker.checkPartWalked(parameter)
	}

	walker.checkPartWalked(function.Body())
}

func (walker *ownershipWalker) checkPartWalked(node *shimast.Node) {
	whole, visited := walker.visited[node]

	switch {
	case whole, isTypeNode(node), node.Kind == shimast.KindInterfaceDeclaration,
		node.Kind == shimast.KindTypeAliasDeclaration, node.Kind == shimast.KindDecorator:
	case node.Kind == shimast.KindIdentifier:
		if !visited && shimast.IsExpressionNode(node) && !isMemberName(node) {
			walker.analyzer.reportForm(walker.file, node, walker.name, "the ownership rules pass by this name")
		}
	default:
		walker.checkWalked(node)
	}
}

// isMemberName reports whether an identifier is the name of the member that an
// expression reads: item in box.item.
func isMemberName(identifier *shimast.Node) bool {
	return identifier.Parent.Kind == shimast.KindPropertyAccessExpression && identifier.Parent.Name() == identifier
}
