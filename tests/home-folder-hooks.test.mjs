// Tests of the hooks of lefthook.yml, which run scripts/home-folder-check.mjs before a commit exists.
import { ENVIRONMENT, SECRET, git, stage, withRepository } from "./home-folder-repository.mjs";
import { REPOSITORY_ROOT, SCRIPTS_PATH, SUCCESS } from "#scripts/settings.mjs";
import { copyFile, readFile, rm, symlink, writeFile } from "node:fs/promises";
import assert from "node:assert/strict";
import { parse } from "yaml";
import path from "node:path";
import { runCaptured } from "#scripts/child-process.mjs";
import { test } from "node:test";

/**
 * Runs Git with the hooks and returns what it printed and its exit status.
 * @typedef {(commandArguments: readonly string[]) => Promise<import("#scripts/child-process.mjs").CapturedRun>} RunGit
 */

const CONFIGURATION = path.join(REPOSITORY_ROOT, "lefthook.yml");
// How many dashes Git writes on each side of the line below which it cuts off a message.
const DASHES = 24;
const FOUND_IN_KEPT = 'home folder in "kept.txt"';

/**
 * Installs the hooks of lefthook.yml in a repository and commits the configuration.
 * @param {string} directory - The repository.
 * @returns {Promise<RunGit>} Runs Git with the hooks.
 */
const installHooks = async (directory) => {
  const program = path.join(REPOSITORY_ROOT, "node_modules", ".bin", "lefthook");
  const home = path.join(directory, ".git");
  const options = { directory, environment: { ...ENVIRONMENT, HOME: home, LEFTHOOK_BIN: program } };
  // The link leads to the folder of the repository, which can be in a home folder.
  await writeFile(path.join(home, "info", "exclude"), "scripts\n");
  await symlink(SCRIPTS_PATH, path.join(directory, "scripts"));
  await copyFile(CONFIGURATION, path.join(directory, "lefthook.yml"));
  const { output, status } = await runCaptured(program, ["install"], options);
  assert.equal(status, SUCCESS, output);
  return async (commandArguments) => {
    const result = await runCaptured("git", commandArguments, options);
    return result;
  };
};

/**
 * Runs Git and expects that the hooks let the commit pass.
 * @param {RunGit} run - Runs Git with the hooks.
 * @param {readonly string[]} commandArguments - The arguments.
 * @returns {Promise<void>} When it is compared.
 */
const expectCommit = async (run, commandArguments) => {
  const { output, status } = await run(commandArguments);
  assert.equal(status, SUCCESS, output);
};

/**
 * Runs an action on a new repository with the hooks, whose tag base is the commit that adds their configuration.
 * @param {(directory: string, run: RunGit) => Promise<void>} action - The action.
 * @returns {Promise<void>} When the repository is deleted.
 */
const withHooks = async (action) => {
  await withRepository(async (directory) => {
    const run = await installHooks(directory);
    await stage(directory, {});
    await expectCommit(run, ["commit", "--message", "add the hooks"]);
    await git(directory, ["tag", "--force", "base"]);
    await action(directory, run);
  });
};

/**
 * Runs Git and expects that the hooks stop the commit with a finding.
 * @param {RunGit} run - Runs Git with the hooks.
 * @param {readonly string[]} commandArguments - The arguments.
 * @param {string} finding - The finding.
 * @returns {Promise<void>} When it is compared.
 */
const expectStop = async (run, commandArguments, finding) => {
  const { output, status } = await run(commandArguments);
  assert.notEqual(status, SUCCESS, output);
  assert.ok(output.includes(finding), output);
};

/**
 * Expects a number of commits after base.
 * @param {string} directory - The repository.
 * @param {string} count - The number.
 * @returns {Promise<void>} When it is compared.
 */
const expectCount = async (directory, count) => {
  assert.equal(await git(directory, ["rev-list", "--count", "base..HEAD"]), count);
};

