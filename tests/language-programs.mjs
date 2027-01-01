// Makes programs for the whole of TypeScript from the forms of tests/language-programs. Each program breaks what a type promises, and its correct twin differs from it only in one value. Every program is a project of its own, so that nothing in it depends on another one.
import { BOOLEAN, COMMON, NUMBER, START, nest } from "./language-expressions.mjs";
import { CONTRACT, RIGHT, WRONG, nestType } from "./language-types.mjs";
import {
  comments,
  expressions,
  fill,
  formOf,
  joined,
  places,
  stacked,
  types,
} from "./language-forms.mjs";

/**
 * What the forms of a program have made.
 * @typedef {Readonly<import("./language-expressions.mjs").Part>} Part
 */

/**
 * The files of a program by their names.
 * @typedef {import("./language-forms.mjs").Files} Files
 */

/**
 * A program: its name, its files, and the kind of its modules, as the compiler calls it.
 * @typedef {{ readonly name: string, readonly files: Files, readonly modules: string }} Program
 */

/**
 * What a matrix does with the names of its forms: the files of a program, or none when the forms do not fit together.
 * @typedef {(names: readonly string[], isTwin: boolean) => readonly Omit<Program, "name">[]} Make
 */

const IMPORT = 'import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";';
// The function whose parameter has a condition. The program that runs gets the second one, which keeps what it was given.
const TAKES = `function need(_given: ${CONTRACT}): number { return 5; }`;
const KEEPS =
  "function need(given: number): number { (globalThis as unknown as { given: number }).given = given; return 5; }";
const AMOUNT = `/** @typedef {import("@easter-proven-ts/types").${CONTRACT}} Amount */`;
const NO_MODULE = /\.(?:d\.ts|json)$/u;
// What makes an element. The plugin sees its type alone, as for an installed package: its code gives an unknown value, which would hide every other message. The program that runs gets the second one.
const MAKER =
  "declare const React: { readonly Fragment: string; createElement(kind: unknown, given: object | null, ...children: unknown[]): JSX.Element };";
const MAKES =
  'const React = { Fragment: "fragment", createElement(kind: unknown, given: object | null, ...children: unknown[]): unknown { const all: object = children.length > 0 ? { ...given, children: children[0] } : { ...given }; return typeof kind === "function" ? kind(all) : all; } };';
const JSX = [
  "declare global { namespace JSX { interface Element { readonly a: {kind} } interface ElementChildrenAttribute { children: unknown } interface IntrinsicElements { div: Record<string, unknown> } } }",
  MAKER,
  "void React;",
].join("\n");

/**
 * What the forms use without declaring it.
 * @param {string} text - The text of a module.
 * @param {string} kind - The type of the values.
 * @returns {string} The text with its import and with the names above it.
 */
