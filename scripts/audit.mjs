// Compares every package that a lock file of the repository names with the published vulnerabilities: npm audit asks the registry about them. It ends with 3 when a package has one whose severity is not in TOLERATED_SEVERITIES, and with 1 when a lock file could not be checked. The workflow audit runs it.
import { PACKAGE_FOLDER, connectTo, readLockFile } from "./lock-files.mjs";
import {
  REGISTRY_ADDRESS,
  REPOSITORY_ROOT,
  SUCCESS,
  TOLERATED_SEVERITIES,
  VULNERABLE_PACKAGE,
} from "./settings.mjs";
import { mkdir, writeFile } from "node:fs/promises";
import { runNpm, withEmptyDirectory } from "./npm-program.mjs";
import { openCheckout } from "./tracked-files.mjs";
import path from "node:path";

/**
 * An advisory about a package.
 * @typedef {{ readonly severity: string, readonly title: string, readonly url: string }} Advisory
 */

/**
 * A package with a vulnerability: the advisories about it, or the names of its dependencies that bring one, and what npm says about the repair: the version of a package of our own to install, whether npm audit fix is enough, or that there is none.
 * @typedef {{ readonly name: string, readonly severity: string, readonly range: string, readonly nodes: readonly string[], readonly via: readonly (Advisory | string)[], readonly fixAvailable: boolean | { readonly name: string, readonly version: string, readonly isSemVerMajor: boolean } }} Vulnerability
 */

/**
 * What npm audit prints. Without an answer of the registry it prints another object.
 * @typedef {{ readonly vulnerabilities: Readonly<Record<string, Vulnerability>> }} AuditReport
 */

/**
 * The result of an audit: the lines to print and the exit status.
 * @typedef {{ readonly lines: readonly string[], readonly status: number }} Audit
 */

// Node.js itself ends with 1 when it cannot run a script, so a finding has a status of its own.
const NOT_CHECKED = 1;
const FOUND = 3;
const CONTROL_BYTES = 8;
const REPAIR = "What to do stands in .agents/skills/pull-requests/SKILL.md, section Checks.";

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
 * The severities of a vulnerable package. npm states the highest one that it knows, so one that it does not know stands only in the advisory.
 * @param {Vulnerability} vulnerability - The package.
 * @returns {string[]} The severity that npm states and the one of each advisory.
 */
