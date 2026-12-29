package analyze

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// The types whose values are a list or a pattern: an enum, a template literal
// type, and the classes of the standard library that are checked by name.

// enumShape is the union of the values of the members of an enum. A member
// whose value the compiler does not compute can be any number, and the texts of
// other members stay beside it. An enum without members takes any number, too.
func (analyzer *Analyzer) enumShape(symbol *shimast.Symbol, declaration *shimast.Node) *shape {
	if known, found := analyzer.declaredShapes[declaration]; found {
		return known
	}

	members := analyzer.enumMembers(symbol)
	if len(members) == settings.EmptyLength {
		members = append(members, analyzer.anyNumberOf(declaration))
	}

	resolved := analyzer.unionOf(withoutCoveredNumbers(members))
	if !isScalarShape(resolved) {
		named := *resolved
		named.name = symbol.Name()
		named.declaration = declaration
		resolved = &named
	}

	analyzer.declaredShapes[declaration] = resolved

	return resolved
}

// enumMembers are the types of the members in every part of an enum.
func (analyzer *Analyzer) enumMembers(symbol *shimast.Symbol) []*shape {
	var members []*shape

	for _, part := range symbol.Declarations() {
		if part.Kind != shimast.KindEnumDeclaration {
			continue
		}

		for _, member := range part.Members() {
			members = append(members, analyzer.enumMemberShape(member))
		}
	}

	return members
}

// withoutCoveredNumbers leaves the numbers out when a member can be any number: it
// can have the number of another member.
func withoutCoveredNumbers(members []*shape) []*shape {
	if !slices.ContainsFunc(members, isScalarShape) {
		return members
	}

	return slices.DeleteFunc(members, func(member *shape) bool {
		return member.kind == shapeLiteral && !isStringLiteralText(member.literal)
	})
}

func isScalarShape(current *shape) bool { return current.kind == shapeScalar }

// enumMemberShape is the literal type of a member of an enum.
func (analyzer *Analyzer) enumMemberShape(member *shimast.Node) *shape {
	if known, found := analyzer.declaredShapes[member]; found {
		return known
	}

	resolved, isConstant := enumLiteral(analyzer.checker.GetConstantValue(member))
	if !isConstant {
		resolved = analyzer.anyNumberOf(member.Parent)
	}

	resolved.enumeration = member.Parent
	analyzer.declaredShapes[member] = resolved

	return resolved
}

// anyNumberOf is a number that an enum allows without a member that says which one.
func (analyzer *Analyzer) anyNumberOf(enumeration *shimast.Node) *shape {
	contract, _ := primitiveCondition(shimast.KindNumberKeyword)
	number := *analyzer.scalarShape(contract)
	number.enumeration = enumeration

	return &number
}

// enumLiteral is the literal type of a constant value of the compiler, or false
// for a member whose value it does not compute.
func enumLiteral(constant any) (*shape, bool) {
	var resolved *shape

	switch constant := constant.(type) {
	case string:
		resolved = literalShape(javaScriptString(constant))
	case fmt.Stringer:
		number, isFinite := finiteLiteral(constant.String())
		if !isFinite {
			return nil, false
		}

		resolved = number
	default:
		return nil, false
	}

	return resolved, true
}

// combinedValues accepts the numbers that |, &, ^ and ~ make of the members of
// an enum in a union, or is "" when the union has none. TypeScript allows them:
// Flags.Read | Flags.Write is a value of Flags. The operators give a number from
// -2^31 to 2^31 - 1, and a member such as 0x80000000 stands above that. The bits
// that no member has are all 0, or after ~ all 1.
func combinedValues(members []*shape) string {
	bits := int64(settings.EmptyLength)
	hasBits := false

	for _, member := range members {
		number, isInteger := bitsOf(member.literal)
		if member.enumeration != nil && isInteger {
			bits |= number
			hasBits = true
		}
	}

	if !hasBits {
		return ""
	}

	others := strconv.FormatInt(^bits, settings.DecimalBase)

	return "typeof checked === \"number\" && ((checked | 0) === checked || (checked >>> 0) === checked) && " +
		"((checked & " + others + ") === 0 || (checked & " + others + ") === " + others + ")"
}

// orCombined accepts the same for an enum that has only one member, which is the type
// of that member. The type of one member of several is only its value.
func orCombined(current *shape) string {
	if current.declaration == nil || current.declaration.Kind != shimast.KindEnumDeclaration {
		return ""
	}

	if combined := combinedValues([]*shape{current}); combined != "" {
		return orElse + combined
	}

	return ""
}

