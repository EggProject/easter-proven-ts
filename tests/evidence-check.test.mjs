// Tests of scripts/evidence-check.mjs. tests/evidence-title.test.mjs tests the step of title.yml that runs it, and tests/home-folder-hooks.test.mjs the hook.
import { EMPTY_LENGTH, REPOSITORY_ADDRESS, SCRIPTS_PATH, SUCCESS } from "#scripts/settings.mjs";
import {
  ENVIRONMENT,
  FOUND,
  NOT_CHECKED,
  commit,
  git,
  stage,
  withRepository,
} from "./home-folder-repository.mjs";
import { LINK, PLUGIN_FILE, SOURCES } from "./evidence-title.mjs";
import assert from "node:assert/strict";
import path from "node:path";
import { runCaptured } from "#scripts/child-process.mjs";
import { test } from "node:test";
import { writeFile } from "node:fs/promises";

/**
 * What a command printed, and its exit status.
 * @typedef {import("#scripts/child-process.mjs").CapturedRun} CapturedRun
 */

const SCRIPT = path.join(SCRIPTS_PATH, "evidence-check.mjs");
/**
 * Runs the check.
 * @param {string} directory - The repository.
 * @param {readonly string[]} commandArguments - The arguments before the file.
 * @param {string} text - The text of the file.
 * @returns {Promise<CapturedRun>} What it prints and its exit status.
 */
const check = async (directory, commandArguments, text) => {
  const file = path.join(directory, ".git", "text");
  await writeFile(file, text);
  const options = { directory, environment: ENVIRONMENT };
  const result = await runCaptured(process.execPath, [SCRIPT, ...commandArguments, file], options);
  return result;
};

/**
 * Checks several texts one after the other and expects a status for each.
 * @param {string} directory - The repository.
 * @param {readonly string[]} commandArguments - The arguments before the file.
 * @param {readonly (readonly [string, number])[]} cases - Each text and its status.
 * @returns {Promise<void>} When they are compared.
 */
const expectStatuses = async (directory, commandArguments, cases) => {
  const [next, ...rest] = cases;
  const [text, expected] = next;
  const { output, status } = await check(directory, commandArguments, text);
  assert.equal(status, expected, `${text}\n${output}`);
  if (rest.length > EMPTY_LENGTH) {
    await expectStatuses(directory, commandArguments, rest);
  }
};

await test("a commit that changes the code of the plugin needs a source or the words of a search", async () => {
  await withRepository(async (directory) => {
    await stage(directory, { [PLUGIN_FILE]: "changed\n" });
    await expectStatuses(
      directory,
      ["commit"],
      [
        ["fix: repair it", FOUND],
        [`fix: repair it\n\nsee ${LINK}`, FOUND],
        ["fix: repair it\n\nResearch:", FOUND],
        ["fix: repair it\n\nResearch: done", FOUND],
        ["fix: repair it\n\nResearch: nothing found", FOUND],
        ['fix: repair it\n\nResearch: searched "", nothing found', FOUND],
        [`fix: repair it\n\nResearch: ${REPOSITORY_ADDRESS}/issues/30`, FOUND],
        [`fix: repair it\n\nResearch: ${LINK}\nRefs: #30`, SUCCESS],
        [`fix: repair it\n\n<!-- in a text\nResearch: ${LINK}`, SUCCESS],
        [`fix: repair it\n\nResearch: a method: <${LINK}>`, SUCCESS],
        ['fix: repair it\n\nResearch: searched "growing types", nothing found', SUCCESS],
        [`fix: repair it\n\nResearch: ${REPOSITORY_ADDRESS}.`, FOUND],
        [`fix: repair it\n\nResearch: ${REPOSITORY_ADDRESS.replace("https", "http")}/a`, FOUND],
        [`fix: repair it\n\nResearch: ${REPOSITORY_ADDRESS.replace("//", "//www.")}/a`, FOUND],
        ['fix: repair it\n\nResearch: searched "<the words>", nothing found', FOUND],
        ['fix: repair it\n\nResearch: searched "{{words}}", nothing found', FOUND],
        [
          `fix: repair it\n\nResearch: https://raw.githubusercontent.com/wiki${REPOSITORY_ADDRESS.replace("https://github.com", "")}/Home.md`,
          FOUND,
        ],
        [`fix: repair it\n\nResearch: ${REPOSITORY_ADDRESS}.git`, FOUND],
        [`fix: repair it\n\nResearch: ${REPOSITORY_ADDRESS.replace("com/", "com//")}`, FOUND],
        [
          "fix: repair it\n\nResearch: https://api.github.com/repos/eggproject/easter-proven-ts",
          FOUND,
        ],
        [
          "fix: repair it\n\nResearch: https://raw.githubusercontent.com/EggProject/easter-proven-ts/main/a",
          FOUND,
        ],
        [`fix: repair it\n\nResearch: ${REPOSITORY_ADDRESS}-examples/issues/1`, SUCCESS],
      ],
    );
    const { output } = await check(directory, ["commit"], "fix: repair it");
    assert.ok(output.includes(PLUGIN_FILE), output);
    assert.match(output, /^Research: <the link/mu);
    assert.match(output, /^Research: searched "<the words>", nothing found$/mu);
  });
});

