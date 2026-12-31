// Tests how a task of Turborepo runs (scripts/run-task.mjs): its result is stored only when it succeeded, read exactly what turbo.json states, and no file changed in the meantime, because Turborepo stores nothing of a task that fails. The program runs as a copy in a repository of its own, where small programs stand in for Turborepo and strace.
import {
  ARGUMENTS_START,
  COMMAND_FAILED,
  PROJECT_NAME,
  SCRIPTS_PATH,
  SUCCESS,
} from "#scripts/settings.mjs";
import { cp, mkdir, readdir, realpath, writeFile } from "node:fs/promises";
import { pathOfNpm, pathWith, withDirectory, writeExecutable } from "./setup-fakes.mjs";
import { runCaptured, runCapturedBytes, runInherited } from "#scripts/child-process.mjs";
import assert from "node:assert/strict";
import { once } from "node:events";
import os from "node:os";
import path from "node:path";
import { spawn } from "node:child_process";
import { test } from "node:test";

/**
 * How a task runs: the file that strace sees the command open, the inputs that turbo.json states, the exit status of the command, the hash that Turborepo computes after the run, whether the run is traced, and the npm packages that are installed.
 * @typedef {{ readonly opened?: string, readonly inputs?: readonly string[], readonly exit?: number, readonly hashAfterwards?: string, readonly isTraced?: boolean, readonly missing?: readonly string[], readonly installed?: Readonly<Record<string, object>> }} Situation
 */

const TASK = "check:one";
const HASH = "the-hash";
const SUCCEEDING = {
  exit: SUCCESS,
  hashAfterwards: HASH,
  inputs: ["one.txt"],
  installed: {},
  isTraced: true,
  missing: [],
  opened: "one.txt",
};
// Runs the command and gives the file trace.txt as what strace wrote about it.
const FAKE_STRACE = `#!/bin/sh
while [ $# -gt 0 ]; do
  case "$1" in
    --output=*) cp "$(dirname "$0")/../trace.txt" "\${1#--output=}.1" ;;
    --*) ;;
    *) break ;;
  esac
  shift
done
"$@"
`;
// Prints the environment that the task gets, and ends with its argument as the status.
const COMMAND = `const { CI: ci, HAS_ONE: stated, HOME: home, NODE_OPTIONS: options, TTSC_CACHE_DIR: plugin, TZ: zone } = process.env;
const turborepo = Object.keys(process.env).filter((name) => name.startsWith("TURBO_"));
console.log(JSON.stringify({ ci, home, options, plugin, stated, turborepo, zone }));
process.exitCode = Number(process.argv[${String(ARGUMENTS_START)}]);
`;

const PROGRAM = "shared";
const PRINT_PATH = `#!/bin/sh\necho "$PATH"\n`;
const RUNNER = "scripts/run-task.mjs";
// Where turbo.json takes the built plugin from.
const PLUGIN_CACHE = path.join(".cache", "ttsc");
// What Turborepo and npm hand on to a task.
const VARIABLES = {
  HAS_ONE: "true",
  NODE_OPTIONS: "--no-warnings",
  TURBO_HASH: HASH,
  TURBO_TOKEN: "secret",
  npm_lifecycle_event: TASK,
  npm_package_name: PROJECT_NAME,
};

/**
 * Writes the programs that stand in for Turborepo and strace, and what they answer.
 * @param {string} directory - The repository.
 * @param {Required<Situation>} situation - How the task runs.
 * @returns {Promise<{ readonly PATH: string }>} The environment that finds them.
 */
const writeFakes = async (directory, { hashAfterwards, inputs, opened }) => {
  const [programs, trace, plan] = ["programs", "trace.txt", "plan.json"].map((name) =>
    path.join(directory, "node_modules", name),
  );
  const planned = {
    directory: "",
    hash: hashAfterwards,
    inputs: Object.fromEntries(inputs.map((file) => [file, "digest"])),
    task: TASK,
    taskId: `//#${TASK}`,
  };
  const target = path.join(directory, opened);
  const turborepo = path.join(directory, "node_modules", ".bin", "turbo");
  await writeExecutable(path.join(programs, "strace"), FAKE_STRACE);
  await writeExecutable(turborepo, `#!/bin/sh\ncat "${plan}"\n`);
  await writeFile(plan, JSON.stringify({ globalCacheInputs: { files: {} }, tasks: [planned] }));
  await writeFile(trace, `openat(AT_FDCWD<${directory}>, "${target}", O_RDONLY) = 3<${target}>\n`);
  return { PATH: pathWith(programs) };
};

