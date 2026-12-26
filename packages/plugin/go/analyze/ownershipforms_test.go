package analyze_test

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/diagnostic"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// The programs of this file give an object a second name, let that name live on
// with a type that has no condition, and use the object afterwards. Every
// combination of the three is wrong, whatever its parts look like, and the same
// program with a copy of the object is correct. So a form that the ownership
// rules do not know shows itself here.

// The places in the text of a form that a program fills.
const (
	// placeOfNumber makes the names of a program its own: a member counts by its
	// name in the whole project.
	placeOfNumber = "#"
	placeOfValue  = "VALUE"
	placeOfRest   = "REST"
	secondName    = "second"
	betweenParts  = " "
	functionWord  = "function"
	getterForm    = "getter"
	originalName  = "item"
)

// nameForm gives the object of the constant item a second name.
type nameForm struct {
	name         string
	declarations string
	// body has the release of the second name in place of VALUE, and the use of
	// the object in place of REST.
	body string
	// second is the expression that gives the object by its second name.
	second string
	// used is the name through which the object is used afterwards.
	used string
	// refusal is a part of the message that the form gets whatever lives on,
	// because it makes a second holder by itself.
	refusal string
	isAsync bool
	// isLeaving marks a form whose release runs when the function is left: only
	// what the function returns is used after it.
	isLeaving bool
}

// lifeForm lets a value live on. VALUE is the expression that gives it.
type lifeForm struct {
	name         string
	declarations string
	statement    string
	// copied is the statement for a copy, where the copy has to be made before
	// the function that keeps it.
	copied string
}

// useForm uses the object afterwards. VALUE is its name.
type useForm struct {
	name         string
	declarations string
	statement    string
	result       string
}

func around(name, declarations, body, second, used string) nameForm {
	return nameForm{
		name: name, declarations: declarations, body: body, second: second, used: used,
		isAsync: false, isLeaving: false, refusal: "",
	}
}

func named(name, declarations, before, second string) nameForm {
	return around(name, declarations, before+betweenParts+placeOfValue+betweenParts+placeOfRest, second, originalName)
}

// refused is a form that gets a message whatever lives on.
func refused(message, name, declarations, before, second string) nameForm {
	form := named(name, declarations, before, second)
	form.refusal = message

	return form
}

func secondNames() []nameForm {
	const holder = "class Holder# { inner: Item = { price: 1 }; }"

	const getter = "class Reader# { given: Item = { price: 1 }; get inner#(): Item { return this.given; } }"

	return slices.Concat([]nameForm{
		named("itself", "", "", originalName),
		named("assignment", "", "let second: Item = { price: 2 }; second = item;", secondName),
		named("pattern", "", "const { inner: second } = { inner: item };", secondName),
		named("array pattern", "", "const [second] = [item];", secondName),
		named("assigned pattern", "", "let second: Item = { price: 2 }; ({ inner: second } = { inner: item });",
			secondName),
		named("default value", "", "const { inner: second = item }: { inner?: Item } = {};", secondName),
		named("conditional", "", "const second: Item = item.price > 5 ? { price: 1 } : item;", secondName),
		named("logical", "", "const none: Item | undefined = undefined; const second: Item = none ?? item;",
			secondName),
		named("comma", "", "const second: Item = (spoil(), item);", secondName),
		named("call result", "function same#(given: Item): Item { return given; }", "", "same#(item)"),
		named("tagged template",
			"function tagged#(texts: TemplateStringsArray, given: Item): Item { return given; }", "",
			"tagged#`${item}`"),
		named("spread", "", "const box = { ...{ inner: item } };", "box.inner"),
		named("literal field", "", "const box = { inner: item };", "box.inner"),
		named("literal element", "", "const box = [item];", "box[0]!"),
		named("class field", holder, "const holder = new Holder#(); holder.inner = item;", "holder.inner"),
		named(getterForm, getter, "const reader = new Reader#(); reader.given = item;", "reader.inner#"),
		named("collection", "", "const list = new Map<string, Item>([[\"a\", item]]);", "list.get(\"a\")!"),
	}, secondNamesInFunctions(), secondNamesInPaths())
}

