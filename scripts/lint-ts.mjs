// Runs the pinned Oxlint over every JavaScript and TypeScript file of the repository, type-aware. .oxlintrc.json is its only configuration: one in a folder could weaken the rules there. The examples are linted with their own dependencies, so an example without those of its lock file is installed first.
import { EMPTY_LENGTH, EXAMPLES_PATH, OXLINT_PATH, REPOSITORY_ROOT, SUCCESS } from "./settings.mjs";
import { readFile, readdir } from "node:fs/promises";
import { areInstalled } from "./current-packages.mjs";
import path from "node:path";
import { runInherited } from "./child-process.mjs";

/**
 * The directories of every example that need an npm install, as their example.json lists them.
 * @returns {Promise<string[]>} The directories.
 */
const exampleInstallDirectories = async () => {
  const entries = await readdir(EXAMPLES_PATH, { withFileTypes: true });
  const lists = await Promise.all(
    entries
      .filter((entry) => entry.isDirectory())
      .map(async (entry) => {
        const directory = path.join(EXAMPLES_PATH, entry.name);
        const description = /** @type {{ install: string[] }} */ (
          JSON.parse(await readFile(path.join(directory, "example.json"), "utf8"))
        );
        return description.install.map((subdirectory) => path.join(directory, subdirectory));
      }),
  );
  return lists.flat();
};

/**
 * Installs the dependencies of every example directory that has none or others than its lock file states, one directory after the other.
 * @param {readonly string[]} directories - The directories.
 * @returns {Promise<number>} The exit status of the first failed install, or 0.
 */
const installMissing = async (directories) => {
  if (directories.length === EMPTY_LENGTH) {
    return SUCCESS;
  }
  const [directory, ...rest] = directories;
  if (!(await areInstalled(directory))) {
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
    ? await runInherited(OXLINT_PATH, ["--disable-nested-config"], { directory: REPOSITORY_ROOT })
    : installStatus;