await test("the hooks stop a commit with the path in a file or in the message", async () => {
  await withHooks(async (directory, run) => {
    const message = "home folder in text 1, line 1";
    await expectStop(run, ["commit", "--allow-empty", "--message", SECRET], message);
    await stage(directory, { "kept.txt": SECRET });
    await expectStop(run, ["commit", "--message", "clean"], FOUND_IN_KEPT);
    await expectCount(directory, "0");
  });
});

await test("the hooks stop a commit whose only change replaces a file by a symbolic link", async () => {
  await withHooks(async (directory, run) => {
    await rm(path.join(directory, "kept.txt"));
    await symlink(SECRET, path.join(directory, "kept.txt"));
    await stage(directory, {});
    assert.match(await git(directory, ["diff", "--cached", "--name-status"]), /^T\tkept\.txt$/u);
    await expectStop(run, ["commit", "--message", "clean"], FOUND_IN_KEPT);
  });
});

await test("the hooks check the files that a commit names itself, and no others", async () => {
  await withHooks(async (directory, run) => {
    await writeFile(path.join(directory, "kept.txt"), SECRET);
    await writeFile(path.join(directory, "lefthook.yml"), "# changed\n", { flag: "a" });
    await expectStop(run, ["commit", "--all", "--message", "clean"], FOUND_IN_KEPT);
    await expectStop(run, ["commit", "--message", "clean", "--", "kept.txt"], FOUND_IN_KEPT);
    await expectCommit(run, ["commit", "--message", "clean", "--", "lefthook.yml"]);
    await expectCount(directory, "1");
  });
});

await test("the hooks let a commit pass whose shown diff removes the path", async () => {
  await withHooks(async (directory, run) => {
    await stage(directory, { "kept.txt": SECRET });
    await expectCommit(run, ["commit", "--no-verify", "--message", "with the path"]);
    await stage(directory, { "kept.txt": "clean\n" });
    const editor = ["-c", String.raw`core.editor=printf 'remove it\n%s' "$(cat "$1")" >"$1"; true`];
    await expectCommit(run, [...editor, "commit", "--verbose"]);
    assert.equal(await git(directory, ["log", "-1", "--format=%s"]), "remove it");
  });
});

await test("the hooks check a message below a line that only looks like the end of it", async () => {
  await withHooks(async (directory, run) => {
    const dashes = "-".repeat(DASHES);
    const message = `clean\n\n# ${dashes} >8 ${dashes}\n${SECRET}`;
    const finding = "home folder in text 1, line 4";
    await expectStop(run, ["commit", "--allow-empty", "--message", message], finding);
  });
});

await test("the hooks let a deletion and an empty commit pass", async () => {
  await withHooks(async (directory, run) => {
    await rm(path.join(directory, "kept.txt"));
    await expectCommit(run, ["commit", "--all", "--message", "delete"]);
    await expectCommit(run, ["commit", "--allow-empty", "--message", "empty"]);
    await expectCount(directory, "2");
  });
});

await test("the hooks check the merge commit that Git makes without a conflict", async () => {
  await withHooks(async (directory, run) => {
    await git(directory, ["switch", "--quiet", "--create", "clean"]);
    await stage(directory, { "clean.txt": "clean\n" });
    await expectCommit(run, ["commit", "--message", "clean"]);
    await git(directory, ["switch", "--quiet", "--create", "dirty", "base"]);
    await stage(directory, { "kept.txt": SECRET });
    await expectCommit(run, ["commit", "--no-verify", "--message", "dirty"]);
    await git(directory, ["switch", "--quiet", "main"]);
    await expectCommit(run, ["merge", "--no-ff", "--message", "merge", "clean"]);
    await expectStop(run, ["merge", "--no-ff", "--message", "merge", "dirty"], FOUND_IN_KEPT);
  });
});

await test("a missing lefthook stops the commit", async () => {
  const configuration = /** @type {Readonly<Record<string, unknown>>} */ (
    parse(await readFile(CONFIGURATION, "utf8"))
  );
  assert.equal(configuration.assert_lefthook_installed, true);
});