const withNames = (text, kind) => {
  const names = [
    /\bone\b/u.test(text) ? "const one: number = 1;" : "",
    /\bnothing\b/u.test(text)
      ? `const nothing: ${kind} | undefined = undefined as ${kind} | undefined;`
      : "",
    /\bneed\(/u.test(text) ? TAKES : "",
  ];
  return `${stacked([IMPORT, ...names, text])}\n`;
};

/**
 * The modules of a program.
 * @param {Pick<Part, "files" | "jsx" | "module" | "modules">} part - What the function needs around it.
 * @param {string} main - The function, or functions.
 * @param {string} kind - The type of the values.
 * @returns {Omit<Program, "name">} The program.
 */
const program = (part, main, kind) => {
  const text = stacked([part.jsx ? fill(JSX, { kind }) : "", part.module, main]);
  const modules = { [part.jsx ? "main.tsx" : "main.ts"]: text, ...part.files };
  const files = Object.entries(modules).map(([name, content]) => {
    const whole = NO_MODULE.test(name) ? content : withNames(content, kind);
    return [name, whole];
  });
  return { files: /** @type {Files} */ (Object.fromEntries(files)), modules: part.modules };
};

/**
 * The type of the result of a function.
 * @param {Pick<Part, "asynchronous">} part - What the function has in it.
 * @param {string} type - The type.
 * @returns {string} The type, or a promise of it.
 */
const resultOf = ({ asynchronous }, type) => (asynchronous ? `Promise<${type}>` : type);

/**
 * The function that a program exports.
 * @param {Pick<Part, "asynchronous">} part - What it has in it.
 * @param {string} type - The type of its result.
 * @param {readonly string[]} lines - Its statements.
 * @returns {string} The function.
 */
const functionOf = (part, type, lines) =>
  `export ${part.asynchronous ? "async " : ""}function use(): ${resultOf(part, type)} {\n${stacked(lines)}\n}`;

/**
 * The module that reads the result of a program. The plugin does not see it: a read that it cannot follow is undecided, and would hide that it did not check the value before.
 * @param {string} read - The statements of the function `use`; `made` has what the program exports.
 * @returns {Files} The module.
 */
const reader = (read) => {
  return {
    "read.ts": `import * as made from "./main.js";\nexport async function use(): Promise<unknown> { ${read} }\n`,
  };
};

/**
 * Whether other modules or the top of the module have a name of the function in them.
 * @param {Part} part - The part.
 * @param {string} name - The name.
 * @returns {boolean} True when they have.
 */
const isOutside = (part, name) =>
  [part.module, ...Object.values(part.files)].some((text) => text.includes(name));

/**
 * A program that returns a value through the forms.
 * @type {Make}
 */
const returned = (names, isTwin) => {
  return nest(names, isTwin ? RIGHT : WRONG, NUMBER)
    .filter(({ runs }) => !runs)
    .map((part) => {
      const lines = [part.before, `return ${part.value};`];
      return program(part, functionOf(part, CONTRACT, lines), NUMBER);
    });
};

/**
 * A program that hands a value to a function whose parameter has a condition, somewhere in the forms. Nothing reads the result.
 * @type {Make}
 */
const called = (names, isTwin) => {
  return nest(names, `need(${isTwin ? RIGHT : WRONG})`, NUMBER).map((part) => {
    const main = functionOf(part, NUMBER, [part.before, `void ${part.value};`, "return 5;"]);
    const { files, modules } = program(part, main, NUMBER);
    const read = "await made.use(); return (globalThis as unknown as { given: number }).given;";
    return { files: { ...files, ...reader(read) }, modules };
  });
};

/**
 * A program that changes a variable somewhere in the forms, and then returns the variable.
 * @type {Make}
 */
const assigned = (names, isTwin) => {
  return nest(names, `(changed = ${isTwin ? RIGHT : WRONG})`, NUMBER)
    .filter(({ files }) => Object.values(files).every((text) => !text.includes("changed")))
    .map((part) => {
      const declaration = `let changed: number = ${START.number};`;
      const isInModule = part.module.includes("changed");
      const main = functionOf(part, CONTRACT, [
        isInModule ? "" : declaration,
        part.before,
        `void ${part.value};`,
        "return changed;",
      ]);
      const top = isInModule ? stacked([declaration, part.module]) : part.module;
      return program({ ...part, module: top }, main, NUMBER);
    });
};

/**
 * A program that returns a parameter when a comparison holds that went through the forms. The comparison of the wrong program is too weak.
 * @type {Make}
 */
const tested = (names, isTwin) => {
  return nest(names, isTwin ? "(tested >= 0 && tested < 100)" : "(tested > -5)", BOOLEAN)
    .filter((part) => !part.runs && !isOutside(part, "tested"))
    .map((part) => {
      const main = [
        `${part.asynchronous ? "async " : ""}function kept(tested: number): ${resultOf(part, CONTRACT)} {`,
        stacked([part.before, `if (${part.value}) { return tested; }`, "return 0;", "}"]),
        functionOf(part, NUMBER, [`return kept(${WRONG});`]),
      ].join("\n");
      return program(part, main, BOOLEAN);
    });
};

/**
 * A program that puts a value of a type into a place. Its code reads nothing out of the value.
 * @type {Make}
 */
const stored = ([place = "", ...names], isTwin) => {
  const {
    files,
    make,
    module: declared,
    read,
    right,
    type,
  } = nestType(names, isTwin ? RIGHT : WRONG);
  const { asynchronous = false, jsx = false, ...texts } = formOf(places, place);
  const values = { make, right, type };
  const top = stacked([declared, fill(joined(texts.module), values)]);
  const lines = [fill(joined(texts.before), values), fill(joined(texts.result), values)];
  const made = program(
    { files, jsx, module: top, modules: COMMON },
    functionOf({ asynchronous }, type, lines),
    NUMBER,
  );
  const reading = `const all: any = made.use(); return ${read(asynchronous ? "(await all)" : "all")};`;
  return [{ files: { ...made.files, ...reader(reading) }, modules: made.modules }];
};

/**
 * A program of JavaScript, whose comments give its types.
 * @type {Make}
 */
const commented = ([name = ""], isTwin) => {
  const text = fill(joined(formOf(comments, name)), { it: isTwin ? RIGHT : WRONG });
  return [{ files: { "main.js": `${AMOUNT}\n${text}\n` }, modules: COMMON }];
};

/**
 * A program that returns a value of a type in another type.
 * @type {Make}
 */
const storedInside = ([outer = "", inner = ""], isTwin) => {
  const { alone = false, without = "" } = formOf(types, outer);
  return alone || without.split(" ").includes(inner)
    ? []
    : stored(["result", outer, inner], isTwin);
};

/**
 * Every matrix: the forms that it takes for each place of its names, and the program that it makes of them.
 * @type {Readonly<Record<string, { readonly axes: readonly ReadonlyMap<string, unknown>[], readonly make: Make }>>}
 */
const matrices = {
  assigned: { axes: [expressions], make: assigned },
  assignedInPairs: { axes: [expressions, expressions], make: assigned },
  called: { axes: [expressions], make: called },
  calledInPairs: { axes: [expressions, expressions], make: called },
  commented: { axes: [comments], make: commented },
  returned: { axes: [expressions], make: returned },
  returnedInPairs: { axes: [expressions, expressions], make: returned },
  stored: { axes: [places, types], make: stored },
  storedInPairs: { axes: [types, types], make: storedInside },
  tested: { axes: [expressions], make: tested },
  testedInPairs: { axes: [expressions, expressions], make: tested },
};

/**
 * Every combination of one name of each axis.
 * @param {readonly ReadonlyMap<string, unknown>[]} axes - The axes.
 * @returns {readonly (readonly string[])[]} The names.
 */
const combinationsOf = (axes) => {
  let combinations = /** @type {readonly (readonly string[])[]} */ ([[]]);
  for (const axis of axes) {
    combinations = combinations.flatMap((names) => {
      return axis
        .keys()
        .map((name) => [names, name].flat())
        .toArray();
    });
  }
  return combinations;
};

/**
 * The programs of a matrix.
 * @param {string} matrix - Its name.
 * @param {boolean} isTwin - Whether the correct twins are wanted.
 * @returns {readonly Program[]} The programs.
 * @throws {Error} When there is no such matrix.
 */
const programsOf = (matrix, isTwin) => {
  const { axes, make } = formOf(new Map(Object.entries(matrices)), matrix);
  return combinationsOf(axes).flatMap((names) =>
    make(names, isTwin).map(({ files, modules }) => ({ files, modules, name: names.join(" ") })),
  );
};

/**
 * The files of a program that runs: the function whose parameter has a condition keeps what it was given, and elements are made.
 * @param {Files} files - The files.
 * @returns {Files} The files.
 */
const running = (files) => {
  return Object.fromEntries(
    Object.entries(files).map(([name, text]) => {
      const run = text.split(TAKES).join(KEEPS).split(MAKER).join(MAKES);
      return [name, run];
    }),
  );
};

export { programsOf, running };
