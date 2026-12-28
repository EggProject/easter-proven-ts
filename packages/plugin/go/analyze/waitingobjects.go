package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// The fields of T extends Route ? Parsed<T> : never are those of its constraint, and
// TypeScript finds it by writing the type out for every member of Route: thousands of
// objects for one annotation. What the annotation is made of names every field that the
// constraint can have, and nothing is written out for that. So such a type waits until
// somebody asks for fields that it can have.

// possibleNames collects the names that an annotation can give the fields of its value.
type possibleNames struct {
	analyzer *Analyzer
	names    map[string]bool
	met      map[*shimast.Symbol]bool
	// given are the arguments for the type parameters that no field name has come from yet.
	given map[*shimast.Symbol][]*shimast.Node
	// hasPattern and hasKeys say that a template literal and a mapped type were met, which
	// together make names that stand nowhere, and unknown that a name can come from a place
	// that is not read.
	hasPattern, hasKeys, unknown bool
}

// asksForConstraint reports whether TypeScript needs the constraint of a type to tell its
// fields.
func asksForConstraint(made *shimchecker.Type) bool {
	return made.Flags()&shimchecker.TypeFlagsInstantiableNonPrimitive != noFlags ||
		made.Flags()&shimchecker.TypeFlagsIntersection != noFlags &&
			slices.ContainsFunc(made.Types(), asksForConstraint)
}

// letWait puts a type that an annotation names among those that wait, and reports false
// when its fields have to be read at once.
func (analyzer *Analyzer) letWait(annotation *shimast.Node, made *shimchecker.Type) bool {
	if annotation.Kind != shimast.KindTypeReference && annotation.Kind != shimast.KindIntersectionType ||
		!asksForConstraint(made) {
		return false
	}

	possible := possibleNames{
		analyzer: analyzer, names: map[string]bool{}, met: map[*shimast.Symbol]bool{},
		given: map[*shimast.Symbol][]*shimast.Node{}, hasPattern: false, hasKeys: false, unknown: false,
	}
	possible.collect(annotation)

	if possible.unknown || possible.hasPattern && possible.hasKeys {
		return false
	}

	analyzer.waitingTypes = append(analyzer.waitingTypes, made)
	analyzer.waitingObjects.add(possible.names)

	return true
}

// readsCommonObject is haveCommonObject for the types that wait: it reads the fields of
// those that can have the fields of both types, until one of them has.
func (analyzer *Analyzer) readsCommonObject(first, second *shape) bool {
	ofFirst, ofSecond := analyzer.waitingObjects.with(first), analyzer.waitingObjects.with(second)

	for common := firstCommon(ofFirst, ofSecond); common != nil; common = firstCommon(common[singleMember:], ofSecond) {
		if analyzer.readsWaiting(common[settings.FirstElement]) &&
			firstCommon(analyzer.madeObjects.with(first), analyzer.madeObjects.with(second)) != nil {
			return true
		}
	}

	return false
}

// readsWaiting reads the fields of the type at a place, and reports whether it still waited.
func (analyzer *Analyzer) readsWaiting(place int) bool {
	waiting := analyzer.waitingTypes[place]
	if waiting == nil {
		return false
	}

	analyzer.waitingTypes[place] = nil
	analyzer.addFieldsMade(waiting)

	return true
}

// collect reads one node of an annotation.
func (possible *possibleNames) collect(node *shimast.Node) {
	switch node.Kind {
	case shimast.KindTypeReference:
		named := resolveTypeSymbol(possible.analyzer.checker, node.AsTypeReferenceNode().TypeName)
		possible.collectNamed(named)
		possible.collectGiven(named, node.TypeArguments())
	case shimast.KindUnionType:
		possible.collectAll(node.AsUnionTypeNode().Types.Nodes)
	case shimast.KindIntersectionType:
		possible.collectAll(node.AsIntersectionTypeNode().Types.Nodes)
	case shimast.KindConditionalType:
		possible.collectConditional(node.AsConditionalTypeNode())
	case shimast.KindParenthesizedType, shimast.KindTypeOperator:
		possible.collect(node.Type())
	case shimast.KindMappedType:
		possible.collectKeys(node.AsMappedTypeNode())
	case shimast.KindLiteralType:
		possible.collectLiteral(node.AsLiteralTypeNode().Literal)
	case shimast.KindTemplateLiteralType:
		possible.hasPattern = true
	default:
		possible.collectObject(node)
	}
}

func (possible *possibleNames) collectAll(nodes []*shimast.Node) {
	for _, node := range nodes {
		possible.collect(node)
	}
}

// collectConditional reads the two branches. In the first one the type that is asked about
// has the fields of what it extends, too, also for [Type] extends [Priced]. Those of a type
// parameter wait until it gives names.
func (possible *possibleNames) collectConditional(node *shimast.ConditionalTypeNode) {
	asked, extended := withoutWrapper(node.CheckType), withoutWrapper(node.ExtendsType)

	var parameter *shimast.Symbol
	if asked.Kind == shimast.KindTypeReference {
		parameter = resolveTypeSymbol(possible.analyzer.checker, asked.AsTypeReferenceNode().TypeName)
	}

	if parameter != nil && parameter.Flags()&shimast.SymbolFlagsTypeParameter != noFlags {
		possible.give(parameter, extended)
	} else {
		possible.collect(extended)
	}

	possible.collect(node.TrueType)
	possible.collect(node.FalseType)
}

