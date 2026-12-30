#!/usr/bin/env node
// Counts the steps (rlimit) z3 takes for the queries of the fixtures, at two commits, and compares them. Each commit is unpacked into a folder of its own, outside of the checkout, and runs in the container that its own scripts/container.mjs makes. Only that copy records: a Go file written beside solver.go asks z3 for the steps after each query and keeps the answer, so no query is asked a second time. The container and the copies are removed at the end, also after a failure, a signal or a closed output.
//
// The same file runs in the container with --in-container: there it checks the fixtures side by side, which changes the time and never the steps, and prints what was recorded.
import { copyFile, cp, mkdir, mkdtemp, readFile, readdir, realpath, rm, writeFile } from "node:fs/promises";
import os from "node:os";
import path from "node:path";
import { parseArgs, stripVTControlCharacters } from "node:util";
import { existsSync } from "node:fs";
import { pathToFileURL } from "node:url";
import { spawn } from "node:child_process";

const USAGE = `usage: node scripts/count-solver-steps.mjs --temporary <folder> <base commit> <changed commit>
  --temporary  the folder for temporary files; the copies of the commits stand in it while the count runs
  --help       show this help
Run it in a checkout of the repository. It needs Docker, and counts the committed state only.
Exit codes: 0 counted, 1 failed, 2 usage error, 129, 130 or 143 stopped by SIGHUP, SIGINT or SIGTERM.`;

const FAILED = 1;
const USAGE_ERROR = 2;
const SIGNAL_STATUS = { SIGHUP: 129, SIGINT: 130, SIGTERM: 143 };
const IN_CONTAINER = "in-container";
// The line of the container output that holds the result; the lines before it come from the setup of the container.
const RESULT_MARK = "solver-steps-result:";
const MOST_EXPENSIVE = 10;
const SHOWN_DIGITS = 12;

// Where the recording goes in the copy, and the variable that names the folder of the fixture that is checked.
const SOLVER_FILE = "packages/plugin/go/smt/solver.go";
const RECORDING_FILE = "packages/plugin/go/smt/recording.go";
const RECORDING_VARIABLE = "SOLVER_STEPS_DIRECTORY";
const FIXTURES = "tests/fixtures";
const TTSC = "node_modules/ttsc/lib/launcher/ttsc.js";
const DIAGNOSTICS = "scripts/ttsc-diagnostics.mjs";
const CONTAINER = "scripts/container.mjs";
// The bytes a marker such as {{ED A0 80}} in a fixture stands for, as in tests/fixtures.test.mjs.
const BYTE_MARKER = /\{\{(?<bytes>[\dA-F]{2}(?: [\dA-F]{2})*)\}\}/gu;

const RUN_SCRIPT = "func runScript(path, script string) (string, error) {";
const RENAMED_RUN_SCRIPT = "func runScriptUnrecorded(path, script string) (string, error) {";
const RECORDING = `package smt

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// runScript asks z3 for the steps after the query, records its answer and returns the answer without them.
${RUN_SCRIPT}
	output, runError := runScriptUnrecorded(path, script+"(get-info :rlimit)\\n")
	if runError != nil {
		return output, runError
	}

	name := fmt.Sprintf("%x", sha256.Sum256([]byte(script)))
	if writeError := os.WriteFile(filepath.Join(os.Getenv("${RECORDING_VARIABLE}"), name), []byte(output), 0o644); writeError != nil {
		panic(writeError)
	}

	// z3 that has reached its memory limit is gone before it reads the question for the steps.
	if strings.HasPrefix(output, "(error \\"out of memory\\")") {
		return output, nil
	}

	return output[:strings.LastIndex(output, "(:rlimit")], nil
}
`;

/** Arguments that name no count. */
class UsageError extends Error {}

/** A command that this run stopped itself, so its failure says nothing. */
class StoppedError extends Error {}

/**
 * The source of solver.go with its runScript under another name, so that the recording can take its place.
 * @param {string} source - The source of solver.go.
 * @returns {string} The changed source.
 * @throws {Error} When it does not have exactly one runScript with the expected parameters.
 */
const withoutRunScript = (source) => {
  const found = source.split(RUN_SCRIPT).length - 1;
  if (found !== 1) {
    throw new Error(
      `the recording does not fit ${SOLVER_FILE}: it has ${found} times the line "${RUN_SCRIPT}", not once. Bring RUN_SCRIPT and RECORDING in count-solver-steps.mjs in line with it.`,
    );
  }
  return source.replace(RUN_SCRIPT, RENAMED_RUN_SCRIPT);
};

