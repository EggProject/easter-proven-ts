// Tests that other code does not declare the name of a setting of a central file (CENTRAL_FILES in scripts/settings-checks.mjs) again, that it states neither the text of one nor a version, a web address or a digest, except in a comment, an import or a test, and that a file that has to repeat a setting states the central value. A repeated number under a new name is found only by the review, and so is a new setting under a new name in another file that is no version, web address or digest. Each check of scripts/settings-checks.mjs and scripts/settings-copies.mjs is also run on a fault that it has to find.
import { copies, files, inRepository, matching, names } from "./repeated-settings.mjs";
import {
  dependenciesOf,
  differingDependencies,
  differingVersions,
  missingCopies,
  unknownPackages,
} from "#scripts/settings-copies.mjs";
import { namesDeclaredAgain, strayValues } from "#scripts/settings-checks.mjs";
import assert from "node:assert/strict";
import { builtinModules } from "node:module";
import { createHash } from "node:crypto";
import { pinnedSolvers } from "#scripts/build-solver-packages.mjs";
import { test } from "node:test";

/**
 * @typedef {import("#scripts/settings-copies.mjs").Manifest} Manifest
 */

const settings = await import("#scripts/settings.mjs");
const { EMPTY_LENGTH, NODE_VERSION, PROJECT_NAME, REPOSITORY_ROOT } = settings;
const ONE_FINDING = 1;
const LAST = -1;
// A text with quotation marks around it is every second part between them.
const TEXT_AND_REST = 2;
// The documents and configurations whose versions and package names are compared. Every other one is left out, such as docs/performance.md and CHANGELOG.md, which state versions of the past.
const DOCUMENTS = String.raw`^(?:AGENTS|README)\.md$|^Dockerfile$|^docs/wiki/|^\.github/(?:actions|workflows)/|^\.(?:golangci\.yml|oxlintrc\.json)$|^packages/plugin/plugin\.cjs$|^(?!tests/).*package\.json$`;
// The package.json files of the fixtures are the input of the plugin.
const OUR_MANIFESTS = String.raw`^(?!tests/).*package\.json$`;
const OUR_LOCKS = String.raw`^(?!tests/).*package-lock\.json$`;
// The lists of dependencies in a package.json, and the packages it puts in the place of others. They are taken out of its text before the versions are compared with the central ones, because a dependency of one example alone has no central version; differingDependencies compares the dependencies with each other.
const DEPENDENCIES = /"(?:\w*ependencies|overrides)": \{[^}]*\}/gu;

const documents = matching(DOCUMENTS);
const versioned = Object.fromEntries(
  Object.entries(documents).map(([file, text]) => {
    const isManifest = file.endsWith("package.json");
    return [file, isManifest ? text.replaceAll(DEPENDENCIES, "") : text];
  }),
);
const { LibraryPackage: libraryPackage, NpmScope: scope, PluginPackage: pluginPackage } = names;
const constants = Object.values(settings).filter((value) => typeof value === "string");
// The texts that other code may not state. A text in a list or in a map and those of the settings of an example are not among them.
const texts = [
  ...Object.values(names),
  ...constants,
  // A script can also name a path from the root of the repository. One of a single part is left out, because "scripts" or "packages" is an ordinary word too.
  ...constants
    .filter((value) => value.startsWith(`${REPOSITORY_ROOT}/`))
    .map((value) => inRepository(value))
    .filter((value) => value.includes("/")),
];
const manifests = Object.fromEntries(
  Object.entries(matching(OUR_MANIFESTS)).map(([file, text]) => {
    const manifest = /** @type {Manifest} */ (JSON.parse(text));
    return [file, manifest];
  }),
);
const installed = new Map(dependenciesOf(manifests["package.json"]));
const { z3 } = await pinnedSolvers();
/**
 * The central version of each tool, by its name.
 * @type {[string, string][]}
 */
const versions = [
  ["Go", settings.GO_VERSION],
  ["golangci-lint", settings.GOLANGCI_LINT_VERSION],
  ["mise", settings.MISE_VERSION],
  ["node", NODE_VERSION],
  ["Node.js", NODE_VERSION],
  ["node-version", NODE_VERSION],
  ["package manager", settings.NPM_VERSION],
  [PROJECT_NAME, names.PluginVersion],
  ["TypeScript", installed.get("typescript") ?? ""],
  ["z3", z3.version],
  // The wheel of a release has a fourth number.
  ["z3-solver", `${z3.version}.0`],
  // The packages of the repository are taken from their directories and have no version there.
  ...[...installed].filter(([, version]) => !version.startsWith("file:")),
];
// The lock files name every package that npm installs, those of the repository too. A package.json is no source of the names, because a wrong one in it has to be found.
const packages = Object.values(matching(OUR_LOCKS)).flatMap((text) => {
  const lock = /** @type {{ readonly packages: Readonly<Record<string, unknown>> }} */ (
    JSON.parse(text)
  );
  return Object.keys(lock.packages).map((place) => place.split("node_modules/").at(LAST) ?? "");
});

