// The files of the working tree, as Git lists them.
import { REPOSITORY_ROOT, SUCCESS } from "./settings.mjs";
import { runCapturedBytes } from "./child-process.mjs";

/**
 * Lists files with Git.
 * @param {readonly string[]} options - Which files.
 * @returns {Promise<string[]>} Their paths from the root of the repository.
 * @throws {Error} When Git fails.
 */
const listFiles = async (options) => {
  // Each path ends with a null character, which no path contains.
  const { errors, output, status } = await runCapturedBytes("git", ["ls-files", "-z", ...options], {
    directory: REPOSITORY_ROOT,
  });
  if (status !== SUCCESS) {
    throw new Error(`git ls-files ${options.join(" ")}: ${errors.trim()}`);
  }
  const text = Buffer.from(output, "latin1").toString("utf8");
  return text.split("\0").filter((file) => file !== "");
};

/**
 * The files of the working tree: the tracked ones and the new ones that Git does not ignore, without those that are deleted.
 * @returns {Promise<string[]>} Their paths from the root of the repository.
 */
const repositoryFiles = async () => {
  const [listed, deleted] = await Promise.all([
    listFiles(["--cached", "--others", "--exclude-standard"]),
    listFiles(["--deleted"]),
  ]);
  const files = new Set(listed);
  return [...files.difference(new Set(deleted))];
};

export { repositoryFiles };
