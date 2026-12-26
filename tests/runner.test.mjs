// Tests what "npm test" asks of Turborepo: which tasks, whether it looks at the change, and that a failure or an unknown name is never a success. The program runs as a copy in a folder of its own, where small programs stand in for Turborepo and for strace.
import { ARGUMENTS_START, COMMAND_FAILED, SCRIPTS_PATH, SUCCESS } from "#scripts/settings.mjs";
import { cp, mkdir, readFile, stat, symlink, writeFile } from "node:fs/promises";
import { takeCalls, withDirectory, writeExecutable } from "./setup-fakes.mjs";
import assert from "node:assert/strict";
import path from "node:path";
import { runCaptured } from "#scripts/child-process.mjs";
import { test } from "node:test";

/**
 * The result of a run: its exit status, its output, the calls of Turborepo, and the text by which Turborepo tells the results of this computer from others.
 * @typedef {{ readonly status: number, readonly output: string, readonly calls: readonly string[], readonly key: string }} Run
 */

const TASKS = [
  "check:fixtures",
  "package#build",
  "package#build:z3",
  "//#check:fixtures:folder",
  "//#check:format",
  "//#check:scripts:one",
  "//#check:solver",
];
const SOLVER_BUILD = "package#build:z3";
const NEEDS_SOLVER = "//#check:solver";
const CONFIGURATION = JSON.stringify({
  tasks: Object.fromEntries(
    TASKS.map((task) => [task, task === NEEDS_SOLVER ? { dependsOn: [SOLVER_BUILD] } : {}]),
  ),
});
const LOCKED = JSON.stringify({ packages: { "": {} } });
const INSTALLED = JSON.stringify({ packages: {} });
const MANIFEST = JSON.stringify({ imports: { "#a": "./a.mjs" }, scripts: { one: "one" } });
// Gives FAKE_PLAN as the plan of a run; otherwise logs the base of the comparison and the arguments, and fails for a task that FAKE_FAILURE names.
const FAKE_TURBOREPO = `#!/bin/sh
case "$*" in *--dry=json) echo "$FAKE_PLAN"; exit 0 ;; esac
echo "$TURBO_SCM_BASE $*" >>"$FAKE_LOG"
case " $* " in *" $FAKE_FAILURE "*) exit ${COMMAND_FAILED} ;; esac
`;
const BASE = "refs/remotes/origin/main";
const AFFECTED = "--affected";
const ONE = 1;

/**
 * Makes the folders of ttsc from which the go.work is written.
 * @param {string} directory - The folder of the copy.
 * @returns {Promise<void>} When they exist.
 */
const makeEmptyTtsc = async (directory) => {
  const trees = ["bridge", "shim"].map((tree) =>
    path.join(directory, "node_modules", "ttsc", tree),
  );
  await Promise.all(trees.map(async (tree) => mkdir(tree, { recursive: true })));
};

/**
 * Makes what is installed in the folder of the copy.
 * @param {string} directory - The folder.
 * @param {string} installed - What npm says that it installed.
 * @returns {Promise<void>} When it exists.
 */
const makePackages = async (directory, installed) => {
  await makeEmptyTtsc(directory);
  await Promise.all([
    writeFile(path.join(directory, "package-lock.json"), LOCKED),
    writeFile(path.join(directory, "node_modules", ".package-lock.json"), installed),
  ]);
};

/**
 * Writes the scripts, the programs that they start and the files that they read.
 * @param {string} directory - The folder of the copy.
 * @param {{ readonly before: string, readonly hasBase: boolean, readonly hasStrace: boolean, readonly programs: string }} options - As for a run, and the folder of the programs.
 * @returns {Promise<void>} When they are written.
 */
const writeCopy = async (directory, { before, hasBase, hasStrace, programs }) => {
  await Promise.all([
    cp(SCRIPTS_PATH, path.join(directory, "scripts"), {
      filter: (file) => !file.includes("node_modules"),
      recursive: true,
    }),
    symlink(process.execPath, path.join(programs, "node")),
    symlink("/bin/sh", path.join(programs, "sh")),
    writeExecutable(
      path.join(programs, "git"),
      `#!/bin/sh\ncase "$*" in merge-base*) echo commit ;; *lock.json) echo '${LOCKED}' ;; *) echo '${before}' ;; esac\nexit ${hasBase ? SUCCESS : COMMAND_FAILED}\n`,
    ),
    writeExecutable(path.join(directory, "node_modules", ".bin", "turbo"), FAKE_TURBOREPO),
    ...(hasStrace
      ? [writeExecutable(path.join(programs, "strace"), "#!/bin/sh\necho strace\n")]
      : []),
    writeFile(path.join(directory, "turbo.json"), CONFIGURATION),
    writeFile(path.join(directory, "package.json"), MANIFEST),
  ]);
};

