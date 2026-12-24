// Tests that every setting stands in one central file (packages/plugin/go/settings/settings.go, scripts/settings.mjs, examples/nextjs/settings.mjs): no other file declares its name or states its value, and a file that has to repeat a value states the same. After each check a test puts the fault in and expects the finding.
import {
  dependenciesOf,
  differingDependencies,
  differingVersions,
  missingCopies,
  unknownPackages,
} from "#scripts/settings-copies.mjs";
import { namesDeclaredAgain, pluginTexts, strayValues } from "#scripts/settings-checks.mjs";
import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import path from "node:path";
import { pinnedSolvers } from "#scripts/build-solver-packages.mjs";
import { readFile } from "node:fs/promises";
import { runCaptured } from "#scripts/child-process.mjs";
import { test } from "node:test";

/**
 * @typedef {import("#scripts/settings-copies.mjs").Manifest} Manifest
 */

const settings = await import("#scripts/settings.mjs");
const { EMPTY_LENGTH, NODE_VERSION, PROJECT_NAME, REPOSITORY_ROOT } = settings;
const ONE_FINDING = 1;
const LAST = -1;
const SETUP_ACTION = ".github/actions/setup/action.yml";
const ENTRYPOINT = "scripts/container-entrypoint.sh";
const DOCUMENTS = String.raw`^(?:AGENTS|README)\.md$|^Dockerfile$|^docs/wiki/|^\.github/(?:actions|workflows)/|^\.(?:golangci\.yml|oxlintrc\.json)$|^(?!tests/).*package\.json$`;
const OUR_MANIFESTS = String.raw`^(?!tests/).*package\.json$`;
const OUR_LOCKS = String.raw`^(?!tests/).*package-lock\.json$`;
const DEPENDENCIES = /"\w*ependencies": \{[^}]*\}/gu;

/**
 * Reads every text file of the repository.
 * @returns {Promise<Record<string, string>>} The texts, by path.
 */
const readFiles = async () => {
  const { output } = await runCaptured("git", ["ls-files", "-z"], { directory: REPOSITORY_ROOT });
  const names = output
    .split("\0")
    .filter((file) => /\.(?:[cm]?js|go|json|md|sh|tsx?|yml)$|^Dockerfile$/u.test(file));
  const texts = await Promise.all(
    names.map(async (file) => [file, await readFile(path.join(REPOSITORY_ROOT, file), "utf8")]),
  );
  return /** @type {Record<string, string>} */ (Object.fromEntries(texts));
};

const files = await readFiles();

/**
 * The files whose path matches a pattern.
 * @param {string} pattern - The source of the regular expression.
 * @returns {Record<string, string>} The files that match.
 */
const matching = (pattern) => {
  const expression = new RegExp(pattern, "u");
  return Object.fromEntries(Object.entries(files).filter(([file]) => expression.test(file)));
};

const documents = matching(DOCUMENTS);
// The versions of the dependencies are compared by differingDependencies.
const versioned = Object.fromEntries(
  Object.entries(documents).map(([file, text]) => {
    const isManifest = file.endsWith("package.json");
    return [file, isManifest ? text.replaceAll(DEPENDENCIES, "") : text];
  }),
);
const names = pluginTexts(files);
const { LibraryPackage: libraryPackage, NpmScope: scope, PluginPackage: pluginPackage } = names;
const texts = [
  ...Object.values(names),
  ...Object.values(settings).filter((value) => typeof value === "string"),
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
  ["golangci-lint", settings.GOLANGCI_LINT_VERSION],
  ["node", NODE_VERSION],
  ["Node.js", NODE_VERSION],
  ["node-version", NODE_VERSION],
  [PROJECT_NAME, names.PluginVersion],
  ["TypeScript", installed.get("typescript") ?? ""],
  ["z3", z3.version],
  // The wheel of a release has a fourth number.
  ["z3-solver", `${z3.version}.0`],
  // The packages of the repository are taken from their directories and have no version there.
  ...[...installed].filter(([, version]) => !version.startsWith("file:")),
];
// What a file has to repeat because it cannot read the central file.
const copies = [
  { file: "packages/plugin/plugin.cjs", text: `name: "${pluginPackage}",` },
  { file: "packages/plugin/package.json", text: `"name": "${pluginPackage}",` },
  { file: "packages/types/package.json", text: `"name": "${libraryPackage}",` },
  { file: "package.json", text: `"name": "${PROJECT_NAME}",` },
  { file: "README.md", text: `"${pluginPackage}": "file:` },
  { file: "README.md", text: `from "${libraryPackage}"` },
  { file: "examples/nextjs/app/layout.tsx", text: `title: "${PROJECT_NAME} Next.js cart"` },
  { file: SETUP_ACTION, text: `node-version: ${NODE_VERSION}\n` },
  { file: "Dockerfile", text: `WORKDIR ${settings.CONTAINER_VOLUME_PATH}\n` },
  { file: "Dockerfile", text: `HOME=${settings.CONTAINER_VOLUME_PATH}/.cache/home ` },
  { file: "Dockerfile", text: `TTSC_CACHE_DIR=${settings.CONTAINER_VOLUME_PATH}/.cache/ttsc\n` },
  { file: "Dockerfile", text: `ENTRYPOINT ["${settings.CONTAINER_CHECKOUT_PATH}/scripts/` },
  {
    file: ENTRYPOINT,
    text: ` ${settings.CONTAINER_CHECKOUT_PATH}/ ${settings.CONTAINER_VOLUME_PATH}/`,
  },
  { file: ENTRYPOINT, text: `PATH="${settings.CONTAINER_VOLUME_PATH}/.tools/node/bin:$PATH"` },
  { file: "package.json", text: `"node": ">=${NODE_VERSION}"` },
  { file: "packages/plugin/package.json", text: `"node": ">=${NODE_VERSION}"` },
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
