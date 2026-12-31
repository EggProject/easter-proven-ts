package analyze

import (
	"slices"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// The obligations of an object cover the objects in its fields, and a type or
// an object can lead back to itself: a tree whose node has a parent, a node
// that is stored in its own child. The recording ends where another object
// adds nothing to what is being recorded already.

// obligatedKind says which objects an obligatedObject stands for.
type obligatedKind int

const (
	// sameObject is one object.
	sameObject obligatedKind = iota
	// anyObject is every object that is stored where the shape is declared.
	anyObject
	// objectOfShape is an object of which only its shape is known.
	objectOfShape
	// unknownFields is an object of whose fields nothing is known.
	unknownFields
)

// obligatedObject is what the obligations of a declared shape are being
// recorded for.
type obligatedObject struct {
	declared *shape
	// identity is the object of sameObject.
	identity *identity
	// shape is the shape of objectOfShape.
	shape *shape
	kind  obligatedKind
}

// addsNoObligation reports whether an object needs no obligations of its own
// inside those that are being recorded. That holds for an object that is a part
// of itself, for one of which as little is known as of another one, and for one
// that still has the declared type since it was checked. The last one is a part
// of the hypotheses. An object that was changed through a weaker type is not.
func (prover *prover) addsNoObligation(declared *shape, object *objectValue) bool {
	if prover.obligating[sameObjectOf(declared, object)] {
		return true
	}

	if arbitrary := prover.arbitraryObject(declared, object); arbitrary != nil && prover.obligating[*arbitrary] {
		return true
	}

	return prover.obligating[everyObjectOf(declared)] && prover.keepsShape(declared, object)
}

// obligate records that the obligations of an object are being recorded, and
// returns what ends that.
func (prover *prover) obligate(declared *shape, object *objectValue) func() {
	entries := []obligatedObject{sameObjectOf(declared, object), everyObjectOf(declared)}
	if arbitrary := prover.arbitraryObject(declared, object); arbitrary != nil {
		entries = append(entries, *arbitrary)
	}

	added := make([]obligatedObject, settings.EmptyLength, len(entries))

	for _, entry := range entries {
		if !prover.obligating[entry] {
			prover.obligating[entry] = true
			added = append(added, entry)
		}
	}

	return func() {
		for _, entry := range added {
			delete(prover.obligating, entry)
		}
	}
}

func sameObjectOf(declared *shape, object *objectValue) obligatedObject {
	return obligatedObject{declared: declared, identity: object.identity, shape: nil, kind: sameObject}
}

func everyObjectOf(declared *shape) obligatedObject {
	return obligatedObject{declared: declared, identity: nil, shape: nil, kind: anyObject}
}

// arbitraryObject describes an object by its shape when nothing else is known
// about it, or returns nil. What is known about an object is known about a field
// that was read, so an object with a field that was read is not arbitrary.
func (prover *prover) arbitraryObject(declared *shape, object *objectValue) *obligatedObject {
	if object.merged != nil {
		return prover.arbitraryChoice(declared, object.choices())
	}

	current := prover.shapeNow(object)

	switch {
	case prover.showsFields(object):
		return nil
	case current == nil:
		return &obligatedObject{declared: declared, identity: nil, shape: nil, kind: unknownFields}
	case len(object.cache) > settings.EmptyLength:
		return nil
	default:
		return &obligatedObject{declared: declared, identity: nil, shape: current, kind: objectOfShape}
	}
}

// arbitraryChoice is arbitraryObject for an object that is one of several: they
// need the same description.
func (prover *prover) arbitraryChoice(declared *shape, choices []*objectValue) *obligatedObject {
	var common *obligatedObject

	for _, choice := range choices {
		current := prover.arbitraryObject(declared, choice)
		if current == nil || common != nil && *common != *current {
			return nil
		}

		common = current
	}

	return common
}

// keepsShape reports whether an object has the declared shape since it was
// checked, and no weaker reference could change it.
func (prover *prover) keepsShape(declared *shape, object *objectValue) bool {
	if object.merged != nil {
		return !slices.ContainsFunc(object.choices(), func(choice *objectValue) bool {
			return !prover.keepsShape(declared, choice)
		})
	}

	return prover.shapeNow(object) == declared
}

// keepsField reports whether a field of an object still has the declared type,
// because the object was checked and nothing has read or written the field since:
// proving it again would ask z3 for what the object already guarantees. A field
// that was read or written has a value of its own, and an object literal the
// values written in it, so those are proven. So is a condition the prover does
// not analyse: it stays CP200.
func (prover *prover) keepsField(declared *shape, object *objectValue, declaredField *field) bool {
	if object.merged != nil {
		return !slices.ContainsFunc(object.choices(), func(choice *objectValue) bool {
			return !prover.keepsField(declared, choice, declaredField)
		})
	}

	if object.isLiteral || object.undecided != "" || prover.shapeNow(object) != declared {
		return false
	}

	_, isRead := prover.cachedField(object, declaredField.name)

	return !isRead && prover.analyzer.isAnalysed(declaredField.shape)
}

// shapeNow is the shape an object has in the current epoch (orderedField), or
// nil when nothing is known about its fields.
func (prover *prover) shapeNow(object *objectValue) *shape {
	if object.identity.stale(prover.epoch) {
		return nil
	}

	if contract := object.identity.contractAt(prover.epoch); contract != nil {
		return contract
	}

	return object.shape
}

// showsFields reports whether the fields of an object are those written in its
// literal (orderedField).
func (prover *prover) showsFields(object *objectValue) bool {
	return !object.identity.stale(prover.epoch) && object.identity.contractAt(prover.epoch) == nil &&
		object.isLiteral && (!object.mutable || prover.epoch <= object.epoch || prover.followsWrites())
}
