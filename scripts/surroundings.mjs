// Finds what a traced task read outside of what a commit can have: files in the repository that Git ignores, and files in the folders above it, where many programs look for settings. The stored result of such a task would stand for computers without these files. The user's own settings need no search, because a task has a home folder of the repository (TASK_ENVIRONMENT in settings.mjs).
import { REPOSITORY_ROOT } from "./settings.mjs";
import path from "node:path";
import { stat } from "node:fs/promises";

/**
 * Whether a path is that of a file, not of a folder, and still there.
 * @param {string} location - The path.
 * @returns {Promise<boolean>} True when it is.
 */
const isFile = async (location) => {
  try {
    const found = await stat(location);
    return found.isFile();
  } catch {
    return false;
  }
};

/**
 * The folders above a folder. The root of the file system is left out: the system has files there.
 * @param {string} folder - The absolute path of the folder.
 * @returns {string[]} Their absolute paths.
 */
const foldersAbove = (folder) => {
  const above = path.dirname(folder);
  return above === path.dirname(above) ? [] : [above, ...foldersAbove(above)];
};

/**
 * The files that a task read and no commit can have.
 * @param {ReadonlySet<string>} found - The absolute paths that it opened or asked for.
 * @param {(file: string) => boolean} isKnown - Whether a path from the root of the repository is one of its files, or one that programs of the repository make.
 * @returns {Promise<string[]>} Their paths from the root of the repository.
 */
const foreignFiles = async (found, isKnown) => {
  const above = foldersAbove(REPOSITORY_ROOT);
  const possible = [...found].filter((location) => {
    const file = path.relative(REPOSITORY_ROOT, location);
    if (!file.startsWith("..")) {
      return !isKnown(file);
    }
    return above.some((folder) => {
      const packages = path.join(folder, "node_modules", path.sep);
      return path.dirname(location) === folder || location.startsWith(packages);
    });
  });
  const files = await Promise.all(
    possible.map(async (location) => ((await isFile(location)) ? [location] : [])),
  );
  return files.flat().map((location) => path.relative(REPOSITORY_ROOT, location));
};

export { foreignFiles };
