// The registry of the tests of scripts/audit.mjs, which knows one vulnerability, and the checkouts they check.
import { SUCCESS, VULNERABLE_PACKAGE } from "#scripts/settings.mjs";
import { mkdir, writeFile } from "node:fs/promises";
import assert from "node:assert/strict";
import path from "node:path";
import { runCaptured } from "#scripts/child-process.mjs";
import { startServer } from "./fake-server.mjs";
import { withDirectory } from "./setup-fakes.mjs";

/**
 * A running registry: its address, the names of the packages it was asked about, and how it ends.
 * @typedef {{ readonly address: string, readonly asked: readonly string[], readonly [Symbol.dispose]: () => void }} Registry
 */

const OK = 200;
const BROKEN = 500;
const QUESTION = "POST /-/npm/v1/security/advisories/bulk";
const VULNERABLE = "vulnerable-package";
const VERSION = "1.0.0";
// The folder of our second package.
const MEMBER = "member";
const REPAIRED = "1.0.1";
const TITLE = "Runs any command";
const ADVISORY = "https://github.com/advisories/GHSA-0000-0000-0000";
const LOCKFILE_VERSION = 3;
// The form of a lock file calls a development tool so.
const DEVELOPMENT = "dev";
// The registry calls the published files of a package so.
const PUBLISHED = "dist";
// The registry of npm answers with an error for every other name and version.
const PLAIN_NAME = /^(?:@[\w.-]+\/)?\w[\w.-]*$/u;
const PLAIN_VERSION = /^\d+\.\d+\.\d+(?:-[\w.-]+)?$/u;
const UNKNOWN = 404;
const LATEST = "latest";
const ONE_VERSION = 1;

/**
 * An advisory about every version before REPAIRED.
 * @param {string} severity - Its severity.
 * @returns {object} The advisory as the registry sends it.
 */
const advisoryOf = (severity) => {
  const range = `<${REPAIRED}`;
  return {
    cvss: { score: 0 },
    cwe: [],
    id: 1,
    severity,
    title: TITLE,
    url: ADVISORY,
    vulnerable_versions: range,
  };
};

/**
 * The address of a package in the registry of npm.
 * @param {string} name - The name of the package.
 * @param {string} version - Its version.
 * @returns {string} The address.
 */
const addressOf = (name, version) =>
  `https://registry.npmjs.org/${name}/-/${path.posix.basename(name)}-${version}.tgz`;

/**
 * The digest of the archive of a package.
 * @param {string} name - The name of the package.
 * @param {string} version - Its version.
 * @returns {string} The digest.
 */
const digestOf = (name, version) => {
  const bytes = new TextEncoder();
  return `sha512-${bytes.encode(`${name} ${version}`).toBase64()}`;
};

// The packages that bring others with them, and how the registry says so.
const CONTAINERS = {
  "all-dependencies": { bundleDependencies: true },
  "own-lock-file": { _hasShrinkwrap: true },
  "with-bundle": { bundleDependencies: [VULNERABLE] },
  "with-other-spelling": { bundledDependencies: [VULNERABLE] },
};

/**
 * What the registry answers to the question about one version of a package. It spells the name in small letters.
 * @param {string} asked - The name of the package.
 * @param {string} askedVersion - The version, or the tag LATEST.
 * @returns {import("./fake-server.mjs").Answer} The answer.
 */
const manifestOf = (asked, askedVersion) => {
  const version = askedVersion === LATEST ? REPAIRED : askedVersion;
  const name = asked.toLowerCase();
  if (!PLAIN_NAME.test(name) || !PLAIN_VERSION.test(version)) {
    return { body: {}, status: UNKNOWN };
  }
  const containers = new Map(Object.entries(CONTAINERS));
  const archive = { integrity: digestOf(name, version), tarball: addressOf(name, version) };
  const published = { [PUBLISHED]: archive, name, version };
  return { body: { ...published, ...containers.get(name) }, status: OK };
};

/**
 * What the registry answers to the question about all versions of a package.
 * @param {string} name - The name of the package.
 * @returns {import("./fake-server.mjs").Answer} The answer.
 */
