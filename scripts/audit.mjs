// Compares every package that a lock file of the repository names with the published vulnerabilities: npm audit asks the registry about them. It ends with 3 when a package has one that is severe enough for AUDIT_LEVEL, and with 1 when a lock file could not be checked. The workflow audit runs it.
import {
  AUDIT_LEVEL,
  EMPTY_LENGTH,
  LOCK_FILES,
  PROJECT_NAME,
  REGISTRY_ADDRESS,
  REPOSITORY_ROOT,
  SUCCESS,
} from "./settings.mjs";
import { copyFile, mkdtemp, rm } from "node:fs/promises";
import { decode } from "./git-objects.mjs";
import os from "node:os";
import path from "node:path";
import { runCapturedBytes } from "./child-process.mjs";

/**
 * An advisory about a package.
 * @typedef {{ readonly severity: string, readonly title: string, readonly url: string }} Advisory
 */

/**
 * A package with a vulnerability: the advisories about it, or the names of its dependencies that bring one, and what npm says about the repair: the version of a package of our own to install, whether npm audit fix is enough, or that there is none.
 * @typedef {{ readonly name: string, readonly severity: string, readonly range: string, readonly nodes: readonly string[], readonly via: readonly (Advisory | string)[], readonly fixAvailable: boolean | { readonly name: string, readonly version: string, readonly isSemVerMajor: boolean } }} Vulnerability
 */

/**
 * What npm audit prints. Without an answer of the registry it prints another object, which has no metadata.
 * @typedef {{ readonly vulnerabilities: Readonly<Record<string, Vulnerability>>, readonly metadata: { readonly dependencies: { readonly total: number } } }} AuditReport
 */

/**
 * The result of an audit: the lines to print and the exit status.
 * @typedef {{ readonly lines: readonly string[], readonly status: number }} Audit
 */

// Node.js itself ends with 1 when it cannot run a script, so a finding has a status of its own.
const NOT_CHECKED = 1;
const FOUND = 3;
const REPAIR =
  "What to do about a finding stands in .agents/skills/pull-requests/SKILL.md, section Checks.";

/**
 * Runs a program.
 * @param {string} command - The program.
 * @param {readonly string[]} commandArguments - Its arguments.
 * @param {import("./child-process.mjs").RunOptions} options - Where and how it runs.
 * @returns {Promise<{ readonly errors: string, readonly output: string, readonly status: number }>} The exit status and what it prints.
 */
const runProgram = async (command, commandArguments, options) => {
  const { errors, output, status } = await runCapturedBytes(command, commandArguments, options);
  return { errors, output: decode(output), status };
};

/**
 * The lock files that Git tracks.
 * @param {string} root - The checkout.
 * @returns {Promise<string[]>} Their paths, relative to the checkout.
 * @throws {Error} When there is none, or Git fails.
 */
const trackedLockFiles = async (root) => {
  const patterns = LOCK_FILES.map((name) => `:(top,glob)**/${name}`);
  const { errors, output, status } = await runProgram(
    "git",
    ["ls-files", "-z", "--", ...patterns],
    {
      directory: root,
    },
  );
  const files = output.split("\0").filter((file) => file !== "");
  if (status !== SUCCESS || files.length === EMPTY_LENGTH) {
    throw new Error(`Git names no lock file: ${errors}`);
  }
  return files;
};

/**
 * What npm says about the repair of a vulnerability.
 * @param {Vulnerability["fixAvailable"]} fix - The field fixAvailable.
 * @returns {string} The repair.
 */
const repairOf = (fix) => {
  if (typeof fix === "object") {
    const major = fix.isSemVerMajor ? ", which is another major version" : "";
    return `install ${fix.name} ${fix.version}${major}`;
  }
  return fix ? "npm audit fix --package-lock-only" : "none is known to npm";
};

/**
 * Describes a vulnerable package.
 * @param {Vulnerability} vulnerability - The package.
 * @returns {string[]} The lines.
 */
const describe = ({ fixAvailable, name, nodes, range, severity, via }) => {
  const causes = via.map((cause) => {
    const isAdvisory = typeof cause === "object";
    return isAdvisory
      ? `    ${cause.severity}: ${cause.title}, ${cause.url}`
      : `    through ${cause}`;
  });
  return [
    `  ${severity}: ${name} ${range} (${nodes.join(", ")})`,
    ...causes,
    `    repair: ${repairOf(fixAvailable)}`,
  ];
};

