// Tests of docs/wiki, the source of the wiki, without the network: every link leads to a page, a heading or a file that exists, the sidebar and Home name every page, the error page has a heading for every code the plugin emits, every code example is part of a tested file, every message is one a fixture expects, the CI steps of Safeguards find a changed plugin entry, another package whose plugin ttsc loads and a tracked file in a folder node_modules, no page links the probe of a known defect, and the text has none of the marks the skill wiki forbids. After each check a test puts the fault in and expects the finding.
import {
  EXAMPLES_PATH,
  FIXTURES_PATH,
  PLUGIN_GO_PATH,
  PROJECT_NAME,
  REPOSITORY_ADDRESS,
  REPOSITORY_ROOT,
  SUCCESS,
  WIKI_ADDRESS,
  WIKI_PATH,
} from "#scripts/settings.mjs";
import {
  brokenLinks,
  defectLinks,
  undocumentedCodes,
  unknownBlocks,
  unlistedPages,
} from "#scripts/wiki-checks.mjs";
import { mkdir, mkdtemp, readFile, readdir, rm, writeFile } from "node:fs/promises";
import assert from "node:assert/strict";
import os from "node:os";
import path from "node:path";
import { runCaptured } from "#scripts/child-process.mjs";
import { test } from "node:test";

const CODE_LENGTH = 3;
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
  const files = await readdir(WIKI_PATH);
  const pages = await Promise.all(
    files.map(async (file) => {
      const text = await readFile(path.join(WIKI_PATH, file), "utf8");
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

const entryStep =
  /```sh\n(?<command>node -e .+)\n```/u.exec(pages.Safeguards)?.groups?.command ?? "exit 3";

/**
 * Runs the CI step of the page Safeguards in a project.
 * @param {unknown} entry - The plugins in the tsconfig.json of the project.
 * @param {string} reviewed - The text of its ci/plugin-entry.json.
 * @returns {Promise<number>} The exit status.
 */
const entryStepStatus = async (entry, reviewed) => {
  const directory = await mkdtemp(path.join(os.tmpdir(), `${PROJECT_NAME}-entry-`));
  try {
    await mkdir(path.join(directory, "ci"));
    await writeFile(path.join(directory, "ci", "plugin-entry.json"), reviewed);
    const configuration = JSON.stringify({ compilerOptions: { plugins: entry } });
    await writeFile(path.join(directory, "tsconfig.json"), configuration);
    const options = { directory, environment: process.env };
    const result = await runCaptured("sh", ["-c", entryStep], options);
    return result.status;
  } finally {
    await rm(directory, { force: true, recursive: true });
  }
};

const pluginStep =
  /```sh\n(?<command>node -e .+findPackageJSON.+)\n```/u.exec(pages.Safeguards)?.groups?.command ??
  "exit 3";

/**
 * Writes a package.json into a folder, which it creates.
 * @param {string} folder - The folder.
 * @param {object} manifest - What the file holds.
 */
const writeManifest = async (folder, manifest) => {
  await mkdir(folder, { recursive: true });
  await writeFile(path.join(folder, "package.json"), JSON.stringify(manifest));
};

/**
 * Runs the CI step of the page Safeguards that looks for other packages whose plugin ttsc loads.
 * @param {object} manifest - The package.json of the package "helper", on which the project depends.
 * @param {string} field - The field of the package.json of the project that lists it.
 * @returns {Promise<number>} The exit status.
 */
const pluginStepStatus = async (manifest, field) => {
  const directory = await mkdtemp(path.join(os.tmpdir(), `${PROJECT_NAME}-plugins-`));
  try {
    const plugin = "@easter-proven-ts/plugin";
    const installed = path.join(directory, "node_modules");
    await writeManifest(path.join(installed, plugin), { name: plugin, ttsc: { plugin: {} } });
    await writeManifest(path.join(installed, "helper"), manifest);
    await writeManifest(directory, {
      dependencies: { [plugin]: "1.0.0" },
      [field]: { helper: "1.0.0" },
    });
    const result = await runCaptured("sh", ["-c", pluginStep], {
      directory,
      environment: process.env,
    });
    return result.status;
  } finally {
    await rm(directory, { force: true, recursive: true });
  }
};

const trackedStep =
  /```sh\n(?<command>files=.+)\n```/u.exec(pages.Safeguards)?.groups?.command ?? "exit 3";

/**
 * Runs the CI step of the page Safeguards that looks for tracked files in a folder node_modules.
 * @param {string} file - The path of the only file that Git tracks.
 * @returns {Promise<number>} The exit status.
 */
const trackedStepStatus = async (file) => {
  const directory = await mkdtemp(path.join(os.tmpdir(), `${PROJECT_NAME}-tracked-`));
  try {
    await mkdir(path.join(directory, path.dirname(file)), { recursive: true });
    await writeFile(path.join(directory, file), "");
    const options = { directory, environment: process.env };
    const added = await runCaptured(
      "sh",
      ["-c", `git init --quiet && git add --force "${file}"`],
      options,
    );
    assert.equal(added.status, SUCCESS, added.output);
    const result = await runCaptured("sh", ["-c", trackedStep], options);
    return result.status;
  } finally {
    await rm(directory, { force: true, recursive: true });
  }
};
const registry = await readFile(path.join(PLUGIN_GO_PATH, "diagnostic", "diagnostic.go"), "utf8");
const numbers = registry.matchAll(/^\s\w+\s+Code = (?<number>\d+)$/gmu);
const emittedCodes = numbers
  .map((match) => `CP${(match.groups?.number ?? "").padStart(CODE_LENGTH, "0")}`)
  .toArray();
const sources = [
  ...(await textsUnder(FIXTURES_PATH, String.raw`/src/.+\.tsx?`)),
  ...(await textsUnder(EXAMPLES_PATH, String.raw`\.(?:mjs|tsx?)`)),
];
const expectations = await textsUnder(FIXTURES_PATH, String.raw`expect\.json`);
const messages = expectations.flatMap((text) => stringsIn(JSON.parse(text)));

await test("every link leads to a page, a heading or a file that exists", async () => {
  assert.deepEqual(await brokenLinks(pages), []);
});

await test("a link that leads nowhere is found", async () => {
  const faults = {
    "#missing": "no such heading",
    "Speed.md": "not a full https address",
    [`${REPOSITORY_ADDRESS}/blob/main/README.md#missing`]: "no such heading",
    [`${REPOSITORY_ADDRESS}/blob/main/missing.md`]: "no such file",
    [`${WIKI_ADDRESS}Missing`]: "no such page",
    [`${WIKI_ADDRESS}Speed#missing`]: "no such heading",
  };
  const links = Object.keys(faults).map((link) => `[link](${link})`);
  assert.deepEqual(
    await brokenLinks({ ...pages, Home: links.join(" ") }),
    Object.entries(faults).map(([link, fault]) => `Home: ${link}: ${fault}`),
  );
});

await test("no page collects known defects: none links the probe of one", () => {
  assert.deepEqual(defectLinks(pages), []);
});

await test("a link to the probe of a known defect is found", () => {
  const probe = `${REPOSITORY_ADDRESS}/blob/main/tests/fixtures/known-hole-silent-calls/src/this-argument.ts`;
  assert.deepEqual(
    defectLinks({ Home: `| [a \`this\` parameter](${probe}) | [a name](#name) |` }),
    [`Home: ${probe}: link the issue of the defect, not its probe`],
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
    assert.match(pages[name], /that works? on the code of the plugin/u, name);
  }
});

await test("the error page has a heading for every code the plugin emits", () => {
  assert.ok(emittedCodes.includes("CP001") && emittedCodes.includes("CP900"));
  assert.deepEqual(undocumentedCodes(pages, emittedCodes), []);
});

await test("a code without a heading is found", () => {
  const name = "Reading-an-Error";
  const changed = { ...pages, [name]: pages[name].replace("\n## CP403\n", "\n") };
  assert.deepEqual(undocumentedCodes(changed, emittedCodes), ["CP403"]);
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

await test("the CI step of Safeguards accepts the entry on one line and rejects a changed or a formatted one", async () => {
  const entry = [{ exclude: ["some-lib"], transform: "@easter-proven-ts/plugin" }];
  const line = JSON.stringify(entry);
  assert.equal(await entryStepStatus(entry, `${line}\n`), SUCCESS);
  assert.notEqual(await entryStepStatus([], line), SUCCESS);
  assert.notEqual(await entryStepStatus(entry, line.replaceAll(",", ",\n")), SUCCESS);
});

await test("the CI step of Safeguards rejects another package whose plugin ttsc loads", async () => {
  const helper = { name: "helper", ttsc: { plugin: { transform: "./plugin.cjs" } } };
  assert.equal(await pluginStepStatus({ name: "helper" }, "devDependencies"), SUCCESS);
  assert.notEqual(await pluginStepStatus(helper, "devDependencies"), SUCCESS);
  // The plugin of a package that only this field lists is not loaded by ttsc.
  assert.equal(await pluginStepStatus(helper, "optionalDependencies"), SUCCESS);
});

await test("the CI step of Safeguards rejects a tracked file in a folder node_modules", async () => {
  assert.equal(await trackedStepStatus("src/shop.ts"), SUCCESS);
  assert.notEqual(await trackedStepStatus("node_modules/shop/index.js"), SUCCESS);
  assert.notEqual(await trackedStepStatus("src/node_modules/shop/index.ts"), SUCCESS);
  // A link with this name is one tracked path, like this file.
  assert.notEqual(await trackedStepStatus("src/node_modules"), SUCCESS);
});

// The linter has tests of its own in the skill, which show that it finds each fault.
await test("the text has none of the marks the skill wiki forbids", async () => {
  const linter = path.join(
    REPOSITORY_ROOT,
    ".agents",
    "skills",
    "wiki",
    "scripts",
    "wiki-text-lint.mjs",
  );
  const result = await runCaptured(process.execPath, [linter, WIKI_PATH], {
    directory: REPOSITORY_ROOT,
    environment: process.env,
  });
  assert.equal(result.status, SUCCESS, result.output);
});
