package analyze

import (
	"slices"
	"strconv"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// This file is the one list of the fields and elements that a loop writes, for every
// question whether a path such as box.lines gives the same value in the next round. One
// place has several spellings, box.lines, box["lines"] and box[name], so both sides are
// compared by the key that they name, and not by the kind of their syntax.

// writtenKey is the key of a member that an access names.
type writtenKey struct {
	// name is the written name of a field.
	name string
	// isElement says that the key is a number, such as that of an element of a list.
	isElement bool
	// isUnknown says that the key is calculated and can be every one.
	isUnknown bool
}

// canBe reports whether two keys can name one member.
func (key writtenKey) canBe(other writtenKey) bool {
	return key.isUnknown || other.isUnknown ||
		key.isElement == other.isElement && (key.isElement || key.name == other.name)
}

// keyOf is the key that an access such as box.lines, box["lines"] or rows[index] names. A
// written text that is a number names the element.
func (analyzer *Analyzer) keyOf(access *shimast.Node) writtenKey {
	const bitsOfFloat64 = 64

	key := writtenKey{name: "", isElement: false, isUnknown: false}

	if name := accessedName(access); name != nil {
		key.name = name.Text()
		_, parseError := strconv.ParseFloat(key.name, bitsOfFloat64)
		key.isElement = parseError == nil
	} else {
		key.isElement = analyzer.givesNumber(skipOuter(access.AsElementAccessExpression().ArgumentExpression))
		key.isUnknown = !key.isElement
	}

	return key
}

// writtenPlace is a field or an element that the loop gives another value.
type writtenPlace struct {
	// access is the expression that is written.
	access *shimast.Node
	// object is the expression of the object, or nil when the code does not show it.
	object *shimast.Node
	key    writtenKey
	// isNumber says that the place has the type of a number, although the value that it gets
	// can be a text, a list or an object.
	isNumber bool
}

// writes records a field or an element that is written or deleted. A number that replaces a
// number is no limit that moves away: the prover reads its value itself.
func (found *growth) writes(access *shimast.Node) {
	isNumber := hasFixedSize(found.analyzer.checker.GetTypeAtLocation(access))
	if isNumber && found.analyzer.getsFixedSize(access) {
		return
	}

	found.written = append(found.written, writtenPlace{
		access: access, object: access.Expression(), key: found.analyzer.keyOf(access), isNumber: isNumber,
	})
}

// getsFixedSize reports whether the value that a place gets has a fixed size too, below
// every assertion. What an object inherits can stand where a field was deleted.
func (analyzer *Analyzer) getsFixedSize(target *shimast.Node) bool {
	target = withOuter(target)

	switch write := target.Parent; write.Kind {
	case shimast.KindPrefixUnaryExpression, shimast.KindPostfixUnaryExpression:
		return true
	case shimast.KindBinaryExpression:
		return !isDefaultInPattern(write) && analyzer.isFixedSize(write.AsBinaryExpression().Right)
	case shimast.KindArrayLiteralExpression:
		value := listedValue(write, target)

		return value != nil && analyzer.isFixedSize(value)
	default:
		return false
	}
}

func (analyzer *Analyzer) isFixedSize(value *shimast.Node) bool {
	return hasFixedSize(analyzer.checker.GetTypeAtLocation(skipOuter(value))) && !analyzer.canBeObject(value)
}

// listedValue is the value that a target in [first, second] = [second, first] gets, or nil
// when no list stands on the right side.
func listedValue(pattern, target *shimast.Node) *shimast.Node {
	given := assignedValue(pattern)
	if given == nil || skipOuter(given).Kind != shimast.KindArrayLiteralExpression {
		return nil
	}

	position := slices.Index(pattern.AsArrayLiteralExpression().Elements.Nodes, target)
	values := skipOuter(given).AsArrayLiteralExpression().Elements.Nodes

	if position < settings.FirstElement || position >= len(values) || slices.ContainsFunc(values, isSpread) {
		return nil
	}

	return values[position]
}

// isWritten reports whether the loop can give the field or the element of an access another
// value. A key that is calculated, and a place that has only the type of a number, count
// where the program can make both objects the same one.
func (found *growth) isWritten(access *shimast.Node) bool {
	read := found.analyzer.keyOf(access)

	return slices.ContainsFunc(found.written, func(place writtenPlace) bool {
		switch {
		case !read.canBe(place.key):
			return false
		case place.object == nil || !read.isUnknown && !place.key.isUnknown && !place.isNumber:
			return true
		default:
			return found.analyzer.canMeet(place.object, access.Expression())
		}
	})
}

// canLoseElement reports whether a list can be one that loses an element in the loop.
func (found *growth) canLoseElement(list *shimast.Node) bool {
	return slices.ContainsFunc(found.lostBy, func(shortened *shimast.Node) bool {
		return found.analyzer.canMeet(shortened, list)
	})
}

// isSamePath reports whether two expressions name the same variable, or this, and the same
// members behind it. The same text can name another variable in an inner block.
func (analyzer *Analyzer) isSamePath(one, other *shimast.Node) bool {
	one, other = skipOuter(one), skipOuter(other)

	switch {
	case one.Kind == shimast.KindThisKeyword && other.Kind == shimast.KindThisKeyword:
		return functionOfThis(one) == functionOfThis(other)
	case one.Kind == shimast.KindIdentifier:
		variable := analyzer.variableOf(one)

		return variable != nil && analyzer.variableOf(other) == variable
	case !isMemberRead(one) || !isMemberRead(other):
		return false
	default:
		return analyzer.isSameKey(one, other) && analyzer.isSamePath(one.Expression(), other.Expression())
	}
}

// isSameKey reports whether two accesses name one member: by the same text, the same
// number or the same variable.
func (analyzer *Analyzer) isSameKey(one, other *shimast.Node) bool {
	first, second := accessedName(one), accessedName(other)
	if first != nil || second != nil {
		return first != nil && second != nil && first.Text() == second.Text()
	}

	index := one.AsElementAccessExpression().ArgumentExpression
	otherIndex := other.AsElementAccessExpression().ArgumentExpression
	number, isNumber := literalNumber(index)

	if otherNumber, isOther := literalNumber(otherIndex); isNumber || isOther {
		return isNumber && isOther && number == otherNumber
	}

	return analyzer.isSamePath(index, otherIndex)
}

// functionOfThis is the innermost function or class around a node that has a this of its own.
func functionOfThis(node *shimast.Node) *shimast.Node {
	for node = node.Parent; node != nil; node = node.Parent {
		if shimast.IsFunctionLike(node) && node.Kind != shimast.KindArrowFunction || isClass(node) {
			break
		}
	}

	return node
}
