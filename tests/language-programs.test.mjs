// The programs of tests/language-programs.mjs cover the whole of TypeScript, each wrong one breaks what a type promises, and the plugin says what tests/language-programs/known.json expects: a wrong program that passes without a message stands there with its issue, and a correct one that gets a message stands there by its name.
//
// When the plugin catches a program that stood there, or refuses one less, write the file anew: node tests/language-check.mjs, and then npm run format. A program that comes in is a new defect: repair it, or add its issue.
import { TESTED, TWINS_CHECKED, readKnown, resultOf, resultsOf } from "./language-check.mjs";
import { elements, elementsIn } from "./language-elements.mjs";
import { EMPTY_LENGTH } from "#scripts/settings.mjs";
import assert from "node:assert/strict";
import exceptions from "./language-programs/without-program.json" with { type: "json" };
import { programsOf } from "./language-programs.mjs";
import { run } from "./language-run.mjs";
import { test } from "node:test";

// These have every form: the others only combine them.
const programs = ["returned", "called", "tested", "commented", "stored"].flatMap((matrix) => {
  return programsOf(matrix, false).filter(
    ({ name }) => matrix !== "stored" || name.startsWith("result ") || name.endsWith(" plain"),
  );
});

/**
 * The elements that no program has.
 * @param {ReadonlySet<string>} wanted - The elements.
 * @param {readonly import("./language-programs.mjs").Program[]} made - The programs.
 * @returns {readonly string[]} The missing ones.
 */
const missingIn = (wanted, made) => {
  const modules = made.flatMap(({ files }) =>
    Object.entries(files).filter(([name]) => name !== "read.ts" && !name.endsWith(".json")),
  );
  const found = elementsIn(new Map(modules.map(([name, text]) => [text, name])));
  return [...wanted.difference(found)].toSorted((one, other) => one.localeCompare(other));
};

await test("every element of the installed TypeScript is in a program or has a reason", () => {
  const explained = exceptions.flatMap(({ elements: names }) => names.split(" "));
  assert.deepEqual(
    missingIn(elements, programs),
    explained.toSorted((one, other) => one.localeCompare(other)),
  );
});

await test("an element whose only program is taken away is missed", () => {
  const others = programs.filter(({ files }) =>
    Object.values(files).every((text) => !/\bwhile\b/u.test(text)),
  );
  assert.deepEqual(missingIn(new Set(["WhileStatement", "WhileStatement.expression"]), others), [
    "WhileStatement",
    "WhileStatement.expression",
  ]);
});

await test("a program that does not compile hides no error of another one, and no program reads what another one has left", async () => {
  const modules = "commonjs";
  const [calling] = programsOf("called", false);
  const works = "export function use(): number { return 5; }";
  const made = [
    calling,
    { files: { ...calling.files, "main.ts": works }, modules, name: "callsNothing" },
    { files: { "main.ts": "export const = 1;" }, modules, name: "wrongSyntax" },
    { files: { "main.ts": `const text: string = 1;\n${works}` }, modules, name: "wrongType" },
  ];
  const values = await run(made);
  assert.deepEqual(
    made.map((program) => typeof values.get(program)),
    ["number", "undefined", "string", "string"],
  );
});

await test("a crash on a correct twin is a crash, and a program that does not work is only unexpected", () => {
  const program = { files: {}, modules: "commonjs", name: "form" };
  const messages = ["the plugin crashed: a"];
  const twin = { isTwin: true, messages, program, value: 1 };
  const nothing = { crashed: [], refused: [], silent: [], unexpected: [] };
  assert.deepEqual(resultOf([twin]), { ...nothing, crashed: ["form"] });
  assert.deepEqual(resultOf([twin, { ...twin, isTwin: false, value: -1 }]), {
    ...nothing,
    crashed: ["form"],
  });
  assert.deepEqual(resultOf([{ isTwin: false, messages: [], program, value: "an error" }]), {
    ...nothing,
    unexpected: ["form"],
  });
});

const [known, results] = await Promise.all([readKnown(), resultsOf(TESTED)]);

await Promise.all(
  Object.entries(results).flatMap(([matrix, { crashed, refused, silent, unexpected }]) => {
    const expected = known[matrix];
    return [
      test(`${matrix}: each wrong program breaks its type, and each correct one keeps it`, () => {
        assert.deepEqual(unexpected, []);
      }),
      test(`${matrix}: the plugin catches every wrong program but the known ones`, () => {
        assert.deepEqual(
          { crashed, silent },
          { crashed: expected?.crashed, silent: expected?.silent },
        );
      }),
      test(`${matrix}: the plugin refuses no correct program but the known ones, or nobody has checked them`, () => {
        assert.deepEqual(
          TWINS_CHECKED.has(matrix) ? [refused] : [],
          [expected?.refused].filter(Boolean),
        );
      }),
      test(`${matrix}: what passes has an issue`, () => {
        const issues = expected?.issues ?? [];
        assert.equal(issues.length > EMPTY_LENGTH, [...crashed, ...silent].length > EMPTY_LENGTH);
      }),
    ];
  }),
);
