package analyze

import (
	"slices"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	shimast "github.com/microsoft/typescript-go/shim/ast"
)

// An object literal that only variables of its own function name is out of reach for all other
// code: no call, no getter and nothing that runs during an await can change it.

// holderName is a variable that holds an object of this function.
type holderName struct {
	symbol *shimast.Symbol
	// isAround is set when the object stands somewhere in the one of the variable.
	isAround bool
}

// isLocallyMade reports whether an object or an array literal goes only into such variables.
func (prover *prover) isLocallyMade(literal *shimast.Node) bool {
	name := prover.analyzer.namedBy(literal)

	return name.symbol != nil && hasPlainParts(literal) && prover.isLocalName(name)
}

// hasPlainParts reports whether a literal is a list, or has only values under names and the
// values of other objects: no code gets it as its this.
func hasPlainParts(literal *shimast.Node) bool {
	return literal.Kind == shimast.KindArrayLiteralExpression ||
		literal.Kind == shimast.KindObjectLiteralExpression && all(literal.Properties(), hasPlainName)
}

func hasPlainName(property *shimast.Node) bool {
	switch property.Kind {
	case shimast.KindPropertyAssignment, shimast.KindShorthandPropertyAssignment:
		return property.Name().Kind != shimast.KindComputedPropertyName
	default:
		return property.Kind == shimast.KindSpreadAssignment
	}
}

// namedBy is the variable that gets the value of an expression under its own type, by itself
// or as a part of another object. It names none when the value goes anywhere else, too.
func (analyzer *Analyzer) namedBy(expression *shimast.Node) holderName {
	whole, isPlain := wholeLiteral(expression)
	name := holderName{symbol: nil, isAround: whole != expression}
	child := outside(whole)

	parent := child.Parent

	switch {
	case !isPlain, parent == nil, placeOf(whole) != child:
	case parent.Kind == shimast.KindVariableDeclaration && parent.Initializer() == child &&
		parent.Name().Kind == shimast.KindIdentifier:
		name.symbol = parent.Symbol()
	case parent.Kind == shimast.KindBinaryExpression && !isAssignedTarget(child):
		return analyzer.assignedHolder(parent, name)
	default:
	}

	return name
}

// wholeLiteral is the outermost literal of which an expression is a part, or the expression
// itself, and whether each literal on the way has only plain parts.
func wholeLiteral(expression *shimast.Node) (*shimast.Node, bool) {
	for {
		child := outside(expression)

		parent := child.Parent

		around := literalAround(child, parent)
		if around == nil {
			return expression, true
		}

		if placeOf(expression) != child || !hasPlainParts(around) {
			return expression, false
		}

		expression = around
	}
}

// assignedHolder is the variable that an assignment with a statement of its own gives a value.
func (analyzer *Analyzer) assignedHolder(assignment *shimast.Node, name holderName) holderName {
	assigned := assignment.AsBinaryExpression().Left
	if !isAssignedTarget(assigned) || !isWholeStatement(assignment) {
		return name
	}

	holder := holderOf(assigned)
	if holder.Kind != shimast.KindIdentifier {
		return name
	}

	symbol := analyzer.checker.GetSymbolAtLocation(holder)

	if isMemberAccess(assigned) {
		name.isAround = true

		if symbol == nil || skipOuter(assigned.Expression()) != holder || !analyzer.holdsOwnObjects(symbol) {
			return name
		}
	}

	name.symbol = symbol

	return name
}

// holdsOwnObjects reports whether a variable holds only objects and arrays that its function
// writes for it. What is stored in another one can be read through a name that is not seen here.
func (analyzer *Analyzer) holdsOwnObjects(symbol *shimast.Symbol) bool {
	if known, found := analyzer.ownObjects[symbol]; found {
		return known
	}

	uses, isInside := analyzer.usesInOwnFunction(symbol)
	analyzer.ownObjects[symbol] = isInside && !isLoopVariable(symbol.ValueDeclaration()) &&
		isOwnObject(symbol.ValueDeclaration().Initializer()) && all(uses, func(use *shimast.Node) bool {
		return !isReplaced(use) || isOwnObject(outside(use).Parent.AsBinaryExpression().Right)
	})

	return analyzer.ownObjects[symbol]
}

