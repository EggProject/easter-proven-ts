package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// A new instance of a class fulfils what its class proves (isFulfilledByClass), also after it went
// through a variable that is assigned again, a condition or ??. The prover does not know which of
// the values such an expression has, so each value that it can have is proven on its own.

// valueSource is one expression that a value can come from.
type valueSource struct {
	expression *shimast.Node
	// isPresent marks a source of which null and undefined do not arrive: ?? takes another value
	// then, or TypeScript has narrowed the type of the variable.
	isPresent bool
}

// sourcesOf are the expressions of which a value that the prover does not analyse is one,
// without undefined where the place takes it. The expression of the place is the whole value: it
// says nothing about a part of it whose source is not known, and there are none then.
func (prover *prover) sourcesOf(stored value, where place) []valueSource {
	made := stored.source
	if made == nil && where.path == "" {
		made = where.node
	}

	if made == nil {
		return nil
	}

	whole := valueSource{expression: made, isPresent: false}

	return slices.DeleteFunc(prover.sourcesIn(whole, map[*shimast.Node]bool{}), func(source valueSource) bool {
		return where.optional && prover.isUndefinedName(source.expression)
	})
}

// sourcesIn are the expressions that a value can come from. seen are the variables that were
// asked already: a variable can get its own value again.
func (prover *prover) sourcesIn(source valueSource, seen map[*shimast.Node]bool) []valueSource {
	source.expression = skipOuter(source.expression)

	if source.isPresent && (source.expression.Kind == shimast.KindNullKeyword ||
		prover.isUndefinedName(source.expression)) {
		return nil
	}

	switch source.expression.Kind {
	case shimast.KindConditionalExpression:
		conditional := source.expression.AsConditionalExpression()

		return prover.sourcesInEach(seen,
			valueSource{expression: conditional.WhenTrue, isPresent: source.isPresent},
			valueSource{expression: conditional.WhenFalse, isPresent: source.isPresent})
	case shimast.KindBinaryExpression:
		binary := source.expression.AsBinaryExpression()

		switch binary.OperatorToken.Kind {
		case shimast.KindQuestionQuestionToken, shimast.KindQuestionQuestionEqualsToken,
			shimast.KindBarBarToken, shimast.KindBarBarEqualsToken:
			return prover.sourcesInEach(seen,
				valueSource{expression: binary.Left, isPresent: true},
				valueSource{expression: binary.Right, isPresent: source.isPresent})
		default:
		}
	case shimast.KindIdentifier:
		return prover.sourcesOfName(source, seen)
	default:
	}

	return []valueSource{source}
}

func (prover *prover) sourcesInEach(seen map[*shimast.Node]bool, sources ...valueSource) []valueSource {
	found := make([]valueSource, settings.EmptyLength, len(sources))
	for _, source := range sources {
		found = append(found, prover.sourcesIn(source, seen)...)
	}

	return found
}

// sourcesOfName are the sources of every value that a variable gets, or the name itself when one
// of them is not known.
func (prover *prover) sourcesOfName(name valueSource, seen map[*shimast.Node]bool) []valueSource {
	name.isPresent = name.isPresent || !prover.analyzer.canBeNothing(name.expression)

	symbol := prover.symbolOf(name.expression)
	if symbol == nil || !isPlainVariable(symbol.ValueDeclaration()) {
		return []valueSource{name}
	}

	if seen[symbol.ValueDeclaration()] {
		return nil
	}

	seen[symbol.ValueDeclaration()] = true

	stored, known := prover.storedIn(symbol.ValueDeclaration(), name.expression)
	if !known {
		return []valueSource{name}
	}

	sources := make([]valueSource, settings.EmptyLength, len(stored))
	for _, expression := range stored {
		sources = append(sources, valueSource{expression: expression, isPresent: name.isPresent})
	}

	return prover.sourcesInEach(seen, sources...)
}

// storedIn are the expressions whose values a variable gets, and false when one of its values has
// none, or when it can be read before it has one.
func (prover *prover) storedIn(declaration, use *shimast.Node) ([]*shimast.Node, bool) {
	initial := declaration.Initializer()
	if isConstantDeclaration(declaration) {
		return []*shimast.Node{initial}, initial != nil
	}

	assigned, known := prover.assignedTo(declaration)
	if initial != nil {
		return append(assigned, initial), known
	}

	return assigned, known && isAssignedBeforeUse(declaration, use)
}

// isPlainVariable reports whether a declaration is that of a variable with a name of its own,
// which no loop gives a value.
func isPlainVariable(declaration *shimast.Node) bool {
	if declaration == nil || declaration.Kind != shimast.KindVariableDeclaration ||
		declaration.Name().Kind != shimast.KindIdentifier {
		return false
	}

	return declaration.Initializer() != nil || !hasInitialValue(declaration)
}

// assignedTo are the expressions that are assigned to a variable, and false when a pattern or a
// loop gives it a value.
func (prover *prover) assignedTo(declaration *shimast.Node) ([]*shimast.Node, bool) {
	var assigned []*shimast.Node

	for _, stored := range prover.valuesOf(declaration) {
		if stored.isInitial {
			continue
		}

		if stored.expression == nil || stored.isElement {
			return nil, false
		}

		assigned = append(assigned, stored.expression)
	}

	return assigned, true
}

// isAssignedBeforeUse reports whether TypeScript has checked that a variable without an initial
// value has one where it is read. let money!: Money and a nested function are not checked.
func isAssignedBeforeUse(declaration, use *shimast.Node) bool {
	return declaration.AsVariableDeclaration().ExclamationToken == nil &&
		enclosingFunction(declaration) == enclosingFunction(use)
}

// canBeNothing reports whether TypeScript takes null or undefined for a value of an expression.
func (analyzer *Analyzer) canBeNothing(expression *shimast.Node) bool {
	return slices.ContainsFunc(typeParts(analyzer.checker.GetTypeAtLocation(expression)),
		func(part *shimchecker.Type) bool {
			return part.Flags()&(shimchecker.TypeFlagsNullable|shimchecker.TypeFlagsAnyOrUnknown) != noFlags
		})
}

func (prover *prover) isUndefinedName(expression *shimast.Node) bool {
	return expression.Kind == shimast.KindIdentifier && prover.isUndefinedIdentifier(expression)
}

// obligateSources records the conditions of an object type for each source of a value, or reports
// false when one of them is neither a new instance of a class nor a parameter.
func (prover *prover) obligateSources(declared *shape, sources []valueSource, where place) bool {
	values := make([]value, settings.EmptyLength, len(sources))

	for _, source := range sources {
		given, found := prover.instanceByClass(declared, source.expression)
		if !found {
			given, found = prover.parameterValue(source)
		}

		if !found {
			return false
		}

		values = append(values, given)
	}

	for _, given := range values {
		prover.obligateObject(declared, given, where)
	}

	return len(values) > settings.EmptyLength
}

// parameterValue is the object that a parameter holds, or false for another source and for a
// parameter that can hold nothing or another value.
func (prover *prover) parameterValue(source valueSource) (value, bool) {
	if source.expression.Kind != shimast.KindIdentifier {
		return unknownValue(), false
	}

	symbol := prover.symbolOf(source.expression)
	if symbol == nil || symbol.ValueDeclaration() == nil ||
		symbol.ValueDeclaration().Kind != shimast.KindParameter || prover.assigned[symbol.Name()] {
		return unknownValue(), false
	}

	held, found := prover.state.get(symbol)
	if !found || held.object == nil || held.mayBeAbsent() && !source.isPresent {
		return unknownValue(), false
	}

	held.absent = nil

	return held, true
}
