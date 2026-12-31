package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// trapEffects are the effects of a trap of a Proxy on the object whose member
// is used: a trap gets that object as its target and the proxy as its receiver,
// so as arguments. A trap that writes gets the value, too.
func (analyzer *Analyzer) trapEffects(trap *shimast.Node) *functionEffects {
	effects := anyEffects()
	if trap == nil {
		effects.receiver = anyEffect()
		effects.receiver.written = true

		return effects
	}

	known, writes := analyzer.effectsOf(trap), slices.Contains(valueTraps(), nameOfTrap(trap))
	effects.receiver, effects.further = known.further, noEffect()

	if writes {
		// A rest parameter and the name arguments give the trap the value, too.
		effects.further = known.further
	}

	for position, effect := range known.parameters {
		if writes && position == trappedValuePosition {
			effects.further = effects.further.joined(effect)
		} else {
			effects.receiver = effects.receiver.joined(effect)
		}
	}

	return effects
}

// nameOfTrap is the name under which a function is written into a handler.
func nameOfTrap(trap *shimast.Node) string {
	if placed := outerParent(trap); trap.Kind != shimast.KindMethodDeclaration && placed.parent != nil {
		return nameOfMember(placed.parent)
	}

	return nameOfMember(trap)
}

// The traps of a Proxy that get a value which is written get it at
// trappedValuePosition. readingTrap gives the value of a member.
const (
	trappedValuePosition = 2
	readingTrap          = getMethod
)

func valueTraps() []string { return []string{setMethod, definePropertyMethod} }

// writingTraps run where a member is written, and no other one.
func writingTraps() []string {
	return append(valueTraps(), deletePropertyMethod, setPrototypeMethod, preventExtensionsMethod)
}

// collectTraps adds the functions of the handler a Proxy gets: they run where
// a member of any name is used. A handler that does not show its functions can
// have every trap.
func (analyzer *Analyzer) collectTraps(arguments []*shimast.Node) {
	if len(arguments) <= singleArgument {
		return
	}

	index, handler := analyzer.effects.members, skipOuter(arguments[singleArgument])

	traps, shown := analyzer.trapsOf(handler)
	if shown && len(traps) == settings.EmptyLength {
		return
	}

	hidden := trapMember(nil)
	if shown {
		hidden = givenMember()
	}

	for _, kind := range []memberKind{calledMember, getterMember, setterMember} {
		index.add(anyName, kind, hidden)
	}

	for _, trap := range traps {
		analyzer.collectTrap(trap)
	}
}

func (analyzer *Analyzer) collectTrap(trap *shimast.Node) {
	index := analyzer.effects.members
	index.add(anyName, setterMember, trapMember(trap))

	if !slices.Contains(writingTraps(), nameOfTrap(trap)) {
		index.add(anyName, getterMember, trapMember(trap))
		index.add(anyName, calledMember, trapMember(trap))
	}

	if nameOfTrap(trap) == readingTrap && !analyzer.givesMember(trap) {
		index.add(anyName, calledMember, unknownMember())
	}
}

// trapsOf are the functions of a handler, and false when it does not show them
// all.
func (*Analyzer) trapsOf(handler *shimast.Node) ([]*shimast.Node, bool) {
	if handler.Kind != shimast.KindObjectLiteralExpression {
		return nil, false
	}

	traps := make([]*shimast.Node, settings.EmptyLength, len(handler.Properties()))

	for _, property := range handler.Properties() {
		trap := property
		if property.Kind == shimast.KindPropertyAssignment {
			trap = skipOuter(property.Initializer())
		}

		if !isTrapFunction(trap) || nameOfTrap(trap) == anyName {
			return nil, false
		}

		traps = append(traps, trap)
	}

	return traps, true
}

func isTrapFunction(function *shimast.Node) bool {
	return function.Kind == shimast.KindMethodDeclaration || function.Kind == shimast.KindArrowFunction ||
		function.Kind == shimast.KindFunctionExpression
}

// givesMember reports whether a trap that reads a member gives the one the
// target has: every return is Reflect.get with the parameters of the trap.
func (analyzer *Analyzer) givesMember(trap *shimast.Node) bool {
	if trap.Body().Kind != shimast.KindBlock {
		return analyzer.forwards(trap, trap.Body())
	}

	forwarded := true

	var visit func(node *shimast.Node) bool

	visit = func(node *shimast.Node) bool {
		if node.Kind == shimast.KindReturnStatement {
			forwarded = forwarded && node.Expression() != nil && analyzer.forwards(trap, node.Expression())
		}

		return !shimast.IsFunctionLike(node) && node.ForEachChild(visit)
	}
	trap.Body().ForEachChild(visit)

	return forwarded
}

// forwards reports whether an expression in a trap does what the code would do
// without the trap: it calls the function of Reflect with the name of the trap
// and the parameters of the trap.
func (analyzer *Analyzer) forwards(trap, node *shimast.Node) bool {
	node = skipOuter(node)
	if node.Kind != shimast.KindCallExpression || writerName(calleeOf(node)) != nameOfTrap(trap) ||
		!analyzer.declaredInStandardLibrary(node) ||
		standardFunctionOf(analyzer.checker.GetResolvedSignature(node).Declaration()).owner != reflectNamespace {
		return false
	}

	parameters := trap.Parameters()

	for index, argument := range node.Arguments() {
		if index >= len(parameters) || !analyzer.isUnwrittenName(argument, parameters[index], trap) {
			return false
		}
	}

	return true
}

// isUnwrittenName reports whether an argument is a parameter of a trap that
// always has the value the trap got.
func (analyzer *Analyzer) isUnwrittenName(argument, parameter, trap *shimast.Node) bool {
	symbol := analyzer.valueSymbol(argument)
	if argument.Kind != shimast.KindIdentifier || symbol == nil || symbol.ValueDeclaration() != parameter ||
		parameter.Initializer() != nil || parameter.AsParameterDeclaration().DotDotDotToken != nil {
		return false
	}

	var writes func(node *shimast.Node) bool

	writes = func(node *shimast.Node) bool {
		return node.Kind == shimast.KindIdentifier && !isDeclarationName(node) &&
			analyzer.valueSymbol(node) == symbol && isWritten(node) || node.ForEachChild(writes)
	}

	return !trap.Body().ForEachChild(writes)
}

// isForwarded reports whether a call in a trap of a Proxy writes what code
// outside the trap writes: that code is found where it stands.
func (analyzer *Analyzer) isForwarded(node *shimast.Node) bool {
	trap := functionAround(node)
	if trap == nil || !isTrapFunction(trap) || !analyzer.forwards(trap, node) {
		return false
	}

	handler := outerParent(trap)
	if trap.Kind != shimast.KindMethodDeclaration {
		handler = outerParent(handler.parent)
	}

	return handler.parent != nil && handler.parent.Kind == shimast.KindObjectLiteralExpression &&
		analyzer.isHandler(handler.parent)
}

// isHandler reports whether an object literal is written as the handler of a
// Proxy.
func (analyzer *Analyzer) isHandler(literal *shimast.Node) bool {
	placed := outerParent(literal)

	return placed.parent != nil && placed.parent.Kind == shimast.KindNewExpression &&
		len(placed.parent.Arguments()) > singleArgument && placed.parent.Arguments()[singleArgument] == placed.child &&
		writerName(calleeOf(placed.parent)) == proxyClass && analyzer.declaredInStandardLibrary(placed.parent)
}