// bitsOf are the bits that the operators of JavaScript take from a number: its
// integer part modulo 2^32, from -2^31 to 2^31 - 1 (ECMAScript, ToInt32). It
// reports false for a text.
func bitsOf(literal string) (int64, bool) {
	const integers = 1 << 32

	number, parseError := strconv.ParseFloat(literal, settings.DoubleBits)
	if parseError != nil {
		return settings.EmptyLength, false
	}

	bits := int64(math.Mod(number, integers))

	switch {
	case bits > math.MaxInt32:
		return bits - integers, true
	case bits < math.MinInt32:
		return bits + integers, true
	default:
		return bits, true
	}
}

// readersOfClasses are the classes of the standard library that are checked by
// name, with a function that only reads an object of the class: it throws for
// anything else, also for an object that only has the prototype of the class.
// Unlike instanceof, it accepts a Date of another realm, such as a frame. The
// getter global gives undefined for RegExp.prototype, which is no regular
// expression, where source gives a text.
func readersOfClasses() map[string]string {
	return map[string]string{
		dateObject: globalObject + "Date.prototype.getTime",
		"RegExp": globalObject + "Object.getOwnPropertyDescriptor(" + globalObject +
			"RegExp.prototype, \"global\")!.get!",
	}
}

// classCondition renders the check of a class of the standard library.
func (edits *fileEdits) classCondition(current *shape) string {
	edits.classes[current.literal] = true

	return edits.prefix + readableHelper + settings.OpenParenthesis + edits.prefix + readerPrefix + current.literal +
		"(), checked)"
}

// classCaptures are the statements that keep what the checks of classes call
// as it was when the module loaded, so that a method replaced later cannot
// weaken them.
func (edits *fileEdits) classCaptures() string {
	if len(edits.classes) == settings.EmptyLength {
		return ""
	}

	var captures strings.Builder

	captures.WriteString(edits.capture(applyHelper, anyType, globalObject+"Reflect.apply"))

	for _, class := range slices.Sorted(maps.Keys(edits.classes)) {
		captures.WriteString(edits.capture(readerPrefix+class, anyType, readersOfClasses()[class]))
	}

	return captures.String()
}

// readableHelperSource generates the test whether a reader of a class accepts
// a value.
func (edits *fileEdits) readableHelperSource() string {
	return functionKeyword + edits.prefix + readableHelper +
		"(read: (...values: any) => unknown, value: unknown): boolean { " +
		"try { return " + edits.prefix + applyHelper + "()(read, value, []) !== undefined; } catch { return false; } } "
}

// classOfLibraryShape resolves a type of the standard library that is checked
// by its name: Date, RegExp and Function.
func classOfLibraryShape(name string) (*shape, bool) {
	if name == functionTypeName {
		return newShape(shapeFunction, name), true
	}

	if _, found := readersOfClasses()[name]; !found {
		return nil, false
	}

	resolved := newShape(shapeInstance, name)
	resolved.literal = name

	return resolved, true
}

// patternCondition renders the check of a template literal type.
func (edits *fileEdits) patternCondition(current *shape) string {
	edits.checksPatterns = true
	edits.checksCase = edits.checksCase || slices.ContainsFunc(current.members, func(place *shape) bool {
		return place.kind == shapePattern
	})

	kinds := make([]string, settings.EmptyLength, len(current.members))
	for _, place := range current.members {
		asked := placeKinds(place)
		quoted := make([]string, settings.EmptyLength, len(asked))

		for _, kind := range asked {
			quoted = append(quoted, javaScriptString(kind))
		}

		kinds = append(kinds, "["+strings.Join(quoted, argumentSeparator)+"]")
	}

	return "typeof checked === \"string\" && " + edits.prefix + patternHelper + "(checked, " + current.literal +
		", [" + strings.Join(kinds, argumentSeparator) + "])"
}

