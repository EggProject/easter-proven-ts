package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// A class of a JavaScript file declares a field with this.price = 1 in its constructor or a
// method. No member of the class says so, only its symbol does, and @type on the assignment
// is the type of the field.

// assignedMembers are the fields that only assignments to this declare in a class, in the
// order of the source.
func assignedMembers(class *shimast.Node) []*shimast.Symbol {
	if !isClassLike(class) || class.Symbol() == nil || !isJavaScriptFile(sourceFileOf(class)) {
		return nil
	}

	var assigned []*shimast.Symbol

	for member := range shimast.SymbolMembersOf(class.Symbol()).Values() {
		if member.Flags()&shimast.SymbolFlagsAssignment != noFlags &&
			!slices.ContainsFunc(member.Declarations(), func(declaration *shimast.Node) bool {
				return declaration.Kind != shimast.KindBinaryExpression
			}) {
			assigned = append(assigned, member)
		}
	}

	return assigned
}

// writtenOfAssigned is the type that @type gives to a field, or nil.
func writtenOfAssigned(member *shimast.Symbol) *shimast.Node {
	for _, assignment := range member.Declarations() {
		if assignment.Type() != nil {
			return assignment.Type()
		}
	}

	return nil
}

// firstStored is the value of the only assignment that declares a field, or nil.
func firstStored(member *shimast.Symbol) *shimast.Node {
	if len(member.Declarations()) != singleMember {
		return nil
	}

	return member.Declarations()[settings.FirstElement].AsBinaryExpression().Right
}

// assignedFields are the fields of assignedMembers with their types.
func (analyzer *Analyzer) assignedFields(class *shimast.Node) []*field {
	members := assignedMembers(class)
	fields := make([]*field, settings.EmptyLength, len(members))

	for _, member := range members {
		var resolved *shape

		stored := shimchecker.Checker_getTypeOfSymbol(analyzer.checker, member)

		switch written := writtenOfAssigned(member); {
		case written != nil:
			resolved = analyzer.shapeOf(written)
		case analyzer.scope != nil && analyzer.hidesArgument(stored, map[*shimchecker.Type]bool{}):
			resolved = newShape(shapeUnsupported, member.Name())
		default:
			resolved = analyzer.storedShape(stored, firstStored(member), member.Name())
		}

		fields = append(fields, &field{
			name: member.Name(), shape: resolved, optional: false, readonly: false, private: false,
			numeric: false, method: false, computed: false, inferred: writtenOfAssigned(member) == nil,
		})
	}

	return fields
}
