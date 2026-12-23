// The directories, the archives and the fakes of tests/setup.test.mjs. A fake stands in for every program that names the system, uses the network or changes a repository; the others, such as tar, are the real ones.
import { mkdir, mkdtemp, readFile, readdir, rm, writeFile } from "node:fs/promises";
import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import os from "node:os";
import path from "node:path";
import { runCaptured } from "#scripts/child-process.mjs";

const scriptsDirectory = path.resolve(import.meta.dirname, "..", "scripts");
const EXECUTABLE = 0o755;
const SUCCESS = 0;
const DOWNLOAD_FAILED = 1;

// Answers with the system FAKE_SYSTEM and the processor FAKE_MACHINE.
const FAKE_UNAME = `#!/bin/sh
if [ "$1" = -s ]; then echo "$FAKE_SYSTEM"; else echo "$FAKE_MACHINE"; fi
`;

// Writes FAKE_ARCHIVE as the download and logs the address. With FAKE_DOWNLOAD set to "failed" it fails after that, with "interrupted" it sends SIGTERM to the script that called it.
const FAKE_CURL = `#!/bin/sh
for argument; do
  if [ "$previous" = --output ]; then cp "$FAKE_ARCHIVE" "$argument"; fi
  previous=$argument
done
echo "curl $argument" >>"$FAKE_LOG"
case "$FAKE_DOWNLOAD" in
  failed) exit ${DOWNLOAD_FAILED} ;;
  interrupted) kill -TERM "$PPID" ;;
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
 * @param {(directory: string) => Promise<void>} action - The action.
 * @returns {Promise<void>} When the directory is deleted.
 */
const withDirectory = async (action) => {
  const directory = await mkdtemp(path.join(os.tmpdir(), "easter-proven-ts-setup-"));
  try {
    await action(directory);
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
  await writeFile(file, text, { mode: EXECUTABLE });
};

/**
 * The search path of the programs, with a directory in front of it.
 * @param {string} directory - The directory with the fakes.
 * @returns {string} The search path.
 */
const pathWith = (directory) => `${directory}${path.delimiter}${process.env.PATH ?? ""}`;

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
 * Packs one program into a compressed tar archive.
 * @param {string} directory - The directory for the archive.
 * @param {string} member - The path of the program in the archive.
 * @param {string} text - The text of the program.
 * @returns {Promise<{ readonly archive: string, readonly digest: string }>} The archive and its SHA-256 digest.
 */
const packProgram = async (directory, member, text) => {
  const content = await mkdtemp(path.join(directory, "content-"));
  await writeExecutable(path.join(content, member), text);
  const archive = `${content}.tar.gz`;
  const packed = await runCaptured("tar", ["-czf", archive, "-C", content, member], {
    // Without it the tar of macOS adds a member for the extended attributes.
    environment: { ...process.env, COPYFILE_DISABLE: "1" },
  });
  assert.equal(packed.status, SUCCESS, packed.output);
  const bytes = await readFile(archive);
  return { archive, digest: createHash("sha256").update(bytes).digest("hex") };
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
 * Writes a checkout with a copy of scripts/setup.sh, and packs a small program in place of Node.js.
 * @param {string} directory - An empty directory; the checkout gets the name checkout in it.
 * @param {boolean} isPinned - Whether the copy pins the digest of the small archive; otherwise it keeps the digests of Node.js.
 * @returns {Promise<{ readonly archive: string, readonly version: string }>} The archive and the pinned version of Node.js.
 */
const writeCheckout = async (directory, isPinned) => {
  const text = await readFile(path.join(scriptsDirectory, "setup.sh"), "utf8");
  const version = /^node_version=(?<version>\S+)$/mu.exec(text)?.groups?.version ?? "";
  const { archive, digest } = await packProgram(
    directory,
    "node/bin/node",
    `#!/bin/sh\necho v${version}\n`,
  );
  const pinned = text.replaceAll(/(?<=^ *digest=)[0-9a-f]+$/gmu, () => digest);
  assert.notEqual(pinned, text, "the copy pins the digest of the small archive");
  const checkout = path.join(directory, "checkout");
  await writeExecutable(path.join(checkout, "scripts", "setup.sh"), isPinned ? pinned : text);
  await mkdir(path.join(checkout, "packages", "plugin"), { recursive: true });
  await Promise.all(
    ["package.json", "package-lock.json", "packages/plugin/package.json"].map(async (file) => {
      await writeFile(path.join(checkout, file), "{}\n");
    }),
  );
  return { archive, version };
};

/**
 * What the fakes answer: the system, the processor and how the download ends.
 * @typedef {{ readonly system?: string, readonly machine?: string, readonly download?: "failed" | "interrupted" }} FakeAnswers
 */

/**
 * The result of a run of scripts/setup.sh: its exit status, its output, the calls of curl and npm, and the entries left in the folder for temporary files.
 * @typedef {{ readonly status: number, readonly output: string, readonly calls: readonly string[], readonly temporary: readonly string[] }} SetupRun
 */

/**
 * Makes a checkout in which scripts/setup.sh runs with the fakes.
 * @param {string} directory - An empty directory.
 * @param {{ readonly isPinned: boolean }} options - Whether the script pins the digest of the archive that the fake download gives.
 * @returns {Promise<{ readonly checkout: string, readonly version: string, readonly setup: (answers: FakeAnswers) => Promise<SetupRun> }>} The checkout, the pinned version of Node.js and the function that runs the script.
 */
const setupCheckout = async (directory, { isPinned }) => {
  const { archive, version } = await writeCheckout(directory, isPinned);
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
        FAKE_ARCHIVE: archive,
        FAKE_DOWNLOAD: answers.download ?? "",
        FAKE_LOG: log,
        FAKE_MACHINE: answers.machine ?? "x86_64",
        FAKE_SYSTEM: answers.system ?? "Linux",
        PATH: pathWith(fakes),
        TMPDIR: temporary,
      },
    });
    return { calls: await takeCalls(log), output, status, temporary: await readdir(temporary) };
  };
  return { checkout, setup, version };
};

export {
  packProgram,
  pathWith,
  scriptsDirectory,
  setupCheckout,
  takeCalls,
  withDirectory,
  writeExecutable,
};
