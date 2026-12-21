// A proof must not depend on the names in the source: z3 can answer differently for the same formula under other symbol names, so the plugin never puts a source name in a query. Each fixture below is checked with one identifier renamed (a parameter, a field of an object type), and every diagnostic (code, file, line, condition, reason, counterexample) must be the same, apart from the name itself.
import { copyFile, mkdir, mkdtemp, readFile, rm, symlink, writeFile } from "node:fs/promises";
import assert from "node:assert/strict";
import os from "node:os";
import path from "node:path";
import { runCaptured } from "#scripts/child-process.mjs";
import { test } from "node:test";

/**
 * A fixture, the identifier renamed in it and the names it gets.
 * @typedef {{ readonly fixture: string, readonly renamedIdentifier: string, readonly otherNames: readonly string[] }} RenamingCase
 */

const root = path.resolve(import.meta.dirname, "..");
const ttsc = path.join(root, "node_modules", "ttsc", "lib", "launcher", "ttsc.js");

/**
 * The renamed identifiers: in cp200-unsupported renaming quantity to units once turned a disproof into an exhausted resource limit; in objects-wrong price is a field of an object type, read through objects, spreads and literals; in loops-wrong and loops-unproven total and down are the state of loops, in the candidates of Houdini, the clauses for Spacer and the unrolled counterexamples; in ownership-errors item is the variable moved, borrowed, stored, returned and captured in every ownership diagnostic; in ownership-captures-wrong cart is the variable a function that runs later captures and the function uses afterwards; in async-wrong current is the value await gives, a constant of the resolved type of the callee, in two of the disproved returns.
 * @type {readonly RenamingCase[]}
 */
const renamingCases = [
  {
    fixture: "cp200-unsupported",
    otherNames: ["qty", "units", "count", "amount", "numberOfItemsInTheShoppingCartOfTheCustomer"],
    renamedIdentifier: "quantity",
  },
  {
    fixture: "objects-wrong",
    otherNames: ["cost", "amount", "total", "unitPriceBeforeAnyDiscount"],
    renamedIdentifier: "price",
  },
  {
    fixture: "loops-wrong",
    otherNames: ["sum", "accumulated", "runningTotalOfAllPrices"],
    renamedIdentifier: "total",
  },
  {
    fixture: "loops-unproven",
    otherNames: ["second", "lower", "decreasingCounterOfMatchedValues"],
    renamedIdentifier: "down",
  },
  {
    fixture: "ownership-errors",
    otherNames: ["product", "entry", "purchasedArticleOfTheCustomer"],
    renamedIdentifier: "item",
  },
  {
    fixture: "ownership-captures-wrong",
    otherNames: ["basket", "order", "shoppingBasketOfTheCustomer"],
    renamedIdentifier: "cart",
  },
  {
    fixture: "async-wrong",
    otherNames: ["resolvedPrice", "now", "priceTheServiceAnsweredWith"],
    renamedIdentifier: "current",
  },
];

/**
 * Matches a whole identifier.
 * @param {string} name - The identifier.
 * @returns {RegExp} A global expression that matches it as a whole word.
 */
const wholeWord = (name) => new RegExp(String.raw`\b${name}\b`, "gu");

// The lines of a diagnostic: its header ("src/main.ts:8:10 - error TS200: [CP200] ...") and its detail lines ("  reason:      ..."). The source excerpt below them is left out, because the underline is as long as the renamed code.
const diagnosticLine = /^(?:\S+:\d+:\d+ - error | {2}[a-z]+: )/u;

/**
 * Writes a copy of the fixture in which the renamed identifier has another name.
 * @param {RenamingCase} renaming - The fixture and the renamed identifier.
 * @param {string} name - The name the identifier gets.
 * @param {string} copy - The directory of the copy.
 */
const writeRenamedCopy = async (renaming, name, copy) => {
  const fixture = path.join(root, "tests", "fixtures", renaming.fixture);
  const source = await readFile(path.join(fixture, "src", "main.ts"), "utf8");
  const renamed = source.replaceAll(wholeWord(renaming.renamedIdentifier), () => name);
  await mkdir(path.join(copy, "src"));
  await Promise.all([
    copyFile(path.join(fixture, "tsconfig.json"), path.join(copy, "tsconfig.json")),
    writeFile(path.join(copy, "src", "main.ts"), renamed),
    symlink(path.join(root, "node_modules"), path.join(copy, "node_modules"), "dir"),
  ]);
};

/**
 * Checks a copy of the fixture in which the renamed identifier has another name.
 * @param {RenamingCase} renaming - The fixture and the renamed identifier.
 * @param {string} name - The name the identifier gets.
 * @returns {Promise<{ status: number, diagnostics: string[] }>} The exit status and the lines of the diagnostics without terminal colors, with the name written back as the original identifier.
 */
const checkRenamed = async (renaming, name) => {
  const copy = await mkdtemp(path.join(os.tmpdir(), `easter-proven-ts-rename-${name}-`));
  try {
    await writeRenamedCopy(renaming, name, copy);
    const result = await runCaptured(process.execPath, [ttsc, "check", "--cwd", copy], {
      directory: copy,
      environment: process.env,
    });
    // oxlint-disable-next-line eslint/no-control-regex -- the escape character starts the terminal color codes this removes
    const lines = result.output.replaceAll(/\u{1B}\[[\d;]*m/gu, "").split("\n");
    const diagnostics = lines
      .filter((line) => diagnosticLine.test(line))
      .map((line) => line.replaceAll(wholeWord(name), () => renaming.renamedIdentifier));
    return { diagnostics, status: result.status };
  } finally {
    await rm(copy, { force: true, recursive: true });
  }
};

/**
 * Checks that a fixture gives the same diagnostics for every name of its renamed identifier.
 * @param {RenamingCase} renaming - The fixture and the renamed identifier.
 * @returns {Promise<void>} When the test is done.
 */
const testRenaming = async (renaming) => {
  await test(`${renaming.fixture} gives the same diagnostics for every name of ${renaming.renamedIdentifier}`, async () => {
    const names = [renaming.renamedIdentifier, ...renaming.otherNames];
    const [baseline, ...renamed] = await Promise.all(
      names.map(async (name) => checkRenamed(renaming, name)),
    );
    assert.ok(
      baseline.diagnostics.some((line) => line.includes("[CP")),
      "the fixture reports its diagnostics",
    );
    for (const [index, result] of renamed.entries()) {
      assert.deepEqual(
        result,
        baseline,
        `renaming ${renaming.renamedIdentifier} to ${renaming.otherNames[index] ?? ""} changed the diagnostics`,
      );
    }
  });
};

for (const renaming of renamingCases) {
  // oxlint-disable-next-line eslint/no-await-in-loop -- the renaming tests run one after the other, each with its copies in parallel
  await testRenaming(renaming);
}