await test("only the code of the plugin asks a commit for its sources", async (context) => {
  /**
   * The status of each changed file.
   * @type {Readonly<Record<string, number>>}
   */
  const cases = {
    "docs/packages/file.go": SUCCESS,
    "package-lock.json": SUCCESS,
    "packages/plugin/LICENSE": SUCCESS,
    "packages/plugin/README.md": SUCCESS,
    "packages/plugin/go/solvers/binaries.json": FOUND,
    "packages/plugin/package.json": SUCCESS,
    "packages/plugin/package.json.go": FOUND,
    "packages/types/index.d.ts": FOUND,
    "packages/z3-linux-x64/LICENSE.txt": SUCCESS,
    "scripts/file.mjs": SUCCESS,
  };
  await Promise.all(
    Object.entries(cases).map(async ([file, expected]) => {
      await context.test(file, async () => {
        await withRepository(async (directory) => {
          await stage(directory, { [file]: "changed\n" });
          await expectStatuses(directory, ["commit"], [["fix: repair it", expected]]);
        });
      });
    }),
  );
});

await test("a deleted and a moved file of the plugin count as a change", async () => {
  await withRepository(async (directory) => {
    await commit(directory, "add", { [PLUGIN_FILE]: "content\n" });
    await git(directory, ["mv", PLUGIN_FILE, "file.go"]);
    await expectStatuses(directory, ["commit"], [["refactor: move it", FOUND]]);
    await git(directory, ["rm", "--quiet", "--cached", "file.go"]);
    await expectStatuses(directory, ["commit"], [["refactor: delete it", FOUND]]);
  });
});

await test("a commit without a staged change needs no source, also after a change of the plugin", async () => {
  await withRepository(async (directory) => {
    await commit(directory, "add", { [PLUGIN_FILE]: "content\n" });
    await expectStatuses(directory, ["commit"], [["chore: start the work", SUCCESS]]);
  });
});

await test("a description names the sources of a change of the plugin", async () => {
  await withRepository(async (directory) => {
    await commit(directory, "work", { [PLUGIN_FILE]: "changed\n" });
    await expectStatuses(
      directory,
      ["sources", "base", "HEAD"],
      [
        ["", FOUND],
        [`- Searched: types\n- Found: ${LINK}`, FOUND],
        ["## Sources\n- Searched: {{words}}\n- Found: {{claim}}: {{link}}", FOUND],
        [`## Sources\n- Searched:\n- Found: ${LINK}`, FOUND],
        [`## Sources\n<details>\n\n- Found: ${LINK}\n- Searched:\n\n</details>`, FOUND],
        ["## Sources\n- Searched: types\n- Found: a method", FOUND],
        ["## Sources\n- Searched: types\n- Found: ht<b>tps://example.com/a", FOUND],
        [`## Sources\n- Searched: types\n- Found: ${REPOSITORY_ADDRESS}`, FOUND],
        [`## Sources\n- Searched: types\n## Why\n- Found: ${LINK}`, FOUND],
        [`<!--\n${SOURCES}\n-->`, FOUND],
        [`## Sources\n- Searched: types\n- Found: a method <!-- ${LINK} -->`, FOUND],
        [`text\n\n<!--\n\n${SOURCES}`, FOUND],
        [SOURCES, SUCCESS],
        [`\`\`\`foo\`\`\` is dropped.\n\n${SOURCES}`, SUCCESS],
        [`text\n\n ${SOURCES.replace("Sources", "Sources ##")}`, SUCCESS],
        [
          `## How\n- \`\`\`sh\n  npm test\n  \`\`\`\n\n## Sources\n- Searched: x\n- Found: ${LINK}`,
          SUCCESS,
        ],
        [
          `One \` here:\n\`\`\`sh\necho \`date\`\n\`\`\`\n\n## Sources\n- Searched: x\n- Found: ${LINK}`,
          SUCCESS,
        ],
        [`## Sources\n- Searched: types\n- Found:\n  - a method:\n    ${LINK}`, SUCCESS],
        [`## Sources\n- Searched:\n  - growing types\n- Found: ${LINK}`, SUCCESS],
        [`## Sources\n- Searched:\n- Found: ${LINK}`, FOUND],
        [`## Sources\n- Searched: types\n- Found: a method\n\n### Notes\n${LINK}`, FOUND],
        [`## Sources\n- Found:\n- Searched: ${LINK}`, FOUND],
        [`Sources\n- Searched: types\n- Found: ${LINK}`, FOUND],
        [
          `## Sources\n- Searched: types\n- Found: a method\n\n🤖 Generated with [x](${LINK})`,
          FOUND,
        ],
        [`## Sources\n- Searched: types\n- Found:\n- Unverified: ${LINK}`, FOUND],
        [`It drops \`<!--\` in a text.\n\n${SOURCES}\n\nA --> B`, SUCCESS],
        [`It drops <!-- in a text.\n\n${SOURCES}\n\nA --> B`, SUCCESS],
        [SOURCES.replaceAll("\n", "\r\n"), SUCCESS],
        ["## Sources\nSearched: types\nFound: nothing", SUCCESS],
        [`## What\ntext\n\n${SOURCES}\n\n</details>\n\n## Why\ntext`, SUCCESS],
      ],
    );
  });
});

await test("a wrong command and a missing commit end as not checked", async () => {
  await withRepository(async (directory) => {
    await expectStatuses(directory, ["unknown"], [["", NOT_CHECKED]]);
    await expectStatuses(directory, ["sources", "missing", "HEAD"], [[SOURCES, NOT_CHECKED]]);
  });
});
