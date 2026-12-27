package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// The type of a key, object[key] with key: "price", is no proof of its value: an
// assertion gives it to any text, and from there it goes through variables,
// fields and lists. So the values themselves are followed, and a key that comes
// from another place than the ones here can have every name.

// keySearch follows the values that a key can have.
type keySearch struct {
	analyzer *Analyzer
	// open are the variables followed since the search left the first of them: one that
	// gets its own value gets no new one.
	open map[askedVariable]bool
}

// namedVariable is what a search has found about a variable. That it has another value
// is so for every search. That it is named holds while the ones it was followed from
// are, so it is kept only when the first of them is.
type namedVariable int

const (
	notFollowed namedVariable = iota
	variableIsNamed
	variableIsNot
)

// askedVariable is a variable with the place it is asked for: which mentions of it a
// search reads depends on the file and on what an import calls it there (mentionsOf).
type askedVariable struct {
	symbol *shimast.Symbol
	file   *shimast.SourceFile
	name   string
}

// isNamedKey reports whether a key has one of the names that its type lists.
func (analyzer *Analyzer) isNamedKey(key *shimast.Node) bool {
	search := keySearch{analyzer: analyzer, open: map[askedVariable]bool{}}

	return search.isNamed(key)
}

func (search *keySearch) isNamed(value *shimast.Node) bool {
	if outerAssertion(value) != nil ||
		search.analyzer.checker.GetTypeAtLocation(value).Flags()&shimchecker.TypeFlagsAny != noFlags {
		return false
	}

	value = skipOuter(value)

	switch value.Kind {
	case shimast.KindPrefixUnaryExpression, shimast.KindTypeOfExpression:
		return true
	case shimast.KindIdentifier:
		return search.isNamedVariable(value)
	case shimast.KindConditionalExpression, shimast.KindBinaryExpression:
		return search.isNamedResult(value)
	case shimast.KindCallExpression:
		return search.analyzer.givesName(value)
	case shimast.KindPropertyAccessExpression, shimast.KindElementAccessExpression:
		return search.isNamedMember(value)
	default:
		return isTextLiteral(value)
	}
}

// isNamedResult reports whether an operator gives one of two named values, or
// the named value it assigns.
func (search *keySearch) isNamedResult(value *shimast.Node) bool {
	if value.Kind == shimast.KindConditionalExpression {
		conditional := value.AsConditionalExpression()

		return search.isNamed(conditional.WhenTrue) && search.isNamed(conditional.WhenFalse)
	}

	expression := value.AsBinaryExpression()

	switch expression.OperatorToken.Kind {
	case shimast.KindBarBarToken, shimast.KindAmpersandAmpersandToken, shimast.KindQuestionQuestionToken:
		return search.isNamed(expression.Left) && search.isNamed(expression.Right)
	case shimast.KindEqualsToken, shimast.KindCommaToken:
		return search.isNamed(expression.Right)
	default:
		return false
	}
}

// isNamedMember reports whether an access reads a member that always is named:
// of an enum, of the library, or of a constant with named values.
func (search *keySearch) isNamedMember(access *shimast.Node) bool {
	return search.analyzer.isMemberOfEnum(access) || search.analyzer.isNamespace(access) ||
		search.holdsNames(access.Expression())
}

// givesName reports whether the result of a call always is named.
func (analyzer *Analyzer) givesName(call *shimast.Node) bool {
	return analyzer.checksName(call) || analyzer.makesSymbol(call)
}

// checksName reports whether a call runs a function that checks its own result
// at run time: one that the called name always stands for.
func (analyzer *Analyzer) checksName(call *shimast.Node) bool {
	callee := skipOuter(call.Expression())
	if callee.Kind != shimast.KindIdentifier {
		return false
	}

	function := analyzer.functionValue(callee)

	return function != nil && function.Body() != nil && analyzer.isProjectFile(sourceFileOf(function)) &&
		analyzer.isCheckedName(function.Type())
}

// makesSymbol reports whether a call makes a symbol, which is the name of no
// field with a text as its name.
func (analyzer *Analyzer) makesSymbol(call *shimast.Node) bool {
	callee := skipOuter(call.Expression())

	return analyzer.checker.GetTypeAtLocation(call).Flags()&shimchecker.TypeFlagsESSymbolLike != noFlags &&
		analyzer.namesLibrary(callee) && (!isMemberAccess(callee) || !analyzer.replacesMethod(callee))
}

