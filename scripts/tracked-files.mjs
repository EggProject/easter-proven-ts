// Lists the files of npm that Git tracks and reads them, for scripts/audit.mjs, and refuses what another computer can read differently.
import { EMPTY_LENGTH, LOCK_FILES, NPM_SETTINGS_FILE, SUCCESS } from "./settings.mjs";
import { decode } from "./git-objects.mjs";
import path from "node:path";
import { readFile } from "node:fs/promises";
import { runCapturedBytes } from "./child-process.mjs";

/**
 * Reads a file with JSON, whose path is absolute. It refuses a file that Git does not have as a file.
 * @typedef {(file: string) => Promise<unknown>} ReadJson
 */

/**
 * The lock files that Git tracks, with paths relative to the checkout, and the way to read a file of it.
 * @typedef {{ readonly lockFiles: readonly string[], readonly readJson: ReadJson }} Checkout
 */

const FIRST = 0;
const ONE_SPELLING = 1;
const LIST_FILES = ["ls-files", "-z", "--format=%(objectmode) %(path)"];
const RECORD = /^(?<mode>\d+) (?<file>[^]+)$/u;
// The modes of a file. A symbolic link has another one: Git for Windows can write it as a text with the path that it leads to, and this path can lead to nothing on another computer.
const REGULAR_FILE = /^100(?:644|755)$/u;
// The names of the files that decide what npm installs.
const PACKAGE_FILES = new Set([...LOCK_FILES, "package.json", NPM_SETTINGS_FILE]);
// The characters that every file system takes for themselves, apart from the case of the letters, and a name that does not end with a period. Which other characters a file system takes for the same differs, so no list of our own could name them all.
const PORTABLE_PATH = /^(?:[\w.@()[\]+-]*[\w@()[\]+-](?:\/|$))+$/u;

/**
 * Finds the paths that another computer, such as one with macOS or Windows, can take for the path of another file: npm installs something else there than on the computer of the check.
 * @param {readonly string[]} files - The paths that Git tracks.
 * @returns {string[]} The paths.
 */
const findAmbiguousPaths = (files) => {
  const folders = files.flatMap((file) => {
    const ends = file.matchAll(/\//gu);
    return ends.map(({ index }) => file.slice(FIRST, index)).toArray();
  });
  const paths = new Set(Iterator.concat(files, folders));
  const spellings = Map.groupBy(paths, (file) => file.toLowerCase()).values();
  const equal = spellings.filter(({ length }) => length > ONE_SPELLING).toArray();
  const unclear = files.filter((file) => {
    const name = path.posix.basename(file);
    const isMisspelled = PACKAGE_FILES.has(name.toLowerCase()) && !PACKAGE_FILES.has(name);
    return isMisspelled || !PORTABLE_PATH.test(file);
  });
  return [unclear, ...equal].flat();
};

/**
 * Lists what Git tracks.
 * @param {string} root - The checkout.
 * @returns {Promise<Record<string, string>>} The mode of each file, keyed by its path.
 * @throws {Error} When Git fails, or a path is ambiguous.
 */
const listModes = async (root) => {
  const { errors, output, status } = await runCapturedBytes("git", LIST_FILES, { directory: root });
  if (status !== SUCCESS) {
    throw new Error(`Git does not list the files: ${errors}`);
  }
  const records = decode(output).split("\0").filter(Boolean);
  const files = records.map((record) => {
    const { file = "", mode = "" } = RECORD.exec(record)?.groups ?? {};
    return /** @type {const} */ ([file, mode]);
  });
  const ambiguous = findAmbiguousPaths(files.map(([file]) => file));
  if (ambiguous.length > EMPTY_LENGTH) {
    const reason = "Another computer can take these paths for others";
    throw new Error(`${reason}: ${ambiguous.join(", ")}`);
  }
  return Object.fromEntries(files);
};

/**
 * Finds the lock files of a checkout.
 * @param {string} root - The checkout.
 * @returns {Promise<Checkout>} The lock files, and the way to read them.
 * @throws {Error} When there is none, or Git does not list the files.
 */
const openCheckout = async (root) => {
  const modes = await listModes(root);
  const lockFiles = Object.keys(modes).filter((file) =>
    LOCK_FILES.includes(path.posix.basename(file)),
  );
  if (lockFiles.length === EMPTY_LENGTH) {
    throw new Error("Git tracks no lock file.");
  }
  const regular = new Set(
    Object.entries(modes)
      .filter(([, mode]) => REGULAR_FILE.test(mode))
      .map(([file]) => path.join(root, file)),
  );
  return {
    lockFiles,
    readJson: async (file) => {
      if (!regular.has(file)) {
        throw new Error(
          `Git has no file ${path.relative(root, file)}, or a symbolic link stands in its path. Another computer can find something else there.`,
        );
      }
      return /** @type {unknown} */ (JSON.parse(await readFile(file, "utf8")));
    },
  };
};

export { openCheckout };
