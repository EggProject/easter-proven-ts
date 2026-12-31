// Tests how the trace of a task is judged (scripts/trace.mjs): which paths the lines of strace name, which of them a change can touch, and that a task fails for a file that it reads and does not state as well as for one that it states and does not read. The lines are written here as strace writes them, so the test needs no strace. That a real run is traced is seen in the CI, where every task runs under it.
import { addCall, readTrace } from "#scripts/system-calls.mjs";
import { notRead, notStated, usedBy } from "#scripts/trace.mjs";
import { REPOSITORY_ROOT } from "#scripts/settings.mjs";
import assert from "node:assert/strict";
import path from "node:path";
import { statementOf } from "#scripts/statement.mjs";
import { test } from "node:test";
import { withDirectory } from "./setup-fakes.mjs";
import { writeFile } from "node:fs/promises";

const FOLDER = "/work";
const CHECKED = "check:one";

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

const files = ["docs/a.md", "docs/b.md", "scripts/a.mjs", "tests/a.test.mjs"];
const links = new Map([["node_modules/@scope/own", "packages/own"]]);

/**
 * What a task of the root states.
 * @param {Readonly<Record<string, readonly string[]>>} tasks - The inputs of the task check:one and of those that it depends on, by the name of each.
 * @param {string} [checked] - The name of the task, when it has another one.
 * @returns {ReturnType<typeof statementOf>} The statement.
 */
const stating = (tasks, checked = CHECKED) => {
  const planned = Object.entries(tasks).map(([task, inputs]) => {
    const own = files.filter((file) => inputs.some((input) => path.matchesGlob(file, input)));
    return {
      directory: "",
      hash: `hash of ${task}`,
      inputs: Object.fromEntries(own.map((file) => [file, "digest"])),
      task,
      taskId: `//#${task}`,
    };
  });
  const configured = Object.fromEntries(
    Object.entries(tasks).map(([task, inputs]) => [`//#${task}`, { inputs }]),
  );
  return statementOf(
    `//#${checked}`,
    { globalCacheInputs: { files: { "scripts/global.mjs": "digest" } }, tasks: planned },
    { globalDependencies: ["scripts/global.mjs"], tasks: configured },
  );
};

/**
 * Turns paths of the repository into absolute ones.
 * @param {readonly string[]} names - The paths.
 * @returns {Set<string>} The absolute paths.
 */
const absolute = (names) => new Set(names.map((name) => path.join(REPOSITORY_ROOT, name)));

/**
 * What a task used, when these paths of the repository were accessed.
 * @param {Partial<Record<"found" | "listed" | "missing" | "opened", readonly string[]>>} paths - The paths from the root.
 * @returns {ReturnType<typeof usedBy>} What it used.
 */
const used = ({ found = [], listed = [], missing = [], opened = [] }) => {
  const [asked, folders, absent, read] = [found, listed, missing, opened].map((names) =>
    absolute(names),
  );
  return usedBy({ found: asked, listed: folders, missing: absent, opened: read }, { files, links });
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
  assert.deepEqual(accesses.listed, new Set(["/work/folder"]));
  assert.deepEqual(accesses.missing, new Set(["/work/gone.txt"]));
  assert.deepEqual(accesses.opened, new Set(["/work/place.txt", "/work/real.txt"]));
});

await test("a relative path begins in the folder that the process works in", () => {
  const { found } = accessesOf([
    'openat(AT_FDCWD</moved>, "/etc/hosts", O_RDONLY) = 3</etc/hosts>',
    'access("here.txt", F_OK) = 0',
  ]);
  assert.ok(found.has("/moved/here.txt"));
});

await test("a process that changes its folder looks for a relative path there", () => {
  const { missing } = accessesOf([
    'chdir("sub") = 0',
    'access("one", F_OK) = -1 ENOENT (No such file or directory)',
    'chdir("gone") = -1 ENOENT (No such file or directory)',
    'access("two", F_OK) = -1 ENOENT (No such file or directory)',
    "fchdir(3</other>) = 0",
    'access("three", F_OK) = -1 ENOENT (No such file or directory)',
  ]);
  const expected = ["/work/sub/one", "/work/sub/gone", "/work/sub/two", "/other/three"];
  assert.deepEqual(missing, new Set(expected));
});

await test("what is no file does not count", () => {
  const { found } = accessesOf([
    'openat(AT_FDCWD</work>, "/proc/self/fd/9", O_RDONLY) = 3<pipe:[17]>',
  ]);
  assert.deepEqual(found, new Set(["/proc/self/fd/9"]));
});