// secondNamesInFunctions release the object in a function inside, or get it
// from one.
func secondNamesInFunctions() []nameForm {
	const outside = "item is declared outside this function"

	const constructed = "class Taker# { inner: Item; constructor(given: Item) { this.inner = given; } }"

	return []nameForm{
		around("closure", "", "const run = (): void => { VALUE }; run(); REST", originalName, originalName),
		around("inner function above", "", "function run(): void { VALUE } run(); REST", originalName, originalName),
		around("inner function below", "", "run(); REST function run(): void { VALUE }", originalName, originalName),
		around("callback", "", "[0].forEach((): void => { VALUE }); REST", originalName, originalName),
		refused(outside, "closure that gives it", "", "const read = (): Item => item;", "read()"),
		refused("captured", "closure in a literal", "", "const box = { read#: (): Item => item };", "box.read#()"),
		refused(outside, "callback that gives it", "", "const list: Item[] = [0].map((): Item => item);", "list[0]!"),
		refused("which stores it", "constructor", constructed, "const taker = new Taker#(item);", "taker.inner"),
	}
}

// secondNamesInPaths are the forms in which the order of the statements
// decides.
func secondNamesInPaths() []nameForm {
	leaving := around("return before finally", "", "try { REST } finally { VALUE }", originalName, originalName)
	leaving.isLeaving = true

	awaited := around("await", "", "const second = await Promise.resolve(item); VALUE REST", secondName, originalName)
	awaited.isAsync = true

	return []nameForm{
		leaving, awaited,
		around("finally", "", "try { spoil(); } finally { VALUE } REST", originalName, originalName),
		around("generator", "function* one#(given: Item): Generator<Item> { yield given; }",
			"for (const second of one#(item)) { VALUE } REST", secondName, originalName),
		around("loop", "", "for (const second of [item]) { VALUE } REST", secondName, originalName),
		around("first name gets another value", "",
			"let first: Item = item; const second = first; first = { price: 2 }; VALUE REST", secondName, originalName),
		around("released name gets another value", "",
			"let first: Item = item; const old = first; VALUE first = { price: 2 }; REST", "first", "old"),
	}
}

func lives() []lifeForm {
	const lower = "const plain: Plain = VALUE; plain.price = -1;"

	const lowerCopy = "const plain: Plain = VALUE; "

	const failure = "class Failure# extends Error { held#: Item = { price: 0 }; } " +
		"function fail#(given: Item): void { const failure = new Failure#(); failure.held# = given; throw failure; }"

	return slices.Concat([]lifeForm{
		{name: "array of the module", declarations: "", statement: "saved.push(VALUE);", copied: ""},
		{
			name: "field",
			declarations: "const vault: { held: Plain } = { held: { price: 1 } }; " +
				"export function open#(): void { vault.held.price = -1; }",
			statement: "vault.held = VALUE;",
			copied:    "",
		},
		{
			name: "map", declarations: "const index = new Map<string, Plain>();",
			statement: "index.set(\"a\", VALUE);",
			copied:    "",
		},
		{
			name: "thrown and caught", declarations: failure,
			statement: "try { fail#(VALUE); } catch (error) { " +
				"if (error instanceof Failure#) { saved.push(error.held#); } }",
			copied: "",
		},
		{
			name: "timer", declarations: "",
			statement: "setTimeout((): void => { " + lower + " }, 0);",
			copied:    lowerCopy + "setTimeout((): void => { plain.price = -1; }, 0);",
		},
		{
			name: "callback of a promise", declarations: "",
			statement: "void Promise.resolve().then((): void => { " + lower + " });",
			copied:    lowerCopy + "void Promise.resolve().then((): void => { plain.price = -1; });",
		},
		{
			name: "async function",
			declarations: "async function later#(given: Plain): Promise<void> " +
				"{ await Promise.resolve(); given.price = -1; }",
			statement: "void later#(VALUE);",
			copied:    "",
		},
		{
			name: functionWord, declarations: "function keep#(given: Item): void { saved.push(given); }",
			statement: "keep#(VALUE);",
			copied:    "",
		},
		{
			name: "two functions",
			declarations: "function keep#(given: Item): void { saved.push(given); } " +
				"function pass#(given: Item): void { keep#(given); }",
			statement: "pass#(VALUE);",
			copied:    "",
		},
	}, livesInMembers())
}

