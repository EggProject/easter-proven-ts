// The programs of tests/language-programs.mjs cover the whole of TypeScript, each wrong one breaks what a type promises, and the plugin says what tests/language-programs/known.json expects: a wrong program that passes without a message stands there with its issue, and so does a correct one that gets a message.
//
// When the plugin catches a program that stood there, or refuses one less, write the file anew: node tests/language-check.mjs, and then npm run format. A program that comes in is a new defect: repair it, or add its issue.
import { TESTED, readKnown, resultsOf } from "./language-check.mjs";
import { elements, elementsIn } from "./language-elements.mjs";
import { EMPTY_LENGTH } from "#scripts/settings.mjs";
import assert from "node:assert/strict";
import exceptions from "./language-programs/without-program.json" with { type: "json" };
import { programsOf } from "./language-programs.mjs";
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
      test(`${matrix}: the plugin refuses no correct program but the known ones`, () => {
        assert.deepEqual(refused, expected?.refused);
      }),
      test(`${matrix}: what passes has an issue`, () => {
        const issues = expected?.issues ?? [];
        assert.equal(issues.length > EMPTY_LENGTH, [...crashed, ...silent].length > EMPTY_LENGTH);
      }),
    ];
  }),
);