await test("a letter outside ASCII is read from its octal bytes", () => {
  const { found } = accessesOf([String.raw`access("/work/\303\251.txt", F_OK) = 0`]);
  assert.deepEqual(found, new Set(["/work/é.txt"]));
  const inFolder = accessesOf([
    String.raw`getdents64(4</\303\251>, 0x55d /* 5 entries */, 32768) = 144`,
    String.raw`openat(AT_FDCWD</\303\251>, "a.txt", O_RDONLY) = 3</\303\251/a.txt>`,
    'access("b.txt", F_OK) = 0',
  ]);
  assert.deepEqual(inFolder.listed, new Set(["/é"]));
  assert.deepEqual(inFolder.found, new Set(["/é/a.txt", "/é/b.txt"]));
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

await test("a file of our own package counts by its source, not by the link of npm to it", () => {
  const { files: read } = usedBy(
    {
      ...accessesOf([]),
      found: absolute(["node_modules/@scope/own/index.js", "node_modules/@scope/other/index.js"]),
    },
    { files: [...files, "packages/own/index.js"], links },
  );
  assert.deepEqual(read, new Set(["packages/own/index.js"]));
});

await test("a task has to state every file that it reads, looks for or would find in a listed folder", () => {
  const statement = stating({ [CHECKED]: ["docs/a.md"], build: ["packages/plugin/**"] });
  /**
   * What the task accessed, and what of it the task does not state.
   * @type {readonly [Parameters<typeof used>[0], readonly string[]][]}
   */
  const cases = [
    [{ found: ["docs/a.md"] }, []],
    [{ found: ["docs/b.md"] }, ["docs/b.md"]],
    [{ missing: ["docs/c.md"] }, ["docs/c.md"]],
    // The task that it depends on states them, and the global list does for every task.
    [{ missing: ["packages/plugin/new.go", "scripts/global.mjs"] }, []],
    [{ found: ["docs/a.md"], listed: ["docs"] }, ["docs/a-new-file.md"]],
    // The folder is on the way to a stated file.
    [{ found: ["docs"] }, []],
    // A folder that goes takes the result with it, as the target of a link does.
    [{ found: ["tests"] }, ["tests/"]],
    [{ listed: ["tests"] }, ["tests/"]],
    // It found the folder in the list of the one above, as a program does that walks through all of them.
    [{ found: ["tests"], listed: ["", "tests"] }, []],
    // The program ttsc looks for the name of a file or a folder in the other case, to learn whether the file system tells them apart.
    [{ found: ["docs/b.md"], listed: ["docs"], missing: ["docs/B.MD"] }, []],
    [{ listed: [""], missing: ["DOCS"] }, []],
    // It never opens the file, so another program read this one.
    [
      { found: ["docs/b.md"], listed: ["docs"], missing: ["docs/B.MD"], opened: ["docs/b.md"] },
      ["docs/b.md", "docs/a-new-file.md"],
    ],
    // Nobody listed the folder, so this program knows the name, and looks for the file.
    [{ found: ["docs/b.md"], missing: ["docs/B.MD"] }, ["docs/b.md", "docs/B.MD"]],
    // Turborepo counts the lock file itself.
    [{ missing: ["package-lock.json"] }, []],
    // What npm and Turborepo write is in no change.
    [
      {
        missing: [
          "examples/one/next-env.d.ts",
          "node_modules/yaml/index.js",
          ".turbo/cache/one.json",
        ],
      },
      [],
    ],
  ];
  for (const [paths, expected] of cases) {
    assert.deepEqual(notStated(statement, used(paths), files), expected);
  }
});

await test("a pattern takes files in, also below a folder whose name begins with a dot, and out again", () => {
  const statement = stating({ "check:one": ["docs/**", "!docs/*.txt"] });
  /**
   * What of the paths the task does not state when it looked for them.
   * @param {readonly string[]} missing - The paths.
   * @returns {string[]} The paths that are not stated.
   */
  const unstated = (missing) => notStated(statement, used({ missing }), files);
  assert.deepEqual(unstated(["docs/.hidden/new.md", "docs/new.md"]), []);
  assert.deepEqual(unstated(["docs/new.txt"]), ["docs/new.txt"]);
});

await test("the patterns of a package begin in its folder or, with $TURBO_ROOT$, in the root", () => {
  const directory = "packages/own";
  const statement = statementOf(
    "own#check:one",
    {
      globalCacheInputs: { files: {} },
      tasks: [
        {
          directory,
          hash: "one",
          inputs: { "../../docs/a.md": "digest", "index.js": "digest", "package.json": "digest" },
          task: "check:one",
          taskId: "own#check:one",
        },
      ],
    },
    {
      globalDependencies: [],
      tasks: {
        "check:one": { inputs: ["$TURBO_DEFAULT$", "!*.txt", "$TURBO_ROOT$/docs/a.md"] },
      },
    },
  );
  assert.equal(statement.hash, "one");
  // Turborepo counts package.json for every task of the package, without a statement.
  assert.deepEqual(statement.own, ["docs/a.md", "packages/own/index.js"]);
  assert.deepEqual(statement.patterns, [
    [],
    ["packages/own/**", "!packages/own/*.txt", "docs/a.md"],
  ]);
});

await test("an exception covers only the tasks that it names", () => {
  const read = used({ missing: ["scripts/new.mjs"] });
  const [named, other] = ["check:scripts:documentation", "check:scripts:coverage"].map((task) =>
    stating({ [task]: [] }, task),
  );
  assert.deepEqual(notStated(named, read, files), []);
  assert.deepEqual(notStated(other, read, files), ["scripts/new.mjs"]);
});

await test("a task states nothing that it does not read", () => {
  const statement = stating({ [CHECKED]: ["docs/**", "scripts/a.mjs"], build: ["tests/**"] });
  assert.deepEqual(notRead(statement, used({})), ["docs/a.md", "docs/b.md", "scripts/a.mjs"]);
  assert.deepEqual(notRead(statement, used({ found: ["scripts/a.mjs"], listed: ["docs"] })), []);
});