// livesInMembers let a value live on through code that a member runs.
func livesInMembers() []lifeForm {
	return []lifeForm{
		{
			name:         "method",
			declarations: "class Keeper# { take#(given: Item): void { saved.push(given); } }",
			statement:    "new Keeper#().take#(VALUE);",
			copied:       "",
		},
		{
			name:         "setter",
			declarations: "class Keeper# { set held#(given: Item) { saved.push(given); } }",
			statement:    "const keeper = new Keeper#(); keeper.held# = VALUE;",
			copied:       "",
		},
		{
			name: "conversion",
			declarations: "class Text# { constructor(private readonly given: Item) {} " +
				"toString(): string { saved.push(this.given); return \"\"; } }",
			statement: "const text = `${new Text#(VALUE)}`;",
			copied:    "",
		},
		{
			name: "iterator",
			declarations: "class Walk# { constructor(private readonly given: Item) {} " +
				"*[Symbol.iterator](): Generator<number> { saved.push(this.given); yield 1; } }",
			statement: "for (const step of new Walk#(VALUE)) { void step; }",
			copied:    "",
		},
		{
			name: getterForm,
			declarations: "class Size# { constructor(private readonly given: Item) {} " +
				"get size#(): number { saved.push(this.given); return 1; } }",
			statement: "const size = new Size#(VALUE).size#;",
			copied:    "",
		},
	}
}

func laterUses() []useForm {
	return []useForm{
		{name: "returned", declarations: "", statement: "return VALUE;", result: itemName},
		{
			name:         "passed on",
			declarations: "function look#(given: Item): PositiveOrZeroNumber { spoil(); return given.price; }",
			statement:    "return look#(VALUE);", result: "PositiveOrZeroNumber",
		},
		{
			name: "read after a call that writes", declarations: "", statement: "spoil(); return VALUE.price;",
			result: "PositiveOrZeroNumber",
		},
	}
}

// ownershipForm is one combination.
type ownershipForm struct {
	life  lifeForm
	use   useForm
	named nameForm
}

func (form *ownershipForm) String() string {
	return form.named.name + ", " + form.life.name + ", " + form.use.name
}

// lineOfBody is the line of the function of a combination: the lines before it
// declare what it uses.
const lineOfBody = 7

// module is the program of a combination: the object itself lives on.
func (form *ownershipForm) module(number int) moduleFile {
	return form.moduleWith(form.named.second, form.life.statement, number)
}

// moduleOfCopy is the same program in which a copy of the object lives on.
func (form *ownershipForm) moduleOfCopy(number int) moduleFile {
	copied := "{ price: " + form.named.second + ".price }"
	if form.life.copied != "" {
		return form.moduleWith(copied, form.life.copied, number)
	}

	return form.moduleWith(copied, form.life.statement, number)
}

func (form *ownershipForm) moduleWith(value, statement string, number int) moduleFile {
	body := strings.NewReplacer(
		placeOfValue, strings.ReplaceAll(statement, placeOfValue, value),
		placeOfRest, strings.ReplaceAll(form.use.statement, placeOfValue, form.named.used),
	).Replace(form.named.body)

	keyword, result := functionWord, form.use.result
	if form.named.isAsync {
		keyword, result = "async function", "Promise<"+result+">"
	}

	text := strings.Join([]string{
		"import type { PositiveOrZeroNumber } from \"@easter-proven-ts/types\";",
		"interface Item { price: PositiveOrZeroNumber }",
		"interface Plain { price: number }",
		"const saved: Plain[] = [];",
		"function spoil(): void { for (const one of saved) { one.price = -1; } }",
		form.named.declarations + betweenParts + form.life.declarations + betweenParts + form.use.declarations,
		"export " + keyword + " wrong(): " + result + " { const item: Item = { price: 1 }; " + body + " }",
	}, "\n")

	return moduleFile{
		name: "form" + strconv.Itoa(number) + ".ts",
		text: strings.ReplaceAll(text, placeOfNumber, strconv.Itoa(number)),
	}
}

