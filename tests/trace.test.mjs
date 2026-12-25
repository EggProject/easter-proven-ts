// Tests how the trace of a step is judged (scripts/trace.mjs): which paths the lines of strace name, which of them a change can touch, and that a step fails for a file that it reads and does not state as well as for one that it states and does not read. The lines are written here as strace writes them, so the test needs no strace. That a real run is traced is seen in the CI, where every step runs under it.
import { addCall, readTrace } from "#scripts/system-calls.mjs";
import { notRead, notStated, usedBy } from "#scripts/trace.mjs";
import { REPOSITORY_ROOT } from "#scripts/settings.mjs";
import assert from "node:assert/strict";
import path from "node:path";
import { test } from "node:test";
import { withDirectory } from "./setup-fakes.mjs";
import { writeFile } from "node:fs/promises";

/**
 * A step.
 * @typedef {import("#scripts/step-inputs.mjs").Step} Step
 */

const FOLDER = "/work";
const NONE = { files: [], packages: [] };

/**
 * Reads lines of strace.
 * @param {readonly string[]} lines - The lines of one process, which starts in the folder /work.
 * @returns {{ readonly found: Set<string>, readonly listed: Set<string>, readonly missing: Set<string>, readonly opened: Set<string> }} The paths.
 */
const accessesOf = (lines) => {
  /**
   * The paths of the lines.
   * @type {{ readonly found: Set<string>, readonly listed: Set<string>, readonly missing: Set<string>, readonly opened: Set<string> }}
   */
  const accesses = { found: new Set(), listed: new Set(), missing: new Set(), opened: new Set() };
  let current = FOLDER;
  for (const line of lines) {
    current = addCall(line, current, accesses);
  }
  return accesses;
};

/**
 * A step that states what it reads.
 * @param {Partial<import("#scripts/step-inputs.mjs").Inputs>} inputs - What it states.
 * @returns {Step} The step.
 */
const stepWith = (inputs) => {
  const command = /** @type {string[]} */ ([]);
  return {
    command,
    directory: REPOSITORY_ROOT,
    inputs: { ...NONE, ...inputs },
    item: "one",
    name: "scripts",
    surroundings: NONE,
  };
};

const files = ["docs/a.md", "docs/b.md", "scripts/a.mjs", "tests/a.test.mjs"];
const locked = {
  "": {},
  "node_modules/ms": {},
  "node_modules/own": { link: true, resolved: "packages/own" },
  "node_modules/used": { dependencies: { helper: "1.0.0" } },
  "node_modules/used/node_modules/helper": {},
  "node_modules/yaml": {},
};

/**
 * Turns paths of the repository into absolute ones.
 * @param {readonly string[]} names - The paths.
 * @returns {Set<string>} The absolute paths.
 */
const absolute = (names) => new Set(names.map((name) => path.join(REPOSITORY_ROOT, name)));

/**
 * What a step used, when these paths of the repository were accessed.
 * @param {Partial<Record<"found" | "listed" | "missing" | "opened", readonly string[]>>} paths - The paths from the root.
 * @returns {ReturnType<typeof usedBy>} What it used.
 */
const used = ({ found = [], listed = [], missing = [], opened = [] }) => {
  const accesses = {
    found: absolute([...found, ...opened]),
    listed: absolute(listed),
    missing: absolute(missing),
    opened: absolute(opened),
  };
  return usedBy(accesses, { files, locked });
};

await test("the lines of strace name what a process opened, asked for, listed and did not find", () => {
  const accesses = accessesOf([
    'execve("/bin/node", ["node"], 0x7ff /* 3 vars */) = 0',
    'openat(AT_FDCWD</work>, "link.txt", O_RDONLY|O_CLOEXEC) = 3</work/real.txt>',
    'openat(AT_FDCWD</work>, "place.txt", O_RDONLY|O_CLOEXEC|O_PATH) = 3</work/place.txt>',
    'access("asked.txt", F_OK) = 0',
    'newfstatat(5</other>, "below.txt", 0x7ffd, 0) = 0',
    'openat(AT_FDCWD</work>, "gone.txt", O_RDONLY) = -1 ENOENT (No such file or directory)',
    'openat(AT_FDCWD</work>, "secret.txt", O_RDONLY) = -1 EACCES (Permission denied)',
    "getdents64(4</work/folder>, 0x55d /* 5 entries */, 32768) = 144",
    "+++ exited with 0 +++",
  ]);
  assert.deepEqual(
    accesses.found,
    new Set([
      "/bin/node",
      "/other/below.txt",
      "/work/asked.txt",
      "/work/link.txt",
      "/work/place.txt",
      "/work/real.txt",
    ]),
  );
  assert.deepEqual(accesses.opened, new Set(["/bin/node", "/work/real.txt"]));
  assert.deepEqual(accesses.listed, new Set(["/work/folder"]));
  assert.deepEqual(accesses.missing, new Set(["/work/gone.txt"]));
});

await test("a relative path begins in the folder that the process works in", () => {
  const { found } = accessesOf([
    'openat(AT_FDCWD</moved>, "/etc/hosts", O_RDONLY) = 3</etc/hosts>',
    'access("here.txt", F_OK) = 0',
  ]);
  assert.ok(found.has("/moved/here.txt"));
});