/**
 * Writes the files of the repository, with a copy of the scripts.
 * @param {string} directory - The repository.
 * @param {Required<Situation>} situation - How the task runs.
 * @returns {Promise<void>} When they are written.
 */
const writeRepository = async (directory, { inputs, installed, isTraced, missing }) => {
  await mkdir(path.join(directory, "node_modules"));
  await cp(SCRIPTS_PATH, path.join(directory, "scripts"), {
    filter: (file) => !file.includes("node_modules"),
    recursive: true,
  });
  const files = {
    ".gitignore": "node_modules/\n*.log\n",
    "command.mjs": COMMAND,
    "ignored.log": "",
    "node_modules/.package-lock.json": JSON.stringify({ packages: installed }),
    "one.txt": "",
    "package-lock.json": JSON.stringify({ packages: { "": {} } }),
    "turbo-cache-key.json": JSON.stringify({ missing, traced: isTraced }),
    "turbo.json": JSON.stringify({
      globalDependencies: [],
      tasks: { [`//#${TASK}`]: { env: ["HAS_ONE"], inputs } },
    }),
    "two.txt": "",
  };
  await Promise.all(
    Object.entries(files).map(async ([file, text]) => writeFile(path.join(directory, file), text)),
  );
  const git = await runCaptured("git", ["init", "--quiet"], { directory });
  assert.equal(git.status, SUCCESS, git.output);
};

/**
 * Runs a task in a repository of its own that has the files one.txt and two.txt.
 * @param {Situation} given - How it runs, where that differs from a run that succeeds.
 * @returns {Promise<import("#scripts/child-process.mjs").CapturedRun>} The exit status and the output.
 */
const runTask = async (given) => {
  const situation = { ...SUCCEEDING, ...given };
  return withDirectory(async (created) => {
    // On macOS the temporary folder is a link, and the programs see the folder that it leads to.
    const directory = await realpath(created);
    await writeRepository(directory, situation);
    const fakes = await writeFakes(directory, situation);
    const command = [process.execPath, "command.mjs", String(situation.exit)];
    return runCaptured(process.execPath, [RUNNER, ...command], {
      directory,
      environment: { ...fakes, ...VARIABLES },
    });
  });
};

/**
 * Runs a program, which prints its PATH, by its name as the task of a package, as npm does.
 * @param {string} directory - The repository.
 * @param {string} name - The folder of the package.
 * @returns {Promise<string>} What it printed.
 */
const runInPackage = async (directory, name) => {
  const folder = path.join(directory, "packages", name);
  await mkdir(folder, { recursive: true });
  const { PATH: before } = await writeFakes(directory, SUCCEEDING);
  const run = await runCaptured(process.execPath, [path.join(directory, RUNNER), PROGRAM], {
    directory: folder,
    environment: { ...VARIABLES, PATH: pathOfNpm(folder, before) },
  });
  assert.equal(run.status, SUCCESS, run.output);
  return run.output.trim();
};

/**
 * What the command printed about its environment.
 * @param {string} output - The output.
 * @returns {{ readonly ci?: string, readonly home?: string, readonly options?: string, readonly plugin?: string, readonly stated?: string, readonly turborepo: readonly string[], readonly zone?: string }} The variables.
 */
const environmentIn = (output) => {
  const variables =
    /** @type {{ ci?: string, home?: string, options?: string, plugin?: string, stated?: string, turborepo: string[], zone?: string }} */ (
      JSON.parse(output)
    );
  return variables;
};

await test("a task that reads what it states succeeds, as in continuous integration and with no other variables than the stated ones", async () => {
  const { output, status } = await runTask({});
  assert.equal(status, SUCCESS, output);
  const { home = "", plugin = "", ...others } = environmentIn(output);
  assert.deepEqual(others, { ci: "true", stated: "true", turborepo: [], zone: "UTC" });
  // The settings of the user are in another one.
  assert.ok(home.endsWith(path.join(".cache", "home")));
  assert.ok(plugin.endsWith(PLUGIN_CACHE));
});

await test("the tasks of two packages get the same PATH, because ttsc prepares the plugin again for another one", async () => {
  await withDirectory(async (created) => {
    const directory = await realpath(created);
    await writeRepository(directory, SUCCEEDING);
    await writeExecutable(path.join(directory, "node_modules", ".bin", PROGRAM), PRINT_PATH);
    const first = await runInPackage(directory, "first");
    const second = await runInPackage(directory, "second");
    assert.equal(first, second);
    // The programs of the root come first, as npm put them.
    assert.ok(first.startsWith(path.join(directory, "node_modules", ".bin")), first);
  });
});