// isLoopVariable reports whether a declaration gets its values from a for...of or for...in loop.
func isLoopVariable(declaration *shimast.Node) bool {
	around := declaration.Parent.Parent

	return around.Kind == shimast.KindForOfStatement || around.Kind == shimast.KindForInStatement
}

// isOwnObject reports whether a variable that gets a value, or none, holds no object that
// another name has.
func isOwnObject(value *shimast.Node) bool {
	return value == nil || isMadeInitializer(value) && hasPlainParts(skipOuter(value))
}

// literalAround is the literal in which an expression is the value of a property or an
// element, or nil.
func literalAround(child, parent *shimast.Node) *shimast.Node {
	switch {
	case parent == nil:
		return nil
	case parent.Kind == shimast.KindArrayLiteralExpression:
		return parent
	case parent.Kind == shimast.KindPropertyAssignment && parent.Initializer() == child,
		parent.Kind == shimast.KindShorthandPropertyAssignment && parent.Name() == child:
		return parent.Parent
	default:
		return nil
	}
}

// holderOf is what a chain of members is read from.
func holderOf(expression *shimast.Node) *shimast.Node {
	holder := skipOuter(expression)
	for isMemberAccess(holder) {
		holder = skipOuter(holder.Expression())
	}

	return holder
}

// isWholeStatement reports whether nothing takes the value of an expression.
func isWholeStatement(expression *shimast.Node) bool {
	parent := outside(expression).Parent

	return parent != nil && parent.Kind == shimast.KindExpressionStatement
}

// isLocalName reports whether a variable, and every one that gets its value, is named only in
// the function that declares it, and gives its value to nobody else.
func (prover *prover) isLocalName(first holderName) bool {
	if known, found := prover.localNames[first]; found {
		return known
	}

	names, isLocal := prover.analyzer.namesOfObject(first)

	// When it is not, the names behind it can still be.
	prover.localNames[first] = isLocal
	for _, name := range names {
		prover.localNames[name] = true
	}

	return isLocal
}

// namesOfObject are a variable and all that get its value, directly or through another one, or
// false when somebody else gets it.
func (analyzer *Analyzer) namesOfObject(first holderName) ([]holderName, bool) {
	names, met := []holderName{first}, map[holderName]bool{first: true}

	for position := settings.FirstElement; position < len(names); position++ {
		aliases, isKept := analyzer.aliasesOf(names[position])
		if !isKept {
			return nil, false
		}

		names = append(names, slices.DeleteFunc(aliases, func(alias holderName) bool {
			isMet := met[alias]
			met[alias] = true

			return isMet
		})...)
	}

	return names, true
}

// calledHolderOf is holderOf that also goes through the calls of methods: list.at(0) gives a
// part of the list (partRead).
func calledHolderOf(expression *shimast.Node) *shimast.Node {
	holder := holderOf(expression)
	for holder.Kind == shimast.KindCallExpression {
		called := skipOuter(holder.Expression())
		if !isMemberAccess(called) {
			break
		}

		holder = holderOf(called)
	}

	return holder
}

// changesOwnList reports whether a call runs a method that changes an array which only variables
// of the function name.
func (prover *prover) changesOwnList(call *shimast.Node) bool {
	callee := calleeOf(call)
	if call.Kind != shimast.KindCallExpression || !isMemberAccess(callee) {
		return false
	}

	name, known := prover.analyzer.accessedName(callee)

	return (!known || slices.Contains(arrayWriters(), name)) && prover.namesLocal(callee.Expression())
}

// namesLocal reports whether an expression is a variable that can hold an object literal that
// only variables name, or a member of one, also through a method. No other expression gives such
// an object.
func (prover *prover) namesLocal(expression *shimast.Node) bool {
	holder := calledHolderOf(expression)
	if holder.Kind != shimast.KindIdentifier {
		return false
	}

	symbol := prover.symbolOf(holder)

	return prover.localNames[holderName{symbol: symbol, isAround: false}] ||
		prover.localNames[holderName{symbol: symbol, isAround: true}]
}