await test("the project has one name in both central files", () => {
  assert.equal(names.ProjectName, PROJECT_NAME);
});

await test("no other file declares the name of a setting", async (context) => {
  assert.deepEqual(namesDeclaredAgain(files), []);
  const samples = {
    "a constant in a block": { "packages/plugin/go/new.go": "const (\n\tstringTactic = 1\n)\n" },
    "a constant in a block of a function": {
      "packages/plugin/go/new.go": "func run() {\n\tconst (\n\t\tstringTactic = 1\n\t)\n}\n",
    },
    "a constant of a script": { "scripts/new.mjs": "const NODE_VERSION = read();\n" },
    "a constant of a test": { "tests/new.test.mjs": "const shownLines = 3;\n" },
    "a constant of an example": { "examples/nextjs/new.ts": "const portRange = 10;\n" },
    "a constant of another package": { "packages/plugin/go/new.go": "const resourceLimit = 1\n" },
    "a shared constant": { "scripts/new.mjs": "const EMPTY_LENGTH = 0;\n" },
    "a variable in a block of a function": {
      "packages/plugin/go/new.go": "func run() {\n\tvar (\n\t\tother, npmScope string\n\t)\n}\n",
    },
    "a variable of a Go test": { "packages/plugin/go/new_test.go": "\tnpmScope := name()\n" },
    "a variable of a shell function": { "scripts/new.sh": "run() {\n  local node_version=1\n}\n" },
    "a variable of a shell script": { "scripts/new.sh": "node_version=1\n" },
    "a variable that a shell script exports": { "scripts/new.sh": "export NODE_VERSION=1\n" },
    "a variable that a shell script only reads": { "scripts/new.sh": "readonly NODE_VERSION=1\n" },
  };
  await Promise.all(
    Object.entries(samples).map(async ([title, sample]) => {
      await context.test(title, () => {
        assert.equal(
          namesDeclaredAgain({ ...files, ...sample }).length,
          Object.keys(sample).length,
        );
      });
    }),
  );
});

await test("no other file states the value of a setting", async (context) => {
  assert.deepEqual(strayValues(files, texts, copies), []);
  const file = "scripts/new.mjs";
  const digest = createHash("sha256").digest("hex");
  const samples = {
    "a digest": { [file]: `const digest = "${digest}";\n` },
    "a package name in Go": { "packages/plugin/go/new.go": `const name = "${pluginPackage}"\n` },
    "a path from the root of the repository": {
      [file]: `const pages = "${inRepository(settings.WIKI_PATH)}";\n`,
    },
    "a setting with a line break in a quoted text": {
      "packages/plugin/go/new.go": `const options = ${JSON.stringify(names.HornOptions)}\n`,
    },
    "a text of a setting": { [file]: `const prefix = "${PROJECT_NAME}-new-";\n` },
    "a version": { [file]: 'const version = "1.2.3";\n' },
    "a version after a number sign in a shell word": { "scripts/new.sh": "page=other#1.2.3\n" },
    "a version in a shell script": { "scripts/new.sh": "version=1.2.3\n" },
    "a version of Go": { [file]: 'const line = "go 1.99";\n' },
    "a web address": { [file]: 'const address = "https://example.org";\n' },
    "a web address in a regular expression": { [file]: "const link = /https:\\/\\/example/u;\n" },
    "a web address in a template": { [file]: "const link = `https://[::1]/`;\n" },
  };
  await Promise.all(
    Object.entries(samples).map(async ([title, sample]) => {
      await context.test(title, () => {
        const [finding, ...others] = strayValues({ ...files, ...sample }, texts, copies);
        assert.match(finding, /new\.(?:go|mjs|sh):1: /u);
        assert.deepEqual(others, []);
      });
    }),
  );
  await context.test("every line of a setting with a line break in a raw text", () => {
    const sample = { "packages/plugin/go/new.go": `const options = \`${names.HornOptions}\`\n` };
    const [first, second, ...others] = strayValues({ ...files, ...sample }, texts, copies);
    assert.match(first, /new\.go:1: the setting /u);
    assert.match(second, /new\.go:2: the setting /u);
    assert.deepEqual(others, []);
  });
});

await test("a comment, an import and a test may state the value of a setting", () => {
  const stated = `"${PROJECT_NAME} 1.2.3 https://example.org"`;
  const samples = {
    "packages/plugin/go/new.go": `/* ${stated}\n*/\nimport (\n\t"github.com/x/${PROJECT_NAME}"\n)\n// ${stated}\n`,
    "packages/plugin/go/new_test.go": `var text = ${stated}\n`,
    "scripts/new.mjs": `/** ${stated} */\nimport { a } from "${pluginPackage}"; // ${stated}\n`,
    "scripts/new.sh": `# ${stated}\nrun # ${stated}\n`,
    "tests/new.mjs": `run(${stated});\n`,
  };
  assert.deepEqual(strayValues({ ...files, ...samples }, texts, copies), []);
});

