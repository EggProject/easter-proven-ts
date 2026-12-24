package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// memberKind is what runs a member function: a call, a read or a write.
type memberKind int

const (
	calledMember memberKind = iota
	getterMember
	setterMember
)

// memberFunction is a function of the project that a member of a class or of
// an object literal runs.
type memberFunction struct {
	// container is the class or the object literal.
	container *shimast.Node
	// declaration is the function, or nil when the member gets a value that
	// is not a function written in the project under a name.
	declaration *shimast.Node
	kind        memberKind
	static      bool
}

// calledEffects is what a call of a function of the project does. The
// signature TypeScript resolves shows only the type of the callee, so the
// functions that can be its value decide: a name that always stands for one
// function runs that function, a member can be every member of the project
// that can be in its place, and any other value counts as a function whose
// body is not visible.
func (analyzer *Analyzer) calledEffects(node, declaration *shimast.Node) *functionEffects {
	callee := calleeOf(node)

	switch callee.Kind {
	case shimast.KindPropertyAccessExpression, shimast.KindElementAccessExpression:
		return analyzer.memberEffects(callee, declaration)
	case shimast.KindSuperKeyword:
		return analyzer.effectsOf(declaration)
	default:
	}

	if node.Kind == shimast.KindNewExpression && analyzer.namesClass(callee) {
		return analyzer.effectsOf(declaration)
	}

	if function := analyzer.functionValue(callee); function != nil {
		return analyzer.effectsOf(function)
	}

	return analyzer.invisibleEffects(declaration)
}

// namesClass reports whether an expression is the name of a class
// declaration, which always stands for that class.
func (analyzer *Analyzer) namesClass(callee *shimast.Node) bool {
	if callee.Kind != shimast.KindIdentifier {
		return false
	}

	symbol := analyzer.withoutAlias(analyzer.checker.GetSymbolAtLocation(callee))

	return symbol != nil && symbol.ValueDeclaration() != nil &&
		symbol.ValueDeclaration().Kind == shimast.KindClassDeclaration
}

// memberEffects is what a call of a member does: of the member TypeScript
// resolves, and of every other one that can be in its place.
func (analyzer *Analyzer) memberEffects(callee, declaration *shimast.Node) *functionEffects {
	name, known := accessedName(callee)
	if !known {
		return analyzer.invisibleEffects(declaration)
	}

	effects := analyzer.effectsOf(declaration)
	expected := analyzer.checker.GetTypeAtLocation(callee.Expression())

	for _, member := range analyzer.standingFor(name, calledMember, expected) {
		switch member.declaration {
		case declaration:
		case nil:
			effects = effects.joined(analyzer.invisibleEffects(declaration))
		default:
			effects = effects.joined(analyzer.effectsOf(member.declaration))
		}
	}

	return effects
}

// accessorEffects is what reading or writing the member name of a value of
// a type runs: the accessors of the project that can be behind the name, or
// nil when there is none. An interface does not show whether a field is an
// accessor, so the name decides, not the declaration.
func (analyzer *Analyzer) accessorEffects(name string, kind memberKind, receiver *shimchecker.Type) *functionEffects {
	var effects *functionEffects

	for _, member := range analyzer.standingFor(name, kind, receiver) {
		found := analyzer.effectsOf(member.declaration)
		if effects != nil {
			found = effects.joined(found)
		}

		effects = found
	}

	return effects
}

// standingFor are the member functions of the project with a name whose
// class or object literal can stand where a value of the type expected is
// expected. TypeScript compares types by their structure, so this covers
// classes that extend the type, and classes and object literals that only
// look like it. The type arguments of a generic class are not known here, so
// a generic member always counts.
func (analyzer *Analyzer) standingFor(name string, kind memberKind, expected *shimchecker.Type) []memberFunction {
	var found []memberFunction

	for _, member := range analyzer.memberFunctions()[name] {
		if member.kind != kind {
			continue
		}

		actual := analyzer.containerType(member)
		if expected == nil || actual == nil || isGenericContainer(member.container) || holdsTypeParameters(expected) ||
			!analyzer.lacksProperty(actual, expected) && analyzer.checker.IsTypeAssignableTo(actual, expected) {
			found = append(found, member)
		}
	}

	return found
}

// lacksProperty reports whether an object type has no property that the
// object type expected requires, so that it is not assignable to it.
// TypeScript asks the same first, but keeps the answer for every pair of types
// it compared, which is most of the memory of a project with many classes that
// share a name. Like TypeScript, it leaves out private names: a class does not
// have the static ones of the class it extends.
func (analyzer *Analyzer) lacksProperty(actual, expected *shimchecker.Type) bool {
	if actual.Flags()&expected.Flags()&shimchecker.TypeFlagsObject == noFlags {
		return false
	}

	return slices.ContainsFunc(shimchecker.Checker_getPropertiesOfType(analyzer.checker, expected),
		func(property *shimast.Symbol) bool {
			return property.Flags()&shimast.SymbolFlagsOptional == noFlags && !hasPrivateName(property) &&
				analyzer.checker.GetPropertyOfType(actual, property.Name()) == nil
		})
}

