package analyze

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"
	shimstringutil "github.com/microsoft/typescript-go/shim/stringutil"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// The plugin works out itself what a generic, mapped or conditional type stands
// for, because the checker drops the name of a contract. The checker knows
// everything else about the same type: its fields, which of them are optional,
// the members of a union. A shape that disagrees with it was worked out wrongly,
// and would leave a value unchecked without a word, so it becomes CP200.

// comparedType is a shape with the type of the checker it is compared with.
type comparedType struct {
	resolved *shape
	declared *shimchecker.Type
	// optional marks the type of an optional field, to which the checker adds
	// undefined.
	optional bool
}

// confirmed is resolved when the checker agrees with it, and otherwise a type
// the plugin cannot check. An annotation inside of a generic declaration has no
// type of its own: it is compared where the declaration is used.
func (analyzer *Analyzer) confirmed(typeNode *shimast.Node, resolved *shape) *shape {
	if analyzer.scope != nil || len(analyzer.incomplete) > settings.EmptyLength || isMadeReadonly(typeNode) {
		return resolved
	}

	declared := analyzer.checker.GetTypeAtLocation(typeNode)
	if analyzer.agrees(comparedType{resolved: resolved, declared: declared, optional: false}) {
		return resolved
	}

	return newShape(shapeUnsupported, nodeText(sourceFileOf(typeNode), typeNode))
}

// isMadeReadonly reports whether an array type stands after readonly, where the
// checker already gives it the type of the whole.
func isMadeReadonly(typeNode *shimast.Node) bool {
	outer := typeNode.Parent

	return outer != nil && outer.Kind == shimast.KindTypeOperator &&
		outer.AsTypeOperatorNode().Operator == shimast.KindReadonlyKeyword
}

// agrees reports whether a shape is built like a type of the checker. A type
// inside of itself agrees where it stands again, also when it grows each time and
// the checker makes a new type for it.
func (analyzer *Analyzer) agrees(compared comparedType) bool {
	if compared.declared == nil || isUncheckedShape(compared.resolved) {
		return true
	}

	if known, found := analyzer.agreements[compared]; found {
		analyzer.assumedFrom = min(analyzer.assumedFrom, known.assumedFrom)

		return known.holds
	}

	if position, found := analyzer.confirming[compared.resolved]; found {
		analyzer.assumedFrom = min(analyzer.assumedFrom, position)

		return true
	}

	outerAssumedFrom := analyzer.assumedFrom
	result := analyzer.compare(compared)
	analyzer.agreements[compared] = result
	analyzer.assumedFrom = min(outerAssumedFrom, result.assumedFrom)

	return result.holds
}

// agreement is the result of a comparison, and the position of the outermost
// shape whose agreement it assumes.
type agreement struct {
	holds       bool
	assumedFrom int
}

// nothingAssumed is the position of an agreement that holds by itself.
const nothingAssumed = math.MaxInt

// compare compares a shape with a type part by part. What the parts assumed
// about the shape is settled with it: they agree when it does, and are compared
// again when it does not.
func (analyzer *Analyzer) compare(compared comparedType) agreement {
	position, before := len(analyzer.confirming), len(analyzer.assumed)
	analyzer.confirming[compared.resolved] = position
	analyzer.assumedFrom = nothingAssumed

	result := agreement{
		holds:       analyzer.partsAgree(compared.parts(), analyzer.typesOf(compared)),
		assumedFrom: nothingAssumed,
	}

	delete(analyzer.confirming, compared.resolved)

	if result.holds && analyzer.assumedFrom < position {
		result.assumedFrom = analyzer.assumedFrom
		analyzer.assumed = append(analyzer.assumed, compared)

		return result
	}

	for _, part := range analyzer.assumed[before:] {
		if result.holds {
			analyzer.agreements[part] = result
		} else {
			delete(analyzer.agreements, part)
		}
	}

	analyzer.assumed = analyzer.assumed[:before]

	return result
}

// parts are the members of the shape, without the undefined that an optional
// field can have too.
func (compared comparedType) parts() []*shape {
	parts := distributed(compared.resolved)
	if !compared.optional {
		return parts
	}

	return slices.DeleteFunc(slices.Clone(parts), func(part *shape) bool { return part.literal == undefinedText })
}

