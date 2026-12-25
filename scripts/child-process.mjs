// Runs child processes for the build and test tooling, asynchronously.
import { spawn } from "node:child_process";

/**
 * Where and how a child process runs.
 * @typedef {{ readonly directory?: string, readonly environment?: Readonly<Record<string, string | undefined>> }} RunOptions
 */

/**
 * Where and how a child process runs whose output is captured, and the text it reads from its standard input.
 * @typedef {RunOptions & { readonly input?: string }} CaptureOptions
 */

/**
 * The exit status and the combined standard output and standard error of a finished child process.
 * @typedef {{ readonly status: number, readonly output: string }} CapturedRun
 */

/**
 * The exit status, the standard output and the standard error of a finished child process. The output has one character for each byte.
 * @typedef {{ readonly status: number, readonly output: string, readonly errors: string }} CapturedBytes
 */

/**
 * Where a child process runs, and whether it writes to the streams of this process or to pipes.
 * @typedef {{ readonly directory?: string, readonly environment?: Readonly<Record<string, string | undefined>>, readonly streams: "inherit" | "pipe" }} StartOptions
 */

/**
 * A started child process and the promise of its exit status.
 * @typedef {{ readonly child: import("node:child_process").ChildProcess, readonly exited: Promise<number> }} StartedProcess
 */

const failedToStart = 127;

/**
 * Starts a command; a process that cannot start or is killed by a signal exits with the status 127.
 * @param {string} command - The program.
 * @param {readonly string[]} commandArguments - Its arguments.
 * @param {StartOptions} options - Where it runs and where it writes.
 * @returns {StartedProcess} The process and the promise of its exit status.
 */
const start = (command, commandArguments, options) => {
  const child = spawn(command, commandArguments, {
    cwd: options.directory,
    env: options.environment,
    stdio: options.streams,
  });
  /**
   * The promise of the exit status.
   * @type {PromiseWithResolvers<number>}
   */
  const exit = Promise.withResolvers();
  child.once("error", () => {
    exit.resolve(failedToStart);
  });
  child.once("close", (status) => {
    exit.resolve(status ?? failedToStart);
  });
  return { child, exited: exit.promise };
};

/**
 * The standard input of a child process, as far as it is used here.
 * @typedef {{ readonly end: () => unknown, readonly write: (text: string, encoding: BufferEncoding) => unknown }} Input
 */

/**
 * Hands a child process its input and closes the pipe. An empty text is no input: on Linux it would be written too, and that fails when the process has already ended.
 * @param {Input | null} stream - Its standard input.
 * @param {string} text - The input.
 * @param {BufferEncoding} encoding - The encoding in which the process gets it.
 */
const writeInput = (stream, text, encoding) => {
  if (text !== "") {
    stream?.write(text, encoding);
  }
  stream?.end();
};

/**
 * Runs a command with the standard streams of this process and returns its exit status.
 * @param {string} command - The program.
 * @param {readonly string[]} commandArguments - Its arguments.
 * @param {RunOptions} options - Where and how it runs.
 * @returns {Promise<number>} The exit status.
 */
const runInherited = async (command, commandArguments, options) => {
  const status = await start(command, commandArguments, { ...options, streams: "inherit" }).exited;
  return status;
};

/**
 * Runs a command and captures its standard output and standard error.
 * @param {string} command - The program.
 * @param {readonly string[]} commandArguments - Its arguments.
 * @param {CaptureOptions} options - Where and how it runs, and its input.
 * @returns {Promise<CapturedRun>} The exit status and the output.
 */
const runCaptured = async (command, commandArguments, options) => {
  const { child, exited } = start(command, commandArguments, { ...options, streams: "pipe" });
  /**
   * The output, in the order it arrived.
   * @type {string[]}
   */
  const chunks = [];
  // Keeps a character whole whose bytes arrive in two pieces.
  child.stdout?.setEncoding("utf8");
  child.stderr?.setEncoding("utf8");
  child.stdout?.on("data", (chunk) => {
    chunks.push(String(chunk));
  });
  child.stderr?.on("data", (chunk) => {
    chunks.push(String(chunk));
  });
  // A process that ends before it has read its input closes the pipe, which is no error of this process.
  child.stdin?.on("error", (error) => {
    chunks.push(String(error));
  });
  writeInput(child.stdin, options.input ?? "", "utf8");
  const status = await exited;
  return { output: chunks.join(""), status };
};

/**
 * Runs a command and captures the bytes of its standard output, apart from its standard error. Its input has one character for each byte too.
 * @param {string} command - The program.
 * @param {readonly string[]} commandArguments - Its arguments.
 * @param {CaptureOptions} options - Where and how it runs, and its input.
 * @returns {Promise<CapturedBytes>} The exit status, the output and the errors.
 */
const runCapturedBytes = async (command, commandArguments, options) => {
  const { child, exited } = start(command, commandArguments, { ...options, streams: "pipe" });
  /**
   * The output and the errors, each in the order it arrived.
   * @type {{ readonly errors: string[], readonly output: string[] }}
   */
  const chunks = { errors: [], output: [] };
  child.stdout?.setEncoding("latin1");
  child.stderr?.setEncoding("utf8");
  child.stdout?.on("data", (chunk) => {
    chunks.output.push(String(chunk));
  });
  child.stderr?.on("data", (chunk) => {
    chunks.errors.push(String(chunk));
  });
  // As in runCaptured.
  child.stdin?.on("error", (error) => {
    chunks.errors.push(String(error));
  });
  writeInput(child.stdin, options.input ?? "", "latin1");
  const status = await exited;
  return { errors: chunks.errors.join(""), output: chunks.output.join(""), status };
};

export { runCaptured, runCapturedBytes, runInherited };
