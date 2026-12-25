// The checkouts of the tests of scripts/audit.mjs: a project with its lock file.
import { LOCK_FILES, SUCCESS } from "#scripts/settings.mjs";
import { NOT_CHECKED, audit } from "#scripts/audit.mjs";
import { VERSION, addressOf, digestOf, startRegistry } from "./audit-registry.mjs";
import { mkdir, writeFile } from "node:fs/promises";
import assert from "node:assert/strict";
import path from "node:path";
import { runCaptured } from "#scripts/child-process.mjs";
import { withDirectory } from "./setup-fakes.mjs";

/**
 * An entry of a lock file, as far as a test changes it.
 * @typedef {Readonly<Record<string, unknown>> & { readonly link?: boolean, readonly name?: string, readonly resolved?: string, readonly version?: string }} Entry
 */

/**
 * A lock file, as far as it is read here.
 * @typedef {{ readonly packages?: Readonly<Record<string, unknown>> }} Project
 */

const [LOCK_FILE] = LOCK_FILES;
// How a lock file of a test begins.
const WRITTEN = `{"`;
// The folder of our second package.
const MEMBER = "member";
const LOCKFILE_VERSION = 3;
// The registry answers as it does without a failure.
const { MISSING } = /** @type {Readonly<Record<string, undefined>>} */ ({});
// The form of a lock file calls a development tool so.
const DEVELOPMENT = "dev";
// The folder of a package that the project asks for itself.
const DIRECT_ENTRY = /^node_modules\/(?:@[^/]+\/)?[^/]+$/u;

/**
 * What npm writes into a lock file for a package of the registry.
 * @param {string} name - The name of the package.
 * @returns {Entry} The entry.
 */
const entryOf = (name) => {
  const [integrity, resolved] = [digestOf(name, VERSION), addressOf(name, VERSION)];
  return { integrity, resolved, version: VERSION };
};

/**
 * What a project asks for, so that npm installs exactly the given entries of its lock file.
 * @param {Readonly<Record<string, Entry>>} entries - The entries.
 * @returns {Readonly<Record<string, string>>} The dependencies.
 */
const dependenciesOn = (entries) => {
  const direct = Object.entries(entries).filter(([location]) => DIRECT_ENTRY.test(location));
  const dependencies = direct.map(([location, entry]) => {
    const folder = location.replace("node_modules/", "");
    const { link = false, name = folder, resolved = "", version = VERSION } = entry;
    const source = name === folder ? version : `npm:${name}@${version}`;
    return /** @type {const} */ ([folder, link ? `file:${resolved}` : source]);
  });
  return Object.fromEntries(dependencies);
};

/**
 * The lock file of a project with a workspace and one development tool.
 * @param {string} tool - The name of the tool.
 * @param {Entry} [changes] - The fields of its entry that differ from what npm writes.
 * @param {Readonly<Record<string, Entry>>} [others] - Further entries.
 * @returns {string} The text.
 */
const lockFileWith = (tool, changes, others) => {
  const packages = {
    "": {
      dependencies: dependenciesOn(others ?? {}),
      devDependencies: dependenciesOn({ [`node_modules/${tool}`]: changes ?? {} }),
      name: "project",
      workspaces: [MEMBER],
    },
    [MEMBER]: { version: VERSION },
    [`node_modules/${MEMBER}`]: { link: true, resolved: MEMBER },
    [`node_modules/${tool}`]: {
      [DEVELOPMENT]: true,
      ...entryOf(tool),
      ...changes,
    },
    ...others,
  };
  return JSON.stringify({
    lockfileVersion: LOCKFILE_VERSION,
    name: "project",
    packages,
    requires: true,
  });
};

/**
 * The files of the projects whose lock files are given: the package.json that each lock file describes, and the one of its folder MEMBER.
 * @param {Readonly<Record<string, string>>} files - The text of each file, keyed by its path.
 * @returns {Readonly<Record<string, string>>} The text of each package.json.
 */
const projectsOf = (files) => {
  const named = Object.entries(files).filter(([file]) => LOCK_FILES.includes(path.basename(file)));
  /**
   * The text of each package.json.
   * @type {Record<string, string>}
   */
  const projects = {};
  for (const [file, text] of named) {
    const folder = path.dirname(file);
    // A test can give a text that is no lock file.
    const { packages } = text.startsWith(WRITTEN) ? /** @type {Project} */ (JSON.parse(text)) : {};
    projects[path.join(folder, "package.json")] = JSON.stringify(packages?.[""] ?? {});
    projects[path.join(folder, MEMBER, "package.json")] = "{}";
  }
  return projects;
};

/**
 * Runs an action in a checkout with the given files, which Git tracks, and with each package.json that the lock files among them need.
 * @param {Readonly<Record<string, string>>} files - The text of each file, keyed by its path.
 * @param {(root: string) => Promise<void>} action - The action.
 * @returns {Promise<void>} When the checkout is deleted.
 */
const withCheckout = async (files, action) => {
  await withDirectory(async (root) => {
    await Promise.all(
      Object.entries({ ...projectsOf(files), ...files }).map(async ([file, text]) => {
        await mkdir(path.dirname(path.join(root, file)), { recursive: true });
        await writeFile(path.join(root, file), text);
      }),
    );
    const script = "git init --quiet && git add --all";
    const { output, status } = await runCaptured("sh", ["-c", script], { directory: root });
    assert.equal(status, SUCCESS, output);
    await action(root);
  });
};

/**
 * Lets the registry state what the entries of a lock file state.
 * @param {string} text - The lock file.
 * @returns {Readonly<Record<string, object>>} What it says, by the name and the version of the package.
 */
const publishedIn = (text) => {
  const { packages = {} } = /** @type {Project} */ (JSON.parse(text));
  const known = Object.entries(packages).map(([location, entry]) => {
    const {
      name = location.replace(/^.*node_modules\//u, ""),
      version,
      ...fields
    } = /** @type {Entry} */ (entry);
    return /** @type {const} */ ([`${name}@${version}`, fields]);
  });
  return Object.fromEntries(known);
};

/**
 * Checks a project against the fake registry.
 * @param {Readonly<Record<string, string>>} files - The files that differ from the lock file with the package tool.
 * @param {(root: string) => Promise<void>} [prepare] - What happens to the checkout before.
 * @returns {Promise<{ readonly report: string, readonly status: number }>} The result.
 */
const checkProject = async (files, prepare) => {
  const text = files[LOCK_FILE] ?? lockFileWith("tool");
  using registry = await startRegistry("high", MISSING, publishedIn(text));
  const results = { report: "", status: NOT_CHECKED };
  await withCheckout({ [LOCK_FILE]: text, ...files }, async (root) => {
    await prepare?.(root);
    const { lines, status } = await audit(root, registry.address);
    Object.assign(results, { report: lines.join("\n"), status });
  });
  return results;
};

export { MEMBER, checkProject, entryOf, lockFileWith, publishedIn, withCheckout };
