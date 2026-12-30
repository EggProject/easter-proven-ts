// The forms of tests/language-programs, from which tests/language-programs.mjs makes its programs, and how their texts are filled in.
//
// - expressions.json: every place where an expression can stand, and every statement, declaration and operator around it. `value` gives back what stands in `{it}`; with `runs` it only runs it.
// - types.json: every way to write a type around `{type}`: `make` makes a value of it, and `read` takes the value out again.
// - places.json: every place where a value gets a type.
// - comments.json: every place where a comment of a JavaScript file gives a type.
import commentForms from "./language-programs/comments.json" with { type: "json" };
import expressionForms from "./language-programs/expressions.json" with { type: "json" };
import placeForms from "./language-programs/places.json" with { type: "json" };
import typeForms from "./language-programs/types.json" with { type: "json" };

/**
 * A text, or its lines.
 * @typedef {string | readonly string[]} Text
 */

/**
 * A form of expressions.json. `before` stands before the statement with the value, `module` at the top of the module, `file` in a module of its own that `reexport` can hand on. `data` is a JSON file, so only a number can stand in it. `only` names the one type that the form takes, and `ecmascript` a form that CommonJS does not have.
 * @typedef {{ readonly value: string, readonly before?: Text, readonly module?: Text, readonly file?: Text, readonly reexport?: string, readonly data?: string, readonly only?: string, readonly runs?: boolean, readonly asynchronous?: boolean, readonly jsx?: boolean, readonly notInJsx?: boolean, readonly ecmascript?: boolean }} ExpressionForm
 */

/**
 * A form of types.json. `file` is a module that declares the type, and `declaration` a file that declares such a module. With `alone` no other form stands inside: what that one declares cannot be imported there. `without` names the forms that cannot: a promise of a promise is one promise, and a unique symbol that two modules declare is two symbols. `{inside}` is the name of the form inside, for what is global in all programs.
 * @typedef {{ readonly type: string, readonly without?: string, readonly make: string, readonly read: string, readonly module?: Text, readonly file?: Text, readonly declaration?: string, readonly alone?: boolean, readonly asynchronous?: boolean }} TypeForm
 */

/**
 * A place of places.json.
 * @typedef {{ readonly result: Text, readonly before?: Text, readonly module?: Text, readonly asynchronous?: boolean, readonly jsx?: boolean }} Place
 */

/**
 * The files of a program by their names. The plugin checks all of them but `read.ts`, which shows what the program does.
 * @typedef {Readonly<Record<string, string>>} Files
 */

/**
 * The forms of expressions by their names.
 * @type {ReadonlyMap<string, ExpressionForm>}
 */
const expressions = new Map(Object.entries(expressionForms));
/**
 * The forms of types by their names.
 * @type {ReadonlyMap<string, TypeForm>}
 */
const types = new Map(Object.entries(typeForms));
/**
 * The places by their names.
 * @type {ReadonlyMap<string, Place>}
 */
const places = new Map(Object.entries(placeForms));
/**
 * The forms of comments by their names.
 * @type {ReadonlyMap<string, Text>}
 */
const comments = new Map(Object.entries(commentForms));
const PLACE = /\{(?<name>[a-z]+)\}/gu;

/**
 * The form with a name.
 * @template Form - What the forms are.
 * @param {ReadonlyMap<string, Form>} forms - The forms.
 * @param {string} name - The name.
 * @returns {Form} The form.
 * @throws {Error} When there is none.
 */
const formOf = (forms, name) => {
  if (!forms.has(name)) {
    throw new Error(`there is no form ${name}`);
  }
  return /** @type {Form} */ (forms.get(name));
};

/**
 * The text of the lines.
 * @param {Text} text - The text, or its lines.
 * @returns {string} The text.
 */
const joined = (text = "") => (typeof text === "string" ? text : text.join("\n"));

/**
 * Fills the places of a text. What it puts there is not filled again: it can have the places of another form.
 * @param {string} text - The text.
 * @param {Readonly<Record<string, string>>} values - The values by the names of the places.
 * @returns {string} The text.
 */
const fill = (text, values) =>
  text.replaceAll(PLACE, (place, name) => values[String(name)] ?? place);

/**
 * Puts texts below each other.
 * @param {readonly string[]} texts - The texts.
 * @returns {string} One text without the empty ones.
 */
const stacked = (texts) => texts.filter((text) => text !== "").join("\n");

export { comments, expressions, fill, formOf, joined, places, stacked, types };