func hasPrivateName(property *shimast.Symbol) bool {
	declaration := property.ValueDeclaration()

	return declaration != nil && declaration.Name() != nil && declaration.Name().Kind == shimast.KindPrivateIdentifier
}

// holdsTypeParameters reports whether a type has type arguments: the
// declared type of a generic class or interface has its own type parameters.
func holdsTypeParameters(current *shimchecker.Type) bool {
	symbol := current.Symbol()
	if symbol == nil {
		return false
	}

	return slices.ContainsFunc(symbol.Declarations(), isGenericContainer)
}

func isGenericContainer(container *shimast.Node) bool {
	switch container.Kind {
	case shimast.KindClassDeclaration, shimast.KindClassExpression, shimast.KindInterfaceDeclaration:
		return len(container.TypeParameters()) > settings.EmptyLength
	default:
		return false
	}
}

// containerType is the type of the values a member belongs to: the instances
// of a class, or the class itself for a static member.
func (analyzer *Analyzer) containerType(member memberFunction) *shimchecker.Type {
	container := member.container

	switch container.Kind {
	case shimast.KindClassDeclaration, shimast.KindClassExpression, shimast.KindInterfaceDeclaration:
		symbol := container.Symbol()
		if symbol == nil {
			return nil
		}

		if member.static {
			return shimchecker.Checker_getTypeOfSymbol(analyzer.checker, symbol)
		}

		return shimchecker.Checker_getDeclaredTypeOfSymbol(analyzer.checker, symbol)
	default:
		return analyzer.checker.GetTypeAtLocation(container)
	}
}

// memberFunctions are the member functions of the project by their names.
func (analyzer *Analyzer) memberFunctions() map[string][]memberFunction {
	if analyzer.effects.members != nil {
		return analyzer.effects.members
	}

	analyzer.effects.members = map[string][]memberFunction{}

	for _, file := range analyzer.program.SourceFiles() {
		if analyzer.isProjectFile(file) {
			analyzer.collectMembers(file.AsNode())
		}
	}

	return analyzer.effects.members
}

func (analyzer *Analyzer) collectMembers(node *shimast.Node) {
	if member, found := analyzer.memberFunctionOf(node); found {
		analyzer.addMember(nameOfMember(node), member)
	}

	if node.Kind == shimast.KindBinaryExpression &&
		node.AsBinaryExpression().OperatorToken.Kind == shimast.KindEqualsToken {
		analyzer.collectWrittenMember(node.AsBinaryExpression())
	}

	if node.Kind == shimast.KindCallExpression {
		analyzer.collectAssignedMembers(node)
	}

	node.ForEachChild(func(child *shimast.Node) bool {
		analyzer.collectMembers(child)

		return false
	})
}

func (analyzer *Analyzer) addMember(name string, member memberFunction) {
	if name != "" {
		analyzer.effects.members[name] = append(analyzer.effects.members[name], member)
	}
}

// collectWrittenMember adds the function that object.name = value puts in the
// place of a member. Under a name that is not written there it can be any
// member of the object: it is added under every name of the type.
func (analyzer *Analyzer) collectWrittenMember(assignment *shimast.BinaryExpression) {
	target := skipOuter(assignment.Left)
	if target.Kind != shimast.KindPropertyAccessExpression && target.Kind != shimast.KindElementAccessExpression ||
		!analyzer.isCallable(assignment.Right) {
		return
	}

	member := memberFunction{
		container: target.Expression(), declaration: analyzer.functionValue(assignment.Right), kind: calledMember,
		static: false,
	}

	if name, known := accessedName(target); known {
		analyzer.addMember(name, member)

		return
	}

	for _, property := range shimchecker.Checker_getPropertiesOfType(
		analyzer.checker, analyzer.checker.GetTypeAtLocation(target.Expression())) {
		analyzer.addMember(property.Name(), member)
	}
}

// collectAssignedMembers adds the functions Object.assign(object, { name:
// value }) puts in the place of members of the object.
func (analyzer *Analyzer) collectAssignedMembers(node *shimast.Node) {
	callee := calleeOf(node)
	if callee.Kind != shimast.KindPropertyAccessExpression || callee.Name().Text() != assignMethod ||
		len(node.Arguments()) == settings.EmptyLength {
		return
	}

	target := node.Arguments()[settings.FirstElement]

	for _, source := range node.Arguments()[singleArgument:] {
		analyzer.collectAssignedFrom(target, source)
	}
}

func (analyzer *Analyzer) collectAssignedFrom(target, source *shimast.Node) {
	current := analyzer.checker.GetTypeAtLocation(source)

	for _, property := range shimchecker.Checker_getPropertiesOfType(analyzer.checker, current) {
		if analyzer.isCallableType(shimchecker.Checker_getTypeOfSymbol(analyzer.checker, property)) {
			analyzer.addMember(property.Name(), memberFunction{
				container: target, declaration: nil, kind: calledMember, static: false,
			})
		}
	}
}

