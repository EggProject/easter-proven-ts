package analyze

import (
	"cmp"
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// The value of an element is what the function gives that makes it, and TypeScript says that it is a
// JSX.Element without a look at this function
// (https://www.typescriptlang.org/docs/handbook/jsx.html#the-jsx-result-type).

// createElementName is the function of the namespace of JSX that makes an element when no setting and
// no comment names another one (https://www.typescriptlang.org/tsconfig/#jsxFactory).
const createElementName = "createElement"

// memberSeparator stands between the names in the name of a function, as in React.createElement.
const memberSeparator = "."

// jsxPragma is the comment of a file that names this function.
const jsxPragma = "jsx"

// elementMaker is a function that makes an element at run time. Its type is nil when nobody knows it.
type elementMaker struct {
	made *shimchecker.Type
	name string
	// isReported says that checkCreateElement reports the module of the function.
	isReported bool
}

// obligateMaker records that the function that makes an element gives what JSX.Element says.
func (prover *prover) obligateMaker(element *shimast.Node) {
	checker, text := prover.analyzer.checker, nodeText(prover.file, element)
	declared := checker.GetTypeAtLocation(element)

	maker := prover.analyzer.makerOf(prover.file, element)
	if maker.isReported || declared.Flags()&shimchecker.TypeFlagsAny != noFlags ||
		prover.analyzer.makes(maker, declared) {
		return
	}

	condition := checker.TypeToString(declared)

	prover.record(place{
		node: element, target: target("result of "+text, "", maker.name+" gives", equalsText),
		path: "", condition: nil, optional: false, written: false,
	}, prover.opaqueValue(smt.Boolean, "what "+maker.name+
		" gives (the function that makes the element, whose type does not say that it gives "+condition+")").term,
		unknownValue(), condition)
}

// makes reports whether each signature of a function gives a value of a type. TypeScript drops the
// conditions from this comparison.
func (analyzer *Analyzer) makes(maker elementMaker, declared *shimchecker.Type) bool {
	if maker.made == nil {
		return false
	}

	signatures := analyzer.checker.GetSignaturesOfType(maker.made, shimchecker.SignatureKindCall)

	return len(signatures) > settings.EmptyLength && all(signatures, func(signature *shimchecker.Signature) bool {
		given := shimchecker.Checker_getReturnTypeOfSignature(analyzer.checker, signature)

		return given.Flags()&shimchecker.TypeFlagsAny == noFlags &&
			analyzer.checker.IsTypeAssignableTo(given, declared) &&
			analyzer.newFunctionComparison().valueGap(
				analyzer.shownFunctions(given), analyzer.shownFunctions(declared)) == ""
	})
}

// makerOf is the function that makes an element of a file: one of the module that TypeScript imports
// for it, or the one that a comment, a setting or the namespace of JSX names.
func (analyzer *Analyzer) makerOf(file *shimast.SourceFile, element *shimast.Node) elementMaker {
	_, runtime := analyzer.program.TSProgram.GetJSXRuntimeImportSpecifier(file.PathKey())
	if runtime == nil {
		return analyzer.factoryOf(file, element)
	}

	if opening := openingOf(element); opening != nil && hasKeyAfterSpread(opening) {
		_, found := findCreateElement(analyzer.program, file)

		maker := analyzer.makerIn(found, createElementName)
		maker.isReported = analyzer.isUnreadMaker(file, found)

		return maker
	}

	name := "jsx"

	switch children := childrenOfElement(element); {
	case strings.HasSuffix(runtime.Text(), developmentRuntime):
		name = "jsxDEV"
	case len(children) > singleMember, slices.ContainsFunc(children, isSpreadChild):
		name = "jsxs"
	default:
	}

	return analyzer.makerIn(findModule(analyzer.program, file, runtime), name)
}

// makerIn is the function of a module with a name.
func (analyzer *Analyzer) makerIn(found foundModule, name string) elementMaker {
	maker := elementMaker{name: name + " of " + found.specifier, made: nil, isReported: false}
	if found.file != nil {
		maker.made = analyzer.typeOfNamed(
			analyzer.checker.TryGetMemberInModuleExports(name, found.file.AsNode().Symbol()))
	}

	return maker
}

// factoryOfComment is the function that the last comment about it in a file names, as in TypeScript.
func factoryOfComment(file *shimast.SourceFile) string {
	named := ""

	for _, pragma := range file.Pragmas {
		if pragma.Name == jsxPragma {
			named = pragma.Args["factory"].Value
		}
	}

	return named
}

// factoryOf is the function that makes an element of a file without a module of its own.
func (analyzer *Analyzer) factoryOf(file *shimast.SourceFile, element *shimast.Node) elementMaker {
	named := cmp.Or(factoryOfComment(file), analyzer.program.TSProgram.Options().JsxFactory,
		analyzer.checker.GetJsxNamespace(element)+memberSeparator+createElementName)
	first, members, _ := strings.Cut(named, memberSeparator)

	made := analyzer.typeOfNamed(analyzer.checker.ResolveName(first, element, shimast.SymbolFlagsValue, false))
	for made != nil && members != "" {
		first, members, _ = strings.Cut(members, memberSeparator)
		made = analyzer.typeOfNamed(analyzer.checker.GetPropertyOfType(made, first))
	}

	return elementMaker{name: named, made: made, isReported: false}
}

// typeOfNamed is the type of what a name stands for, or nil for no name.
func (analyzer *Analyzer) typeOfNamed(symbol *shimast.Symbol) *shimchecker.Type {
	named := analyzer.withoutAlias(symbol)
	if named == nil {
		return nil
	}

	return shimchecker.Checker_getTypeOfSymbol(analyzer.checker, named)
}

// attributesPosition is where the function that makes an element gets its attributes, behind the tag.
const attributesPosition = 1

// obligateMakerArguments records that what the function of the project that makes an element gets
// fulfils its parameters: TypeScript compares the attributes only with what the component takes.
func (prover *prover) obligateMakerArguments(element *shimast.Node, attributes value) {
	maker := prover.analyzer.makerOf(prover.file, element)
	if maker.made == nil {
		return
	}

	for _, signature := range prover.analyzer.callSignatures(maker.made) {
		declaration := signature.Declaration()
		if declaration == nil || !prover.analyzer.isProjectFile(sourceFileOf(declaration)) {
			continue
		}

		for position, parameter := range declaration.Parameters() {
			prover.obligateMakerArgument(element, maker.name, position, parameter, attributes)
		}
	}
}

func (prover *prover) obligateMakerArgument(
	element *shimast.Node, maker string, position int, parameter *shimast.Node, attributes value,
) {
	declared := prover.analyzer.argumentShape(parameter)
	if !prover.analyzer.hasConditions(declared) {
		return
	}

	name := nodeText(sourceFileOf(parameter), parameter.Name())
	where := place{
		node: element, target: target(argumentPrefix+name, ofCallee+maker, passesPrefix+name, equalsText),
		path: "", condition: nil, optional: false, written: false,
	}

	if position == attributesPosition {
		prover.obligateShape(declared, attributes, where)
	} else {
		prover.obligateUnknown(declared, where, "what "+maker+" gets as "+name)
	}
}
