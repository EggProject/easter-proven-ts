// The registry of the tests of scripts/audit.mjs, which knows one vulnerability.
import { VULNERABLE_PACKAGE } from "#scripts/settings.mjs";
import path from "node:path";
import { startServer } from "./fake-server.mjs";

/**
 * A running registry: its address, the names of the packages whose vulnerabilities it was asked about, the other questions, and how it ends.
 * @typedef {{ readonly address: string, readonly asked: readonly string[], readonly calls: readonly string[], readonly [Symbol.dispose]: () => void }} Registry
 */

const OK = 200;
const BROKEN = 500;
const QUESTION = "POST /-/npm/v1/security/advisories/bulk";
const VULNERABLE = "vulnerable-package";
const VERSION = "1.0.0";
const REPAIRED = "1.0.1";
// The version for the packages that ask for an older TypeScript than this repository has.
const NEWER = "5.0.0";
const TITLE = "Runs any command";
const ADVISORY = "https://github.com/advisories/GHSA-0000-0000-0000";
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

// A package of which the registry has no other version than VERSION.
const WITH_ONE_VERSION = "with-one-version";
// A package with an optional peer dependency, and how the registry says so.
const WITH_OPTIONAL_PEER = "with-optional-peer";
const OPTIONAL_PEER = {
  peerDependencies: { tool: REPAIRED },
  peerDependenciesMeta: { tool: { optional: true } },
};

/**
 * What the registry says about packages besides the version and the archive, by the name and the version, such as tool@1.0.0.
 * @typedef {Readonly<Record<string, object>>} Published
 */

/**
 * What the registry answers to the question about one version of a package. It spells the name in small letters.
 * @param {string} asked - The name of the package.
 * @param {string} askedVersion - The version, or the tag LATEST.
 * @param {Published} others - What it says about other packages than those of this file.
 * @returns {import("./fake-server.mjs").Answer} The answer.
 */
const manifestOf = (asked, askedVersion, others) => {
  const version = askedVersion === LATEST ? REPAIRED : askedVersion;
  const name = asked.toLowerCase();
  if (!PLAIN_NAME.test(name) || !PLAIN_VERSION.test(version)) {
    return { body: {}, status: UNKNOWN };
  }
  const containers = new Map(
    Object.entries({ ...CONTAINERS, [WITH_OPTIONAL_PEER]: OPTIONAL_PEER }),
  );
  const archive = { integrity: digestOf(name, version), tarball: addressOf(name, version) };
  const published = { [PUBLISHED]: archive, name, version };
  return {
    body: { ...others[`${name}@${version}`], ...published, ...containers.get(name) },
    status: OK,
  };
};

// The registry knows each version of this package, and does not answer the question about all of them.
const WITHOUT_LIST = "without-list";

/**
 * The versions of a package that the registry has.
 * @param {string} name - The name of the package.
 * @returns {readonly string[]} The versions.
 */
const versionsOf = (name) =>
  name === WITH_ONE_VERSION ? [VERSION] : [VERSION, REPAIRED, NEWER, VULNERABLE_PACKAGE.version];

/**
 * What the registry answers to the question about all versions of a package.
 * @param {string} name - The name of the package.
 * @param {Published} others - What it says about other packages than those of this file.
 * @returns {import("./fake-server.mjs").Answer} The answer.
 */
const packageOf = (name, others) => {
  if (name === WITHOUT_LIST) {
    return { body: {}, status: BROKEN };
  }
  const versions = Object.fromEntries(
    versionsOf(name).map((version) => {
      const { body } = manifestOf(name, version, others);
      return [version, body];
    }),
  );
  return { body: { "dist-tags": { [LATEST]: REPAIRED }, name, versions }, status: OK };
};

/**
 * What the registry answers to a question about a package: one version, or all of them.
 * @param {string} call - The question.
 * @param {Published} others - What it says about other packages than those of this file.
 * @returns {import("./fake-server.mjs").Answer} The answer.
 */
const packageAt = (call, others) => {
  const [name = "", ...versionParts] = call.replace("GET /", "").split("/");
  if (versionParts.length === ONE_VERSION) {
    return manifestOf(decodeURIComponent(name), decodeURIComponent(versionParts.join("")), others);
  }
  return packageOf(decodeURIComponent(name), others);
};

/**
 * Starts a registry that knows a vulnerability of the package VULNERABLE, and the one of the package that it is asked about each time.
 * @param {string} severity - Its severity.
 * @param {import("./fake-server.mjs").Answer} [failure] - What it answers instead to the question about vulnerabilities.
 * @param {Published} [others] - What it says about other packages than those of this file.
 * @returns {Promise<Registry>} The registry.
 */
const startRegistry = async (severity, failure, others = {}) => {
  /**
   * The names of the packages.
   * @type {string[]}
   */
  const asked = [];
  /**
   * The other questions.
   * @type {string[]}
   */
  const calls = [];
  const { address, close } = await startServer((call, body) => {
    if (call !== QUESTION) {
      calls.push(call);
      return packageAt(call, others);
    }
    const names = Object.keys(/** @type {Record<string, unknown>} */ (JSON.parse(body)));
    asked.push(...names);
    const known = {
      [VULNERABLE]: [advisoryOf(severity)],
      [VULNERABLE_PACKAGE.name]: [advisoryOf("critical")],
    };
    return failure ?? { body: known, status: OK };
  });
  return { [Symbol.dispose]: close, address: `${address}/`, asked, calls };
};

export {
  ADVISORY,
  BROKEN,
  CONTAINERS,
  LATEST,
  OK,
  REPAIRED,
  TITLE,
  VERSION,
  VULNERABLE,
  OPTIONAL_PEER,
  WITHOUT_LIST,
  WITH_ONE_VERSION,
  WITH_OPTIONAL_PEER,
  addressOf,
  advisoryOf,
  digestOf,
  startRegistry,
};
