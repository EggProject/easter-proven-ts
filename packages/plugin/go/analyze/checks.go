package analyze

import (
	"slices"
	"strconv"
	"strings"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// The shared helpers every module with checks gets: check throws the
// violation a shape check returns, failure renders a violation and describe
// renders the value that breaks a check. isArray is Array.isArray, captured
// when the module loads (see render). checkResolved, emitted only when a
// function returns a Promise with a check, returns a new promise that
// resolves to the checked resolved value of the promise it gets, or rejects
// with the violation. Their names start with an underscore after the prefix,
// so that a type of the same name gets another helper name.
const (
	checkHelper    = "_check"
	failureHelper  = "_failure"
	describeHelper = "_describe"
	isArrayHelper  = "_isArray"
	hasOwnHelper   = "_hasOwn"
	resolvedHelper = "_checkResolved"
	patternHelper  = "_matches"
	// These check one place of a template literal type.
	bigIntegerHelper = "_isBigInteger"
	changeHelper     = "_changeCase"
	upperHelper      = "_toUpperCase"
	lowerHelper      = "_toLowerCase"
	readableHelper   = "_isReadable"
	applyHelper      = "_apply"
	standsAtHelper   = "_standsAt"
	readerPrefix     = "_read"
	// keptSuffix ends the name of the variable in which a module keeps a function.
	keptSuffix = "Kept"
)

// The pieces of generated JavaScript used more than twice.
const (
	functionKeyword = "function "
	constKeyword    = "const "
	checkedValue    = "checked"
	noViolation     = "return \"\";"
	failIf          = "if (!"
	failThen        = ") { return "
	endBlock        = "; } "
	endStatement    = "; "
	orElse          = " || "
	// anyType is the type of a part of a check that the compiler does not have to know.
	anyType           = "any"
	argumentSeparator = ", "
	// argumentPrefix begins the name of an argument in a message.
	argumentPrefix = "argument "
	// ofCallee stands between the name of an argument and that of the function.
	ofCallee = " of "
	// passesPrefix begins the advice on what to pass.
	passesPrefix = "passes "
	// returnFirstFailure ends the loop over the parts of a collection.
	returnFirstFailure = "; if (failure !== \"\") { return failure; } } "
)

// checkerName returns the name of the helper that checks a value against a
// shape, registering it and the helpers of the shapes inside it, or "" when
// the shape asks for no check.
func (edits *fileEdits) checkerName(current *shape) string {
	if current.kind == shapeAnything || current.kind == shapeUnsupported {
		return ""
	}

	if name, found := edits.names[current]; found {
		return name
	}

	name := edits.uniqueName(helperBaseName(current))
	edits.names[current] = name
	edits.helpers[name] = current

	// A pattern is matched as a whole, so its places need no helper.
	if current.kind == shapePattern {
		return name
	}

	for _, member := range current.members {
		edits.checkerName(member)
	}

	for _, current := range current.fields {
		edits.checkerName(current.shape)
	}

	return name
}

// uniqueName returns base, or base with a number when another shape already has that name,
// or when base begins with an underscore. Every other generated name begins with one behind
// the prefix and ends with no digit, so no name of a type is one of them. A name that is
// taken stays taken, so the search goes on behind the number that the last shape with this
// base got.
func (edits *fileEdits) uniqueName(base string) string {
	// The first name with a base has no number.
	const numberOfTheFirst = 1

	if strings.HasPrefix(base, partsPrefix) {
		// _partsOfTree would be the second helper of a recursive type Tree.
		base = sharedHelper + base
	}

	if strings.HasPrefix(base, "_") {
		edits.lastNumbers[base] = max(edits.lastNumbers[base], numberOfTheFirst)
	}

	for {
		edits.lastNumbers[base]++

		name := base
		if number := edits.lastNumbers[base]; number > numberOfTheFirst {
			name += strconv.Itoa(number)
		}

		if edits.helpers[name] == nil {
			return name
		}
	}
}

// helperBaseName names the helper of a shape after its type: the contract or
// type name, or a name built from the names of its parts (ArrayOfItem,
// ItemOrUndefined).
func helperBaseName(current *shape) string {
	if current.declaration != nil && !strings.HasPrefix(current.name, anonymousClass) {
		// A generic type is named with its type arguments: Box<Item>.
		name, _, _ := strings.Cut(current.name, "<")

		return name
	}

	if name, found := helperBaseNames()[current.kind]; found {
		return name(current)
	}

	return "ObjectType"
}

// helperBaseNames names the helper of each kind of shape that has no
// declaration of its own.
func helperBaseNames() map[shapeKind]func(current *shape) string {
	fixed := func(name string) func(*shape) string { return func(*shape) string { return name } }

	return map[shapeKind]func(current *shape) string{
		shapeScalar: func(current *shape) string {
			return strings.ReplaceAll(current.contract.Name, intersectionSeparator, "And")
		},
		shapeLiteral: func(current *shape) string { return literalHelperName(current.literal) },
		shapeTypeof: func(current *shape) string {
			return map[string]string{bigIntegerName: bigIntegerTypeName, symbolName: symbolTypeName}[current.literal]
		},
		shapeArray:        func(current *shape) string { return "ArrayOf" + helperBaseName(current.element()) },
		shapeTuple:        fixed("Tuple"),
		shapeUnion:        func(current *shape) string { return joinedHelperName(current.members, "Or") },
		shapeIntersection: func(current *shape) string { return joinedHelperName(current.members, "And") },
		shapeMap: func(current *shape) string {
			return "MapOf" + helperBaseName(current.members[keyMember]) + "To" +
				helperBaseName(current.members[valueMember])
		},
		shapeSet:          func(current *shape) string { return "SetOf" + helperBaseName(current.element()) },
		shapeFunction:     fixed(functionTypeName),
		shapeNonPrimitive: fixed(objectTypeName),
		shapeNonNullish:   fixed("NonNullable"),
		shapeNever:        fixed("Never"),
		shapeInstance:     func(current *shape) string { return current.literal },
		shapePattern:      fixed("Pattern"),
	}
}

func literalHelperName(literal string) string {
	names := map[string]string{
		undefinedText:      "Undefined",
		"null":             "Null",
		settings.TrueText:  "True",
		settings.FalseText: "False",
	}
	if name, found := names[literal]; found {
		return name
	}

	return "Literal"
}

func joinedHelperName(members []*shape, separator string) string {
	names := make([]string, settings.EmptyLength, len(members))
	for _, member := range members {
		names = append(names, helperBaseName(member))
	}

	return strings.Join(names, separator)
}

// sharedHelpersSource generates check, failure and describe.
func (edits *fileEdits) sharedHelpersSource() string {
	describe := functionKeyword + edits.prefix + describeHelper + "(value: unknown): string { " +
		"const checked: any = value; " +
		"return typeof checked === \"number\" ? (checked === 0 && 1 / checked < 0 ? \"-0\" : \"\" + checked) : " +
		"typeof checked === \"string\" ? " + globalObject +
		"JSON.stringify(checked) : checked === null ? \"null\" : typeof checked; } "
	failure := functionKeyword + edits.prefix + failureHelper +
		"(label: string, value: unknown, path: string, location: string): string { " + edits.probedFailure() +
		"return \"contract \" + label + \" violated at \" + path + \" (\" + location + \"): got \" + " +
		edits.prefix + describeHelper + "(value); } "
	check := functionKeyword + edits.prefix + checkHelper +
		"(value: unknown, check: (value: unknown, path: string, location: string) => string, " +
		"path: string, location: string): any { const failure = check(value, path, location); " +
		"if (failure !== \"\") { const violation = new " + globalObject + "RangeError(\"" +
		settings.ViolationPrefix + "\" + failure); " +
		"violation.name = \"ContractViolation\"; throw violation; } return value; } "

	if len(edits.classes) > settings.EmptyLength {
		failure += edits.readableHelperSource()
	}

	if edits.checksPatterns {
		failure += edits.patternHelpersSource()
	}

	if edits.visits {
		failure += edits.visitHelpersSource()
	}

	if !edits.checksResolved {
		return check + describe + failure
	}

	// await calls no then method of a promise of this realm: Await calls
	// PromiseResolve(%Promise%, value), which returns such a promise itself,
	// and attaches the reactions with PerformPromiseThen (ECMAScript, Await
	// and PromiseResolve), so a patched Promise.prototype.then cannot skip
	// the check.
	resolved := "async " + functionKeyword + edits.prefix + resolvedHelper +
		"(value: unknown, check: (value: unknown, path: string, location: string) => string, " +
		"path: string, location: string) { return " + edits.prefix + checkHelper +
		"(await value, check, path, location); } "

	return check + describe + failure + resolved
}

// shapeHelperSource generates the helper that checks a value against a
// shape. It returns "" when the value satisfies the shape, and otherwise the
// violation of the first part that breaks it, with the path of that part.
func (edits *fileEdits) shapeHelperSource(name string, current *shape) string {
	if edits.recursionOf(current).reachesCycle {
		return edits.recursiveHelperSource(name, current)
	}

	return functionKeyword + edits.prefix + name + "(value: unknown, path: string, location: string): string { " +
		"const checked: any = value; " + edits.shapeCheckBody(name, current) + " } "
}

// fail renders the violation of the shape itself.
func (edits *fileEdits) fail(current *shape) string {
	return edits.prefix + failureHelper + settings.OpenParenthesis + javaScriptString(shapeLabel(current)) +
		", checked, path, location)"
}

// shapeLabel is the type a violation names: the contract with its
// condition, or the type.
func shapeLabel(current *shape) string {
	if current.kind == shapeScalar {
		return current.contract.Label()
	}

	return current.name
}

// conditional renders a check that is one condition.
func (edits *fileEdits) conditional(current *shape, condition string) string {
	return "return " + condition + " ? \"\" : " + edits.fail(current) + ";"
}

// part renders the check of a part of the value: the call of its helper
// with the extended path, or "" when the part asks for no check.
func (edits *fileEdits) part(current *shape, valueText, pathText string) string {
	name := edits.checkerName(current)
	if name == "" {
		return ""
	}

	if edits.recursionOf(current).reachesCycle {
		return edits.laterPart(name, valueText, pathText)
	}

	return edits.prefix + name + settings.OpenParenthesis + valueText + argumentSeparator + pathText + ", location)"
}

// isObjectCondition accepts an object or a function, which can carry fields.
const isObjectCondition = "((typeof checked === \"object\" && checked !== null) || typeof checked === \"function\")"

// typeOfChecked starts a condition on the typeof of the checked value.
const typeOfChecked = "typeof checked === "

// hasMembersCondition accepts a value that can have the members of an object type: an object, a
// function, and a primitive that has them all, such as a string for { length: number }.
func (edits *fileEdits) hasMembersCondition(current *shape) string {
	primitives := edits.analyzer.primitivesWith(current)
	if len(primitives) == settings.EmptyLength {
		return isObjectCondition
	}

	conditions := []string{isObjectCondition}
	for _, primitive := range primitives {
		conditions = append(conditions, typeOfChecked+javaScriptString(primitive))
	}

	return settings.OpenParenthesis + strings.Join(conditions, orElse) + settings.CloseParenthesis
}

// isArrayCondition accepts an array: Array.isArray as the module captured it
// when it loaded, so a global patched later cannot weaken it. An object that
// only has a length, such as { length: 0 }, is not an array.
func (edits *fileEdits) isArrayCondition() string {
	edits.checksArrays = true

	return edits.prefix + isArrayHelper + "()(checked)"
}

// hasOwnCondition accepts an object that holds a value of its own under a name:
// Object.prototype.hasOwnProperty as the module captured it when it loaded.
func (edits *fileEdits) hasOwnCondition(name string) string {
	edits.readsOwn = true

	return edits.prefix + hasOwnHelper + "()(checked, " + javaScriptString(name) + settings.CloseParenthesis
}

func (edits *fileEdits) shapeCheckBody(name string, current *shape) string {
	if current.kind == shapeUnion && edits.recursionOf(current).reachesCycle {
		return edits.recursiveUnionBody(current)
	}

	if structure, found := edits.structures()[current.kind]; found {
		return edits.structureCheckBody(name, current, structure(current))
	}

	if body, found := edits.checkBodies()[current.kind]; found {
		return body(current)
	}

	return noViolation
}

// checkBodies generates the body of the helper of each kind of shape.
func (edits *fileEdits) checkBodies() map[shapeKind]func(current *shape) string {
	condition := func(build func(current *shape) string) func(current *shape) string {
		return func(current *shape) string { return edits.conditional(current, build(current)) }
	}

	return map[shapeKind]func(current *shape) string{
		shapeScalar: condition(scalarCondition),
		shapeLiteral: condition(func(current *shape) string {
			if current.literal == undefinedText {
				return "checked === " + edits.missing() + orCombined(current)
			}

			return "checked === " + current.literal + orCombined(current)
		}),
		shapeTypeof: condition(func(current *shape) string {
			return typeOfChecked + javaScriptString(current.literal)
		}),
		shapeFunction:     condition(func(*shape) string { return "typeof checked === \"function\"" }),
		shapeNonPrimitive: condition(func(*shape) string { return isObjectCondition }),
		shapeNonNullish: condition(func(*shape) string {
			return "checked !== undefined && checked !== null"
		}),
		shapeNever:    condition(func(*shape) string { return settings.FalseText }),
		shapeInstance: condition(edits.classCondition),
		shapePattern:  condition(edits.patternCondition),
		shapeUnion:    edits.unionCheckBody,
		shapeIntersection: func(current *shape) string {
			return edits.firstFailure(slices.Concat(
				edits.memberChecks(withoutBrands(current.members), checkedValue, "path"), edits.lengthChecks(current)))
		},
	}
}

// scalarCondition is the typeof of the base type and the condition of a
// library contract, generated from its parsed syntax tree.
func scalarCondition(current *shape) string {
	condition := typeOfChecked + javaScriptString(current.contract.Primitive)
	if current.contract.Predicate != nil {
		condition += " && " + current.contract.Predicate.JavaScript(checkedValue)
	}

	return condition
}

// firstFailure returns the first violation of checks, or "".
func (*fileEdits) firstFailure(checks []string) string {
	if len(checks) == settings.EmptyLength {
		return noViolation
	}

	return "return " + strings.Join(checks, orElse) + " || \"\";"
}

// withoutBrands are the members of an intersection without the object types of a
// branded primitive, such as string & { readonly brand: "Name" }: no string has
// such a field, the type only tells it from other strings. One with a condition
// stays, because the code can rely on it.
func withoutBrands(members []*shape) []*shape {
	if !slices.ContainsFunc(members, isPrimitiveShape) {
		return members
	}

	return slices.DeleteFunc(slices.Clone(members), func(member *shape) bool {
		return member.kind == shapeObject && findPart(member, hasCondition, map[*shape]bool{}) == nil
	})
}

// lengthChecks are the checks of the length that an object type without a condition asks of a
// primitive, as in string & { readonly length: 3 }: a string has this field, so it is no brand.
func (edits *fileEdits) lengthChecks(current *shape) []string {
	var checks []string

	if !slices.ContainsFunc(current.members, isPrimitiveShape) {
		return checks
	}

	for _, member := range current.members {
		asked, found := member.field(lengthProperty)
		if !found || findPart(member, hasCondition, map[*shape]bool{}) != nil {
			continue
		}

		path := edits.pathTo(current, `".`+lengthProperty+`"`)
		checks = append(checks, edits.memberChecks([]*shape{asked.shape}, checkedValue+"."+lengthProperty, path)...)
	}

	return checks
}

// memberChecks renders the checks of members of a union or intersection on the
// same value.
func (edits *fileEdits) memberChecks(members []*shape, valueText, pathText string) []string {
	checks := make([]string, settings.EmptyLength, len(members))
	for _, member := range members {
		if check := edits.part(member, valueText, pathText); check != "" {
			checks = append(checks, check)
		}
	}

	return checks
}

// structure is the check of a value with parts: the condition of the value
// itself, the loop over its parts, if any, and the checks of one round of it.
type structure struct {
	condition string
	loop      string
	// size is how many rounds the loop has when it begins.
	size   string
	checks []string
}

// sizeOfCollection is how many entries a Map or a Set has.
const sizeOfCollection = "checked.size"

// structures generates the checks of each kind of shape with parts.
func (edits *fileEdits) structures() map[shapeKind]func(current *shape) structure {
	return map[shapeKind]func(current *shape) structure{
		shapeObject: edits.objectStructure,
		shapeArray:  edits.arrayStructure,
		shapeTuple:  edits.tupleStructure,
		shapeMap:    edits.mapStructure,
		shapeSet:    edits.setStructure,
	}
}

// structureCheckBody generates the body of the helper of a shape with parts.
func (edits *fileEdits) structureCheckBody(name string, current *shape, parts structure) string {
	start := failIf + parts.condition + failThen + edits.fail(current) + endBlock + edits.markOnCycle(name, current)
	checks := edits.waitingLast(parts.checks)

	switch {
	case len(checks) == settings.EmptyLength:
		return start + noViolation
	case parts.loop == "":
		return start + edits.firstFailure(checks)
	default:
		return start + "let rounds = " + parts.size + endStatement + parts.loop + "{ " +
			edits.stopsWhenLarger(current) + strings.Join(checks, orElse) + returnFirstFailure +
			noViolation
	}
}

// stopsWhenLarger starts a round of the check of a value, and ends it when the value got
// elements while it is checked: the check reads fields, and a getter of another program can
// add an element each time. A size that is no number, or larger than any there is, breaks
// the type as well.
func (edits *fileEdits) stopsWhenLarger(current *shape) string {
	return "if (!(--rounds >= 0 && rounds < " + strconv.Itoa(longestArray) + ")) { return " +
		edits.fail(current) + "; } const failure = "
}

func (edits *fileEdits) objectStructure(current *shape) structure {
	checks := make([]string, settings.EmptyLength, len(current.fields))

	for _, member := range current.fields {
		valueText := "checked[" + javaScriptString(member.name) + "]"

		check := edits.part(member.shape, valueText, edits.pathTo(current, javaScriptString("."+member.name)))
		if check == "" {
			continue
		}

		if member.optional {
			check = "(" + valueText + " === " + edits.missing() + " ? \"\" : " + check + ")"
		}

		if member.computed {
			check = "(" + edits.hasOwnCondition(member.name) + " ? " + check + " : \"\")"
		}

		checks = append(checks, check)
	}

	return structure{condition: edits.hasMembersCondition(current), loop: "", size: "", checks: checks}
}

func (edits *fileEdits) arrayStructure(current *shape) structure {
	check := edits.part(current.element(), "checked[index]", edits.pathTo(current, "\"[\" + index + \"]\""))

	return structure{
		condition: edits.isArrayCondition(),
		loop:      "for (let index = 0; index < checked.length; index++) ",
		size:      "checked.length",
		checks:    withoutEmpty(check),
	}
}

func (edits *fileEdits) tupleStructure(current *shape) structure {
	checks := make([]string, settings.EmptyLength, len(current.members))

	for index, member := range current.members {
		position := "[" + strconv.Itoa(index) + "]"
		checks = append(checks, edits.part(member, checkedValue+position,
			edits.pathTo(current, javaScriptString(position))))
	}

	return structure{
		condition: settings.OpenParenthesis + edits.isArrayCondition() + " && checked.length === " +
			strconv.Itoa(len(current.members)) + settings.CloseParenthesis,
		loop:   "",
		size:   "",
		checks: withoutEmpty(checks...),
	}
}

// withoutEmpty leaves out the parts that ask for no check.
func withoutEmpty(checks ...string) []string {
	return slices.DeleteFunc(checks, func(check string) bool { return check == "" })
}

func (edits *fileEdits) unionCheckBody(current *shape) string {
	return edits.conditional(current, strings.Join(edits.acceptedMembers(current.members), orElse))
}

// acceptedMembers renders, for each member of a union, whether a value is one.
func (edits *fileEdits) acceptedMembers(members []*shape) []string {
	checks := edits.memberChecks(members, checkedValue, "path")
	accepted := make([]string, settings.EmptyLength, len(checks))

	for _, check := range checks {
		accepted = append(accepted, check+" === \"\"")
	}

	if combined := combinedValues(members); combined != "" {
		accepted = append(accepted, combined)
	}

	return accepted
}

func (edits *fileEdits) mapStructure(current *shape) structure {
	key := edits.part(current.members[keyMember], "entry[0]", edits.pathTo(current, "\" key\""))
	entryValue := edits.part(
		current.members[valueMember],
		"entry[1]",
		edits.pathTo(current, "\".get(\" + "+edits.prefix+describeHelper+"(entry[0]) + \")\""),
	)

	return structure{
		condition: "(typeof checked === \"object\" && checked !== null && typeof checked.get === \"function\" && " +
			"typeof checked.entries === \"function\")",
		loop:   "for (const entry of checked.entries()) ",
		size:   sizeOfCollection,
		checks: withoutEmpty(key, entryValue),
	}
}

func (edits *fileEdits) setStructure(current *shape) structure {
	return structure{
		condition: "(typeof checked === \"object\" && checked !== null && typeof checked.has === \"function\" && " +
			"typeof checked.values === \"function\")",
		loop:   "for (const element of checked.values()) ",
		size:   sizeOfCollection,
		checks: withoutEmpty(edits.part(current.element(), "element", edits.pathTo(current, "\" element\""))),
	}
}