/**
 * Runs "npm test" in a folder of its own.
 * @param {readonly string[]} given - Its arguments.
 * @param {{ readonly before?: string, readonly failure?: string, readonly hasBase?: boolean, readonly installed?: string, readonly planned?: readonly string[], readonly hasStrace?: boolean, readonly variables?: Readonly<Record<string, string>> }} [situation] - The package.json of the root in the commit to compare with, the task that fails, whether Git has the commit to compare with, what npm says that it installed, the tasks that Turborepo would start, whether there is a strace, and more variables of the environment.
 * @returns {Promise<Run>} The result.
 */
const runTests = async (
  given,
  {
    before = MANIFEST,
    failure = "none",
    hasBase = true,
    hasStrace = true,
    installed = INSTALLED,
    planned = [],
    variables = {},
  } = {},
) => {
  return withDirectory(async (directory) => {
    const [log, programs] = ["log", "programs"].map((name) => path.join(directory, name));
    await mkdir(programs);
    await makePackages(directory, installed);
    await writeCopy(directory, { before, hasBase, hasStrace, programs });
    await writeFile(log, "");
    const { output, status } = await runCaptured(
      process.execPath,
      [path.join(directory, "scripts", "test.mjs"), ...given],
      {
        environment: {
          FAKE_FAILURE: failure,
          FAKE_LOG: log,
          FAKE_PLAN: JSON.stringify({ tasks: planned.map((taskId) => ({ taskId })) }),
          PATH: programs,
          ...variables,
        },
      },
    );
    const calls = await takeCalls(log);
    const file = path.join(directory, "turbo-cache-key.json");
    const key = status === SUCCESS ? await readFile(file, "utf8") : "";
    return { calls, key, output, status };
  });
};

/**
 * The tasks and the options of a call of Turborepo that the tests compare.
 * @param {string} call - The call.
 * @returns {string[]} The names of the tasks, and whether it looks at the change.
 */
const askedBy = (call) => {
  const words = call.split(" ").slice(ARGUMENTS_START);
  return words.filter((word) => !word.startsWith("--") || word === AFFECTED);
};

await test("without names it asks for every test that the change affects, and for no check that runs only by its name", async () => {
  const { calls, output, status } = await runTests([]);
  assert.equal(status, SUCCESS, output);
  assert.ok(calls.every((call) => call.startsWith(`${BASE} run `)));
  assert.deepEqual(
    calls.map((call) => askedBy(call)),
    [
      ["check:fixtures", "//#check:fixtures:folder", "//#check:scripts:one", AFFECTED],
      ["//#check:solver", AFFECTED],
    ],
  );
  // Those of the last call use every processor by themselves.
  const alone = calls.at(-ONE) ?? "";
  assert.ok(alone.includes("--concurrency=1 "));
});

await test("names select the kinds of the tasks, and --all does not look at the change", async () => {
  const named = await runTests(["format", "scripts"]);
  assert.deepEqual(
    named.calls.map((call) => askedBy(call)),
    [["//#check:format", "//#check:scripts:one", AFFECTED]],
  );
  const builds = await runTests(["--all", "build"]);
  assert.deepEqual(
    builds.calls.map((call) => askedBy(call)),
    [["package#build", "package#build:z3"]],
  );
});

await test("a base that the environment names is the one that is compared", async () => {
  const { calls } = await runTests(["scripts"], { variables: { TURBO_SCM_BASE: "one-commit" } });
  assert.ok(calls.every((call) => call.startsWith("one-commit ")));
  const empty = await runTests(["scripts"], { variables: { TURBO_SCM_BASE: "" } });
  assert.ok(empty.calls.every((call) => call.startsWith(`${BASE} `)));
});

await test("the go.work that is in place already stays the same file, because ttsc discards a build during which it is replaced", async () => {
  await withDirectory(async (directory) => {
    const scripts = path.join(directory, "scripts");
    await Promise.all([
      cp(SCRIPTS_PATH, scripts, {
        filter: (file) => !file.includes("node_modules"),
        recursive: true,
      }),
      makeEmptyTtsc(directory),
    ]);
    const write = async () => {
      const { output, status } = await runCaptured(
        process.execPath,
        [path.join(scripts, "go-environment.mjs")],
        {},
      );
      assert.equal(status, SUCCESS, output);
      const { ctimeMs, ino } = await stat(path.join(directory, "go.work"));
      return { ctimeMs, ino };
    };
    const first = await write();
    assert.deepEqual(await write(), first);
  });
});

