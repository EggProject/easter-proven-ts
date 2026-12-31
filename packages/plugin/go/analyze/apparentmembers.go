package analyze

import (
	"cmp"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// wrapper is a global interface with the members of the values of a primitive type.
type wrapper struct {
	primitive string
	global    string
}

func wrappers() []wrapper {
	return []wrapper{
		{primitive: settings.StringName, global: stringTypeName},
		{primitive: settings.NumberName, global: numberObject},
		{primitive: primitiveBoolean, global: booleanTypeName},
		{primitive: bigIntegerName, global: bigIntegerTypeName},
		{primitive: symbolName, global: symbolTypeName},
	}
}

// askedMembers are the members that a value of an object type has.
type askedMembers struct {
	names map[string]bool
	// isIndexed is set for a type with elements under numbers.
	isIndexed bool
}

// primitivesWith are the primitive types that TypeScript accepts for an object type, by their
// typeof: a string has the members of the interface String, so it fits { length: number }.
func (analyzer *Analyzer) primitivesWith(current *shape) []string {
	return analyzer.primitivesHaving(analyzer.membersAskedBy(current))
}

// primitivesHaving are the primitive types whose values have the members that are asked for, or
// none where nobody can have them.
func (analyzer *Analyzer) primitivesHaving(asked *askedMembers) []string {
	if asked == nil {
		return nil
	}

	var fitting []string

	for _, one := range wrappers() {
		// Of the primitive types, only a string has elements under numbers.
		if (!asked.isIndexed || one.primitive == settings.StringName) && analyzer.hasMembers(one.global, asked) {
			fitting = append(fitting, one.primitive)
		}
	}

	return fitting
}

// hasMembers reports whether a global interface has every required member, and at least one of
// them when none is required: TypeScript refuses a value that shares nothing with the type.
func (analyzer *Analyzer) hasMembers(global string, asked *askedMembers) bool {
	symbol := analyzer.checker.GetGlobalSymbol(global, shimast.SymbolFlagsInterface, nil)
	if symbol == nil {
		return false
	}

	declared := analyzer.checker.GetDeclaredTypeOfSymbol(symbol)
	isShared := asked.isIndexed

	for name, isRequired := range asked.names {
		isMember := analyzer.checker.GetPropertyOfType(declared, name) != nil
		if !isMember && isRequired {
			return false
		}

		isShared = isShared || isMember
	}

	return isShared
}

// membersAskedBy are the members of an object type, or nil when no primitive value can have
// them. The compiler knows those that the fields of the shape do not show, such as an iterator
// or an index signature, also when they are inherited, merged or in an intersection.
func (analyzer *Analyzer) membersAskedBy(current *shape) *askedMembers {
	if current.open || current.indexed != nil {
		return analyzer.membersOfType(analyzer.typeOfShape(current))
	}

	asked := &askedMembers{names: map[string]bool{}, isIndexed: false}

	for _, one := range current.fields {
		if one.private {
			return nil
		}

		asked.names[one.name] = !one.optional
	}

	return asked
}

func (analyzer *Analyzer) typeOfShape(current *shape) *shimchecker.Type {
	node := cmp.Or(current.declaration, current.written)

	switch {
	case node == nil || isClass(node):
		return nil
	case node.Kind == shimast.KindInterfaceDeclaration:
		return analyzer.checker.GetDeclaredTypeOfSymbol(node.Symbol())
	case isTypeAlias(node):
		return analyzer.checker.GetTypeAtLocation(node.Type())
	default:
		return analyzer.checker.GetTypeAtLocation(node)
	}
}

func (analyzer *Analyzer) membersOfType(current *shimchecker.Type) *askedMembers {
	if current == nil || current.Flags()&shimchecker.TypeFlagsAny != noFlags ||
		len(analyzer.signaturesOf(current)) > settings.EmptyLength {
		return nil
	}

	asked := &askedMembers{names: map[string]bool{}, isIndexed: false}

	for _, indexed := range shimchecker.Checker_getIndexInfosOfType(analyzer.checker, current) {
		if indexed.KeyType().Flags()&shimchecker.TypeFlagsNumber == noFlags {
			return nil
		}

		asked.isIndexed = true
	}

	for _, member := range shimchecker.Checker_getPropertiesOfType(analyzer.checker, current) {
		asked.names[member.Name()] = member.Flags()&shimast.SymbolFlagsOptional == noFlags
	}

	return asked
}