/**
 * The child processes that run, each the first of a process group, so that a signal reaches its children too.
 * @type {Set<import("node:child_process").ChildProcess>}
 */
const running = new Set();
/** Whether no further command may start, except the clean-up. */
let isStopping = false;
/** The signal that stopped this run. */
let stoppedBy = "";

/** Asks every running child process and its children to stop, and lets none start after them. */
const stopRunning = () => {
  isStopping = true;
  for (const child of running) {
    try {
      process.kill(-child.pid, "SIGTERM");
    } catch (error) {
      // Linux answers ESRCH and macOS EPERM when every process of the group has ended.
      if (error.code !== "ESRCH" && error.code !== "EPERM") {
        throw error;
      }
    }
  }
};

/**
 * Runs a program in a process group of its own and waits until it and everything that writes to its output has ended.
 * @param {readonly string[]} command - The program and its arguments.
 * @param {{ directory?: string, environment?: Record<string, string> }} options - Where it runs and what it finds in its environment besides ours.
 * @returns {Promise<{ status: number | null, output: string, printed: string }>} The exit status (null after a signal), the standard output, and both streams in the order they came.
 */
const run = async ([program, ...programArguments], { directory, environment } = {}) => {
  const child = spawn(program, programArguments, {
    cwd: directory,
    detached: true,
    env: { ...process.env, ...environment },
    stdio: ["ignore", "pipe", "pipe"],
  });
  const output = [];
  const printed = [];
  child.stdout.on("data", (chunk) => {
    output.push(chunk);
    printed.push(chunk);
  });
  child.stderr.on("data", (chunk) => printed.push(chunk));
  if (child.pid) {
    running.add(child);
  }
  try {
    const status = await new Promise((resolve, reject) => {
      child.once("error", reject);
      child.once("close", resolve);
    });
    return { output: Buffer.concat(output).toString(), printed: Buffer.concat(printed).toString(), status };
  } finally {
    running.delete(child);
  }
};

/**
 * Runs a program that has to succeed.
 * @param {readonly string[]} command - The program and its arguments.
 * @param {{ directory?: string }} [options] - Where it runs.
 * @returns {Promise<string>} Its standard output.
 */
const required = async (command, options) => {
  const stopped = `${command.join(" ")} was stopped`;
  if (isStopping) {
    throw new StoppedError(stopped);
  }
  const { output, printed, status } = await run(command, options);
  if (status !== 0) {
    if (isStopping) {
      throw new StoppedError(stopped);
    }
    throw new Error(`${command.join(" ")} failed with the status ${status}:\n${printed}`);
  }
  return output;
};

/**
 * Writes the bytes that the markers in the files of a fixture stand for in place of the markers. The fixture is the one of the disposable copy.
 * @param {string} directory - The folder of the fixture.
 */
const writeMarkedBytes = async (directory) => {
  for (const entry of await readdir(directory, { recursive: true, withFileTypes: true })) {
    if (entry.isFile()) {
      const file = path.join(entry.parentPath, entry.name);
      const written = (await readFile(file, "latin1")).replaceAll(BYTE_MARKER, (_marker, bytes) =>
        Buffer.from(bytes.replaceAll(" ", ""), "hex").toString("latin1"),
      );
      await writeFile(file, written, "latin1");
    }
  }
};

/**
 * Copies a fixture whose expect.json holds packages into a folder of its own, inside of the disposable copy of the repository, and writes the packages beside the copy, as tests/fixtures.test.mjs does. So the diagnostics name the same paths, and the plugin is still found in the folders above.
 * @param {string} directory - The folder of the fixture.
 * @param {Record<string, Record<string, string>>} packages - The files of each package and their texts.
 * @returns {Promise<string>} The folder of the copy.
 */
const copyBesidePackages = async (directory, packages) => {
  const parent = `${directory}.packages`;
  const copy = path.join(parent, path.basename(directory));
  await cp(directory, copy, { recursive: true });
  for (const [name, files] of Object.entries(packages)) {
    for (const [file, text] of Object.entries(files)) {
      const installed = path.join(parent, "node_modules", name, file);
      await mkdir(path.dirname(installed), { recursive: true });
      await writeFile(installed, text);
    }
  }
  return copy;
};

/**
 * The code, file and line of each diagnostic, sorted, to compare what a check printed with what it has to print.
 * @param {readonly { code: string, file?: string, line?: number }[]} diagnostics - The diagnostics.
 * @returns {string} One line for each.
 */
