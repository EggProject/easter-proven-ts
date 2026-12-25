// Tests of the hooks of lefthook.yml, which run scripts/home-folder-check.mjs and scripts/evidence-check.mjs before a commit exists.
import {
  ENVIRONMENT,
  PERSON,
  SECRET,
  git,
  stage,
  withRepository,
} from "./home-folder-repository.mjs";
import { REPOSITORY_ROOT, SCRIPTS_PATH, SUCCESS } from "#scripts/settings.mjs";
import { copyFile, mkdir, readFile, rm, symlink, writeFile } from "node:fs/promises";
import assert from "node:assert/strict";
import path from "node:path";
import { runCaptured } from "#scripts/child-process.mjs";
import { test } from "node:test";

/**
 * Runs Git with the hooks and returns what it printed and its exit status.
 * @typedef {(commandArguments: readonly string[]) => Promise<import("#scripts/child-process.mjs").CapturedRun>} RunGit
 */

/**
 * What a commit with an editor shows below its message: the options of the commit, the files of the commit before it, and a file that nobody staged.
 * @typedef {{ readonly before?: Files, readonly options: readonly string[], readonly untracked?: string }} Shown
 */

/**
 * The files of a commit, by their name.
 * @typedef {import("./home-folder-repository.mjs").Files} Files
 */

const CONFIGURATION = path.join(REPOSITORY_ROOT, "lefthook.yml");
const PLATFORM = `${process.platform}-${process.arch}`;
const LEFTHOOK = path.join(REPOSITORY_ROOT, `node_modules/lefthook-${PLATFORM}/bin/lefthook`);
// Has Git and no lefthook.
const SHORT_PATH = "/usr/bin:/bin";
// How many dashes Git writes on each side of the line below which it cuts off a message.
const DASHES = 24;
const SCISSORS = `# ${"-".repeat(DASHES)} >8 ${"-".repeat(DASHES)}`;
const FOUND_IN_KEPT = 'home folder in "kept.txt"';

/**
 * The options of Git with an editor that writes a text above what the file of the message has.
 * @param {string} text - The text.
 * @returns {string[]} The options.
 */
const editorThatWrites = (text) => {
  const editor = String.raw`printf '%s\n%s\n' '${text}' "$(cat "$1")" >"$1"; true`;
  return ["-c", `core.editor=${editor}`];
};

/**
 * Installs the hooks of lefthook.yml in a repository.
 * @param {string} directory - The repository.
 * @param {string} program - The lefthook program that installs them.
 * @param {Readonly<Record<string, string>>} variables - The variables by which the hooks find a lefthook program.
 * @returns {Promise<RunGit>} Runs Git with the hooks.
 */
