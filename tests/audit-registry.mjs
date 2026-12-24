// The registry of the tests of scripts/audit.mjs, which knows one vulnerability, and the checkouts they check.
import { mkdir, writeFile } from "node:fs/promises";
import { SUCCESS } from "#scripts/settings.mjs";
import assert from "node:assert/strict";
import path from "node:path";
import { runCaptured } from "#scripts/child-process.mjs";
import { startServer } from "./fake-github.mjs";
import { withDirectory } from "./setup-fakes.mjs";

/**
 * A running registry: its address, the names of the packages it was asked about, and how it ends.
 * @typedef {{ readonly address: string, readonly asked: readonly string[], readonly [Symbol.dispose]: () => void }} Registry
 */

const OK = 200;
const UNKNOWN_ADDRESS = 404;
const BROKEN = 500;
const QUESTION = "POST /-/npm/v1/security/advisories/bulk";
const VULNERABLE = "vulnerable-package";
const VERSION = "1.0.0";
const REPAIRED = "1.0.1";
const TITLE = "Runs any command";
const ADVISORY = "https://github.com/advisories/GHSA-0000-0000-0000";
const LOCKFILE_VERSION = 3;
// The form of a lock file calls a development tool so.
const DEVELOPMENT = "dev";

/**
 * Starts a registry that knows one vulnerability.
 * @param {string} severity - Its severity.
 * @param {import("./fake-github.mjs").Answer} [failure] - What it answers instead to the question about vulnerabilities.
 * @returns {Promise<Registry>} The registry.
 */
const startRegistry = async (severity, failure) => {
  /**
   * The names of the packages.
   * @type {string[]}
   */
  const asked = [];
  const advisory = {
    cvss: { score: 0 },
    cwe: [],
    id: 1,
    severity,
    title: TITLE,
    url: ADVISORY,
    vulnerable_versions: `<${REPAIRED}`,
  };
  const { address, close } = await startServer((call, body) => {
    if (call === QUESTION) {
      const names = Object.keys(/** @type {Record<string, unknown>} */ (JSON.parse(body)));
      asked.push(...names);
      const known = names.includes(VULNERABLE) ? { [VULNERABLE]: [advisory] } : {};
      return failure ?? { body: known, status: OK };
    }
    if (call === `GET /${VULNERABLE}`) {
      const versions = Object.fromEntries(
        [VERSION, REPAIRED].map((version) => [version, { name: VULNERABLE, version }]),
      );
      const document = { "dist-tags": { latest: REPAIRED }, name: VULNERABLE, versions };
      return { body: document, status: OK };
    }
    return { body: {}, status: UNKNOWN_ADDRESS };
  });
  return { [Symbol.dispose]: close, address, asked };
};

/**
 * The lock file of a project with a workspace and one development tool.
 * @param {string} tool - The name of the tool.
 * @returns {string} The text.
 */
const lockFileWith = (tool) => {
  const packages = {
    "": { devDependencies: { [tool]: VERSION }, name: "project", workspaces: ["member"] },
    member: { version: VERSION },
    "node_modules/member": { link: true, resolved: "member" },
    [`node_modules/${tool}`]: { [DEVELOPMENT]: true, version: VERSION },
  };
  return JSON.stringify({
    lockfileVersion: LOCKFILE_VERSION,
    name: "project",
    packages,
    requires: true,
  });
};

/**
 * Runs an action in a checkout with the given files, which Git tracks.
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
  OK,
  REPAIRED,
  TITLE,
  VERSION,
  VULNERABLE,
  lockFileWith,
  startRegistry,
  withCheckout,
};
