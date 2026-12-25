// A fake npm for tests/audit-program.test.mjs: the program, and the files that scripts/npm-parts.mjs loads from it.
import { OLDEST_NPM } from "#scripts/settings.mjs";
import { OWN_FIELDS } from "./audit-checkout.mjs";

const UNCHANGED = "module.exports = (value) => value;";

// Keeps its arguments, one per line, and says where its files are.
const SILENT_NPM = `#!/bin/sh
printf '%s\\n' "$@" >"$(dirname "$0")/$$.arguments"
[ "$1" = root ] && echo "$(dirname "$0")/global" && exit
`;

// The files of the fake npm. It installs what the lock file states, and keeps the options that it gets.
const NPM_FILES = {
  "global/npm/node_modules/@npmcli/arborist/index.js": `
  const { readFileSync, writeFileSync } = require("node:fs");
  module.exports = class {
    constructor(options) {
      const programs = __dirname.replace(/global.npm.*$/u, "");
      writeFileSync(programs + crypto.randomUUID() + ".options", JSON.stringify(options));
      this.data = JSON.parse(readFileSync(options.path + "/package-lock.json", "utf8"));
    }
    async buildIdealTree() {
      return { inventory: new Map(), meta: { commit: () => {}, data: this.data }, package: {} };
    }
  };
  module.exports.Node = class {
    constructor({ name: folder, pkg: { entry, name } }) {
      this.entry = folder === name ? entry : { ...entry, name };
    }
  };
  module.exports.Shrinkwrap = { metaFromNode: ({ entry }) => entry };`,
  "global/npm/node_modules/@npmcli/package-json/index.js": `
  const fields = ${JSON.stringify(OWN_FIELDS)};
  exports.normalize = async (folder) => {
    const text = require("node:fs").readFileSync(folder + "/package.json", "utf8");
    const { name, ...project } = JSON.parse(text);
    const stated = fields.filter((field) => project[field]);
    const entry = Object.fromEntries(stated.map((field) => [field, project[field]]));
    return { content: { entry, name } };
  };`,
  "global/npm/node_modules/npm-normalize-package-bin/index.js": UNCHANGED,
  "global/npm/node_modules/npm-package-arg/index.js": "",
  "global/npm/node_modules/npm-pick-manifest/index.js": "",
  "global/npm/package.json": JSON.stringify({ version: OLDEST_NPM }),
};

/**
 * A fake npm that reports two packages: the one that is asked about each time, found by its version, and another one, whose range shows the key of the first one in the lock file.
 * @param {object} fields - The fields of the other one that matter to the test.
 * @returns {string} The text of the program.
 */
const fakeNpm = (fields) => {
  const other = { fixAvailable: true, name: "other", nodes: ["other"], via: [] };
  const program = `
  const { packages } = JSON.parse(require("node:fs").readFileSync("package-lock.json", "utf8"));
  const control = Object.keys(packages).filter((key) => packages[key].version === "0.1.1");
  const other = { ...${JSON.stringify({ ...other, severity: "low", ...fields })}, range: control.join() };
  console.log(JSON.stringify({ vulnerabilities: { control: { nodes: control }, other } }));`;
  return `${SILENT_NPM}exec "${process.execPath}" --eval '${program}'\n`;
};

export { NPM_FILES, SILENT_NPM, fakeNpm };