// reportedForms analyses the programs of combinations as the modules of one
// project, and gives what is reported in the function of each.
func reportedForms(test *testing.T, modules []moduleFile) [][]string {
	test.Helper()

	// The ownership rules ask no solver, and without one the test is fast.
	solver := &smt.Solver{Path: "", Rlimit: settings.ResourceLimit}
	reported := make([][]string, len(modules))

	for _, found := range analyzeModules(test, modules, solver).Diagnostics {
		number := slices.IndexFunc(modules, func(module moduleFile) bool {
			return strings.HasSuffix(found.File, "/"+module.name)
		})
		if number < settings.FirstElement {
			test.Fatalf("a diagnostic without its module: %s", found.Message)
		}

		if found.Line == lineOfBody {
			reported[number] = append(reported[number], found.Message)
		}
	}

	return reported
}

func hasCode(message string, code diagnostic.Code) bool {
	return strings.HasPrefix(message, diagnostic.Message(code, ""))
}

// isAboutHolders reports whether a diagnostic comes from the ownership rules.
func isAboutHolders(message string) bool {
	return hasCode(message, diagnostic.UsedAfterMove) || hasCode(message, diagnostic.MovedBorrow) ||
		hasCode(message, diagnostic.SecondHolder)
}

// isExpectedOfCopy reports whether a diagnostic of a program with a copy comes
// from the form of the second name, and not from what lives on. Whether the
// prover follows the object through the form is another question.
func (form *ownershipForm) isExpectedOfCopy(message string) bool {
	return !isAboutHolders(message) || form.named.refusal != "" && strings.Contains(message, form.named.refusal)
}

// pairsOfForms is a selection of the combinations that has every pair of two
// forms of different lists: the third form goes round.
func pairsOfForms() []ownershipForm {
	names, lived, uses := secondNames(), lives(), laterUses()
	selected := make([]ownershipForm, settings.EmptyLength, len(names)*len(lived))

	for first, named := range names {
		for second, life := range lived {
			use := uses[(first+second)%len(uses)]
			if named.isLeaving {
				use = uses[settings.FirstElement]
			}

			selected = append(selected, ownershipForm{named: named, life: life, use: use})
		}
	}

	return selected
}

// TestEveryFormOfASecondNameIsFollowed verifies that an object that lives on
// under a second name with a weaker type is reported when it is used
// afterwards, for every pair of forms, and that a copy is not.
func TestEveryFormOfASecondNameIsFollowed(test *testing.T) {
	test.Parallel()

	forms := pairsOfForms()

	modules, copies := make([]moduleFile, len(forms)), make([]moduleFile, len(forms))
	for number := range forms {
		modules[number] = forms[number].module(number)
		copies[number] = forms[number].moduleOfCopy(number)
	}

	for number, messages := range reportedForms(test, modules) {
		if !slices.ContainsFunc(messages, isAboutHolders) {
			test.Errorf("nothing is reported for %s:\n%s", forms[number].String(), modules[number].text)
		}
	}

	for number, messages := range reportedForms(test, copies) {
		unexpected := slices.DeleteFunc(messages, forms[number].isExpectedOfCopy)
		if len(unexpected) > settings.EmptyLength {
			test.Errorf("the copy is reported for %s:\n%s\n%s", forms[number].String(),
				strings.Join(unexpected, "\n"), copies[number].text)
		}
	}
}
