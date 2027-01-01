// The directories, the programs and the fakes of tests/setup.test.mjs. A fake stands in for every program that names the system, uses the network or changes a repository; the others are the real ones.
import {
  DOWNLOAD_RETRIES,
  EXECUTABLE_MODE,
  PROJECT_NAME,
  SCRIPTS_PATH,
} from "#scripts/settings.mjs";
import { mkdir, mkdtemp, readFile, readdir, rm, writeFile } from "node:fs/promises";
import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import os from "node:os";
import path from "node:path";
import { runCaptured } from "#scripts/child-process.mjs";

const DOWNLOAD_FAILED = 1;

// Answers with the system FAKE_SYSTEM and the processor FAKE_MACHINE.
const FAKE_UNAME = `#!/bin/sh
if [ "$1" = -s ]; then echo "$FAKE_SYSTEM"; else echo "$FAKE_MACHINE"; fi
`;

// Writes FAKE_MISE as the download and logs the address. Without the repetitions it fails at once. With FAKE_DOWNLOAD set to "failed" it fails after that, with "interrupted" it sends SIGTERM to the script that called it.
const FAKE_CURL = `#!/bin/sh
case "$*" in *" --retry ${String(DOWNLOAD_RETRIES)} --retry-all-errors "*) ;; *) exit ${DOWNLOAD_FAILED} ;; esac
for argument; do
  if [ "$previous" = --output ]; then cp "$FAKE_MISE" "$argument"; fi
  previous=$argument
done
echo "curl $argument" >>"$FAKE_LOG"
case "$FAKE_DOWNLOAD" in
  failed) exit ${DOWNLOAD_FAILED} ;;
  interrupted) kill -TERM "$PPID" ;;
esac
`;

// Stands in for mise: logs its arguments, installs a program of each name, and answers where they are.
const FAKE_MISE = `#!/bin/sh
echo "mise $*" >>"$FAKE_LOG"
installed="$MISE_DATA_DIR/installs"
[ "$1" = "$FAKE_MISE_FAILURE" ] && exit 1
case "$1" in
  install)
    mkdir -p "$installed/node/bin"
    for name in node npm npx; do echo "$name" >"$installed/node/bin/$name"; done
    echo golangci-lint >"$installed/golangci-lint"
    ;;
  where) echo "$installed/$2" ;;
  which) echo "$installed/$2" ;;
esac
`;

// Logs its arguments; the command "npm ci" replaces node_modules, as the real one does.
const FAKE_NPM = `#!/bin/sh
echo "npm $*" >>"$FAKE_LOG"
if [ "$1" = ci ]; then
  rm -rf node_modules
  mkdir node_modules
fi
`;

// Not every macOS has sha256sum; shasum, which it has, takes the same options.
const MACOS_SHA256SUM = `#!/bin/sh
exec shasum --algorithm 256 "$@"
`;

/**
 * Runs an action with an empty directory and deletes the directory afterwards.
 * @template Result The value the action returns.
 * @param {(directory: string) => Promise<Result>} action - The action.
 * @returns {Promise<Result>} What the action returns.
 */
const withDirectory = async (action) => {
  const directory = await mkdtemp(path.join(os.tmpdir(), `${PROJECT_NAME}-setup-`));
  try {
    return await action(directory);
  } finally {
    await rm(directory, { force: true, recursive: true });
  }
};

/**
 * Writes a file that can be run, with the directories above it.
 * @param {string} file - The file.
 * @param {string} text - Its text.
 * @returns {Promise<void>} When it is written.
 */
const writeExecutable = async (file, text) => {
  await mkdir(path.dirname(file), { recursive: true });
  await writeFile(file, text, { mode: EXECUTABLE_MODE });
};

/**
 * The search path of the programs, with a directory in front of it.
 * @param {string} directory - The directory with the fakes.
 * @returns {string} The search path.
 */
const pathWith = (directory) => `${directory}${path.delimiter}${process.env.PATH ?? ""}`;

/**
 * The PATH with which npm starts a script: the folder of programs of the package and of each folder above it, whether it is there or not, and then the one that was there before (https://github.com/npm/run-script/blob/main/lib/set-path.js).
 * @param {string} folder - The folder of the package.
 * @param {string} before - The PATH before.
 * @returns {string} The PATH.
 */
const pathOfNpm = (folder, before) => {
  const above = path.dirname(folder);
  const programs = path.join(folder, "node_modules", ".bin");
  const rest = above === folder ? before : pathOfNpm(above, before);
  return [programs, rest].join(path.delimiter);
};

/**
 * Reads the calls the fakes have logged and empties the log.
 * @param {string} log - The log.
 * @returns {Promise<string[]>} The calls, one text each.
 */
const takeCalls = async (log) => {
  const text = await readFile(log, "utf8");
  await writeFile(log, "");
  return text.split("\n").filter((line) => line !== "");
};