await test("without the commit to compare with nothing is left out", async () => {
  const { calls, output, status } = await runTests(["scripts"], { hasBase: false });
  assert.equal(status, SUCCESS, output);
  assert.match(
    output,
    /^Git does not have refs\/remotes\/origin\/main, so nothing is left out\.$/mu,
  );
  assert.deepEqual(
    calls.map((call) => askedBy(call)),
    [["//#check:scripts:one"]],
  );
});

await test("the settings of the root count for every task, but not its commands, which Turborepo sees", async () => {
  const other = await runTests(["scripts"], { before: '{"imports":{"#a":"./b.mjs"}}' });
  assert.match(other.output, /^package\.json has other settings than in /mu);
  assert.ok(other.calls.every((call) => !call.includes(AFFECTED)));
  const same = await runTests(["scripts"], { before: '{"imports":{"#a":"./a.mjs"}}' });
  assert.ok(same.calls.every((call) => call.includes(AFFECTED)));
});

await test("a failed task fails the run, in either call, and the last call still runs", async () => {
  for (const failure of ["//#check:scripts:one", "//#check:solver"]) {
    // oxlint-disable-next-line eslint/no-await-in-loop -- each run copies the scripts
    const { calls, status } = await runTests([], { failure });
    assert.equal(status, COMMAND_FAILED, failure);
    assert.equal(calls.length, [failure, "the other call"].length);
  }
});

await test("a name that no task has fails before anything runs", async () => {
  const { calls, output, status } = await runTests(["scripts", "fixture"]);
  assert.notEqual(status, SUCCESS);
  assert.match(output, /no check is named fixture; the names: fixtures, build, format/u);
  assert.deepEqual(calls, []);
});

await test("a result without a trace never stands for one that was traced, and continuous integration makes none", async () => {
  const [traced, untraced] = await Promise.all([
    runTests(["scripts"]),
    runTests(["scripts"], { hasStrace: false }),
  ]);
  const isLinux = process.platform === "linux";
  assert.equal(/** @type {{ traced: boolean }} */ (JSON.parse(traced.key)).traced, isLinux);
  assert.equal(/** @type {{ traced: boolean }} */ (JSON.parse(untraced.key)).traced, false);
  for (const variable of ["CI", "GITHUB_ACTIONS"]) {
    // oxlint-disable-next-line eslint/no-await-in-loop -- each run copies the scripts
    const { calls, output, status } = await runTests(["scripts"], {
      hasStrace: false,
      variables: { [variable]: "true" },
    });
    assert.notEqual(status, SUCCESS);
    assert.match(output, /strace is missing/u);
    assert.deepEqual(calls, []);
  }
});

await test("what needs z3 is left out with a notice where z3 cannot be built", async () => {
  const planned = [SOLVER_BUILD, NEEDS_SOLVER];
  const local = await runTests([], { failure: SOLVER_BUILD, planned });
  assert.equal(local.status, SUCCESS, local.output);
  assert.match(local.output, /^NOTICE: z3 cannot be built\. Not checked: \/\/#check:solver$/mu);
  assert.ok(local.calls.every((call) => !call.includes(NEEDS_SOLVER)));
  const built = await runTests([], { planned });
  assert.ok(built.calls.some((call) => call.includes(NEEDS_SOLVER)));
});

await test("in continuous integration nothing is left out", async () => {
  const situation = {
    failure: SOLVER_BUILD,
    planned: [SOLVER_BUILD, NEEDS_SOLVER],
    variables: { CI: "true" },
  };
  const { calls } = await runTests([], situation);
  assert.ok(calls.some((call) => call.includes(NEEDS_SOLVER)));
  assert.ok(calls.every((call) => !call.includes(SOLVER_BUILD)));
});

await test("with other npm packages than those of the lock file nothing runs", async () => {
  const installed = JSON.stringify({ packages: { "node_modules/old": { version: "1.0.0" } } });
  const { calls, output, status } = await runTests([], { installed });
  assert.notEqual(status, SUCCESS);
  assert.match(output, /run npm ci/u);
  assert.deepEqual(calls, []);
});
