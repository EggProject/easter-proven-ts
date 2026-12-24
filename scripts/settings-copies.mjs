// The checks of the files that have to repeat a setting because they cannot read the central file, such as a package.json, a workflow or a document: each states the central value. Each check is a function of the texts of the files that returns its findings, so that tests/settings.test.mjs can put a fault in and expect the finding.

/**
 * @typedef {import("./settings-checks.mjs").Files} Files
 * @typedef {import("./settings-checks.mjs").Copy} Copy
 */

// The line that takes an action is not compared: the comment after the digest names the version of the action, which stands in no central file.
const ACTION = /^\s*(?:- )?uses: .*$/gmu;
// A version is not the one the repository uses when one of these words stands before it.
const FULL_VERSION =
  /(?<!\b(?:before|below|since|until|deprecated in) )(?<![\w.])v?(?<version>\d+\.\d+\.\d+(?:\.\d+|-development)?)(?!\.?\w)/giu;
// Only a name with a scope is searched: one without a scope looks like an ordinary word.
const PACKAGE_NAME = /(?<![\w.])@[a-z][\w-]*\/[\w-]+/gu;

/**
 * The copies that a file does not state as the central file does. One place with the text is enough: a second one with another value is not found.
 * @param {Files} files - The files.
 * @param {readonly Copy[]} copies - What the files have to state.
 * @returns {string[]} One finding per missing copy.
 */
const missingCopies = (files, copies) => {
  const missing = copies.filter(({ file, text }) => !files[file].includes(text));
  return missing.map(({ file, text }) => `${file}: does not state ${JSON.stringify(text)}`);
};

/**
 * The versions a text gives a tool.
 * @param {string} prose - The text.
 * @param {string} name - The name of the tool.
 * @returns {string[]} The versions.
 */
const versionsOf = (prose, name) => {
  const pattern = new RegExp(
    String.raw`(?<![\w/@-])${RegExp.escape(name)}(?:["']?: ["']?[<=>^~]*|\x60? \(?)v?(?<version>\d+(?:\.\d+)*)`,
    "giu",
  );
  return Array.from(prose.matchAll(pattern), ({ groups }) => groups?.version ?? "");
};

/**
 * The versions after the name of a tool that are not the central one or its beginning, as TypeScript 7 is of 7.1.2.
 * @param {string} prose - The text.
 * @param {readonly (readonly [string, string])[]} versions - The central version of each tool, by its name.
 * @returns {string[]} One finding per version.
 */
const differingTools = (prose, versions) => {
  return versions.flatMap(([name, central]) => {
    const differing = versionsOf(prose, name).filter(
      (version) => !`${central}.`.startsWith(`${version}.`),
    );
    return differing.map((version) => `${name} ${version} is not ${central}`);
  });
};

/**
 * The full versions in a text that no setting has.
 * @param {string} prose - The text.
 * @param {readonly string[]} known - The central versions.
 * @returns {string[]} One finding per version.
 */
const unknownVersions = (prose, known) => {
  const stated = Array.from(prose.matchAll(FULL_VERSION), ({ groups }) => groups?.version ?? "");
  const unknown = stated.filter((version) => !known.includes(version));
  return unknown.map((version) => `no setting has the version ${version}`);
};

/**
 * The versions in documents and configurations that are not the central ones: the version after the name of a tool has to be the one of this tool, and every other full version has to be a central one.
 * @param {Files} files - The documents and configurations.
 * @param {readonly (readonly [string, string])[]} versions - The central version of each tool, by its name.
 * @returns {string[]} One finding per version.
 */
const differingVersions = (files, versions) => {
  const known = versions.map(([, version]) => version);
  return Object.entries(files).flatMap(([file, text]) => {
    const prose = text.replaceAll(ACTION, "");
    const findings = [...differingTools(prose, versions), ...unknownVersions(prose, known)];
    return findings.map((finding) => `${file}: ${finding}`);
  });
};

/**
 * The npm packages with a scope that the documents and configurations name and that nothing defines.
 * @param {Files} files - The documents and configurations.
 * @param {readonly string[]} packages - The names of the packages of the repository and of its dependencies.
 * @returns {string[]} One finding per name.
 */
const unknownPackages = (files, packages) => {
  return Object.entries(files).flatMap(([file, text]) => {
    const names = Array.from(text.matchAll(PACKAGE_NAME), ([name]) => name);
    const unknown = names.filter((name) => !packages.includes(name));
    return unknown.map((name) => `${file}: no package is named ${name}`);
  });
};

/**
 * The dependencies of a package.json: the version by the name of the package.
 * @typedef {Readonly<Record<string, string>>} Dependencies
 */

/**
 * The fields of a package.json that state a name or a version.
 * @typedef {{ readonly name: string, readonly dependencies?: Dependencies, readonly devDependencies?: Dependencies, readonly optionalDependencies?: Dependencies, readonly peerDependencies?: Dependencies }} Manifest
 */

/**
 * Every dependency of a package.json with its version.
 * @param {Manifest} manifest - The package.json.
 * @returns {[string, string][]} The name and the version of each.
 */
const dependenciesOf = (manifest) => {
  const { dependencies, devDependencies, optionalDependencies, peerDependencies } = manifest;
  const lists = [dependencies, devDependencies, optionalDependencies, peerDependencies];
  return lists.flatMap((list) => Object.entries(list ?? {}));
};

/**
 * The dependencies that two package.json files take in different versions. A package of this repository is taken from its directory or in its own version, which tests/release.test.mjs compares. The version of a dependency that only one file has is compared with nothing.
 * @param {Readonly<Record<string, Manifest>>} manifests - The package.json files, by their path.
 * @param {string} scope - The scope of the packages of this repository.
 * @returns {string[]} One finding per version that differs from the first one.
 */
const differingDependencies = (manifests, scope) => {
  /**
   * The first version of each dependency.
   * @type {Map<string, string>}
   */
  const first = new Map();
  /**
   * The findings so far.
   * @type {string[]}
   */
  const findings = [];
  for (const [file, manifest] of Object.entries(manifests)) {
    for (const [name, version] of dependenciesOf(manifest)) {
      const expected = first.get(name) ?? version;
      first.set(name, expected);
      if (version !== expected && !name.startsWith(`${scope}/`)) {
        findings.push(`${file}: ${name} ${version} is not ${expected}`);
      }
    }
  }
  return findings;
};

export { dependenciesOf, differingDependencies, differingVersions, missingCopies, unknownPackages };