// isCheckedName reports whether the check at run time compares a value with the
// names of a declared type. It does so only for names that are written in the
// type: Exclude<keyof Item, "price">, an enum and a type parameter get no check.
func (analyzer *Analyzer) isCheckedName(declared *shimast.Node) bool {
	return declared != nil && comparesNames(analyzer.shapeOf(declared))
}

func comparesNames(declared *shape) bool {
	switch declared.kind {
	case shapeLiteral, shapeScalar, shapeTypeof:
		return true
	case shapeUnion, shapeIntersection:
		return all(declared.members, comparesNames)
	default:
		return false
	}
}

// isMemberOfEnum reports whether an access names a member of an enum that no
// place can change: at run time an enum is an object, unless it is a const enum.
func (analyzer *Analyzer) isMemberOfEnum(access *shimast.Node) bool {
	name := skipOuter(access.Expression())
	if name.Kind != shimast.KindIdentifier {
		return false
	}

	symbol := analyzer.valueSymbol(name)
	if symbol == nil || symbol.ValueDeclaration() == nil ||
		symbol.ValueDeclaration().Kind != shimast.KindEnumDeclaration {
		return false
	}

	declaration := symbol.ValueDeclaration()

	return symbol.Flags()&shimast.SymbolFlagsConstEnum != noFlags ||
		!isNamedElsewhere(declaration, sourceFileOf(declaration).AsNode()) &&
			all(analyzer.mentionsOf(symbol, name), readsItsParts)
}

// isNamedVariable reports whether every value that a variable gets is named.
func (search *keySearch) isNamedVariable(name *shimast.Node) bool {
	symbol := search.analyzer.valueSymbol(name)
	if symbol == nil || symbol.ValueDeclaration() == nil {
		return false
	}

	asked := askedVariable{symbol: symbol, file: sourceFileOf(name), name: name.Text()}

	known := search.analyzer.namedVariables
	if known[asked] != notFollowed || search.open[asked] {
		return known[asked] != variableIsNot
	}

	isFirst := len(search.open) == settings.EmptyLength
	search.open[asked] = true
	isNamed := search.getsOnlyNames(symbol, name)

	if !isNamed {
		known[asked] = variableIsNot
	}

	if isFirst {
		search.end(asked)
	}

	return isNamed
}

// end ends the search from its first variable. When that is named, so are the ones that
// were followed from it.
func (search *keySearch) end(first askedVariable) {
	known := search.analyzer.namedVariables
	isNamed := known[first] != variableIsNot

	for followed := range search.open {
		if isNamed && known[followed] == notFollowed {
			known[followed] = variableIsNamed
		}
	}

	clear(search.open)
}

// getsOnlyNames is isNamedVariable for a variable that no search has followed yet.
func (search *keySearch) getsOnlyNames(symbol *shimast.Symbol, name *shimast.Node) bool {
	declaration := symbol.ValueDeclaration()

	return search.startsNamed(declaration) && (isConstant(symbol) || !isAssignedElsewhere(declaration)) &&
		all(search.analyzer.mentionsOf(symbol, name), search.keepsName)
}

// startsNamed reports whether the first value of a variable is named. The
// function checks its parameters when it starts.
func (search *keySearch) startsNamed(declaration *shimast.Node) bool {
	switch {
	case declaration.Kind == shimast.KindParameter:
		return declaration.AsParameterDeclaration().DotDotDotToken == nil && declaration.Parent.Body() != nil &&
			search.analyzer.isCheckedName(declaration.Type()) &&
			(declaration.Initializer() == nil || search.isNamed(declaration.Initializer()))
	case declaration.Kind != shimast.KindVariableDeclaration:
		return false
	case declaration.Initializer() != nil:
		return search.isNamed(declaration.Initializer())
	case declaration.Parent.Parent.Kind == shimast.KindForOfStatement:
		return search.holdsNames(declaration.Parent.Parent.Expression())
	default:
		return declaration.Parent.Parent.Kind == shimast.KindVariableStatement
	}
}

// isAssignedElsewhere reports whether other files can assign a variable.
func isAssignedElsewhere(declaration *shimast.Node) bool {
	return declaration.Kind == shimast.KindVariableDeclaration &&
		isNamedElsewhere(declaration.Parent.Parent, sourceFileOf(declaration).AsNode())
}

