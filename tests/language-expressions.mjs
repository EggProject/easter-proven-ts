// Puts the forms of expressions around an expression (tests/language-forms.mjs).
import { expressions, fill, formOf, joined, stacked } from "./language-forms.mjs";

/**
 * What the forms so far have made: the value, what stands before it and at the top of the module, the other modules, and what the whole program needs.
 * @typedef {object} Part
 * @property {string} value - The expression.
 * @property {string} before - The statements before it.
 * @property {string} module - The declarations at the top of the module.
 * @property {import("./language-forms.mjs").Files} files - The other modules.
 * @property {boolean} runs - Whether the expression inside only runs, and its value is lost.
 * @property {boolean} asynchronous - Whether the function around it is asynchronous.
 * @property {boolean} jsx - Whether it has JSX.
 * @property {boolean} notInJsx - Whether a file with JSX cannot have it.
 * @property {string} modules - The kind of its modules, as the compiler calls it.
 */

const BOOLEAN = "boolean";
const NUMBER = "number";
const COMMON = "commonjs";
const ECMASCRIPT = "esnext";
// What a value has before a program changes it: nothing that the condition forbids.
const START = { [BOOLEAN]: "false", [NUMBER]: "5" };
const COMPONENTS = [
  "function Show{number}(given: { a: {kind} }): JSX.Element { return given; }",
  "function Text{number}(given: { a: {kind}; children: string }): JSX.Element { return given; }",
  "function Hold{number}(given: { children: {kind} }): JSX.Element { return { a: given.children }; }",
  "function Wrap{number}(given: { b: JSX.Element }): JSX.Element { return given.b; }",
].join("\n");

/**
 * Whether a form cannot stand around a part.
 * @param {string} kind - The type of the value.
 * @param {import("./language-forms.mjs").ExpressionForm} form - The form.
 * @param {Readonly<Part>} part - The part.
 * @returns {boolean} True when it cannot.
 */
const isImpossible = (kind, { data = "", jsx = false, notInJsx = false, only = kind }, part) => {
  return (
    only !== kind ||
    (data !== "" && Number.isNaN(Number(part.value))) ||
    (notInJsx && part.jsx) ||
    (jsx && part.notInJsx)
  );
};

/**
 * The modules that a form adds.
 * @param {import("./language-forms.mjs").ExpressionForm} form - The form.
 * @param {string} file - The text of the module that hands the value over; empty when there is none.
 * @param {Readonly<Record<string, string>>} values - What stands in its places.
 * @returns {import("./language-forms.mjs").Files} The modules.
 */
const filesOf = ({ data = "", reexport = "" }, file, values) => {
  const added = [
    [fill("other{number}.ts", values), file],
    [fill("data{number}.json", values), fill(data, values)],
    [fill("again{number}.ts", values), fill(reexport, values)],
  ];
  return /** @type {import("./language-forms.mjs").Files} */ (
    Object.fromEntries(added.filter(([, text]) => text !== ""))
  );
};

/**
 * Puts a form around a part.
 * @param {import("./language-forms.mjs").ExpressionForm} form - The form.
 * @param {Readonly<Part>} part - What stands in its place `{it}`.
 * @param {Readonly<Record<string, string>>} values - What stands in its other places.
 * @returns {Part} The form with the part in it.
 */
const wrap = (form, part, values) => {
  const texts = [form.value, joined(form.before), joined(form.module), joined(form.file)];
  const hasPlace = texts.some((text) => text.includes("{before}"));
  const moved = part.before === "" ? "" : `${part.before}\n`;
  const filled = texts.map((text) => fill(text, { ...values, before: moved, it: part.value }));
  const [value = "", before = "", top = "", file = ""] = filled;
  const above = hasPlace ? "" : moved;
  // The part stands in the other module when the form has its place only there.
  const isInFile = joined(form.file).includes("{it}");
  const other = isInFile ? stacked([part.module, `${above}${file}`]) : file;
  const { asynchronous = false, ecmascript = false, jsx = false, notInJsx = false } = form;
  return {
    asynchronous: part.asynchronous || asynchronous,
    before: `${isInFile ? "" : above}${before}`,
    files: { ...part.files, ...filesOf(form, other, { ...values, it: part.value }) },
    jsx: part.jsx || jsx,
    module: stacked([isInFile ? "" : part.module, top, jsx ? fill(COMPONENTS, values) : ""]),
    modules: ecmascript ? ECMASCRIPT : part.modules,
    notInJsx: part.notInJsx || notInJsx,
    runs: part.runs || form.runs === true,
    value,
  };
};

/**
 * Puts forms around an expression.
 * @param {readonly string[]} names - The names of the forms, from the outside.
 * @param {string} source - The expression.
 * @param {string} kind - Its type.
 * @returns {readonly Part[]} The part, or none when the forms do not fit together.
 */
const nest = (names, source, kind) => {
  /**
   * What is made so far.
   * @type {Part}
   */
  let part = {
    asynchronous: false,
    before: "",
    files: {},
    jsx: false,
    module: "",
    modules: COMMON,
    notInJsx: false,
    runs: false,
    value: source,
  };
  const start = kind === BOOLEAN ? START.boolean : START.number;
  for (const [index, name] of names.toReversed().entries()) {
    const form = formOf(expressions, name);
    if (isImpossible(kind, form, part)) {
      return [];
    }
    part = wrap(form, part, { kind, number: String(names.length - index), start });
  }
  return [part];
};

export { BOOLEAN, COMMON, NUMBER, START, nest };
