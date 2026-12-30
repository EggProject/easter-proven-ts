package analyze

import (
	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// declareLoopInitializer binds the variables a for statement declares.
func (prover *prover) declareLoopInitializer(statement *shimast.Node) {
	if statement.Kind != shimast.KindForStatement {
		return
	}

	if initializer := statement.AsForStatement().Initializer; initializer != nil &&
		initializer.Kind == shimast.KindVariableDeclarationList {
		prover.declare(initializer)
	}
}

// executePart executes a statement, or evaluates an expression, that is a
// part of a statement the prover does not analyse. It returns false so that
// ForEachChild visits every part.
func (prover *prover) executePart(part *shimast.Node) bool {
	if isStatement(part) {
		prover.executeStatement(part)
	} else {
		prover.value(part)
	}

	return false
}

// declare binds the variables of a declaration list. A variable whose type
// is a contract gets an obligation for its initial value.
func (prover *prover) declare(list *shimast.Node) {
	for _, declaration := range list.AsVariableDeclarationList().Declarations.Nodes {
		prover.declareVariable(declaration)
	}
}

func (prover *prover) declareVariable(declaration *shimast.Node) {
	variable := declaration.AsVariableDeclaration()

	initial := unknownValue()
	if variable.Initializer != nil {
		initial = prover.value(variable.Initializer)
	}

	name := declaration.Name()
	if name.Kind != shimast.KindIdentifier {
		prover.declarePattern(variable, initial)

		return
	}

	symbol := prover.symbolOf(name)
	if symbol == nil {
		return
	}

	declared := anythingShape()
	if variable.Type != nil {
		declared = prover.analyzer.shapeOf(variable.Type)
		prover.obligateDeclared(variable, symbol, name.Text(), declared, initial)
	}

	if !isConstantDeclaration(declaration) || prover.unstable[name.Text()] {
		initial = prover.bound(initial, declared, name.Text())
	}

	prover.escape(name.Text(), initial)
	prover.state.set(symbol, initial)

	if variable.Initializer != nil {
		prover.notePartLength(symbol, variable.Initializer, initial)
	}
}

// declarePattern binds the names of a destructuring declaration. Its value
// is stored in a place of the declared type, which can be an alias without
// the contract.
func (prover *prover) declarePattern(variable *shimast.VariableDeclaration, initial value) {
	if variable.Type != nil {
		prover.exposeTo(prover.analyzer.shapeOf(variable.Type), initial)
	}

	prover.patternRun(variable.Name())
	prover.bindPattern(variable.Name(), initial)
	prover.bindLengths(variable, initial)
	prover.declaredPattern(variable, initial)
	prover.patternRun(variable.Name())
}

// bindLengths gives the names in const { length } = values the length of the list or of the text
// (https://tc39.es/ecma262/#sec-runtime-semantics-keyedbindinginitialization). The first
// name counts, because each further one can read the length after a default value has run code.
func (prover *prover) bindLengths(variable *shimast.VariableDeclaration, initial value) {
	pattern := variable.Name()
	if variable.Initializer == nil || initial.object != nil || initial.mayBeAbsent() ||
		pattern.Kind != shimast.KindObjectBindingPattern || len(pattern.Elements()) == settings.EmptyLength {
		return
	}

	element := pattern.Elements()[settings.FirstElement]
	if !readsLength(element) {
		return
	}

	name := element.Name()
	if symbol := prover.symbolOf(name); symbol != nil {
		prover.state.set(symbol, prover.lengthOf(name, variable.Initializer, initial))
	}
}

// readsLength reports whether an element of a pattern gives a variable the length of the object, and
// nothing else.
func readsLength(element *shimast.Node) bool {
	property := element.Name()
	if element.PropertyName() != nil {
		property = element.PropertyName()
	}

	name, _ := literalPropertyName(property)

	return name == lengthProperty && element.Name().Kind == shimast.KindIdentifier &&
		element.AsBindingElement().DotDotDotToken == nil && element.Initializer() == nil
}

// bound is a value stored in a binding that can be reassigned, or that is
// mentioned other than by reads (passed to a call, aliased, changed): a new
// array or object literal can from then on change, so after a call or a
// write only its declared type is known.
func (prover *prover) bound(initial value, declared *shape, name string) value {
	if initial.array != nil && !initial.array.mutable && (declared.kind != shapeArray || !declared.readonly) {
		initial.array = prover.boundArray(initial.array, declared, name)
	}

	if initial.object != nil && initial.object.isLiteral && !initial.object.mutable {
		mutable := *initial.object
		mutable.mutable, mutable.epoch, mutable.label = true, prover.epoch, name

		if declared.kind == shapeObject {
			mutable.shape = declared
		}

		initial.object = &mutable
	}

	return initial
}

// boundArray is an array that can change from now on: after a call or a
// write only its declared element type is known.
func (prover *prover) boundArray(handle *arrayHandle, declared *shape, name string) *arrayHandle {
	mutable := *handle
	mutable.mutable, mutable.fresh, mutable.epoch, mutable.label = true, false, prover.epoch, name

	if declared.kind == shapeArray {
		mutable.element = declared.element()
	}

	return &mutable
}

// obligateDeclared records the obligations of the initial value of a
// variable declared with a type.
func (prover *prover) obligateDeclared(
	variable *shimast.VariableDeclaration,
	symbol *shimast.Symbol,
	name string,
	declared *shape,
	initial value,
) {
	prover.declared[symbol] = declared

	if variable.Initializer == nil {
		return
	}

	prover.obligateShape(declared, initial, place{
		node:      variable.Initializer,
		target:    target("initial value of variable "+name, "", storesText+name, equalsText),
		path:      "",
		condition: nil,
		optional:  false,
		written:   false,
	})
}

func appendTerm(path []smt.Term, terms ...smt.Term) []smt.Term {
	extended := make([]smt.Term, len(path), len(path)+len(terms))
	copy(extended, path)

	return append(extended, terms...)
}