await test("a letter outside ASCII is read from its octal bytes", () => {
  const { found } = accessesOf([String.raw`access("/work/\303\251.txt", F_OK) = 0`]);
  assert.deepEqual(found, new Set(["/work/é.txt"]));
});

await test("a process that reads files unseen stops the run", () => {
  const line = "io_uring_setup(256, {flags=0}) = ";
  assert.throws(() => accessesOf([`${line}9<anon_inode:[io_uring]>`]), /does not see/u);
  assert.doesNotThrow(() => accessesOf([`${line}-1 EPERM (Operation not permitted) (INJECTED)`]));
});

await test("the traces of all processes count together", async () => {
  await withDirectory(async (directory) => {
    await Promise.all(
      ["first", "second"].map(async (name) =>
        writeFile(path.join(directory, `process.${name}`), `access("${name}", F_OK) = 0\n`),
      ),
    );
    const { found } = await readTrace(directory, FOLDER);
    assert.deepEqual(found, new Set(["/work/first", "/work/second"]));
  });
});

await test("only what a change of the repository can touch counts", () => {
  const {
    files: read,
    folders,
    missing,
  } = used({
    found: ["docs/a.md", "docs", ".git/config", "node_modules/yaml/index.js", "../outside.txt"],
    listed: ["docs", "node_modules"],
    missing: ["docs/new.md", "docs/a.md/below.md", "scripts", "packages/z3-any/bin/z3"],
  });
  assert.deepEqual(read, new Set(["docs/a.md"]));
  assert.deepEqual(folders, new Set(["docs"]));
  assert.deepEqual(missing, new Set(["docs/new.md"]));
});

await test("a package is used when one of its files is opened, except its package.json", () => {
  const { packages } = used({
    found: ["node_modules/used/asked.js"],
    opened: [
      "node_modules/yaml/package.json",
      "node_modules/used/node_modules/helper/index.js",
      "node_modules/own/index.js",
    ],
  });
  assert.deepEqual([...packages], [["node_modules/used/node_modules/helper", "index.js"]]);
});

await test("a step has to state every file that it reads, looks for or would find in a listed folder", () => {
  const step = stepWith({ files: ["docs/a.md"], packages: ["used"] });
  const steps = [step, stepWith({ files: ["docs/", "scripts/"] })];
  /**
   * What the step accessed, and what of it the step does not state.
   * @type {readonly [Parameters<typeof used>[0], readonly string[]][]}
   */
  const cases = [
    [{ found: ["docs/a.md"] }, []],
    [{ found: ["docs/b.md"] }, ["docs/b.md"]],
    [{ missing: ["docs/c.md"] }, ["docs/c.md"]],
    // Every step runs for a file that none knows.
    [{ missing: ["unknown.file"] }, []],
    [{ found: ["docs/a.md"], listed: ["docs"] }, ["docs/a-new-file.md"]],
    // A folder that goes takes the result with it, as the target of a link does.
    [{ found: ["docs"] }, []],
    [{ found: ["scripts"] }, ["scripts/"]],
    [{ listed: ["scripts"] }, ["scripts/"]],
    // It found the folder in the list of the one above, as a program does that walks through all of them.
    [{ found: ["scripts"], listed: ["", "scripts"] }, []],
    [{ found: ["tests"] }, []],
    [{ opened: ["node_modules/used/node_modules/helper/index.js"] }, []],
    [{ opened: ["node_modules/yaml/index.js"] }, ["node_modules/yaml/index.js"]],
  ];
  for (const [paths, expected] of cases) {
    assert.deepEqual(notStated(step, used(paths), { files, locked, steps }), expected);
  }
});

await test("a folder on the way to a stated path needs no statement of its own", () => {
  const step = stepWith({ files: ["docs/made-up/"] });
  const read = used({ found: ["docs"] });
  const steps = [step, stepWith({ files: ["docs/"] })];
  assert.deepEqual(notStated(step, read, { files, locked, steps }), []);
});

await test("an exception covers only the steps that it names", () => {
  const read = used({ opened: ["node_modules/ms/index.js"] });
  const step = { ...stepWith({}), item: "react-vite", name: "examples" };
  assert.deepEqual(notStated(step, read, { files, locked, steps: [step] }), []);
  const other = { ...step, item: "node-cli" };
  assert.deepEqual(notStated(other, read, { files, locked, steps: [other] }), [
    "node_modules/ms/index.js",
  ]);
});

await test("a step states nothing that it does not read", () => {
  const step = stepWith({ files: ["docs/", "scripts/a.mjs"], packages: ["used", "yaml"] });
  const repository = { files, locked };
  assert.deepEqual(notRead(step, used({}), repository), [
    "docs/a.md",
    "docs/b.md",
    "scripts/a.mjs",
    "used",
    "yaml",
  ]);
  const everything = {
    listed: ["docs"],
    opened: [
      "scripts/a.mjs",
      "node_modules/used/node_modules/helper/index.js",
      "node_modules/yaml/index.js",
    ],
  };
  assert.deepEqual(notRead(step, used(everything), repository), []);
});
