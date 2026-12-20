// Runs the pinned Oxlint (configuration: .oxlintrc.json) over every JavaScript and TypeScript file of the repository, type-aware. The examples are linted with their own dependencies, so an example without node_modules is installed first.
import { access, readFile, readdir } from "node:fs/promises";
import path from "node:path";
import { root } from "./go-environment.mjs";
import { runInherited } from "./child-process.mjs";

const examplesDirectory = path.join(root, "examples");
const SUCCESS = 0;
const EMPTY_LENGTH = 0;

/**
 * Whether a path exists.
 * @param {string} location - The path.
 * @returns {Promise<boolean>} True when it exists.
 */
const exists = async (location) => {
  try {
    await access(location);
    return true;
  } catch {
    return false;
  }
};

/**
 * The directories of every example that need an npm install, as their example.json lists them.
 * @returns {Promise<string[]>} The directories.
 */
const exampleInstallDirectories = async () => {
  const entries = await readdir(examplesDirectory, { withFileTypes: true });
  const lists = await Promise.all(
    entries
      .filter((entry) => entry.isDirectory())
      .map(async (entry) => {
        const directory = path.join(examplesDirectory, entry.name);
        const description = /** @type {{ install: string[] }} */ (
          JSON.parse(await readFile(path.join(directory, "example.json"), "utf8"))
        );
        return description.install.map((subdirectory) => path.join(directory, subdirectory));
      }),
  );
  return lists.flat();
};

/**
 * Installs the dependencies of every example directory that has none, one directory after the other.
 * @param {readonly string[]} directories - The directories.
 * @returns {Promise<number>} The exit status of the first failed install, or 0.
 */
const installMissing = async (directories) => {
  if (directories.length === EMPTY_LENGTH) {
    return SUCCESS;
  }
  const [directory, ...rest] = directories;
  if (!(await exists(path.join(directory, "node_modules")))) {
    const status = await runInherited("npm", ["ci", "--no-audit", "--no-fund"], { directory });
    if (status !== SUCCESS) {
      return status;
    }
  }
  return installMissing(rest);
};

const installStatus = await installMissing(await exampleInstallDirectories());
process.exitCode =
  installStatus === SUCCESS
    ? await runInherited(path.join(root, "node_modules", ".bin", "oxlint"), [], { directory: root })
    : installStatus;
