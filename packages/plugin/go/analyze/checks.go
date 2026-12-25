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
	resolvedHelper = "_checkResolved"
	patternHelper  = "_matches"
	readableHelper = "_isReadable"
	applyHelper    = "_apply"
	standsAtHelper = "_standsAt"
	readerPrefix   = "_read"
)

// The pieces of generated JavaScript used more than twice.
const (
	functionKeyword   = "function "
	checkedValue      = "checked"
	noViolation       = "return \"\";"
	failIf            = "if (!"
	failThen          = ") { return "
	endBlock          = "; } "
	orElse            = " || "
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

	name := edits.uniqueName(helperBaseName(current), current)
	edits.names[current] = name
	edits.helpers[name] = current

	for _, member := range current.members {
		edits.checkerName(member)
	}

	for _, current := range current.fields {
		edits.checkerName(current.shape)
	}

	return name
}

// uniqueName returns base, or base with a number when another shape or a
// shared helper already has that name.
func (edits *fileEdits) uniqueName(base string, current *shape) string {
	const firstNumber = 2

	name := base
	for number := firstNumber; ; number++ {
		owner, taken := edits.helpers[name]
		if !isSharedHelper(name) && (!taken || owner == current) {
			return name
		}

		name = base + strconv.Itoa(number)
	}
}

func isSharedHelper(name string) bool {
	class, isReader := strings.CutPrefix(name, readerPrefix)

	return isReader && readersOfClasses()[class] != "" || slices.Contains([]string{
		checkHelper, failureHelper, describeHelper, isArrayHelper, resolvedHelper, patternHelper, standsAtHelper,
		readableHelper, applyHelper,
	}, name)
}

// helperBaseName names the helper of a shape after its type: the contract or
// type name, or a name built from the names of its parts (ArrayOfItem,
// ItemOrUndefined).
func helperBaseName(current *shape) string {
	if current.declaration != nil {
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
		shapeScalar:  func(current *shape) string { return current.contract.Name },
		shapeLiteral: func(current *shape) string { return literalHelperName(current.literal) },
		shapeTypeof: func(current *shape) string {
			return map[string]string{"bigint": "BigInt", "symbol": "Symbol"}[current.literal]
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
		shapeFunction:     fixed("Function"),
		shapeNonPrimitive: fixed("Object"),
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
		"typeof checked === \"string\" ? JSON.stringify(checked) : checked === null ? \"null\" : typeof checked; } "
	failure := functionKeyword + edits.prefix + failureHelper +
		"(label: string, value: unknown, path: string, location: string): string { " +
		"return \"contract \" + label + \" violated at \" + path + \" (\" + location + \"): got \" + " +
		edits.prefix + describeHelper + "(value); } "
	check := functionKeyword + edits.prefix + checkHelper +
		"(value: unknown, check: (value: unknown, path: string, location: string) => string, " +
		"path: string, location: string): any { const failure = check(value, path, location); " +
		"if (failure !== \"\") { const violation = new RangeError(\"" + settings.ViolationPrefix + "\" + failure); " +
		"violation.name = \"ContractViolation\"; throw violation; } return value; } "

	if len(edits.classes) > settings.EmptyLength {
		failure += edits.readableHelperSource()
	}

	if edits.checksPatterns {
		failure += edits.patternHelpersSource()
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
	return functionKeyword + edits.prefix + name + "(value: unknown, path: string, location: string): string { " +
		"const checked: any = value; " + edits.shapeCheckBody(current) + " } "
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

	return edits.prefix + name + settings.OpenParenthesis + valueText + argumentSeparator + pathText + ", location)"
}

// isObjectCondition accepts an object or a function, which can carry fields.
const isObjectCondition = "((typeof checked === \"object\" && checked !== null) || typeof checked === \"function\")"

// isArrayCondition accepts an array: Array.isArray as the module captured it
// when it loaded, so a global patched later cannot weaken it. An object that
// only has a length, such as { length: 0 }, is not an array.
func (edits *fileEdits) isArrayCondition() string {
	edits.checksArrays = true

	return edits.prefix + isArrayHelper + "(checked)"
}

func (edits *fileEdits) shapeCheckBody(current *shape) string {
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
			return "checked === " + current.literal
		}),
		shapeTypeof: condition(func(current *shape) string {
			return "typeof checked === " + javaScriptString(current.literal)
		}),
		shapeFunction:     condition(func(*shape) string { return "typeof checked === \"function\"" }),
		shapeNonPrimitive: condition(func(*shape) string { return isObjectCondition }),
		shapeNonNullish: condition(func(*shape) string {
			return "checked !== undefined && checked !== null"
		}),
		shapeNever:    condition(func(*shape) string { return settings.FalseText }),
		shapeInstance: condition(edits.classCondition),
		shapePattern:  condition(edits.patternCondition),
		shapeObject:   edits.objectCheckBody,
		shapeArray:    edits.arrayCheckBody,
		shapeTuple:    edits.tupleCheckBody,
		shapeUnion:    edits.unionCheckBody,
		shapeIntersection: func(current *shape) string {
			return edits.firstFailure(edits.memberChecks(current, checkedValue, "path"))
		},
		shapeMap: edits.mapCheckBody,
		shapeSet: edits.setCheckBody,
	}
}

