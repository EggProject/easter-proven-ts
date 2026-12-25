// The programs that the families of tests/wrong-programs/programs.json make: each fills the places of a text with one value of every axis. The Go tests make the same ones (packages/plugin/go/analyze/wrongprograms_test.go).
import { copyFile, mkdir, readFile, symlink, writeFile } from "node:fs/promises";
import { REPOSITORY_ROOT } from "#scripts/settings.mjs";
import path from "node:path";
import process from "node:process";
import { runCaptured } from "#scripts/child-process.mjs";
import vm from "node:vm";

/**
 * What stands in the places of a text; a value "twinX" stands for "x" in the correct twin.
 * @typedef {Readonly<Record<string, string>>} Values
 */

/**
 * The names of the values of a program, by their axes.
 * @typedef {Readonly<Record<string, string>>} Names
 */

/**
 * What an axis can put in the places, by the names of the axis and of the choice.
 * @typedef {Readonly<Record<string, Readonly<Record<string, Values>>>>} Axes
 */

/**
 * A text, the axes whose values fill its places, and the combinations that make no wrong program.
 * @typedef {{ readonly text: readonly string[], readonly axes: Axes, readonly skip?: readonly Names[] }} Family
 */

/**
 * The content of programs.json that this file reads.
 * @typedef {object} Written
 * @property {Readonly<Record<string, Family>>} families - The families.
 * @property {readonly string[]} outsideCode - The code of the package whose code the plugin does not see.
 * @property {readonly string[]} outsideTypes - Its types.
 * @property {readonly string[]} shop - A module of the project that a program can import.
 */

/**
 * A program of a family: its family and the names of its values, and its code.
 * @typedef {Readonly<{ name: string, text: string }>} Program
 */

/**
 * What a compiled module offers.
 * @typedef {Readonly<Record<string, unknown>>} Exports
 */

/**
 * The function around a module of CommonJS.
 * @typedef {(exports: Exports, require: (name: string) => Exports | undefined) => void} Load
 */

const COMPILER = path.join(REPOSITORY_ROOT, "node_modules/typescript/bin/tsc");
const DATA = path.join(REPOSITORY_ROOT, "tests/wrong-programs");
const CONTRACT_TYPES = path.join(REPOSITORY_ROOT, "packages/types");
const OUTSIDE = "outside";
const PROGRAM = "program";
const SHOP = "shop";
const PLACE = /\{(?<name>[a-zA-Z]+)\}/gu;
const TWIN = /^twin(?<first>[A-Z])(?<rest>.*)$/u;
// A program that runs longer than this, in milliseconds, hangs.
const PATIENCE = 5000;

const written = /** @type {Written} */ (
  JSON.parse(await readFile(path.join(DATA, "programs.json"), "utf8"))
);

/**
 * Fills the places of a text until none is left that has a value.
 * @param {string} text - The text.
 * @param {ReadonlyMap<string, string>} values - The values.
 * @returns {string} The text without places.
 */
const fill = (text, values) => {
  const next = text.replaceAll(PLACE, (place, name) => values.get(String(name)) ?? place);
  return next === text ? text : fill(next, values);
};

/**
 * The values of the correct twin: "twinX" in the place of "x".
 * @param {Values} values - The values of the wrong program.
 * @returns {Values} Those of the twin.
 */
const twinValues = (values) => {
  const changed = Object.entries(values).flatMap(([name, value]) => {
    const { first = "", rest = "" } = TWIN.exec(name)?.groups ?? {};
    return first === "" ? [] : [[`${first.toLowerCase()}${rest}`, value]];
  });
  return { ...values, .../** @type {Values} */ (Object.fromEntries(changed)) };
};

/**
 * What a program is made of.
 * @typedef {Readonly<{ names: Names, values: Values }>} Combination
 */

/**
 * Every combination of one value of each axis.
 * @param {Axes} axes - The axes.
 * @returns {readonly Combination[]} The names of the values and what they are.
 */
const combinationsOf = (axes) => {
  /**
   * The combinations of the axes so far.
   * @type {readonly Combination[]}
   */
  let combinations = [{ names: {}, values: {} }];
  for (const [axis, choices] of Object.entries(axes)) {
    const added = [];
    for (const { names, values } of combinations) {
      for (const [name, chosen] of Object.entries(choices)) {
        added.push({ names: { ...names, [axis]: name }, values: { ...values, ...chosen } });
      }
    }
    combinations = added;
  }
  return combinations;
};