const packageOf = (name) => {
  const versions = Object.fromEntries(
    [VERSION, REPAIRED, VULNERABLE_PACKAGE.version].map((version) => {
      const manifest = { name, version };
      return [version, manifest];
    }),
  );
  return { body: { "dist-tags": { [LATEST]: REPAIRED }, name, versions }, status: OK };
};

/**
 * Starts a registry that knows a vulnerability of the package VULNERABLE, and the one of the package that it is asked about each time.
 * @param {string} severity - Its severity.
 * @param {import("./fake-server.mjs").Answer} [failure] - What it answers instead to the question about vulnerabilities.
 * @returns {Promise<Registry>} The registry.
 */
const startRegistry = async (severity, failure) => {
  /**
   * The names of the packages.
   * @type {string[]}
   */
  const asked = [];
  const { address, close } = await startServer((call, body) => {
    if (call === QUESTION) {
      const names = Object.keys(/** @type {Record<string, unknown>} */ (JSON.parse(body)));
      asked.push(...names);
      const known = {
        [VULNERABLE]: [advisoryOf(severity)],
        [VULNERABLE_PACKAGE.name]: [advisoryOf("critical")],
      };
      return failure ?? { body: known, status: OK };
    }
    const [name = "", ...versionParts] = call.replace("GET /", "").split("/");
    if (versionParts.length === ONE_VERSION) {
      return manifestOf(decodeURIComponent(name), decodeURIComponent(versionParts.join("")));
    }
    return packageOf(decodeURIComponent(name));
  });
  return { [Symbol.dispose]: close, address: `${address}/`, asked };
};

/**
 * The lock file of a project with a workspace and one development tool.
 * @param {string} tool - The name of the tool.
 * @param {Readonly<Record<string, unknown>>} [changes] - The fields of its entry that differ from what npm writes.
 * @param {Readonly<Record<string, unknown>>} [others] - Further entries.
 * @returns {string} The text.
 */
const lockFileWith = (tool, changes, others) => {
  const packages = {
    "": { devDependencies: { [tool]: VERSION }, name: "project", workspaces: [MEMBER] },
    [MEMBER]: { version: VERSION },
    [`node_modules/${MEMBER}`]: { link: true, resolved: MEMBER },
    [`node_modules/${tool}`]: {
      [DEVELOPMENT]: true,
      integrity: digestOf(tool, VERSION),
      resolved: addressOf(tool, VERSION),
      version: VERSION,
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
 * Runs an action in a checkout with the given files, which Git tracks. The folder of each file and its folder MEMBER also get a package.json, when they have none.
 * @param {Readonly<Record<string, string>>} files - The text of each file, keyed by its path.
 * @param {(root: string) => Promise<void>} action - The action.
 * @returns {Promise<void>} When the checkout is deleted.
 */
const withCheckout = async (files, action) => {
  await withDirectory(async (root) => {
    await Promise.all(
      Object.entries(files).map(async ([file, text]) => {
        await mkdir(path.dirname(path.join(root, file)), { recursive: true });
        await writeFile(path.join(root, file), text);
        const projects = ["", MEMBER].map((folder) =>
          path.join(path.dirname(file), folder, "package.json"),
        );
        await mkdir(path.join(root, path.dirname(file), MEMBER), { recursive: true });
        await Promise.all(
          projects.map(async (project) => {
            await writeFile(path.join(root, project), files[project] ?? "{}");
          }),
        );
      }),
    );
    const { output, status } = await runCaptured(
      "sh",
      ["-c", "git init --quiet && git add --all"],
      {
        directory: root,
      },
    );
    assert.equal(status, SUCCESS, output);
    await action(root);
  });
};

export {
  ADVISORY,
  BROKEN,
  CONTAINERS,
  LATEST,
  MEMBER,
  OK,
  REPAIRED,
  TITLE,
  VERSION,
  VULNERABLE,
  addressOf,
  advisoryOf,
  digestOf,
  lockFileWith,
  startRegistry,
  withCheckout,
};