// memberFunctionOf is the function a member of a class or an object literal
// runs, or false for a node that is no such member. The value of a field is
// taken only when it is written there or names a function: another value can
// be called too, and has no declaration.
func (analyzer *Analyzer) memberFunctionOf(node *shimast.Node) (memberFunction, bool) {
	member := memberFunction{container: node.Parent, declaration: node, kind: calledMember, static: isStatic(node)}

	switch node.Kind {
	case shimast.KindMethodDeclaration:
		return member, node.Body() != nil
	case shimast.KindGetAccessor:
		member.kind = getterMember

		return member, node.Body() != nil
	case shimast.KindSetAccessor:
		member.kind = setterMember

		return member, node.Body() != nil
	case shimast.KindPropertyDeclaration, shimast.KindPropertyAssignment:
		if node.Initializer() == nil || isLiteralValue(node.Initializer()) {
			return member, false
		}

		member.declaration = analyzer.functionValue(node.Initializer())

		return member, true
	case shimast.KindShorthandPropertyAssignment:
		member.declaration = analyzer.functionOfSymbol(analyzer.checker.GetShorthandAssignmentValueSymbol(node))

		return member, true
	default:
		return member, false
	}
}

// isLiteralValue reports whether an expression is written as a value that
// cannot be called.
func isLiteralValue(node *shimast.Node) bool {
	switch skipOuter(node).Kind {
	case shimast.KindNumericLiteral, shimast.KindStringLiteral, shimast.KindNoSubstitutionTemplateLiteral,
		shimast.KindTemplateExpression, shimast.KindTrueKeyword, shimast.KindFalseKeyword, shimast.KindNullKeyword,
		shimast.KindArrayLiteralExpression, shimast.KindObjectLiteralExpression:
		return true
	default:
		return false
	}
}

func isStatic(node *shimast.Node) bool {
	return node.ModifierFlags()&shimast.ModifierFlagsStatic != noFlags
}

// nameOfMember is the name of a member, or "" for a computed one.
func nameOfMember(node *shimast.Node) string {
	name := node.Name()
	if name == nil {
		return ""
	}

	switch name.Kind {
	case shimast.KindIdentifier, shimast.KindPrivateIdentifier:
		return name.Text()
	case shimast.KindStringLiteral, shimast.KindNumericLiteral, shimast.KindNoSubstitutionTemplateLiteral:
		return nameText(name)
	default:
		return ""
	}
}

// functionValue is the function an expression stands for: one written there,
// or one it names; nil for any other value.
func (analyzer *Analyzer) functionValue(node *shimast.Node) *shimast.Node {
	node = skipOuter(node)

	switch node.Kind {
	case shimast.KindArrowFunction, shimast.KindFunctionExpression:
		return node
	case shimast.KindIdentifier:
		return analyzer.functionOfSymbol(analyzer.checker.GetSymbolAtLocation(node))
	default:
		return nil
	}
}

// functionOfSymbol is the function a name always stands for: a function
// declaration, or a constant that a function is written into.
func (analyzer *Analyzer) functionOfSymbol(symbol *shimast.Symbol) *shimast.Node {
	symbol = analyzer.withoutAlias(symbol)
	if symbol == nil || symbol.ValueDeclaration() == nil {
		return nil
	}

	switch symbol.ValueDeclaration().Kind {
	case shimast.KindFunctionDeclaration:
		return analyzer.implementationOf(symbol)
	case shimast.KindVariableDeclaration:
		return analyzer.functionInConstant(symbol.ValueDeclaration())
	default:
		return nil
	}
}

// implementationOf is the declaration of a function that has the body: it
// comes after its overloads.
func (analyzer *Analyzer) implementationOf(symbol *shimast.Symbol) *shimast.Node {
	for _, implementation := range symbol.Declarations() {
		if implementation.Kind == shimast.KindFunctionDeclaration && analyzer.visibleBody(implementation) {
			return implementation
		}
	}

	return nil
}

// functionInConstant is the function written into a constant of the project,
// or nil.
func (analyzer *Analyzer) functionInConstant(declaration *shimast.Node) *shimast.Node {
	if !isConstantDeclaration(declaration) || declaration.Initializer() == nil ||
		!analyzer.isProjectFile(sourceFileOf(declaration)) {
		return nil
	}

	function := skipOuter(declaration.Initializer())
	if function.Kind == shimast.KindArrowFunction || function.Kind == shimast.KindFunctionExpression {
		return function
	}

	return nil
}

// withoutAlias is the symbol an import names.
func (analyzer *Analyzer) withoutAlias(symbol *shimast.Symbol) *shimast.Symbol {
	if symbol != nil && symbol.Flags()&shimast.SymbolFlagsAlias != noFlags {
		return analyzer.checker.SkipAlias(symbol)
	}

	return symbol
}