const installHooks = async (directory, program, variables) => {
  const home = path.join(directory, ".git");
  const options = { directory, environment: { ...ENVIRONMENT, HOME: home, ...variables } };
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
    const run = await installHooks(directory, LEFTHOOK, { LEFTHOOK_BIN: LEFTHOOK });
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

await test("the hooks do not check what Git shows below a message and cuts off", async (context) => {
  const named = ["saved", "home", PERSON].join("/");
  const removed = { "kept.txt": SECRET };
  /**
   * The cases, by their name.
   * @type {Readonly<Record<string, Shown>>}
   */
  const cases = {
    "another character for a comment": {
      before: removed,
      options: ["-c", "core.commentChar=;", "commit", "--verbose"],
    },
    "the diff of --verbose": { before: removed, options: ["commit", "--verbose"] },
    "the diff of a second --verbose": {
      before: removed,
      options: ["commit", "--verbose", "--verbose"],
    },
    "the name of a file that is not staged": {
      options: ["commit", "--allow-empty", "--untracked-files=all"],
      untracked: named,
    },
    "the old name of a renamed file": { before: { [named]: "renamed\n" }, options: ["commit"] },
  };
  await Promise.all(
    Object.entries(cases).map(async ([name, { before = {}, options, untracked = "" }]) => {
      await context.test(name, async () => {
        await withHooks(async (directory, run) => {
          await stage(directory, before);
          await expectCommit(run, [
            "commit",
            "--allow-empty",
            "--no-verify",
            "--message",
            "with the path",
          ]);
          await rm(path.join(directory, "saved"), { force: true, recursive: true });
          await stage(directory, { "kept.txt": "clean\n", "new.txt": "renamed\n" });
          if (untracked !== "") {
            await mkdir(path.dirname(path.join(directory, untracked)), { recursive: true });
            await writeFile(path.join(directory, untracked), "");
          }
          await expectCommit(run, [...editorThatWrites("clean"), ...options]);
          assert.equal(await git(directory, ["log", "-1", "--format=%B"]), "clean");
        });
      });
    }),
  );
});

await test("the hooks check what an editor wrote and Git keeps", async () => {
  await withHooks(async (directory, run) => {
    const commit = ["commit", "--allow-empty"];
    await expectStop(
      run,
      [...editorThatWrites(SECRET), ...commit],
      "home folder in text 1, line 1",
    );
    const comment = ["-c", "core.commentChar=;", ...editorThatWrites(`# ${SECRET}`), ...commit];
    await expectStop(run, comment, "home folder in text 1, line 1");
    await expectCount(directory, "0");
  });
});

await test("the hooks check the whole message when Git opens no editor", async () => {
  await withHooks(async (directory, run) => {
    const line = "home folder in text 1, line 4";
    const message = `clean\n\n${SCISSORS}\n${SECRET}`;
    await expectStop(run, ["commit", "--allow-empty", "--message", message], line);
    const file = path.join(directory, ".git", "message");
    await writeFile(file, `clean\n\n${SCISSORS}\n# ${SECRET}\ndiff --git a/file b/file\n`);
    await expectStop(run, ["commit", "--allow-empty", "--file", file], line);
    await expectCount(directory, "0");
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

await test("the hooks ask a change of the plugin for its sources, and a merge for none", async () => {
  await withHooks(async (directory, run) => {
    const source = "Research: https://example.invalid/paper";
    await git(directory, ["switch", "--quiet", "--create", "work"]);
    await stage(directory, { "packages/plugin/file.go": "changed\n" });
    await expectStop(run, ["commit", "--message", "clean"], "its message names no source");
    await expectCommit(run, ["commit", "--message", `clean\n\n${source}`]);
    await git(directory, ["switch", "--quiet", "main"]);
    await expectCommit(run, ["merge", "--no-ff", "--message", "merge", "work"]);
  });
});

await test("the hooks find no source in the diff below a message, and none that an amend took out", async () => {
  await withHooks(async (directory, run) => {
    const source = "Research: https://example.invalid/paper";
    const missing = "its message names no source";
    await stage(directory, { "packages/plugin/file.go": "changed\n" });
    const inDiff = editorThatWrites(`clean\\n\\n${SCISSORS}\\n ${source}`);
    await expectStop(run, [...inDiff, "commit"], missing);
    await expectCommit(run, ["commit", "--message", `clean\n\n${source}`]);
    await expectStop(run, ["commit", "--amend", "--message", "clean"], missing);
  });
});

await test("npm ci may run the install script of lefthook, which installs the hooks", async () => {
  const text = await readFile(path.join(REPOSITORY_ROOT, "package.json"), "utf8");
  const { allowScripts } =
    /** @type {{ readonly allowScripts: Readonly<Record<string, boolean>> }} */ (JSON.parse(text));
  assert.equal(allowScripts.lefthook, true);
});

await test("a missing lefthook stops the commit", async () => {
  await withRepository(async (directory) => {
    const program = path.join(directory, ".git", "lefthook");
    await copyFile(LEFTHOOK, program);
    const run = await installHooks(directory, program, { PATH: SHORT_PATH });
    await rm(program);
    const missing = "Can't find lefthook in PATH";
    await expectStop(run, ["commit", "--allow-empty", "--message", "clean"], missing);
    await expectCount(directory, "0");
  });
});