const diagnosticKeys = (diagnostics) =>
  diagnostics
    .map(({ code, file, line }) => `${code} ${file || "no file"} ${line || "no line"}`)
    .toSorted()
    .join("\n");

/**
 * Checks one fixture with the recording plugin.
 * @param {string} fixture - The name of the fixture.
 * @param {string} recordings - The folder that gets a folder for each fixture.
 * @param {(output: string) => { code: string, file: string, line: number }[]} parseDiagnostics - Reads the diagnostics from the output of ttsc.
 * @returns {Promise<{ fixture: string, digest: string, steps: number, answer: string }[]>} The queries it asked.
 */
const checkFixture = async (fixture, recordings, parseDiagnostics) => {
  const directory = path.join(recordings, fixture);
  await mkdir(directory, { recursive: true });
  const source = path.join(FIXTURES, fixture);
  const { check, hasByteMarkers, packages } = JSON.parse(await readFile(path.join(source, "expect.json"), "utf8"));
  if (hasByteMarkers) {
    await writeMarkedBytes(source);
  }
  const checked = packages ? await copyBesidePackages(source, packages) : source;
  const { printed, status } = await run([process.execPath, TTSC, "check", "--cwd", checked], {
    environment: { [RECORDING_VARIABLE]: directory },
  });
  // A check that ends in another way than the tests expect may have asked only a part of the queries. The status alone does not show it: a crash of the plugin and a program with errors both end with 2.
  const text = stripVTControlCharacters(printed);
  const found = diagnosticKeys(parseDiagnostics(text));
  const expected = diagnosticKeys(check.diagnostics);
  if (status !== check.exit || found !== expected || !text.includes(check.crashes ?? "")) {
    throw new Error(
      `the check of ${fixture} did not end as its expect.json says: status ${status}, expected ${check.exit}.\nExpected diagnostics:\n${expected}\nOutput:\n${text}`,
    );
  }
  const queries = [];
  for (const digest of await readdir(directory)) {
    const answer = await readFile(path.join(directory, digest), "utf8");
    // z3 says nothing of the steps when it stops at its memory limit: the query counts as unknown, with no steps.
    if (answer.startsWith('(error "out of memory")')) {
      queries.push({ answer: "unknown", digest, fixture, steps: 0 });
      continue;
    }
    const steps = /\(:rlimit (?<steps>\d+)\)\s*$/u.exec(answer)?.groups.steps;
    const kind = /^(?:sat|unsat|unknown)\b/u.exec(answer)?.[0];
    if (!steps || !kind) {
      throw new Error(`z3 gave no answer with steps to the query ${digest} of ${fixture}:\n${answer}`);
    }
    queries.push({ answer: kind, digest, fixture, steps: Number(steps) });
  }
  return queries;
};

/** Checks every fixture of the copy in the container and prints the recorded queries on one line. */
const countInContainer = async () => {
  const recordings = path.resolve(".cache", "solver-steps");
  await rm(recordings, { force: true, recursive: true });
  const { parseDiagnostics } = await import(pathToFileURL(path.resolve(DIAGNOSTICS)).href);
  const entries = await readdir(FIXTURES, { withFileTypes: true });
  const [first, ...rest] = entries.filter((entry) => entry.isDirectory()).map((entry) => entry.name);
  // The first check builds the plugin, which the others then find in the cache.
  const queries = await checkFixture(first, recordings, parseDiagnostics);
  const work = async () => {
    for (let fixture = rest.pop(); fixture; fixture = rest.pop()) {
      queries.push(...(await checkFixture(fixture, recordings, parseDiagnostics)));
    }
  };
  await Promise.all(Array.from({ length: os.availableParallelism() }, work));
  const { z3 } = JSON.parse(await readFile("packages/plugin/go/solvers/binaries.json", "utf8"));
  console.log(RESULT_MARK + JSON.stringify({ platform: `${process.platform}-${process.arch}`, queries, version: z3.version }));
};

/**
 * The different queries of a commit, by the digest of their text.
 * @param {{ queries: { fixture: string, digest: string, steps: number, answer: string }[] }} result - What the container printed.
 * @returns {Map<string, { digest: string, steps: number, answer: string, fixtures: string[] }>} The queries, each with the fixtures that ask it.
 * @throws {Error} When there is none, or when one query took two numbers of steps.
 */