func (analyzer *Analyzer) typesOf(compared comparedType) []*shimchecker.Type {
	const undefinedFlags = shimchecker.TypeFlagsUndefined | shimchecker.TypeFlagsVoid

	return slices.DeleteFunc(slices.Clone(typeParts(compared.declared)), func(member *shimchecker.Type) bool {
		return compared.optional && member.Flags()&undefinedFlags != noFlags || analyzer.isEmptyType(member)
	})
}

// isEmptyType reports whether an intersection of object types has no value,
// such as { kind: "a" } & { kind: "b" }. The checker leaves it in a union until
// it reads the fields, of which it has none then.
func (analyzer *Analyzer) isEmptyType(declared *shimchecker.Type) bool {
	if declared.Flags()&shimchecker.TypeFlagsIntersection == noFlags ||
		len(analyzer.propertiesOf(declared)) > settings.EmptyLength {
		return false
	}

	return slices.ContainsFunc(declared.Types(), func(member *shimchecker.Type) bool {
		return member.Flags()&shimchecker.TypeFlagsObject != noFlags &&
			len(analyzer.propertiesOf(member)) > settings.EmptyLength
	})
}

// isUncheckedShape reports whether the obligations of a shape are CP200 where
// it matters already.
func isUncheckedShape(resolved *shape) bool {
	return resolved.kind == shapeUnsupported || resolved.kind == shapeAnything && resolved.unresolved
}

func typeParts(declared *shimchecker.Type) []*shimchecker.Type {
	switch {
	case declared.Flags()&shimchecker.TypeFlagsNever != noFlags:
		return nil
	case declared.Flags()&shimchecker.TypeFlagsUnion != noFlags:
		return declared.Types()
	default:
		return []*shimchecker.Type{declared}
	}
}

// partsAgree reports whether every part of a union is one of the other union.
func (analyzer *Analyzer) partsAgree(parts []*shape, types []*shimchecker.Type) bool {
	if slices.ContainsFunc(parts, isUncheckedShape) || slices.ContainsFunc(types, isOpenType) {
		return true
	}

	written, declared := map[string]bool{}, map[string]bool{}
	for _, part := range parts {
		written[part.literal] = part.kind == shapeLiteral
	}

	for _, one := range types {
		declared[literalTextOf(one)] = true
	}

	// The literals that both unions have need no comparison with every other one: a union can
	// have thousands of them.
	otherParts := slices.DeleteFunc(withoutAbsorbed(parts), func(part *shape) bool {
		return part.kind == shapeLiteral && declared[part.literal]
	})
	otherTypes := slices.DeleteFunc(slices.Clone(types), func(one *shimchecker.Type) bool {
		return written[literalTextOf(one)]
	})

	return everyHasOne(otherParts, types, analyzer.partAgrees) &&
		everyHasOne(otherTypes, parts, func(one *shimchecker.Type, part *shape) bool {
			return analyzer.partAgrees(part, one)
		})
}

// everyHasOne reports whether each of all has one among others that agrees.
func everyHasOne[One, Other any](all []One, others []Other, agree func(one One, other Other) bool) bool {
	return !slices.ContainsFunc(all, func(one One) bool {
		return !slices.ContainsFunc(others, func(other Other) bool { return agree(one, other) })
	})
}

// withoutAbsorbed leaves out the literals and templates that stand in a union
// beside string, number or bigint: for the checker, 5 | number is number.
func withoutAbsorbed(parts []*shape) []*shape {
	return slices.DeleteFunc(slices.Clone(parts), func(part *shape) bool {
		return (part.kind == shapeLiteral || part.kind == shapePattern) &&
			slices.ContainsFunc(parts, func(other *shape) bool {
				return (other.kind == shapeScalar || other.kind == shapeTypeof) &&
					primitiveOf(other) == primitiveOf(part)
			})
	})
}

// isOpenType reports whether a type accepts everything already, or depends on a
// type parameter.
func isOpenType(declared *shimchecker.Type) bool {
	if declared.Flags()&shimchecker.TypeFlagsIntersection != noFlags {
		return slices.ContainsFunc(declared.Types(), isOpenType)
	}

	return declared.Flags()&(shimchecker.TypeFlagsAny|shimchecker.TypeFlagsInstantiableNonPrimitive) != noFlags
}

