// What "npm test" compares a change with, and whether Turborepo can leave out what the change does not affect.
import { MAIN_BRANCH, REPOSITORY_ROOT, SUCCESS } from "./settings.mjs";
import { currentSettings, packageSettings } from "./cache-key.mjs";
import { runCaptured, runCapturedBytes } from "./child-process.mjs";
import path from "node:path";
import { readFile } from "node:fs/promises";

const LOCK_FILE = "package-lock.json";
// The place of a package that npm downloaded. The others are our own, and their files count for the tasks that read them.
const DOWNLOADED = /(?:^|\/)node_modules\//u;

/**
 * The npm packages of a lock file, without our own and the links to them.
 * @param {string} text - The lock file.
 * @returns {string} The entries.
 */
const downloadedPackages = (text) => {
  const { packages } =
    /** @type {{ packages: Readonly<Record<string, { readonly link?: boolean }>> }} */ (
      JSON.parse(text)
    );
  const entries = Object.entries(packages).filter(
    ([place, { link = false }]) => !link && DOWNLOADED.test(place),
  );
  return JSON.stringify(entries);
};

/**
 * A file as it was in a commit.
 * @param {string} commit - The commit.
 * @param {string} file - The path from the root of the repository.
 * @returns {Promise<string>} The text; empty when Git does not have it.
 */
const fileOf = async (commit, file) => {
  const { output, status } = await runCapturedBytes("git", ["show", `${commit}:${file}`], {
    directory: REPOSITORY_ROOT,
  });
  return status === SUCCESS ? Buffer.from(output, "latin1").toString("utf8") : "";
};

/**
 * Why Turborepo cannot leave out what the change does not affect. It counts the npm packages of the root in the hash of every task, but selects only the tasks of the root for a change of them: a new compiler would leave out the tests of the plugin.
 * @param {string} base - The commit that the change is compared with. The container has a checkout without a history.
 * @returns {Promise<string>} The reason; empty when it can.
 */
const reasonForEverything = async (base) => {
  const common = await runCaptured("git", ["merge-base", base, "HEAD"], {
    directory: REPOSITORY_ROOT,
  });
  const commit = common.output.trim();
  const [settings, locked, current] = await Promise.all([
    fileOf(commit, "package.json"),
    fileOf(commit, LOCK_FILE),
    readFile(path.join(REPOSITORY_ROOT, LOCK_FILE), "utf8"),
  ]);
  if (common.status !== SUCCESS || [settings, locked].includes("")) {
    return `Git does not have ${base}`;
  }
  if (packageSettings(settings) !== (await currentSettings())) {
    return `package.json has other settings than in ${base}`;
  }
  return downloadedPackages(locked) === downloadedPackages(current)
    ? ""
    : `${LOCK_FILE} has other npm packages than in ${base}`;
};

/**
 * What a run compares the change with.
 * @param {boolean} isEverything - Whether the run does not look at the change.
 * @returns {Promise<{ readonly base: string, readonly options: readonly string[] }>} The commit, and the option of Turborepo.
 */
const comparisonOf = async (isEverything) => {
  const { TURBO_SCM_BASE: given = "" } = process.env;
  const base = given === "" ? MAIN_BRANCH : given;
  if (isEverything) {
    return { base, options: [] };
  }
  const reason = await reasonForEverything(base);
  if (reason === "") {
    return { base, options: ["--affected"] };
  }
  console.log(`${reason}, so nothing is left out.`);
  return { base, options: [] };
};

export { comparisonOf };