const differentQueries = ({ queries }) => {
  const different = new Map();
  for (const { answer, digest, fixture, steps } of queries) {
    const known = different.get(digest) ?? { answer, digest, fixtures: [], steps };
    if (known.steps !== steps || known.answer !== answer) {
      throw new Error(
        `the query ${digest} is not deterministic: ${known.answer} in ${known.steps} steps in ${known.fixtures.join(", ")}, ${answer} in ${steps} steps in ${fixture}`,
      );
    }
    known.fixtures.push(fixture);
    different.set(digest, known);
  }
  if (different.size === 0) {
    throw new Error("no query was recorded, so there is nothing to count");
  }
  return different;
};

/**
 * One row of the table: how many queries, their steps and how many of them z3 could not decide.
 * @param {string} name - What the queries are.
 * @param {{ steps: number, answer: string }[]} queries - The queries.
 * @returns {string} The row.
 */
const row = (name, queries) => {
  const steps = queries.reduce((total, query) => total + query.steps, 0);
  const unknown = queries.filter((query) => query.answer === "unknown").length;
  return `| ${name} | ${queries.length} | ${steps.toLocaleString("en-US")} | ${unknown} |`;
};

/**
 * The comparison of the two commits, as Markdown.
 * @param {{ commit: string, result: object }[]} counted - The base and the change.
 * @returns {string} The text.
 */
const report = (counted) => {
  const [base, change] = counted.map(({ result }) => differentQueries(result));
  const onlyIn = (queries, others) => [...queries.values()].filter(({ digest }) => !others.has(digest));
  const baseFixtures = new Set([...base.values()].flatMap(({ fixtures }) => fixtures));
  const added = onlyIn(change, base);
  // The text of the query is the same, so the way z3 is started has changed, or z3 itself.
  const answeredDifferently = (queries, others) =>
    [...queries.values()].filter(({ answer, digest, steps }) => {
      const other = others.get(digest);
      return other && (other.steps !== steps || other.answer !== answer);
    });
  const ofNewFixtures = added.filter(({ fixtures }) => fixtures.every((fixture) => !baseFixtures.has(fixture)));
  const newFixtures = [...new Set(ofNewFixtures.flatMap(({ fixtures }) => fixtures))].toSorted();
  const expensive = [...change.values()].toSorted((first, second) => second.steps - first.steps);
  const [baseSource, changeSource] = counted.map(
    ({ commit, result }) => `${commit} (z3 ${result.version}, ${result.platform})`,
  );
  return [
    `Base: ${baseSource}`,
    `Change: ${changeSource}`,
    "",
    "| Different queries | Number | Steps | Unknown |",
    "| --- | ---: | ---: | ---: |",
    row("base", [...base.values()]),
    row("change", [...change.values()]),
    row("only in the base", onlyIn(base, change)),
    row("only in the change", added),
    row("of these, asked only by fixtures without a query in the base", ofNewFixtures),
    row("in both, with other steps or another answer: in the base", answeredDifferently(base, change)),
    row("in both, with other steps or another answer: in the change", answeredDifferently(change, base)),
    "",
    `Fixtures without a query in the base: ${newFixtures.join(", ") || "none"}`,
    "",
    `The ${MOST_EXPENSIVE} most expensive queries of the change:`,
    "",
    "| Steps | Answer | Query | Fixtures |",
    "| ---: | --- | --- | --- |",
    ...expensive
      .slice(0, MOST_EXPENSIVE)
      .map(
        ({ answer, digest, fixtures, steps }) =>
          `| ${steps.toLocaleString("en-US")} | ${answer} | ${digest.slice(0, SHOWN_DIGITS)} | ${fixtures.toSorted().join(", ")} |`,
      ),
  ].join("\n");
};

/**
 * Unpacks a commit into a folder and puts the recording into it.
 * @param {string} repository - The checkout.
 * @param {string} commit - The commit.
 * @param {string} copy - The folder, which exists.
 */
const unpack = async (repository, commit, copy) => {
  const archive = `${copy}.tar`;
  await required(["git", "-C", repository, "archive", `--output=${archive}`, commit]);
  await required(["tar", "-xf", archive, "-C", copy]);
  const solver = path.join(copy, SOLVER_FILE);
  await writeFile(solver, withoutRunScript(await readFile(solver, "utf8")));
  await writeFile(path.join(copy, RECORDING_FILE), RECORDING);
  if (!existsSync(path.join(copy, CONTAINER))) {
    throw new Error(`the commit ${commit} has no ${CONTAINER}, so it cannot be counted`);
  }
  await copyFile(import.meta.filename, path.join(copy, path.basename(import.meta.filename)));
};

/**
 * Counts a copy in its container.
 * @param {string} copy - The copy.
 * @returns {Promise<object>} What the container printed.
 */
