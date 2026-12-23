// Tests of docs/wiki, the source of the wiki, without the network: every link leads to a page, a heading or a file that exists, the sidebar and Home name every page, the error page has a heading for every code the plugin emits, every code example is part of a tested file, every message is one a fixture expects, and the text has none of the marks the skill wiki forbids. After each check a test puts the fault in and expects the finding.
import {
  REPOSITORY,
  WIKI,
  brokenLinks,
  undocumentedCodes,
  unknownBlocks,
  unlistedPages,
} from "#scripts/wiki-checks.mjs";
import { readFile, readdir } from "node:fs/promises";
import assert from "node:assert/strict";
import path from "node:path";
import { runCaptured } from "#scripts/child-process.mjs";
import { test } from "node:test";

const root = path.resolve(import.meta.dirname, "..");
const wikiDirectory = path.join(root, "docs", "wiki");
const fixtures = path.join(root, "tests", "fixtures");
const CODE_LENGTH = 3;
const SUCCESS = 0;
const CODE_LANGUAGES = ["js", "ts", "tsx"];
const MESSAGE_LANGUAGES = ["text"];

/**
 * Reads the files under a directory whose path matches, without dependencies and build output.
 * @param {string} directory - The directory.
 * @param {string} ending - A regular expression for the end of the path.
 * @returns {Promise<string[]>} The texts.
 */
const textsUnder = async (directory, ending) => {
  const files = await readdir(directory, { recursive: true });
  const wanted = new RegExp(`${ending}$`, "u");
  const chosen = files.filter(
    (file) => wanted.test(file) && !/(?:^|\/)(?:node_modules|dist|\.next)\//u.test(file),
  );
  return Promise.all(chosen.map(async (file) => readFile(path.join(directory, file), "utf8")));
};

/**
 * Reads the pages of docs/wiki.
 * @returns {Promise<Record<string, string>>} The text of each page, by its name.
 */
const readPages = async () => {
  const files = await readdir(wikiDirectory);
  const pages = await Promise.all(
    files.map(async (file) => {
      const text = await readFile(path.join(wikiDirectory, file), "utf8");
      return [path.basename(file, ".md"), text];
    }),
  );
  return /** @type {Record<string, string>} */ (Object.fromEntries(pages));
};

/**
 * Collects every text in a parsed JSON value.
 * @param {unknown} value - The value.
 * @returns {string[]} The texts.
 */
const stringsIn = (value) => {
  if (typeof value === "string") {
    return [value];
  }
  return typeof value === "object" && value !== null
    ? Object.values(value).flatMap((part) => stringsIn(part))
    : [];
};

const pages = await readPages();
const registry = await readFile(
  path.join(root, "packages", "plugin", "go", "diagnostic", "diagnostic.go"),
  "utf8",
);
const numbers = registry.matchAll(/^\s\w+\s+Code = (?<number>\d+)$/gmu);
const emittedCodes = numbers
  .map((match) => `CP${(match.groups?.number ?? "").padStart(CODE_LENGTH, "0")}`)
  .toArray();
const sources = [
  ...(await textsUnder(fixtures, String.raw`/src/.+\.tsx?`)),
  ...(await textsUnder(path.join(root, "examples"), String.raw`\.(?:mjs|tsx?)`)),
];
const expectations = await textsUnder(fixtures, String.raw`expect\.json`);
const messages = expectations.flatMap((text) => stringsIn(JSON.parse(text)));

await test("every link leads to a page, a heading or a file that exists", async () => {
  assert.deepEqual(await brokenLinks(pages), []);
});

await test("a link that leads nowhere is found", async () => {
  const faults = {
    "#missing": "no such heading",
    "Speed.md": "not a full https address",
    [`${REPOSITORY}/blob/main/README.md#missing`]: "no such heading",
    [`${REPOSITORY}/blob/main/missing.md`]: "no such file",
    [`${WIKI}Missing`]: "no such page",
    [`${WIKI}Speed#missing`]: "no such heading",
  };
  const links = Object.keys(faults).map((link) => `[link](${link})`);
  assert.deepEqual(
    await brokenLinks({ ...pages, Home: links.join(" ") }),
    Object.entries(faults).map(([link, fault]) => `Home: ${link}: ${fault}`),
  );
});

await test("the sidebar and Home link to every page", () => {
  assert.deepEqual(unlistedPages(pages), []);
});

await test("a page that is missing in the sidebar and on Home is found", () => {
  assert.deepEqual(unlistedPages({ ...pages, "New-Page": "text" }), [
    "_Sidebar: no link to New-Page",
    "Home: no link to New-Page",
  ]);
});

await test("Home, the sidebar and the footer say who the reader is", () => {
  for (const name of ["Home", "_Sidebar", "_Footer"]) {
    assert.match(pages[name], /AI agents? that writes? or repairs?/u, name);
  }
});

await test("the error page has a heading for every code the plugin emits", () => {
  assert.ok(emittedCodes.includes("CP001") && emittedCodes.includes("CP900"));
  assert.deepEqual(undocumentedCodes(pages, emittedCodes), []);
});

await test("a code without a heading is found", () => {
  const name = "Reading-an-Error";
  const changed = { ...pages, [name]: pages[name].replace("\n## CP404\n", "\n") };
  assert.deepEqual(undocumentedCodes(changed, emittedCodes), ["CP404"]);
});

await test("every code example is part of a tested file, and every message is one a fixture expects", () => {
  assert.deepEqual(unknownBlocks(pages, CODE_LANGUAGES, sources), []);
  assert.deepEqual(unknownBlocks(pages, MESSAGE_LANGUAGES, messages), []);
});

await test("an invented example and an invented message are found", () => {
  const code = "1. Step:\n\n   ```ts\n   const invented = 1;\n   ```\n";
  const message = "```text\n[CP100] invented\n```\n";
  const changed = { ...pages, Home: `${code}\n${message}` };
  assert.deepEqual(unknownBlocks(changed, CODE_LANGUAGES, sources), ["Home: const invented = 1;"]);
  assert.deepEqual(unknownBlocks(changed, MESSAGE_LANGUAGES, messages), ["Home: [CP100] invented"]);
});

// The linter has tests of its own in the skill, which show that it finds each fault.
await test("the text has none of the marks the skill wiki forbids", async () => {
  const linter = path.join(root, ".agents", "skills", "wiki", "scripts", "wiki-text-lint.mjs");
  const result = await runCaptured(process.execPath, [linter, wikiDirectory], {
    directory: root,
    environment: process.env,
  });
  assert.equal(result.status, SUCCESS, result.output);
});
