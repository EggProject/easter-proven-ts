package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

const changedOutside = "can be reached by another program, which can put a value into it that closes a cycle"

// changesOutside reports whether another program can close a cycle in the value of a
// variable of a module. It can have the value when it can name the variable, or when the
// program gives the value to it in another way (canPublish). It can change the value when
// the type of the variable lets it put an element into the list, or write one of the
// fields that a walk follows. A walk that starts in this program at such a variable has no
// check at its entry.
func (found *structures) changesOutside(symbol *shimast.Symbol, names []string) bool {
	declaration := symbol.ValueDeclaration()
	if declaration == nil || outerFunction(declaration) != nil ||
		declaration.Name() == nil || declaration.Name().Kind != shimast.KindIdentifier {
		return false
	}

	isReached := found.analyzer.isVisibleOutside(declaration) ||
		slices.ContainsFunc(found.analyzer.objectsOf(declaration.Name()), found.analyzer.canPublish)
	if !isReached {
		return false
	}

	return found.canBeWritten(shimchecker.Checker_getTypeOfSymbol(found.analyzer.checker, symbol), names)
}

// canBeWritten reports whether a type lets a program put an element into the list, or write
// one of the fields.
func (found *structures) canBeWritten(current *shimchecker.Type, names []string) bool {
	return found.analyzer.isWritableList(current) || slices.ContainsFunc(names, func(name string) bool {
		field := found.analyzer.checker.GetPropertyOfType(current, name)

		return field != nil && (!isReadonlyField(field) ||
			found.analyzer.isWritableList(shimchecker.Checker_getTypeOfSymbol(found.analyzer.checker, field)))
	})
}

// isWritableList reports whether a type can be an array and lets a program put elements
// into it.
func (analyzer *Analyzer) isWritableList(current *shimchecker.Type) bool {
	if current != nil && current.Flags()&shimchecker.TypeFlagsUnion != noFlags {
		return slices.ContainsFunc(current.Types(), analyzer.isWritableList)
	}

	return analyzer.mayHoldList(current) && analyzer.checker.GetPropertyOfType(current, pushMethod) != nil
}

// isReadonlyField reports whether every declaration of a field says readonly.
func isReadonlyField(field *shimast.Symbol) bool {
	isWritable := func(declaration *shimast.Node) bool {
		return declaration.ModifierFlags()&shimast.ModifierFlagsReadonly == noFlags
	}

	return len(field.Declarations()) > settings.EmptyLength && !slices.ContainsFunc(field.Declarations(), isWritable)
}