const severitiesOf = ({ severity, via }) => {
  const stated = via.flatMap((cause) => (typeof cause === "object" ? cause.severity : []));
  return [severity, ...stated];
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
 * Runs npm audit over a lock file. The file stands alone in a directory, because it has one more entry than the one in the checkout.
 * @param {string} folder - The folder of the lock file, relative to the checkout. The copy lies in a folder with the same path below the directory. In one that is less deep, the path of a link could lead out of the topmost folder of the computer, and npm audit would fail.
 * @param {string} text - The content of the lock file.
 * @param {string} registry - The address of the registry.
 * @returns {Promise<{ readonly errors: string, readonly output: string }>} What npm prints.
 */
const runAudit = async (folder, text, registry) => {
  const answer = await withEmptyDirectory(async (directory) => {
    const project = path.join(directory, folder);
    await mkdir(project, { recursive: true });
    await writeFile(path.join(project, "package-lock.json"), text);
    return runNpm(project, [
      "audit",
      "--json",
      "--package-lock-only",
      `--registry=${registry}`,
      // Without it npm looks for the project in the directories above.
      `--prefix=${project}`,
    ]);
  });
  return answer;
};

/**
 * Reads the vulnerabilities that npm audit printed.
 * @param {string} output - The output of npm.
 * @returns {Vulnerability[]} The vulnerable packages; none when the output is no report.
 */
const readVulnerabilities = (output) => {
  try {
    const { vulnerabilities } = /** @type {AuditReport} */ (JSON.parse(output));
    return Object.values(vulnerabilities);
  } catch {
    return [];
  }
};

/**
 * Asks the registry about the packages of a lock file, and about one more that is known to be vulnerable: without it, an answer that says nothing would look like one without a vulnerability.
 * @param {string} folder - The folder of the lock file, relative to the checkout.
 * @param {import("./lock-files.mjs").LockFile} lockFile - The content of the lock file.
 * @param {string} registry - The address of the registry.
 * @returns {Promise<Vulnerability[]>} The vulnerable packages of the lock file.
 * @throws {Error} When npm does not report the package that is known to be vulnerable.
 */
const findVulnerabilities = async (folder, lockFile, registry) => {
  // No entry of the lock file has this name. In a UUID npm replaces the digits by asterisks.
  const control = `${PACKAGE_FOLDER}${crypto.getRandomValues(new Uint8Array(CONTROL_BYTES)).toHex()}`;
  const packages = { ...lockFile.packages, [control]: VULNERABLE_PACKAGE };
  const text = JSON.stringify({ ...lockFile, packages });
  const { errors, output } = await runAudit(folder, text, registry);
  const found = readVulnerabilities(output);
  if (found.every(({ nodes }) => !nodes.includes(control))) {
    const { name, version } = VULNERABLE_PACKAGE;
    throw new Error(
      `npm audit did not report the vulnerable package ${name} ${version}, about which it is asked each time. When the registry does not answer, run the check again. npm printed:\n${output}${errors}`,
    );
  }
  return found.filter(({ nodes }) => nodes.some((node) => node !== control));
};

/**
 * Checks a lock file.
 * @param {string} root - The checkout.
 * @param {string} file - The lock file, relative to the checkout.
 * @param {import("./lock-files.mjs").Sources} sources - The checkout and the registry.
 * @returns {Promise<Audit>} The result.
 */
const auditLockFile = async (root, file, sources) => {
  const { length, lockFile } = await readLockFile(path.join(root, file), sources);
  const { address } = sources.registry;
  const vulnerable = await findVulnerabilities(path.dirname(file), lockFile, address);
  const isTolerated = vulnerable
    .flatMap((found) => severitiesOf(found))
    .every((severity) => TOLERATED_SEVERITIES.test(severity));
  return {
    lines: [
      `${file}: ${length} packages, ${vulnerable.length} with a known vulnerability`,
      ...vulnerable.flatMap((vulnerability) => describe(vulnerability)),
    ],
    status: isTolerated ? SUCCESS : FOUND,
  };
};

/**
 * Checks a lock file, and turns every failure into a result, so that it does not hide the results of the other lock files.
 * @param {string} root - The checkout.
 * @param {string} file - The lock file, relative to the checkout.
 * @param {import("./lock-files.mjs").Sources} sources - The checkout and the registry.
 * @returns {Promise<Audit>} The result.
 */
const tryLockFile = async (root, file, sources) => {
  try {
    return await auditLockFile(root, file, sources);
  } catch (auditError) {
    return { lines: [`${file}: NOT CHECKED`, String(auditError)], status: NOT_CHECKED };
  }
};

/**
 * The exit status of the whole check and the lines that explain it.
 * @param {readonly number[]} statuses - The status of each lock file.
 * @returns {Audit} The result. A lock file that could not be checked decides the status, because it may hide a finding.
 */
const conclude = (statuses) => {
  if (statuses.includes(NOT_CHECKED)) {
    const reason = "FAILED: a lock file could not be checked. The reason stands above.";
    return { lines: [reason, REPAIR], status: NOT_CHECKED };
  }
  if (statuses.includes(FOUND)) {
    const reason = "FAILED: a package has a known vulnerability of the severity high or critical.";
    return { lines: [reason, REPAIR], status: FOUND };
  }
  return { lines: [], status: SUCCESS };
};

/**
 * Checks every lock file that Git tracks, side by side.
 * @param {string} root - The checkout.
 * @param {string} address - The address of the registry.
 * @returns {Promise<Audit>} The result.
 */
const audit = async (root, address) => {
  const { lockFiles, lockFolders, readJson } = await openCheckout(root);
  const sources = { lockFolders, readJson, registry: connectTo(address) };
  const audits = await Promise.all(lockFiles.map(async (file) => tryLockFile(root, file, sources)));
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