await test("a task finds a program that only its own package has, and prefers it to that of the root", async () => {
  await withDirectory(async (created) => {
    const directory = await realpath(created);
    await writeRepository(directory, SUCCEEDING);
    const own = path.join(directory, "packages", "first", "node_modules", ".bin");
    await writeExecutable(
      path.join(directory, "node_modules", ".bin", PROGRAM),
      "#!/bin/sh\nexit 1\n",
    );
    await writeExecutable(path.join(own, PROGRAM), PRINT_PATH);
    const printed = await runInPackage(directory, "first");
    assert.ok(printed.startsWith(own), printed);
  });
});

await test("a test may skip itself where a program is missing, and then does not read its files", async () => {
  const { output, status } = await runTask({ inputs: ["one.txt", "two.txt"], missing: ["jq"] });
  assert.equal(status, SUCCESS, output);
  assert.ok(!("ci" in environmentIn(output)));
});

await test("a task that reads a file it does not state fails, so its result is not stored", async () => {
  const { output, status } = await runTask({ inputs: [], opened: "two.txt" });
  assert.notEqual(status, SUCCESS);
  assert.match(output, /^✖ \/\/#check:one reads two\.txt, but turbo\.json does not state it$/mu);
});

await test("a task that reads a file which Git ignores fails, because no other computer has it", async () => {
  const { output, status } = await runTask({ opened: "ignored.log" });
  assert.notEqual(status, SUCCESS);
  assert.match(output, /^✖ \/\/#check:one reads ignored\.log, which no commit has/mu);
});

await test("a task that states a file it does not read fails", async () => {
  const { output, status } = await runTask({ inputs: ["one.txt", "two.txt"] });
  assert.notEqual(status, SUCCESS);
  assert.match(output, /^✖ \/\/#check:one does not read two\.txt, but turbo\.json states it$/mu);
});

await test("a result is not stored under the hash of files that changed in the run", async () => {
  const { output, status } = await runTask({ hashAfterwards: "another-hash" });
  assert.notEqual(status, SUCCESS);
  assert.match(output, /^✖ a file that \/\/#check:one states changed in the run$/mu);
});

await test("a failed task keeps its own message", async () => {
  const { output, status } = await runTask({ exit: COMMAND_FAILED, opened: "two.txt" });
  assert.equal(status, COMMAND_FAILED, output);
  assert.doesNotMatch(output, /✖/u);
});

await test("a task fails with other npm packages than those of the lock file", async () => {
  const { output, status } = await runTask({ installed: { "node_modules/old": {} } });
  assert.notEqual(status, SUCCESS);
  assert.match(output, /run npm ci/u);
});

await test("an interrupted task fails and leaves no trace in the temporary folder", async () => {
  await withDirectory(async (created) => {
    const directory = await realpath(created);
    const temporary = path.join(directory, "temporary");
    await mkdir(temporary);
    await writeRepository(directory, SUCCEEDING);
    const fakes = await writeFakes(directory, SUCCEEDING);
    // The signal goes to every process of the group, as from a terminal.
    const child = spawn(process.execPath, [RUNNER, "sh", "-c", "kill -INT 0; sleep 1"], {
      cwd: directory,
      detached: true,
      env: { ...fakes, ...VARIABLES, TMPDIR: temporary },
      stdio: "ignore",
    });
    await once(child, "close");
    assert.notEqual(child.exitCode, SUCCESS);
    assert.deepEqual(await readdir(temporary), []);
  });
});

await test("without strace a task runs untraced, and finds the plugin in the same folder", async () => {
  const { output, status } = await runTask({ isTraced: false, opened: "two.txt" });
  assert.equal(status, SUCCESS, output);
  const { plugin = "", turborepo } = environmentIn(output);
  assert.deepEqual(turborepo, []);
  assert.ok(plugin.endsWith(PLUGIN_CACHE), plugin);
});

await test("a program that cannot start, or that a signal ends, has not succeeded", async () => {
  const missing = path.join(os.tmpdir(), "missing-program");
  const killed = ["-e", "process.kill(process.pid, 'SIGKILL')"];
  const runs = await Promise.all([
    runCaptured(missing, [], {}),
    runCapturedBytes(missing, [], {}),
    runInherited(missing, [], {}),
    runCaptured(process.execPath, killed, {}),
  ]);
  const statuses = runs.map((run) => (typeof run === "number" ? run : run.status));
  assert.ok(!statuses.includes(SUCCESS), statuses.join(", "));
});