await test("every file that repeats a setting states the central value", async (context) => {
  assert.deepEqual(missingCopies(files, copies), []);
  await Promise.all(
    copies.map(async (copy) => {
      await context.test(`${copy.file}: ${copy.text.trim()}`, () => {
        const changed = files[copy.file].replaceAll(copy.text, "another value");
        assert.equal(missingCopies({ ...files, [copy.file]: changed }, [copy]).length, ONE_FINDING);
      });
    }),
  );
});

await test("documents and configurations state the central versions", async (context) => {
  assert.deepEqual(differingVersions(versioned, versions), []);
  const stated = Object.entries(versioned).flatMap(([file, text]) => {
    const changes = versions.map(([, version]) => text.replace(version, "0.0.1"));
    return changes.filter((changed) => changed !== text).map((changed) => ({ changed, file }));
  });
  const checked = new Set(stated.map(({ file }) => file));
  for (const file of [
    ".github/workflows/ci.yml",
    ".golangci.yml",
    ".oxlintrc.json",
    "README.md",
    "package.json",
    "packages/z3-linux-x64/package.json",
  ]) {
    assert.ok(checked.has(file), file);
  }
  await Promise.all(
    stated.map(async ({ changed, file }) => {
      await context.test(`${file} with an old version`, () => {
        assert.notDeepEqual(differingVersions({ [file]: changed }, versions), []);
      });
    }),
  );
  const samples = {
    '"engines": { "node": ">=24" }': false,
    '"engines": { "node": ">=24.0.0" }': false,
    '"packageManager": "npm@1.2.3"': false,
    "Another tool needs TypeScript below 6.1.0.": true,
    "FROM node:24.0.0": false,
    "It needs Go 1.20.": false,
    [`It needs Go ${settings.GO_VERSION}.`]: true,
    "It runs on TypeScript 6.": false,
    "It runs on TypeScript 7.": true,
    [`Oxlint ${z3.version} checks the code.`]: false,
    "node-version: '24'": false,
  };
  await Promise.all(
    Object.entries(samples).map(async ([text, isRight]) => {
      await context.test(text, () => {
        assert.equal(
          differingVersions({ "AGENTS.md": text }, versions).length === EMPTY_LENGTH,
          isRight,
        );
      });
    }),
  );
});

await test("documents and configurations name only packages that exist", () => {
  assert.deepEqual(unknownPackages(documents, packages), []);
  const sample = { "README.md": `Install \`${scope}/plugins\` or \`@easter/plugin\`.` };
  assert.deepEqual(unknownPackages(sample, packages), [
    `README.md: no package is named ${scope}/plugins`,
    "README.md: no package is named @easter/plugin",
  ]);
});

await test("a wrong name and a wrong version in the comment of plugin.cjs are found", () => {
  const file = "packages/plugin/plugin.cjs";
  const renamed = documents[file].replace(pluginPackage, () => `${scope}/plugins`);
  assert.deepEqual(unknownPackages({ [file]: renamed }, packages), [
    `${file}: no package is named ${scope}/plugins`,
  ]);
  const old = versioned[file].replace(pluginPackage, () => `${pluginPackage} 0.0.1`);
  assert.deepEqual(differingVersions({ [file]: old }, versions), [
    `${file}: no setting has the version 0.0.1`,
  ]);
});

await test("a wrong package name in a package.json is found", async (context) => {
  const samples = {
    "examples/node-cli/package.json": pluginPackage,
    "package.json": "@types/node",
    "packages/plugin/package.json": libraryPackage,
  };
  await Promise.all(
    Object.entries(samples).map(async ([file, name]) => {
      await context.test(file, () => {
        const changed = documents[file].replace(`"${name}": "`, () => `"${name}-wrong": "`);
        assert.deepEqual(unknownPackages({ [file]: changed }, packages), [
          `${file}: no package is named ${name}-wrong`,
        ]);
      });
    }),
  );
});

await test("every package.json takes a dependency in the same version", () => {
  assert.deepEqual(differingDependencies(manifests, scope), []);
  const changed = { dependencies: { ttsc: "0.0.1" }, name: "changed" };
  const findings = differingDependencies({ ...manifests, "new/package.json": changed }, scope);
  assert.equal(findings.length, ONE_FINDING);
});

// The plugin reads no package with the name of a module of Node.js, because Node.js never loads that package. The names with node: or _ at their start are none of packages.
await test("the plugin knows the name of every module of Node.js", () => {
  const [go = ""] = Object.values(
    matching(String.raw`^packages/plugin/go/analyze/packageglobals\.go$`),
  );
  const lists = go.slice(
    go.indexOf("func harmlessModules"),
    go.indexOf("func modulesOfOtherRunners"),
  );
  const parts = lists.split(/["`]/u).filter((_text, index) => index % TEXT_AND_REST);
  const known = new Set(parts.flatMap((text) => text.split(/\s+/u)));
  const missing = builtinModules.filter((name) => !/^(?:node:|_)/u.test(name) && !known.has(name));
  assert.deepEqual(missing, []);
});