// keepsName reports whether a variable is as named after one of its mentions as
// before: it gets no other value there, and no type predicate gives it its type.
func (search *keySearch) keepsName(mention *shimast.Node) bool {
	if value, written := writtenValue(mention); written {
		return value != nil && search.isNamed(value)
	}

	if isWritten(mention) {
		return false
	}

	placed := outerParent(mention)
	if placed.parent.Kind != shimast.KindCallExpression || placed.parent.Expression() == placed.child {
		return true
	}

	signature := search.analyzer.checker.GetResolvedSignature(placed.parent)

	return signature != nil && signature.Declaration() != nil && predicateOf(signature.Declaration()) == nil
}

// holdsNames reports whether every value of a list or an object is named: of a
// literal, or of a constant that holds one and that is only read.
func (search *keySearch) holdsNames(container *shimast.Node) bool {
	if outerAssertion(container) != nil {
		return false
	}

	container = skipOuter(container)
	if container.Kind == shimast.KindIdentifier {
		container = search.literalOf(container)
	}

	if container == nil {
		return false
	}

	switch container.Kind {
	case shimast.KindArrayLiteralExpression:
		return all(container.Elements(), search.isNamed)
	case shimast.KindObjectLiteralExpression:
		return all(container.Properties(), func(property *shimast.Node) bool {
			return property.Kind == shimast.KindPropertyAssignment && search.isNamed(property.Initializer())
		})
	default:
		return false
	}
}

// literalOf is the value a constant is declared with when no place that names
// the constant can change what it holds, or nil.
func (search *keySearch) literalOf(name *shimast.Node) *shimast.Node {
	symbol := search.analyzer.valueSymbol(name)

	initializer := constantInitializer(symbol)
	if initializer == nil || outerAssertion(initializer) != nil ||
		isAssignedElsewhere(symbol.ValueDeclaration()) ||
		!all(search.analyzer.mentionsOf(symbol, name), readsItsParts) {
		return nil
	}

	return skipOuter(initializer)
}

// readsItsParts reports whether a place that names a list or an object reads a
// member of it, steps through it or asks for its type.
func readsItsParts(name *shimast.Node) bool {
	placed := outerParent(name)

	switch parent := placed.parent; parent.Kind {
	case shimast.KindVariableDeclaration, shimast.KindEnumDeclaration:
		return parent.Name() == name
	case shimast.KindPropertyAccessExpression, shimast.KindElementAccessExpression:
		return parent.Expression() == placed.child && !isWritten(parent) && !isCallee(parent)
	case shimast.KindForOfStatement:
		return parent.Expression() == placed.child
	default:
		return parent.Kind == shimast.KindTypeQuery || parent.Kind == shimast.KindTypeReference
	}
}

// mentionsOf are the places that name a variable: in its own file, and in the
// one of a name of it, where an import can call it something else.
func (analyzer *Analyzer) mentionsOf(symbol *shimast.Symbol, name *shimast.Node) []*shimast.Node {
	declared, naming := sourceFileOf(symbol.ValueDeclaration()), sourceFileOf(name)

	found := analyzer.namedIn(declared, symbol.Name())[symbol]
	if declared == naming {
		return found
	}

	return slices.Concat(found, analyzer.namedIn(naming, name.Text())[symbol])
}

// writtenName is a text that is the name of variables in a file.
type writtenName struct {
	file *shimast.SourceFile
	text string
}

// namedIn are the identifiers of a file with a text by what they name, looked up once:
// many functions of a file can have a variable of the same name.
func (analyzer *Analyzer) namedIn(file *shimast.SourceFile, text string) map[*shimast.Symbol][]*shimast.Node {
	asked := writtenName{file: file, text: text}
	if known, found := analyzer.mentions[asked]; found {
		return known
	}

	named := map[*shimast.Symbol][]*shimast.Node{}

	for _, identifier := range analyzer.identifiersOf(file)[text] {
		symbol := analyzer.valueSymbol(identifier)
		named[symbol] = append(named[symbol], identifier)
	}

	analyzer.mentions[asked] = named

	return named
}

// identifiersOf are the identifiers of a file by their text, read once.
func (analyzer *Analyzer) identifiersOf(file *shimast.SourceFile) map[string][]*shimast.Node {
	if known, found := analyzer.identifiers[file]; found {
		return known
	}

	named := map[string][]*shimast.Node{}

	var visit func(node *shimast.Node) bool

	visit = func(node *shimast.Node) bool {
		if node.Kind == shimast.KindIdentifier {
			named[node.Text()] = append(named[node.Text()], node)
		}

		node.ForEachChild(visit)

		return false
	}
	visit(file.AsNode())

	analyzer.identifiers[file] = named

	return named
}