// aliasesOf are the variables that get the object of a variable, and whether every use of it
// stands in its own function and gives the object to nobody else.
func (analyzer *Analyzer) aliasesOf(name holderName) ([]holderName, bool) {
	uses, isInside := analyzer.usesInOwnFunction(name.symbol)
	if !isInside {
		return nil, false
	}

	var aliases []holderName

	for _, use := range uses {
		alias, isKept := analyzer.goesTo(use, name)
		if !isKept {
			return nil, false
		}

		if alias.symbol != nil {
			aliases = append(aliases, alias)
		}
	}

	return aliases, true
}

// usesInOwnFunction are the uses of a variable of a function, or false when it is none, or when
// another function uses it.
func (analyzer *Analyzer) usesInOwnFunction(symbol *shimast.Symbol) ([]*shimast.Node, bool) {
	declaration := symbol.ValueDeclaration()
	if declaration == nil || declaration.Kind != shimast.KindVariableDeclaration ||
		len(symbol.Declarations()) != singleArgument || functionAround(declaration) == nil {
		return nil, false
	}

	uses := analyzer.usesIn(sourceFileOf(declaration)).places[symbol]

	return uses, all(uses, func(use *shimast.Node) bool { return functionAround(use) == functionAround(declaration) })
}

// goesTo is the variable to which a use of another one gives the object, when it does, and
// whether nobody else gets it.
func (analyzer *Analyzer) goesTo(use *shimast.Node, name holderName) (holderName, bool) {
	if name.isAround {
		return analyzer.partGoesTo(use)
	}

	if alias := analyzer.namedBy(use); alias.symbol != nil {
		return alias, true
	}

	return holderName{symbol: nil, isAround: false}, isReplaced(use) || isCopied(use) || analyzer.givesNoName(use) &&
		(!isSteppedThrough(use) || analyzer.isArrayReceiver(analyzer.checker.GetTypeAtLocation(use)))
}

// partGoesTo is goesTo for the object that a part of the variable holds.
func (analyzer *Analyzer) partGoesTo(use *shimast.Node) (holderName, bool) {
	none := holderName{symbol: nil, isAround: false}

	read, isSeen := analyzer.partRead(use)
	if !isSeen || !analyzer.canBeObject(read) {
		return none, isSeen
	}

	if alias := analyzer.namedBy(read); alias.symbol != nil {
		alias.isAround = true

		return alias, true
	}

	parent := outside(read).Parent

	return none, isReplaced(read) || parent.Kind == shimast.KindReturnStatement ||
		parent.Kind == shimast.KindExpressionStatement
}

// partRead is what a use of a variable reads from its object: the last of a chain of members
// and calls of methods. No method gives a part to a function of the project.
func (analyzer *Analyzer) partRead(use *shimast.Node) (*shimast.Node, bool) {
	read := use

	for {
		next, isSeen := analyzer.nextRead(read)
		if next == nil {
			return read, isSeen
		}

		read = next
	}
}

// nextRead is the member that an expression reads of what it is given, or the call of a method,
// or nil at the end of the chain. It is false for a method that can give a part to a function.
func (analyzer *Analyzer) nextRead(read *shimast.Node) (*shimast.Node, bool) {
	child := outside(read)

	member := child.Parent
	if member == nil || !isMemberAccess(member) || member.Expression() != child {
		return nil, true
	}

	call := callOf(member)
	if call == nil || call.Kind == shimast.KindNewExpression {
		return member, true
	}

	if call.Kind != shimast.KindCallExpression || !analyzer.givesNoName(read) ||
		slices.ContainsFunc(call.Arguments(), analyzer.isCallable) {
		return nil, false
	}

	return call, true
}

// isReplaced reports whether a use of a variable only gives it another value.
func isReplaced(use *shimast.Node) bool {
	child := outside(use)

	parent := child.Parent

	return isAssignedTarget(child) && isWholeStatement(parent)
}

// isCopied reports whether only the fields of an object are read: { ...item }.
func isCopied(use *shimast.Node) bool {
	parent := outside(use).Parent

	return parent != nil && parent.Kind == shimast.KindSpreadAssignment
}

// isSteppedThrough reports whether the iterator of an object runs: [...prices].
func isSteppedThrough(use *shimast.Node) bool {
	parent := outside(use).Parent

	return parent != nil && (parent.Kind == shimast.KindSpreadElement || parent.Kind == shimast.KindForOfStatement)
}
