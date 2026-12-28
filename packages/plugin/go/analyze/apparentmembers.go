package analyze

import (
	"cmp"
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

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
		{primitive: settings.NumberName, global: "Number"},
		{primitive: "boolean", global: booleanTypeName},
		{primitive: "bigint", global: bigIntegerTypeName},
		{primitive: "symbol", global: symbolTypeName},
	}
}

// iteratorName is how a type names the member that makes a value iterable.
const iteratorName = "Symbol.iterator"

// primitivesWith are the primitive types that TypeScript accepts for an object type, by their
// typeof: a string has the members of the interface String, so it fits { length: number }.
func (analyzer *Analyzer) primitivesWith(current *shape) []string {
	unnamed, known := unnamedMembers(current)
	if !known {
		return nil
	}

	var fitting []string

	for _, one := range wrappers() {
		// Of the primitive types, only a string has elements and an iterator.
		isElement := one.primitive == settings.StringName && slices.ContainsFunc(unnamed, isMemberOfText)
		if all(unnamed, func(member *shimast.Node) bool { return isElement && isMemberOfText(member) }) &&
			analyzer.hasMembers(one.global, current.fields, isElement) {
			fitting = append(fitting, one.primitive)
		}
	}

	return fitting
}

// hasMembers reports whether a global interface has every required field, and at least one of
// them when none is required: TypeScript refuses a value that shares nothing with the type.
func (analyzer *Analyzer) hasMembers(global string, fields []*field, isShared bool) bool {
	symbol := analyzer.checker.GetGlobalSymbol(global, shimast.SymbolFlagsInterface, nil)
	if symbol == nil {
		return false
	}

	declared := analyzer.checker.GetDeclaredTypeOfSymbol(symbol)

	for _, asked := range fields {
		isMember := !asked.private && analyzer.checker.GetPropertyOfType(declared, asked.name) != nil
		if !isMember && !asked.optional {
			return false
		}

		isShared = isShared || isMember
	}

	return isShared
}

// unnamedMembers are the members of an object type that its fields do not show, and whether
// all of them are known.
func unnamedMembers(current *shape) ([]*shimast.Node, bool) {
	if !current.open && current.indexed == nil {
		return nil, true
	}

	declaration := cmp.Or(current.declaration, current.written)
	if declaration != nil && isTypeAlias(declaration) {
		declaration = declaration.Type()
	}

	if !hasTypeMembers(declaration) {
		return nil, false
	}

	unnamed := slices.DeleteFunc(slices.Clone(declaration.Members()), func(member *shimast.Node) bool {
		return member.Name() != nil && member.Name().Kind != shimast.KindComputedPropertyName
	})

	return unnamed, len(unnamed) > settings.EmptyLength
}

func hasTypeMembers(declaration *shimast.Node) bool {
	return declaration != nil &&
		(declaration.Kind == shimast.KindInterfaceDeclaration || declaration.Kind == shimast.KindTypeLiteral)
}

// isMemberOfText reports whether every string has a member that is no named field: its
// characters under numbers, and its iterator.
func isMemberOfText(member *shimast.Node) bool {
	if member.Kind == shimast.KindIndexSignature {
		return member.Parameters()[settings.FirstElement].Type().Kind == shimast.KindNumberKeyword
	}

	return member.Name() != nil && nodeText(sourceFileOf(member), member.Name().Expression()) == iteratorName
}