// scalarCondition is the typeof of the base type and the condition of a
// library contract, generated from its parsed syntax tree.
func scalarCondition(current *shape) string {
	condition := "typeof checked === " + javaScriptString(current.contract.Primitive)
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

// memberChecks renders the checks of the members of a union or
// intersection on the same value.
func (edits *fileEdits) memberChecks(current *shape, valueText, pathText string) []string {
	checks := make([]string, settings.EmptyLength, len(current.members))
	for _, member := range current.members {
		if check := edits.part(member, valueText, pathText); check != "" {
			checks = append(checks, check)
		}
	}

	return checks
}

func (edits *fileEdits) objectCheckBody(current *shape) string {
	checks := make([]string, settings.EmptyLength, len(current.fields))

	for _, member := range current.fields {
		valueText := "checked[" + javaScriptString(member.name) + "]"

		check := edits.part(member.shape, valueText, "path + "+javaScriptString("."+member.name))
		if check == "" {
			continue
		}

		if member.optional {
			check = "(" + valueText + " === undefined ? \"\" : " + check + ")"
		}

		checks = append(checks, check)
	}

	return failIf + isObjectCondition + failThen + edits.fail(current) + endBlock + edits.firstFailure(checks)
}

func (edits *fileEdits) arrayCheckBody(current *shape) string {
	check := edits.part(current.element(), "checked[index]", "path + \"[\" + index + \"]\"")

	loop := ""
	if check != "" {
		loop = "for (let index = 0; index < checked.length; index++) { const failure = " + check + returnFirstFailure
	}

	return failIf + edits.isArrayCondition() + failThen + edits.fail(current) + endBlock + loop + noViolation
}

func (edits *fileEdits) tupleCheckBody(current *shape) string {
	checks := make([]string, settings.EmptyLength, len(current.members))

	for index, member := range current.members {
		position := strconv.Itoa(index)
		if check := edits.part(member, "checked["+position+"]", "path + \"["+position+"]\""); check != "" {
			checks = append(checks, check)
		}
	}

	length := strconv.Itoa(len(current.members))

	return failIf + settings.OpenParenthesis + edits.isArrayCondition() + " && checked.length === " + length +
		settings.CloseParenthesis +
		failThen + edits.fail(
		current,
	) + endBlock + edits.firstFailure(
		checks,
	)
}

func (edits *fileEdits) unionCheckBody(current *shape) string {
	checks := edits.memberChecks(current, checkedValue, "path")
	accepted := make([]string, settings.EmptyLength, len(checks))

	for _, check := range checks {
		accepted = append(accepted, check+" === \"\"")
	}

	if combined := combinedValues(current.members); combined != "" {
		accepted = append(accepted, combined)
	}

	return edits.conditional(current, strings.Join(accepted, orElse))
}

func (edits *fileEdits) mapCheckBody(current *shape) string {
	key := edits.part(current.members[keyMember], "entry[0]", "path + \" key\"")
	entryValue := edits.part(
		current.members[valueMember],
		"entry[1]",
		"path + \".get(\" + "+edits.prefix+describeHelper+"(entry[0]) + \")\"",
	)
	checks := make([]string, settings.EmptyLength, mapMembers)

	for _, check := range []string{key, entryValue} {
		if check != "" {
			checks = append(checks, check)
		}
	}

	condition := "(typeof checked === \"object\" && checked !== null && typeof checked.get === \"function\" && " +
		"typeof checked.entries === \"function\")"

	loop := ""
	if len(checks) > settings.EmptyLength {
		loop = "for (const entry of checked.entries()) { const failure = " + strings.Join(checks, orElse) +
			returnFirstFailure
	}

	return failIf + condition + failThen + edits.fail(current) + endBlock + loop + noViolation
}

func (edits *fileEdits) setCheckBody(current *shape) string {
	condition := "(typeof checked === \"object\" && checked !== null && typeof checked.has === \"function\" && " +
		"typeof checked.values === \"function\")"

	loop := ""
	if check := edits.part(current.element(), "element", "path + \" element\""); check != "" {
		loop = "for (const element of checked.values()) { const failure = " + check + returnFirstFailure
	}

	return failIf + condition + failThen + edits.fail(current) + endBlock + loop + noViolation
}
