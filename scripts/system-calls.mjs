// Runs a command under strace and reads which paths it, and the processes that it starts, accessed. Linux only.
import { PROJECT_NAME, SUCCESS } from "./settings.mjs";
import { mkdtemp, opendir, rm } from "node:fs/promises";
import { createInterface } from "node:readline";
import { createReadStream } from "node:fs";
import os from "node:os";
import path from "node:path";
import { runCaptured } from "./child-process.mjs";

/**
 * Absolute paths that a command opened or asked for, folders whose content it listed, and paths where it found nothing.
 * @typedef {{ readonly found: ReadonlySet<string>, readonly listed: ReadonlySet<string>, readonly missing: ReadonlySet<string> }} Accesses
 */

/**
 * The accesses while they are collected.
 * @typedef {{ readonly found: Pick<Set<string>, "add">, readonly listed: Pick<Set<string>, "add">, readonly missing: Pick<Set<string>, "add" | "delete"> }} CollectedAccesses
 */

/**
 * What a line of strace says: the name of the call, the folder that a relative path begins in, the path, the path that was opened in the end, and the name of the error. What the line does not have is empty.
 * @typedef {{ readonly name?: string, readonly folder?: string, readonly file?: string, readonly opened?: string, readonly error?: string }} Call
 */

const LISTING_CALL = "getdents64";
const MOVING_CALLS = new Set(["chdir", "fchdir"]);
// It sets up a ring, through which a program can read files without a call that strace sees. It fails here, as it does in a container of Docker, and programs then use the ordinary calls.
const UNSEEN_CALL = "io_uring_setup";
// One file for each process, so that no other process splits a line, and the folder of each relative path resolved. Its name is the number of the process, which Linux gives to a new process again after /proc/sys/kernel/pid_max others (https://man7.org/linux/man-pages/man5/proc_sys_kernel.5.html): without the append mode, that one would delete what the first one read (https://man7.org/linux/man-pages/man1/strace.1.html). The line about the end of each process stays, because it shows where the next one begins.
const STRACE = [
  "--follow-forks",
  "--output-separately",
  "--output-append-mode",
  "--seccomp-bpf",
  "--decode-fds=path",
  "--signal=none",
  "--quiet=attach,path-resolution,personality,thread-execve",
  `--trace=%file,fchdir,${LISTING_CALL},${UNSEEN_CALL}`,
  `--inject=${UNSEEN_CALL}:error=EPERM`,
];
// A line is, for example, openat(AT_FDCWD</folder>, "file", O_RDONLY) = 3</folder/file>, access("/folder/file", F_OK) = -1 ENOENT (...) or getdents64(3</folder>, ...) = 48.
const CALL =
  /^(?<name>\w+)\((?:(?:AT_FDCWD|\d+)<(?<folder>[^>]*)>)?(?:, )?(?:"(?<file>(?:[^"\\]|\\.)*)")?.* = -?\d+(?:<(?<opened>[^>]*)>)?(?: (?<error>E[A-Z]+) .*)?$/u;
// What a process that has ended has as its last line, such as +++ exited with 0 +++ or +++ killed by SIGKILL +++.
const PROCESS_END = /^\+\+\+ .* \+\+\+$/u;
const CURRENT_FOLDER = "(AT_FDCWD<";
// The program strace writes a byte outside ASCII as its octal number.
const OCTAL_BYTE = /\\(?<digits>[0-7]{1,3})/gu;
const OCTAL = 8;
const NOTHING_THERE = new Set(["ENOENT", "ENOTDIR"]);
const LETTER = /[a-z]/giu;

/**
 * Decodes a path that strace wrote.
 * @param {string} text - The path as strace wrote it.
 * @returns {string} The path.
 */
const decodePath = (text) => {
  const bytes = text.replaceAll(OCTAL_BYTE, (_escape, /** @type {string} */ digits) =>
    String.fromCodePoint(Number.parseInt(digits, OCTAL)),
  );
  return Buffer.from(bytes, "latin1").toString("utf8");
};

/**
 * A path whose last name has every small letter as a capital one, and every capital one as a small one.
 * @param {string} location - The path.
 * @returns {string} The other path.
 */
const withOtherLetters = (location) => {
  const name = path.basename(location).replaceAll(LETTER, (letter) => {
    const small = letter.toLowerCase();
    return letter === small ? letter.toUpperCase() : small;
  });
  return path.join(path.dirname(location), name);
};

/**
 * Whether a call only asks whether the file system tells capital letters from small ones, as ttsc does in every folder with a file that a result rests on: it takes any name of the folder, finds nothing under the name with the other letters, and asks for the name itself. Neither the file nor what it holds changes the answer. A program that also opens the file adds it with that call.
 * @param {Call} call - The call.
 * @param {string} asked - The absolute path that it names.
 * @param {CollectedAccesses} accesses - The accesses so far, from which the path with the other letters goes.
 * @returns {boolean} True when it asks nothing else.
 */
