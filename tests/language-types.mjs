// Puts the forms of types around a type with a condition (tests/language-forms.mjs).
import { fill, formOf, joined, stacked, types } from "./language-forms.mjs";

/**
 * A type that is made of forms: how it is written, a wrong and a right value of it, and how the number in it is read.
 * @typedef {{ readonly type: string, readonly make: string, readonly right: string, readonly module: string, readonly files: import("./language-forms.mjs").Files, readonly read: (from: string) => string }} MadeType
 */

const CONTRACT = "PositiveOrZeroNumber";
const WRONG = "-1";
const RIGHT = "1";

/**
 * The modules that a form adds.
 * @param {import("./language-forms.mjs").TypeForm} form - The form.
 * @param {MadeType} inner - The type inside.
 * @param {Readonly<Record<string, string>>} values - What stands in the places of the form.
 * @returns {import("./language-forms.mjs").Files} The modules.
 */
const filesOf = (form, inner, values) => {
  const file = fill(joined(form.file), values);
  const { declaration = "" } = form;
  return {
    // The declarations of the type inside are repeated there: the module cannot see those of the program.
    ...(file !== "" && { [fill("shapes{number}.ts", values)]: stacked([inner.module, file]) }),
    ...(declaration !== "" && {
      [fill("declared{number}.d.ts", values)]: fill(declaration, values),
    }),
  };
};

/**
 * Puts forms of types around the condition.
 * @param {readonly string[]} names - The names of the forms, from the outside.
 * @param {string} source - The number in the value.
 * @returns {MadeType} The type.
 */
const nestType = (names, source) => {
  /**
   * What is made so far.
   * @type {MadeType}
   */
  let made = {
    files: {},
    make: source,
    module: "",
    read: (from) => from,
    right: RIGHT,
    type: CONTRACT,
  };
  for (const [index, name] of names.toReversed().entries()) {
    const form = formOf(types, name);
    const inner = made;
    const number = names.length - index;
    const inside = names.slice(number).join("");
    const values = { inside, number: String(number), type: inner.type };
    made = {
      files: { ...inner.files, ...filesOf(form, inner, values) },
      make: fill(form.make, { ...values, it: inner.make }),
      module: stacked([inner.module, fill(joined(form.module), values)]),
      read: (from) => inner.read(fill(form.read, { from })),
      right: fill(form.make, { ...values, it: inner.right }),
      type: fill(form.type, values),
    };
  }
  return made;
};

export { CONTRACT, RIGHT, WRONG, nestType };