// patternHelpersSource generates the match of a text with the texts and places
// of a template literal type, as the compiler does it: a place takes as little
// as it can, at least one character when no text follows it, and a number is
// what JavaScript reads as a finite one. It calls no method of a string,
// because code that runs later can replace it.
func (edits *fileEdits) patternHelpersSource() string {
	standsAt := edits.prefix + standsAtHelper

	return edits.bigIntegerHelperSource() + edits.caseHelperSource() +
		functionKeyword + standsAt + "(text: string, part: string, position: number): boolean { " +
		"for (let index = 0; index < part.length; index++) { " +
		"if (text[position + index] !== part[index]) { return false; } } return true; } " +
		functionKeyword + edits.prefix + patternHelper +
		"(text: string, parts: readonly string[], places: readonly (readonly string[])[]): boolean { " +
		"const end = text.length - parts[places.length]!.length; let position = parts[0]!.length; " +
		"if (end < position || !" + standsAt + "(text, parts[0]!, 0) || !" + standsAt +
		"(text, parts[places.length]!, end)) { return false; } " +
		"for (let index = 0; index < places.length; index++) { " +
		"const isLast = index + 1 === places.length; const next = isLast ? \"\" : parts[index + 1]!; " +
		"let stop = isLast ? end : next === \"\" ? position + 1 : position; " +
		"while (next !== \"\" && stop + next.length <= end && !" + standsAt + "(text, next, stop)) { stop++; } " +
		"if (stop + next.length > end) { return false; } " +
		"let part = \"\"; for (let place = position; place < stop; place++) { part += text[place]; } " +
		"const kind = places[index]![0]; " +
		"if (kind === \"number\") { const read = +part; " +
		"if (part === \"\" || read - read !== 0) { return false; } } " +
		"if (kind === \"bigint\" && !" + edits.prefix + bigIntegerHelper +
		"(part)) { return false; } " + edits.caseConditionSource() +
		"position = stop + next.length; } return true; } "
}

// bigIntegerHelperSource generates the test whether a part of a text is a bigint without its
// n, as the compiler reads it: digits after an optional minus, or a hexadecimal, octal or
// binary number.
func (edits *fileEdits) bigIntegerHelperSource() string {
	return functionKeyword + edits.prefix + bigIntegerHelper +
		"(text: string): boolean { let start = text[0] === \"-\" ? 1 : 0; let digits = \"0123456789\"; " +
		"if (text[start] === \"0\" && text.length - start > 1) { const base = text[start + 1]; " +
		"digits = base === \"x\" || base === \"X\" ? \"0123456789abcdefABCDEF\" : " +
		"base === \"o\" || base === \"O\" ? \"01234567\" : base === \"b\" || base === \"B\" ? \"01\" : \"\"; " +
		"start += 2; } if (start >= text.length) { return false; } " +
		"for (let index = start; index < text.length; index++) { let found = false; " +
		"for (let digit = 0; digit < digits.length; digit++) { " +
		"if (digits[digit] === text[index]) { found = true; } } if (!found) { return false; } } return true; } "
}

// caseHelperSource generates the change of the case of a text: Capitalize and Uncapitalize
// change only its first character.
func (edits *fileEdits) caseHelperSource() string {
	if !edits.checksCase {
		return ""
	}

	return functionKeyword + edits.prefix + changeHelper + "(change: string, text: string): string { " +
		"const isWhole = change === \"" + upperChange + "\" || change === \"" + lowerChange + "\"; " +
		"let changed = \"\"; let kept = \"\"; for (let index = 0; index < text.length; index++) { " +
		"if (isWhole || index === 0) { changed += text[index]; } else { kept += text[index]; } } " +
		"return (change === \"" + upperChange + "\" || change === \"" + capitalChange + "\" ? " +
		edits.prefix + upperHelper + "()(changed) : " + edits.prefix + lowerHelper + "()(changed)) + kept; } "
}

// caseConditionSource generates the check of a place whose text a change of the case, or one
// after the other, leaves as it is.
func (edits *fileEdits) caseConditionSource() string {
	if !edits.checksCase {
		return ""
	}

	return "let changed = part; for (let change = 1; change < places[index]!.length; change++) { " +
		"changed = " + edits.prefix + changeHelper + "(places[index]![change]!, changed); } " +
		"if (changed !== part) { return false; } "
}

// caseCaptures are the statements that keep the methods that change the case of a text as they
// were when the module loaded.
func (edits *fileEdits) caseCaptures() string {
	if !edits.checksCase {
		return ""
	}

	const textChange = "((text: string) => string)"

	return edits.capture(upperHelper, textChange, boundMethod("String.prototype.toUpperCase")) +
		edits.capture(lowerHelper, textChange, boundMethod("String.prototype.toLowerCase"))
}
