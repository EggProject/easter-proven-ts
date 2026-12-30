package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

const (
	// thirdArgument and fourthArgument are positions in a list of arguments.
	thirdArgument  = 2
	fourthArgument = 3
)

// define follows a function of the library that writes the members or the prototype of an
// object: it gives them to the object as a literal would, and runs nothing but the conversion
// of a name, a setter, and the getters of a description
// (https://tc39.es/ecma262/multipage/reflection.html#sec-reflect.defineproperty).
func (flow *programFlow) define(run *libraryRun) {
	call := run.call
	target, second := call.argument(settings.FirstArgument), call.argument(settings.SecondArgument)
	given := call.argument(thirdArgument)

	switch nameOfMember(run.target) {
	case createMethod:
		target, given = flow.inheriting(call, target), second
		flow.defineAll(call, target, given)
	case definePropertiesMethod:
		flow.defineAll(call, target, second)
	case setPrototypeMethod:
		flow.each(target, func(held *entity) { flow.replaceParent(call.site, held, second) })
	case definePropertyMethod:
		flow.convertValue(call.site, second)
		flow.defineMember(call, target, given, flow.nameGiven(call, second))
	case deletePropertyMethod:
		flow.convertValue(call.site, second)
		flow.each(target, func(held *entity) { flow.move(held.parents, held.uncovered) })
	default:
		flow.convertValue(call.site, second)
		flow.setMember(call, target, given, flow.nameGiven(call, second))
	}

	if !givesPrimitive(run.target) {
		flow.move(target, call.result)
	}
}

// argument is what a call gives at a position, or nothing. Behind a spread each value can stand
// there.
func (call *callFlow) argument(position int) *valueCell {
	switch {
	case call.spread && len(call.arguments) == singleArgument:
		return call.arguments[settings.FirstArgument]
	case position < len(call.arguments):
		return call.arguments[position]
	default:
		return newCell()
	}
}

// nameGiven is the name of the member that an argument of a call gives, or that of every member
// when it is not known.
func (flow *programFlow) nameGiven(call *callFlow, key *valueCell) string {
	if call.site.Kind != shimast.KindCallExpression {
		return anyMember
	}

	// A function that bind or Reflect.apply runs gets other arguments than those of its place.
	place := slices.IndexFunc(
		call.site.Arguments(),
		func(written *shimast.Node) bool { return flow.of(written) == key },
	)
	if place < settings.FirstElement {
		return anyMember
	}

	name, isKnown := flow.keyName(call.site.Arguments()[place])
	if !isKnown {
		return anyMember
	}

	flow.refuseSymbol(call.site, name)

	return name
}

// inheriting is the new object of Object.create, which inherits from the argument.
func (flow *programFlow) inheriting(call *callFlow, parents *valueCell) *valueCell {
	made, found := flow.made[call.site]
	if !found {
		made = newEntity(objectEntity, call.site)
		flow.made[call.site] = made
	}

	flow.move(parents, made.parents)

	return flow.only(made)
}

// replaceParent gives an object, a class or a function another prototype. Each object can be the
// one from outside, and the graph does not ask that one for its prototype.
func (flow *programFlow) replaceParent(site *shimast.Node, held *entity, parents *valueCell) {
	flow.refuseShared(site, held)

	flow.move(parents, held.parents)

	if held.kind != objectEntity && held.kind != classEntity && held.kind != functionEntity {
		flow.each(parents, func(*entity) {
			flow.undecideOnce(site, false, "the call graph does not follow another prototype of such a value")
		})
	}
}

// setMember writes to a member as an assignment does. Its setter gets the last argument as this,
// and this is also the object that gets a member that has no setter
// (https://tc39.es/ecma262/multipage/ordinary-and-exotic-objects-behaviours.html#sec-ordinarysetwithowndescriptor).
func (flow *programFlow) setMember(call *callFlow, target, value *valueCell, name string) {
	receivers := newCell()
	flow.move(target, receivers)
	flow.move(call.argument(fourthArgument), receivers)
	flow.convertValue(call.site, value)

	use := flow.newUse(call.site, receivers, flow.ignored)
	use.name, use.named, use.written = name, name != anyMember, value

	flow.each(receivers, func(held *entity) { flow.write(held, use) })
}

// defineAll gives an object the members that an object of descriptions describes.
func (flow *programFlow) defineAll(call *callFlow, target, described *valueCell) {
	descriptions := newCell()
	flow.runGetters(call.site, described, descriptions)
	flow.eachOrGroup(described, func(held *entity) { flow.membersOf(held, descriptions) })
	flow.defineMember(call, target, descriptions, anyMember)
}

// defineMember gives an object the member that a description describes.
func (flow *programFlow) defineMember(call *callFlow, target, description *valueCell, name string) {
	flow.each(target, func(held *entity) { flow.refuseShared(call.site, held) })
	value := flow.describedBy(call, description, doneValueMember)
	flow.giveMember(target, value, name)

	// The length of a list, and an element of a typed array, become a number
	// (https://tc39.es/ecma262/multipage/ordinary-and-exotic-objects-behaviours.html#sec-arraysetlength).
	if slices.Contains([]string{lengthName, elementsName, anyMember}, name) {
		flow.convertValue(call.site, value)
	}

	flow.defineAccessors(call, target, description, name)
}

// defineAccessors gives an object the getter and the setter that a description holds.
func (flow *programFlow) defineAccessors(call *callFlow, target, description *valueCell, name string) {
	for _, accessor := range []struct{ described, prefix string }{
		{described: getMethod, prefix: getterPrefix}, {described: setMethod, prefix: setterPrefix},
	} {
		given := flow.describedBy(call, description, accessor.described)
		flow.giveMember(target, given, accessor.prefix+name)

		flow.each(given, func(*entity) { flow.refuseOutside(call.site, target) })
	}
}

// refuseOutside leaves an accessor of an object from outside undecided: each object of the
// program can be that one, and no read asks for its accessors.
func (flow *programFlow) refuseOutside(site *shimast.Node, target *valueCell) {
	flow.each(target, func(held *entity) {
		if held.kind == outsideEntity {
			flow.undecideOnce(site, false, "it gives an accessor to an object that comes from outside")
		}
	})
}

// giveMember adds values to a member of every entity of a cell.
func (flow *programFlow) giveMember(target, given *valueCell, name string) {
	flow.each(target, func(held *entity) { flow.move(given, flow.member(held, name)) })
}

// describedBy is what a description has under one of its names.
func (flow *programFlow) describedBy(call *callFlow, description *valueCell, name string) *valueCell {
	given := newCell()

	flow.each(description, func(held *entity) {
		member := flow.hiddenMember(held, name)
		flow.move(member.values, given)
		flow.move(member.whole, given)
		flow.each(member.getters, func(getter *entity) {
			flow.runHidden(call.site, getter, flow.only(held), noArguments(), given)
		})
	})

	return given
}