/**
 * Whether a list names some of the values of a program.
 * @param {readonly Names[]} list - Names of values of some axes.
 * @param {Names} names - The names of the values.
 * @returns {boolean} True when one entry fits.
 */
const isNamed = (list, names) =>
  list.some((entry) => Object.entries(entry).every(([axis, name]) => names[axis] === name));

/**
 * The programs of all families.
 * @param {(values: Values) => Values} [change] - What is done with the values: nothing for the wrong programs, twinValues for the correct ones.
 * @returns {Program[]} The programs.
 */
const allPrograms = (change = (values) => values) => {
  return Object.entries(written.families).flatMap(([familyName, { axes, skip = [], text }]) => {
    const programs = combinationsOf(axes).filter(({ names }) => !isNamed(skip, names));
    return programs.map(({ names, values }) => {
      const places = new Map(Object.entries(change(values)));
      return {
        name: [familyName, ...Object.values(names)].join("/"),
        text: fill(text.join("\n"), places),
      };
    });
  });
};

/**
 * Compiles programs without the plugin.
 * @param {string} directory - An empty folder for them.
 * @param {readonly Program[]} programs - The programs.
 * @returns {Promise<string>} What the compiler reports.
 */
const compile = async (directory, programs) => {
  const sources = path.join(directory, "src");
  const packages = path.join(directory, "node_modules/@easter-proven-ts");
  await Promise.all([mkdir(sources), mkdir(packages, { recursive: true })]);
  const files = [
    [`${OUTSIDE}.d.ts`, written.outsideTypes.join("\n")],
    [`${SHOP}.ts`, written.shop.join("\n")],
    ...programs.map(({ text }, index) => [`${PROGRAM}${index}.ts`, text]),
  ];
  await Promise.all([
    copyFile(path.join(DATA, "tsconfig.json"), path.join(directory, "tsconfig.json")),
    symlink(CONTRACT_TYPES, path.join(packages, "types"), "dir"),
    ...files.map(async ([name = "", text = ""]) => writeFile(path.join(sources, name), text)),
  ]);
  const { output } = await runCaptured(process.execPath, [COMPILER, "--project", directory], {
    directory,
  });
  return output;
};

/**
 * Runs the modules of a program.
 * @param {(text: string) => unknown} evaluate - Runs a text in the world of the program.
 * @param {readonly (readonly [string, string])[]} modules - Their names and their texts; each can import itself and those before it.
 * @returns {Exports} What the last one exports.
 */
const loadModules = (evaluate, modules) => {
  /**
   * What each module exports so far.
   * @type {ReadonlyMap<string, Exports>}
   */
  const loaded = new Map(modules.map(([name]) => [`./${name}`, {}]));
  for (const [name, text] of modules) {
    const load = /** @type {Load} */ (evaluate(`(function (exports, require) {${text}\n})`));
    load(loaded.get(`./${name}`) ?? {}, (wanted) => loaded.get(wanted));
  }
  return loaded.get(`./${PROGRAM}`) ?? {};
};

/**
 * Runs a compiled program in a world of its own, because it can replace what the library offers.
 * @param {string} directory - The folder the programs were compiled in.
 * @param {number} index - The place of the program among them.
 * @returns {Promise<unknown>} What its function use returns.
 */
const run = async (directory, index) => {
  const [shop = "", program = ""] = await Promise.all(
    [SHOP, `${PROGRAM}${index}`].map(async (name) =>
      readFile(path.join(directory, "out", `${name}.js`), "utf8"),
    ),
  );
  // A new world has no name for the disposal of a resource.
  const { dispose } = Symbol;
  const context = vm.createContext({
    AbortController,
    CustomEvent,
    Event,
    EventTarget,
    URL,
    dispose,
  });
  /**
   * Runs a text in this world.
   * @param {string} text - The text.
   * @returns {unknown} Its value.
   */
  const evaluate = (text) => vm.runInContext(text, context, { timeout: PATIENCE });
  evaluate("Symbol.dispose ??= dispose");

  const { use } = loadModules(evaluate, [
    [OUTSIDE, written.outsideCode.join("\n")],
    [SHOP, shop],
    [PROGRAM, program],
  ]);
  Object.assign(context, { use });
  return evaluate("use()");
};

export { allPrograms, compile, run, twinValues };