const isQuestionForLetters = ({ error = "", opened = "" }, asked, { missing }) => {
  const other = withOtherLetters(asked);
  return error === "" && opened === "" && other !== asked && missing.delete(other);
};

/**
 * Adds the paths of a call to the accesses.
 * @param {Call} call - The call.
 * @param {string} asked - The absolute path that it names.
 * @param {CollectedAccesses} accesses - The accesses so far.
 * @returns {void}
 */
const addPath = ({ error = "", opened = "" }, asked, accesses) => {
  if (error === "") {
    accesses.found.add(asked);
  }
  if (NOTHING_THERE.has(error)) {
    accesses.missing.add(asked);
  }
  // What is no file has a name such as pipe:[1] or anon_inode:[eventfd].
  if (path.isAbsolute(opened)) {
    accesses.found.add(decodePath(opened));
  }
};

/**
 * The folder that a process works in after a call.
 * @param {string} line - The line.
 * @param {Call} call - What it says.
 * @param {{ readonly asked: string, readonly current: string }} folders - The path that the call names, and the folder before the call.
 * @returns {string} The folder, as far as the line shows it.
 */
const folderAfter = (line, { error = "", folder = "", name = "" }, { asked, current }) => {
  if (error === "" && MOVING_CALLS.has(name)) {
    return asked;
  }
  return folder !== "" && line.includes(CURRENT_FOLDER) ? folder : current;
};

/**
 * Reads a line of strace.
 * @param {string} line - The line.
 * @returns {Call} Its parts, with the name of the folder decoded.
 */
const callOf = (line) => {
  /**
   * The parts of the line.
   * @type {Call}
   */
  const call = CALL.exec(line)?.groups ?? {};
  return { ...call, folder: decodePath(call.folder ?? "") };
};

/**
 * Adds what one line of strace says to the accesses.
 * @param {string} line - The line.
 * @param {string} current - The folder of a relative path that names none.
 * @param {CollectedAccesses} accesses - The accesses so far.
 * @returns {string} The folder that the process works in, as far as the line shows it.
 * @throws {Error} When the process can read files that strace does not see.
 */
const addCall = (line, current, accesses) => {
  const call = callOf(line);
  const { error = "", file = "", folder = "", name } = call;
  if (name === UNSEEN_CALL && error === "") {
    throw new Error(`a process reads files in a way that strace does not see: ${line}`);
  }
  if (name === LISTING_CALL) {
    accesses.listed.add(folder);
  }
  const asked = path.resolve(folder === "" ? current : folder, decodePath(file));
  if (file !== "" && !isQuestionForLetters(call, asked, accesses)) {
    addPath(call, asked, accesses);
  }
  return folderAfter(line, call, { asked, current });
};

/**
 * Reads what strace wrote about a command.
 * @param {string} directory - The folder with one file for each number of a process.
 * @param {string} started - The folder where the command started.
 * @returns {Promise<Accesses>} What its processes accessed.
 */
const readTrace = async (directory, started) => {
  /**
   * The accesses of every process.
   * @type {Readonly<Record<keyof Accesses, Set<string>>>}
   */
  const accesses = { found: new Set(), listed: new Set(), missing: new Set() };
  const files = await opendir(directory);
  // One after the other: a command that starts thousands of processes leaves more files than a process may have open.
  for await (const { name } of files) {
    let current = started;
    const lines = createInterface({ input: createReadStream(path.join(directory, name)) });
    for await (const line of lines) {
      current = PROCESS_END.test(line) ? started : addCall(line, current, accesses);
    }
  }
  return accesses;
};

/**
 * Runs a command under strace.
 * @param {readonly string[]} command - The program and its arguments.
 * @param {{ readonly directory: string, readonly environment: Readonly<Record<string, string | undefined>> }} options - Where and how it runs.
 * @param {string} output - The folder that gets one file for each process.
 * @returns {Promise<import("./child-process.mjs").CapturedRun>} The exit status and the output of the command.
 */
const runUnderStrace = async (command, options, output) => {
  return runCaptured(
    "strace",
    [...STRACE, `--output=${path.join(output, "process")}`, ...command],
    options,
  );
};

/**
 * Whether strace runs a command on this computer: it can be missing, too old for the options, or not allowed to trace.
 * @returns {Promise<boolean>} True when it does.
 */
const canTrace = async () => {
  if (process.platform !== "linux") {
    return false;
  }
  const directory = await mkdtemp(path.join(os.tmpdir(), `${PROJECT_NAME}-trace-`));
  try {
    const options = { directory, environment: process.env };
    const { status } = await runUnderStrace([process.execPath, "--version"], options, directory);
    return status === SUCCESS;
  } finally {
    await rm(directory, { force: true, recursive: true });
  }
};

export { addCall, canTrace, readTrace, runUnderStrace };