// withoutWrapper is a type without its parentheses and without tuples of one element.
func withoutWrapper(node *shimast.Node) *shimast.Node {
	for {
		switch {
		case node.Kind == shimast.KindParenthesizedType:
			node = node.Type()
		case node.Kind == shimast.KindTupleType && len(node.AsTupleTypeNode().Elements.Nodes) == singleMember:
			node = node.AsTupleTypeNode().Elements.Nodes[settings.FirstElement]
		default:
			return node
		}
	}
}

// collectGiven reads the arguments of a type alias whose parameters can give field names.
// The others wait, because another reference can still show that they do: the argument
// Text of Parsed<Text> in { raw: Text } gives none.
func (possible *possibleNames) collectGiven(named *shimast.Symbol, arguments []*shimast.Node) {
	declaration := typeAliasDeclaration(named)
	if declaration == nil {
		return
	}

	for index, parameter := range declaration.TypeParameters() {
		if index >= len(arguments) {
			return
		}

		possible.give(parameter.Symbol(), arguments[index])
	}
}

// give reads a type that a type parameter can stand for, or lets it wait.
func (possible *possibleNames) give(parameter *shimast.Symbol, given *shimast.Node) {
	if possible.met[parameter] {
		possible.collect(given)
	} else {
		possible.given[parameter] = append(possible.given[parameter], given)
	}
}

// collectNamed reads the declarations of a name, each once.
func (possible *possibleNames) collectNamed(named *shimast.Symbol) {
	if named == nil {
		possible.unknown = true

		return
	}

	if possible.met[named] {
		return
	}

	possible.met[named] = true

	for _, declaration := range named.Declarations() {
		switch declaration.Kind {
		case shimast.KindTypeAliasDeclaration:
			possible.collect(declaration.Type())
		case shimast.KindTypeParameter:
			possible.collectParameter(declaration)
		default:
			possible.collectObject(declaration)
		}
	}
}

// collectParameter reads what stands for a type parameter that is not given: its constraint
// and its default. What infer finds stands in a type that is not read.
func (possible *possibleNames) collectParameter(declaration *shimast.Node) {
	parameter := declaration.AsTypeParameterDeclaration()
	possible.unknown = possible.unknown || declaration.Parent.Kind == shimast.KindInferType

	for _, given := range []*shimast.Node{parameter.Constraint, parameter.DefaultType} {
		if given != nil {
			possible.collect(given)
		}
	}

	possible.collectAll(possible.given[declaration.Symbol()])
}

// collectKeys reads the keys of a mapped type.
func (possible *possibleNames) collectKeys(mapped *shimast.MappedTypeNode) {
	possible.hasKeys = true
	possible.unknown = possible.unknown || mapped.NameType != nil
	possible.collectParameter(mapped.TypeParameter)
}

// collectObject reads a declaration or a type literal, whose fields need no constraint.
func (possible *possibleNames) collectObject(node *shimast.Node) {
	switch node.Kind {
	case shimast.KindStringKeyword, shimast.KindNumberKeyword, shimast.KindBooleanKeyword, shimast.KindNeverKeyword,
		shimast.KindUndefinedKeyword, shimast.KindUnknownKeyword, shimast.KindSymbolKeyword, shimast.KindBigIntKeyword:
	case shimast.KindInterfaceDeclaration, shimast.KindClassDeclaration, shimast.KindTypeLiteral:
		for _, made := range possible.analyzer.objectTypes(node) {
			possible.collectMembers(made)
		}
	case shimast.KindArrayType:
		possible.collectMembers(possible.analyzer.checker.GetTypeAtLocation(node))
	case shimast.KindTupleType:
		// The length of [...Before, Last], and with it the names, depends on an argument.
		possible.unknown = possible.unknown ||
			slices.ContainsFunc(node.AsTupleTypeNode().Elements.Nodes, func(element *shimast.Node) bool {
				return element.Kind == shimast.KindRestType || element.Kind == shimast.KindNamedTupleMember
			})
		possible.collectMembers(possible.analyzer.checker.GetTypeAtLocation(node))
	default:
		possible.unknown = true
	}
}

func (possible *possibleNames) collectMembers(made *shimchecker.Type) {
	for _, member := range shimchecker.Checker_getPropertiesOfType(possible.analyzer.checker, made) {
		possible.names[member.Name()] = true
	}
}

// collectLiteral reads a literal type, which can be the key of a mapped type.
func (possible *possibleNames) collectLiteral(literal *shimast.Node) {
	switch literal.Kind {
	case shimast.KindStringLiteral, shimast.KindNumericLiteral, shimast.KindNoSubstitutionTemplateLiteral:
		possible.names[literal.Text()] = true
	case shimast.KindNullKeyword, shimast.KindTrueKeyword, shimast.KindFalseKeyword:
	default:
		// The -1 of [Key in -1 | "price"] is an operation on a number.
		possible.unknown = true
	}
}
