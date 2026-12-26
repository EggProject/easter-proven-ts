// Tests that the linters reject what the rules of the repository forbid: each lints a text with a deliberate error, with the configuration of the repository.
import {
  GO_LINT_CONFIGURATION_PATH,
  GO_VERSION,
  OXLINT_CONFIGURATION_PATH,
  OXLINT_PATH,
  REPOSITORY_ROOT,
  SUCCESS,
} from "#scripts/settings.mjs";
import assert from "node:assert/strict";
import { bundledGo } from "#scripts/go-environment.mjs";
import path from "node:path";
import { pinnedGolangciLint } from "#scripts/golangci-lint.mjs";
import { runCaptured } from "#scripts/child-process.mjs";
import { test } from "node:test";
import { withDirectory } from "./setup-fakes.mjs";
import { writeFile } from "node:fs/promises";

/**
 * Lints a text as a TypeScript file with the configuration of the repository.
 * @param {string} text - The text.
 * @returns {Promise<{ readonly output: string, readonly status: number }>} What Oxlint prints and its exit status.
 */
const lintTypeScript = async (text) => {
  const linted = await withDirectory(async (directory) => {
    const file = path.join(directory, "sample.ts");
    await writeFile(file, text);
    // On GitHub Actions Oxlint chooses another output format by itself.
    const options = ["--format=default", "-c", OXLINT_CONFIGURATION_PATH, file];
    const result = await runCaptured(OXLINT_PATH, options, {
      directory: REPOSITORY_ROOT,
      environment: process.env,
    });
    return result;
  });
  return linted;
};

await test("Oxlint rejects a JSDoc type in a TypeScript file", async () => {
  const { output, status } = await lintTypeScript(
    "/**\n * Returns the value.\n * @param {number} value - The value.\n * @returns {number} The same value.\n */\nexport const same = (value: number): number => value;\n",
  );
  assert.notEqual(status, SUCCESS, output);
  assert.match(output, /jsdoc-js\(no-types\): Types are not permitted on @param/u);
  assert.match(output, /jsdoc-js\(no-types\): Types are not permitted on @returns/u);
});

await test("Oxlint rejects a number without a name", async () => {
  const { output, status } = await lintTypeScript(
    "export const isLarge = (value: number): boolean => value > 4321;\n",
  );
  assert.notEqual(status, SUCCESS, output);
  assert.match(output, /no-magic-numbers\)?: .*4321/u);
});

/**
 * Whether this computer has the pinned golangci-lint. The container and the continuous integration need it.
 * @returns {Promise<boolean>} True when it has.
 * @throws {Error} In continuous integration, when it has not.
 */
const canLintGo = async () => {
  try {
    await pinnedGolangciLint();
    return true;
  } catch (error) {
    if ((process.env.CI ?? "") !== "" || (process.env.GITHUB_ACTIONS ?? "") !== "") {
      throw error;
    }
    return false;
  }
};

await test(
  "golangci-lint rejects a number without a name",
  { skip: (await canLintGo()) ? false : "NOTICE: the pinned golangci-lint is not installed" },
  async () => {
    const [linter, goBinary] = await Promise.all([pinnedGolangciLint(), bundledGo()]);
    const { output, status } = await withDirectory(async (directory) => {
      await writeFile(path.join(directory, "go.mod"), `module sample\n\ngo ${GO_VERSION}\n`);
      await writeFile(
        path.join(directory, "sample.go"),
        "// Package sample breaks a rule on purpose.\npackage sample\n\n// IsLarge compares with a number without a name.\nfunc IsLarge(value int) bool { return value > 4321 }\n",
      );
      // Both rules report the same line.
      const options = ["run", "--config", GO_LINT_CONFIGURATION_PATH, "--uniq-by-line=false"];
      const result = await runCaptured(linter, options, {
        directory,
        environment: {
          ...process.env,
          GOWORK: "off",
          PATH: `${path.dirname(goBinary)}${path.delimiter}${process.env.PATH ?? ""}`,
        },
      });
      return result;
    });
    assert.notEqual(status, SUCCESS, output);
    assert.match(output, /4321.*\(mnd\)/u);
    assert.match(output, /add-constant: .*4321.*\(revive\)/u);
  },
);