// partAgrees compares a shape that is no union with a type that is no union.
func (analyzer *Analyzer) partAgrees(part *shape, declared *shimchecker.Type) bool {
	declared = analyzer.withoutEmptyObjects(declared)
	flags := declared.Flags()

	switch part.kind {
	case shapeAnything:
		return flags&shimchecker.TypeFlagsAnyOrUnknown != noFlags
	case shapeScalar, shapeTypeof:
		return flags&primitiveTypeFlags(primitiveOf(part)) != noFlags
	case shapeLiteral:
		return literalAgrees(part, declared)
	case shapePattern:
		return flags&(shimchecker.TypeFlagsTemplateLiteral|shimchecker.TypeFlagsStringMapping) != noFlags
	case shapeIntersection:
		return analyzer.intersectionAgrees(part, declared)
	case shapeNonPrimitive:
		return flags&shimchecker.TypeFlagsNonPrimitive != noFlags
	default:
		return flags&(shimchecker.TypeFlagsObject|shimchecker.TypeFlagsIntersection) != noFlags &&
			analyzer.objectAgrees(part, declared)
	}
}

// withoutEmptyObjects is the only member of an intersection beside types without a member,
// such as {}: string & {} has the same values as string, and stands in a union with
// literals so that an editor still offers them.
func (analyzer *Analyzer) withoutEmptyObjects(declared *shimchecker.Type) *shimchecker.Type {
	if declared.Flags()&shimchecker.TypeFlagsIntersection == noFlags {
		return declared
	}

	members := slices.DeleteFunc(slices.Clone(declared.Types()), analyzer.isEmptyObject)
	if len(members) != singleMember {
		return declared
	}

	return members[settings.FirstElement]
}

func (analyzer *Analyzer) isEmptyObject(declared *shimchecker.Type) bool {
	return declared.Flags()&shimchecker.TypeFlagsObject != noFlags &&
		len(analyzer.propertiesOf(declared)) == settings.EmptyLength &&
		len(shimchecker.Checker_getIndexInfosOfType(analyzer.checker, declared)) == settings.EmptyLength &&
		len(shimchecker.Checker_getSignaturesOfType(
			analyzer.checker, declared, shimchecker.SignatureKindCall)) == settings.EmptyLength &&
		len(shimchecker.Checker_getSignaturesOfType(
			analyzer.checker, declared, shimchecker.SignatureKindConstruct)) == settings.EmptyLength
}

// primitiveTypeFlags are the flags of the types whose values have a typeof name.
func primitiveTypeFlags(name string) shimchecker.TypeFlags {
	switch name {
	case settings.NumberName:
		// The value of a computed member of an enum can be any number.
		return shimchecker.TypeFlagsNumber | shimchecker.TypeFlagsEnumLike
	case settings.StringName:
		return shimchecker.TypeFlagsString
	case bigIntegerName:
		return shimchecker.TypeFlagsBigInt
	default:
		return shimchecker.TypeFlagsESSymbolLike
	}
}

func literalAgrees(part *shape, declared *shimchecker.Type) bool {
	flags := declared.Flags()

	switch {
	case part.literal == undefinedText:
		return flags&(shimchecker.TypeFlagsUndefined|shimchecker.TypeFlagsVoid) != noFlags
	case isNullish(part):
		return flags&shimchecker.TypeFlagsNull != noFlags
	case primitiveOf(part) == bigIntegerName:
		return flags&shimchecker.TypeFlagsBigIntLiteral != noFlags &&
			strings.TrimSuffix(declared.AsLiteralType().String(), "n") == strings.TrimSuffix(part.literal, "n")
	default:
		return part.literal == literalTextOf(declared)
	}
}

// literalTextOf is the JavaScript text of a string, number or boolean literal type, or "".
func literalTextOf(declared *shimchecker.Type) string {
	flags := declared.Flags()

	switch {
	case flags&shimchecker.TypeFlagsStringLiteral != noFlags:
		return javaScriptString(fmt.Sprint(declared.AsLiteralType().Value()))
	case flags&(shimchecker.TypeFlagsNumberLiteral|shimchecker.TypeFlagsBooleanLiteral) != noFlags:
		return fmt.Sprint(declared.AsLiteralType().Value())
	default:
		return ""
	}
}

// intersectionAgrees compares the fields of an intersection of object types,
// and otherwise each of its members.
func (analyzer *Analyzer) intersectionAgrees(part *shape, declared *shimchecker.Type) bool {
	if _, known := analyzer.objectFields(part); known {
		return analyzer.objectAgrees(part, declared)
	}

	types := []*shimchecker.Type{declared}
	if declared.Flags()&shimchecker.TypeFlagsIntersection != noFlags {
		types = declared.Types()
	}

	return !slices.ContainsFunc(part.members, func(member *shape) bool {
		return !isUncheckedShape(member) && !slices.ContainsFunc(types, func(one *shimchecker.Type) bool {
			return analyzer.agrees(comparedType{resolved: member, declared: one, optional: false})
		})
	})
}