const count = async (copy) => {
  const command = ["node", path.basename(import.meta.filename), `--${IN_CONTAINER}`];
  const output = await required([process.execPath, path.join(copy, CONTAINER), "run", ...command]);
  const line = output.split("\n").findLast((candidate) => candidate.startsWith(RESULT_MARK));
  if (!line) {
    throw new Error(`the container printed no result:\n${output}`);
  }
  return JSON.parse(line.slice(RESULT_MARK.length));
};

/**
 * Removes the container objects of the copies, then the copies. When container objects are left, the copies stay, because the path of a copy is the name of its objects.
 * @param {string} folder - The folder of this run.
 * @param {readonly string[]} copies - The copies whose container was started.
 */
const cleanUp = async (folder, copies) => {
  const failures = await Promise.all(
    copies.map(async (copy) => {
      const command = [process.execPath, path.join(copy, CONTAINER), "clean"];
      const { printed, status } = await run(command);
      return status === 0 ? "" : `${command.join(" ")} failed with the status ${status}:\n${printed}`;
    }),
  );
  if (failures.some(Boolean)) {
    // Not thrown: the error that ended the count has to be printed too.
    console.error(`the clean-up is not complete. Repeat the command, then remove ${folder}:\n${failures.join("\n")}`);
    process.exitCode = FAILED;
    return;
  }
  await rm(folder, { force: true, recursive: true });
  console.error("removed the containers, the images, the volumes, the builders and the copies");
};

/**
 * Counts both commits side by side and prints the comparison.
 * @param {string} temporary - The folder for temporary files.
 * @param {readonly string[]} names - The base and the change, as Git names them.
 */
const compare = async (temporary, names) => {
  const repository = (await required(["git", "rev-parse", "--show-toplevel"])).trim();
  const commits = [];
  for (const name of names) {
    commits.push((await required(["git", "rev-parse", "--verify", "--end-of-options", `${name}^{commit}`])).trim());
  }
  const folder = await mkdtemp(path.join(await realpath(temporary), "easter-proven-ts-steps-"));
  const started = [];
  const sides = ["base", "change"].map(async (side, index) => {
    const copy = path.join(folder, side);
    await mkdir(copy);
    await unpack(repository, commits[index], copy);
    console.error(`${side}: counting ${commits[index]}`);
    started.push(copy);
    const result = await count(copy);
    console.error(`${side}: counted`);
    return { commit: commits[index], result };
  });
  try {
    console.log(report(await Promise.all(sides)));
  } finally {
    // After a failure of one side the other one may still run, and its container must not outlive the clean-up.
    stopRunning();
    await Promise.allSettled(sides);
    await cleanUp(folder, started);
  }
};

const readArguments = () => {
  try {
    return parseArgs({
      allowPositionals: true,
      options: {
        help: { type: "boolean" },
        // Only the copy in the container is called with it.
        [IN_CONTAINER]: { type: "boolean" },
        temporary: { type: "string" },
      },
    });
  } catch (error) {
    throw new UsageError(error.message);
  }
};

const main = async () => {
  const { positionals, values } = readArguments();
  if (values.help) {
    console.log(USAGE);
    return;
  }
  if (values[IN_CONTAINER]) {
    await countInContainer();
    return;
  }
  if (!values.temporary || positionals.length !== 2) {
    throw new UsageError("give --temporary <folder>, the base commit and the changed commit");
  }
  // The handlers stay, so that what happens during the clean-up does not end it halfway.
  for (const signal of Object.keys(SIGNAL_STATUS)) {
    process.on(signal, () => {
      stoppedBy ||= signal;
      if (!isStopping) {
        stopRunning();
        console.error(`stopped by ${signal}, cleaning up`);
      }
    });
  }
  // Nobody reads the output any more, for example after "| head" or when the terminal was closed.
  for (const stream of [process.stdout, process.stderr]) {
    stream.on("error", () => {
      process.exitCode ||= FAILED;
      if (!isStopping) {
        stopRunning();
      }
    });
  }
  await compare(values.temporary, positionals);
};

if (import.meta.main) {
  try {
    await main();
  } catch (error) {
    if (error instanceof UsageError) {
      console.error(`${error.message}\n${USAGE}`);
      process.exitCode = USAGE_ERROR;
    } else {
      if (!(error instanceof StoppedError)) {
        console.error(error.message);
      }
      process.exitCode = SIGNAL_STATUS[stoppedBy] ?? FAILED;
    }
  }
}

export { RECORDING, SOLVER_FILE, differentQueries, report, withoutRunScript };