/**
 * Writes the fakes that scripts/setup.sh calls.
 * @param {string} directory - The directory for them.
 * @returns {Promise<void>} When they are written.
 */
const writeSetupFakes = async (directory) => {
  await writeExecutable(path.join(directory, "uname"), FAKE_UNAME);
  await writeExecutable(path.join(directory, "curl"), FAKE_CURL);
  await writeExecutable(path.join(directory, "npm"), FAKE_NPM);
  if (process.platform === "darwin") {
    await writeExecutable(path.join(directory, "sha256sum"), MACOS_SHA256SUM);
  }
};

/**
 * Pins the small program in place of mise.
 * @param {string} settings - The text of scripts/settings.mjs.
 * @returns {string} The same with the digest of the small program for every processor.
 */
const pinMise = (settings) => {
  const digest = createHash("sha256").update(FAKE_MISE).digest("hex");
  const pinned = settings.replaceAll(/(?<=_SHA256 = ")[0-9a-f]+(?=";$)/gmu, () => digest);
  assert.notEqual(pinned, settings, "the copy pins the digest of the small program");
  return pinned;
};

/**
 * Writes a checkout with a copy of scripts/setup.sh and of the settings it reads, and a small program in place of mise.
 * @param {string} directory - An empty directory; the checkout gets the name checkout in it.
 * @param {boolean} isPinned - Whether the copy pins the digest of the small program; otherwise it keeps the digests of mise.
 * @returns {Promise<string>} The program.
 */
const writeCheckout = async (directory, isPinned) => {
  const [script, settings] = await Promise.all(
    ["setup.sh", "settings.mjs"].map(async (file) =>
      readFile(path.join(SCRIPTS_PATH, file), "utf8"),
    ),
  );
  const checkout = path.join(directory, "checkout");
  await writeExecutable(path.join(checkout, "scripts", "setup.sh"), script);
  await writeFile(
    path.join(checkout, "scripts", "settings.mjs"),
    isPinned ? pinMise(settings) : settings,
  );
  await mkdir(path.join(checkout, "packages", "plugin"), { recursive: true });
  await Promise.all(
    ["package.json", "package-lock.json", "packages/plugin/package.json"].map(async (file) => {
      await writeFile(path.join(checkout, file), "{}\n");
    }),
  );
  const mise = path.join(directory, "mise");
  await writeFile(mise, FAKE_MISE);
  return mise;
};

/**
 * What the fakes answer: the system, the processor, how the download ends, the command of mise that fails, and whether it is a run on GitHub.
 * @typedef {{ readonly system?: string, readonly machine?: string, readonly download?: "failed" | "interrupted", readonly failure?: string, readonly isRemote?: boolean }} FakeAnswers
 */

/**
 * The result of a run of scripts/setup.sh: its exit status, its output, the calls of curl, mise and npm, and the entries left in the folder for temporary files.
 * @typedef {{ readonly status: number, readonly output: string, readonly calls: readonly string[], readonly temporary: readonly string[] }} SetupRun
 */

/**
 * Makes a checkout in which scripts/setup.sh runs with the fakes.
 * @param {string} directory - An empty directory.
 * @param {{ readonly isPinned: boolean }} options - Whether the script pins the digest of the program that the fake download gives.
 * @returns {Promise<{ readonly checkout: string, readonly setup: (answers: FakeAnswers) => Promise<SetupRun> }>} The checkout and the function that runs the script.
 */
const setupCheckout = async (directory, { isPinned }) => {
  const mise = await writeCheckout(directory, isPinned);
  const checkout = path.join(directory, "checkout");
  const fakes = path.join(directory, "fakes");
  const log = path.join(directory, "log");
  const temporary = path.join(directory, "temporary");
  await writeSetupFakes(fakes);
  await writeFile(log, "");
  await mkdir(temporary);
  /**
   * Runs the script.
   * @param {FakeAnswers} answers - What the fakes answer.
   * @returns {Promise<SetupRun>} The result.
   */
  const setup = async (answers) => {
    const { output, status } = await runCaptured(path.join(checkout, "scripts", "setup.sh"), [], {
      environment: {
        FAKE_DOWNLOAD: answers.download ?? "",
        FAKE_LOG: log,
        FAKE_MACHINE: answers.machine ?? "x86_64",
        FAKE_MISE: mise,
        FAKE_MISE_FAILURE: answers.failure ?? "",
        FAKE_SYSTEM: answers.system ?? "Linux",
        GITHUB_ACTIONS: answers.isRemote === true ? "true" : "",
        PATH: pathWith(fakes),
        TMPDIR: temporary,
      },
    });
    return { calls: await takeCalls(log), output, status, temporary: await readdir(temporary) };
  };
  return { checkout, setup };
};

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

export {
  makeEmptyTtsc,
  pathOfNpm,
  pathWith,
  setupCheckout,
  takeCalls,
  withDirectory,
  writeExecutable,
};