// objectAgrees compares the elements of a collection or the fields of an object.
func (analyzer *Analyzer) objectAgrees(part *shape, declared *shimchecker.Type) bool {
	switch part.kind {
	case shapeObject, shapeIntersection:
		return analyzer.fieldsAgree(part, declared)
	case shapeArray, shapeTuple, shapeMap, shapeSet:
		return analyzer.collectionAgrees(part, declared) && analyzer.membersAgree(part, declared)
	default:
		return true
	}
}

// collectionAgrees compares which collection two types are, and whether it is
// readonly.
func (analyzer *Analyzer) collectionAgrees(part *shape, declared *shimchecker.Type) bool {
	switch part.kind {
	case shapeArray:
		return shimchecker.Checker_isArrayType(analyzer.checker, declared) &&
			part.readonly == (declared.Symbol().Name() == readonlyArrayTypeName)
	case shapeTuple:
		return shimchecker.IsTupleType(declared) && part.readonly == declared.TargetTupleType().IsReadonly()
	case shapeMap:
		return isNamed(declared, mapTypeName, readonlyMapTypeName)
	default:
		return isNamed(declared, setTypeName, readonlySetTypeName)
	}
}

func isNamed(declared *shimchecker.Type, names ...string) bool {
	symbol := declared.Symbol()

	return symbol != nil && slices.Contains(names, symbol.Name())
}

func (analyzer *Analyzer) membersAgree(part *shape, declared *shimchecker.Type) bool {
	arguments := shimchecker.Checker_getTypeArguments(analyzer.checker, declared)
	if part.kind != shapeTuple {
		// What a class extends has one more: the type this of that class.
		arguments = arguments[:min(len(arguments), len(part.members))]
	}

	if len(arguments) != len(part.members) {
		return false
	}

	for index, member := range part.members {
		if !analyzer.agrees(comparedType{resolved: member, declared: arguments[index], optional: false}) {
			return false
		}
	}

	return true
}

// fieldsAgree compares the fields of an object type in both directions: a field
// the plugin does not know of would not be checked.
func (analyzer *Analyzer) fieldsAgree(part *shape, declared *shimchecker.Type) bool {
	fields, known := part.fields, !part.open
	if part.kind == shapeIntersection {
		fields, known = analyzer.objectFields(part)
	}

	properties := analyzer.propertiesOf(declared)

	for _, one := range fields {
		property, found := properties[one.name]
		delete(properties, one.name)

		if !isUncheckedShape(one.shape) && (!found || !analyzer.fieldAgrees(one, property)) {
			return false
		}
	}

	return !known || !slices.ContainsFunc(slices.Collect(maps.Values(properties)), isPlainProperty)
}

// propertiesOf are the properties of a type of the checker by their names.
func (analyzer *Analyzer) propertiesOf(declared *shimchecker.Type) map[string]*shimast.Symbol {
	properties := map[string]*shimast.Symbol{}
	for _, property := range shimchecker.Checker_getPropertiesOfType(analyzer.checker, declared) {
		properties[shimstringutil.CombineSurrogatePairs(property.Name())] = property
	}

	return properties
}

func (analyzer *Analyzer) fieldAgrees(one *field, property *shimast.Symbol) bool {
	return one.optional == (property.Flags()&shimast.SymbolFlagsOptional != noFlags) &&
		analyzer.agrees(comparedType{
			resolved: one.shape,
			declared: shimchecker.Checker_getTypeOfSymbol(analyzer.checker, property),
			optional: one.optional,
		})
}

// internalNamePrefix begins the names the checker gives to what has no name in
// the source, such as a symbol as a key.
const internalNamePrefix = "\xFE"

// isPlainProperty reports whether a property has a name that can be written as
// text and is no accessor of a class, which has its own check.
func isPlainProperty(property *shimast.Symbol) bool {
	return !strings.HasPrefix(property.Name(), internalNamePrefix) &&
		property.Flags()&(shimast.SymbolFlagsAccessor|shimast.SymbolFlagsPrototype) == noFlags
}
