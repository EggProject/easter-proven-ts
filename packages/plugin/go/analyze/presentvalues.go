package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// inferredPlace is a place whose declaration writes no type.
func (prover *prover) inferredPlace(name, stored *shimast.Node, what string) place {
	text := nodeText(prover.file, name)

	return place{
		node:      stored,
		target:    target(what+text, "", storesText+text, equalsText),
		path:      "",
		condition: nil,
		optional:  false,
		written:   false,
	}
}

func (prover *prover) inferredShape(name *shimast.Node) *shape {
	checker := prover.analyzer.checker

	return newShape(shapeUnsupported, checker.TypeToString(checker.GetTypeAtLocation(name)))
}

// obligateReassigned records that a variable whose declaration writes no type gets a value of its
// type, when other functions read it.
func (prover *prover) obligateReassigned(name *shimast.Node, stored value) {
	where := prover.inferredPlace(name, name.Parent, "value assigned to ")
	if prover.isReadElsewhere(name) && !isUntyped(prover.analyzer.checker.GetTypeOfSymbol(prover.symbolOf(name))) &&
		(stored.isUnchecked() || holdsAsserted(stored, map[visitedValue]bool{})) {
		prover.obligateUnknown(prover.inferredShape(name), where, where.target.what("")+uncheckedReason)

		return
	}

	prover.obligatePresent(name, stored, where)
}

// isReadElsewhere reports whether another function can read a variable: it relies on the type.
func (prover *prover) isReadElsewhere(name *shimast.Node) bool {
	symbol := prover.symbolOf(name)

	return symbol != nil && symbol.ValueDeclaration() != nil &&
		(isModuleVariable(symbol) || !within(symbol.ValueDeclaration(), prover.scope) ||
			slices.ContainsFunc(prover.nested[name.Text()], func(read *shimast.Node) bool {
				return prover.symbolOf(read) == symbol || read.Parent.Kind == shimast.KindShorthandPropertyAssignment &&
					prover.analyzer.checker.GetShorthandAssignmentValueSymbol(read.Parent) == symbol
			}))
}

// obligatePresent records that a value is there which other functions read by a type that no
// declaration writes, and that does not allow undefined.
func (prover *prover) obligatePresent(name *shimast.Node, stored value, where place) {
	if prover.isReadElsewhere(name) {
		prover.obligatePresentParts(prover.analyzer.checker.GetTypeOfSymbol(prover.symbolOf(name)), stored, where,
			map[presentPart]bool{})
	}
}

// presentPart is a part of a literal that obligatePresentParts has met, under the type it has there.
type presentPart struct {
	shown  *shimchecker.Type
	stored visitedValue
}

// obligatePresentParts is obligatePresent for a value and for all that a literal holds. A literal
// that names one object twice is walked once.
func (prover *prover) obligatePresentParts(
	shown *shimchecker.Type, stored value, where place, seen map[presentPart]bool,
) {
	checker := prover.analyzer.checker
	part := presentPart{shown: shown, stored: visitOf(stored)}

	switch {
	case shown == nil || isUntyped(shown) || prover.analyzer.mayBeUndefined(shown):
	case stored.mayBeAbsent():
		prover.record(where, smt.Not(absentTerm(stored)), absentOnly(stored), checker.TypeToString(shown))
	case !seen[part]:
		seen[part] = true

		prover.obligatePresentMembers(shown, stored, where, seen)
		prover.obligatePresentElements(shown, stored, where, seen)
	default:
	}
}

// obligatePresentMembers is obligatePresentParts for the members of an object literal.
func (prover *prover) obligatePresentMembers(
	shown *shimchecker.Type, stored value, where place, seen map[presentPart]bool,
) {
	if stored.object == nil || !stored.object.isLiteral {
		return
	}

	checker := prover.analyzer.checker

	for _, written := range stored.object.literal {
		if member := checker.GetPropertyOfType(shown, written.name); member != nil {
			prover.obligatePresentParts(checker.GetTypeOfSymbol(member), written.value,
				where.at("."+written.name, nil, false), seen)
		}
	}
}

// obligatePresentElements is obligatePresentParts for the elements of an array literal.
func (prover *prover) obligatePresentElements(
	shown *shimchecker.Type, stored value, where place, seen map[presentPart]bool,
) {
	if stored.array == nil || !stored.array.snapshot.literal {
		return
	}

	element := prover.analyzer.checker.GetNumberIndexType(shown)

	for _, part := range stored.array.snapshot.parts {
		if part.spread == nil {
			prover.obligatePresentParts(element, part.value, where.at(anyElementPath, nil, false), seen)
		}
	}
}
