// What the plugin says about the programs of tests/language-programs.mjs, and what is known about it (tests/language-programs/known.json).
//
// Started by itself it writes that file anew: node tests/language-check.mjs, and then npm run format. With the names of matrices it only prints their results, for those that the test leaves out because they take too long: node tests/language-check.mjs calledInPairs.
import { ARGUMENTS_START, EMPTY_LENGTH } from "#scripts/settings.mjs";
import { check, run } from "./language-run.mjs";
import { readFile, writeFile } from "node:fs/promises";
import { programsOf } from "./language-programs.mjs";

/**
 * Programs by the first name of their forms, with their second names behind a colon.
 * @typedef {readonly string[]} Names
 */

/**
 * What a matrix gives: the programs that do not do what they should, the wrong ones that pass without a message, the correct twins that get one, and those, wrong or correct, on which the plugin crashes.
 * @typedef {{ readonly unexpected: Names, readonly silent: Names, readonly refused: Names, readonly crashed: Names }} Result
 */

/**
 * What is known of a matrix, with the issues that repair the wrong programs that pass and the crashes. Without `refused`, nobody has checked its correct twins.
 * @typedef {{ readonly issues: readonly number[], readonly silent: Names, readonly refused?: Names, readonly crashed: Names }} Known
 */

/**
 * The matrices that the test runs, and whether their correct twins are checked too. The twins of the others take as long as they do.
 * @type {Readonly<Record<string, boolean>>}
 */
const TESTED = {
  assigned: true,
  called: true,
  commented: true,
  returned: true,
  stored: false,
  storedInPairs: false,
  tested: true,
};
const TWINS_CHECKED = new Set(Object.keys(TESTED).filter((matrix) => TESTED[matrix]));
const KNOWN = new URL("language-programs/known.json", import.meta.url);
const CRASHED = "the plugin crashed: ";

/**
 * Reads what is known.
 * @returns {Promise<Readonly<Record<string, Known | undefined>>>} What is known of each matrix.
 */
const readKnown = async () => {
  const text = await readFile(KNOWN, "utf8");
  return /** @type {Readonly<Record<string, Known | undefined>>} */ (JSON.parse(text));
};

/**
 * Gathers the programs by their first form.
 * @param {readonly { readonly program: import("./language-programs.mjs").Program }[]} programs - The programs.
 * @returns {Names} A line for each first form.
 */
const gathered = (programs) => {
  const names = programs.map(({ program }) => program.name.split(" "));
  return Map.groupBy(names, ([first = ""]) => first)
    .entries()
    .map(([first, group]) => {
      const others = group.flatMap(([, ...rest]) => rest);
      return others.length === EMPTY_LENGTH ? first : `${first}: ${others.join(" ")}`;
    })
    .toArray();
};

/**
 * Whether the plugin crashed on a program.
 * @param {readonly string[]} messages - Its messages.
 * @returns {boolean} True when it did.
 */
const isCrash = (messages) => messages.some((text) => text.startsWith(CRASHED));

/**
 * A program of a matrix, what it gives back, and what the plugin says about it.
 * @typedef {{ readonly isTwin: boolean, readonly program: import("./language-programs.mjs").Program, readonly messages: readonly string[], readonly value: unknown }} Checked
 */

/**
 * What a matrix gives.
 * @param {readonly Checked[]} entries - Its programs.
 * @returns {Result} The names of the programs that matter.
 */
const resultOf = (entries) => {
  // The plugin has not seen the others.
  const working = entries.filter(({ value }) => typeof value === "number");
  const wrong = working.filter(({ isTwin }) => !isTwin);
  const twins = working.filter(({ isTwin }) => isTwin);
  const crashes = working.filter(({ messages }) => isCrash(messages));
  // A wrong program and its twin have one name.
  const crashed = new Map(crashes.map((entry) => [entry.program.name, entry]));
  return {
    crashed: gathered(crashed.values().toArray()),
    refused: gathered(
      twins.filter(({ messages }) => messages.length > EMPTY_LENGTH && !isCrash(messages)),
    ),
    silent: gathered(wrong.filter(({ messages }) => messages.length === EMPTY_LENGTH)),
    unexpected: gathered(
      entries.filter(({ isTwin, value }) => {
        const isNegative = Number(value) < EMPTY_LENGTH;
        return typeof value !== "number" || isTwin === isNegative;
      }),
    ),
  };
};

/**
 * Runs matrices, and has the plugin check them.
 * @param {Readonly<Record<string, boolean>>} matrices - Their names, and whether their twins are checked too.
 * @returns {Promise<Readonly<Record<string, Result>>>} What each gives.
 */
const resultsOf = async (matrices) => {
  const all = Object.entries(matrices).flatMap(([matrix, hasTwins]) => {
    const kinds = hasTwins ? [false, true] : [false];
    return kinds.flatMap((isTwin) =>
      programsOf(matrix, isTwin).map((program) => ({ isTwin, matrix, program })),
    );
  });
  const programs = all.map(({ program }) => program);
  const values = await run(programs);
  // Two forms can fit together badly, such as an `await` inside a function that is not asynchronous. One program that does not compile ends the check of all others, so the plugin gets only those that work.
  const messages = await check(
    programs.filter((program) => typeof values.get(program) === "number"),
  );
  const entries = all.map(({ isTwin, matrix, program }) => {
    const found = messages.get(program) ?? [];
    return { isTwin, matrix, messages: found, program, value: values.get(program) };
  });
  return Object.fromEntries(
    Map.groupBy(entries, ({ matrix }) => matrix)
      .entries()
      .map(([matrix, group]) => [matrix, resultOf(group)]),
  );
};

if (import.meta.main) {
  const asked = process.argv.slice(ARGUMENTS_START);
  if (asked.length > EMPTY_LENGTH) {
    const results = await resultsOf(Object.fromEntries(asked.map((name) => [name, true])));
    console.log(JSON.stringify(results));
  } else {
    const known = await readKnown();
    const results = await resultsOf(TESTED);
    const written = Object.entries(results).map(([matrix, { crashed, refused, silent }]) => {
      const { issues = [] } = known[matrix] ?? {};
      const twins = TWINS_CHECKED.has(matrix) ? { refused } : {};
      return [matrix, { crashed, issues, ...twins, silent }];
    });
    const text = JSON.stringify(Object.fromEntries(written));
    await writeFile(KNOWN, `${text}\n`);
  }
}

export { TESTED, TWINS_CHECKED, readKnown, resultOf, resultsOf };