/**
 * Asks the registry about a copy of a lock file. The copy stands alone in a directory, and npm gets no variable that configures it: a setting such as workspaces, omit or offline, in an .npmrc or in the environment, would leave packages out without an error.
 * @param {string} lockFile - The lock file.
 * @param {string} registry - The address of the registry.
 * @returns {Promise<{ readonly errors: string, readonly output: string, readonly status: number }>} The exit status and what npm prints.
 */
const runAudit = async (lockFile, registry) => {
  const directory = await mkdtemp(path.join(os.tmpdir(), `${PROJECT_NAME}-audit-`));
  try {
    await copyFile(lockFile, path.join(directory, path.basename(lockFile)));
    return await runProgram(
      "npm",
      [
        "audit",
        "--package-lock-only",
        "--json",
        AUDIT_LEVEL,
        `--registry=${registry}`,
        // Without it npm looks for the project in the directories above.
        `--prefix=${directory}`,
        // Two files that do not exist, in the place of those of the user and of the computer.
        `--userconfig=${path.join(directory, "user")}`,
        `--globalconfig=${path.join(directory, "global")}`,
        // The cache of npm keeps every advisory, also after its severity has changed.
        `--cache=${path.join(directory, "cache")}`,
      ],
      { directory, environment: { PATH: process.env.PATH } },
    );
  } finally {
    await rm(directory, { force: true, recursive: true });
  }
};

// Stands for an output that is no report.
const NO_REPORT = { metadata: { dependencies: { total: EMPTY_LENGTH } }, vulnerabilities: {} };

/**
 * Reads the object that npm printed.
 * @param {string} output - The output of npm.
 * @returns {AuditReport | object} The object, or a report about no package when the output is no JSON.
 */
const parseOutput = (output) => {
  try {
    return /** @type {AuditReport | object} */ (JSON.parse(output));
  } catch {
    return NO_REPORT;
  }
};

/**
 * Reads the report of npm audit.
 * @param {string} output - The output of npm.
 * @returns {AuditReport} The report, or one about no package when npm printed none.
 */
const readReport = (output) => {
  const report = parseOutput(output);
  return "metadata" in report ? report : NO_REPORT;
};

/**
 * Checks a lock file.
 * @param {string} root - The checkout.
 * @param {string} file - The lock file, relative to the checkout.
 * @param {string} registry - The address of the registry.
 * @returns {Promise<Audit>} The result.
 */
const auditLockFile = async (root, file, registry) => {
  const { errors, output, status } = await runAudit(path.join(root, file), registry);
  const { metadata, vulnerabilities } = readReport(output);
  const { total } = metadata.dependencies;
  // A lock file that names no package has not been checked either.
  if (total === EMPTY_LENGTH) {
    return { lines: [`${file}: NOT CHECKED`, output, errors], status: NOT_CHECKED };
  }
  const vulnerable = Object.values(vulnerabilities);
  return {
    lines: [
      `${file}: ${total} entries, ${vulnerable.length} packages with a known vulnerability`,
      ...vulnerable.flatMap((vulnerability) => describe(vulnerability)),
    ],
    status: status === SUCCESS ? SUCCESS : FOUND,
  };
};

/**
 * The exit status of the whole check and the lines that explain it.
 * @param {readonly number[]} statuses - The status of each lock file.
 * @returns {Audit} The result. A lock file that could not be checked decides the status, because it may hide a finding.
 */
const conclude = (statuses) => {
  if (statuses.includes(NOT_CHECKED)) {
    const reason = "FAILED: npm gave no report. When the registry does not answer, run it again.";
    return { lines: [reason], status: NOT_CHECKED };
  }
  if (statuses.includes(FOUND)) {
    const reason = `FAILED: a package has a known vulnerability that npm audit ${AUDIT_LEVEL} rejects.`;
    return { lines: [reason, REPAIR], status: FOUND };
  }
  return { lines: [], status: SUCCESS };
};

/**
 * Checks every lock file that Git tracks, side by side.
 * @param {string} root - The checkout.
 * @param {string} registry - The address of the registry.
 * @returns {Promise<Audit>} The result.
 */
const audit = async (root, registry) => {
  const files = await trackedLockFiles(root);
  const audits = await Promise.all(files.map(async (file) => auditLockFile(root, file, registry)));
  const { lines, status } = conclude(audits.map((result) => result.status));
  return { lines: [...audits.flatMap((result) => result.lines), ...lines], status };
};

/**
 * Checks this repository, prints the result and sets the exit status.
 * @returns {Promise<void>} When it is printed.
 */
const run = async () => {
  const { lines, status } = await audit(REPOSITORY_ROOT, REGISTRY_ADDRESS);
  console.log(lines.join("\n"));
  process.exitCode = status;
};

if (import.meta.main) {
  await run();
}

export { FOUND, NOT_CHECKED, audit };
