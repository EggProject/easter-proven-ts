import { chmodSync, existsSync, mkdirSync, mkdtempSync, readFileSync, realpathSync, rmSync, writeFileSync } from "node:fs";
import path from "node:path";
import assert from "node:assert/strict";
import { fileURLToPath } from "node:url";
import { spawnSync } from "node:child_process";
import { test } from "node:test";
import { tmpdir } from "node:os";

const script = fileURLToPath(new URL("../clean-merged.mjs", import.meta.url));
const NUMBER = "7";
const BRANCH = "claude/work";
const REPOSITORY = "owner/repository";

// The fake gh answers "pr view" from a file and records its arguments.
const FAKE_GH = `#!${process.execPath}
const { appendFileSync, readFileSync } = require("node:fs");
appendFileSync(process.env.FAKE_LOG, "gh " + process.argv.slice(2).join(" ") + "\\n");
process.stdout.write(readFileSync(process.env.FAKE_ANSWER, "utf8"));
`;

/**
 * A repository with its origin, where the branch of pull request 7 was squashed into main, as GitHub does it.
 * Git runs for real, through a wrapper that records its arguments.
 */
const sandbox = (context) => {
  const root = realpathSync(mkdtempSync(path.join(tmpdir(), "clean-merged-test-")));
  context.after(() => rmSync(root, { force: true, recursive: true }));
  const place = (...names) => path.join(root, ...names);
  const checkout = place("checkout");
  const worktree = place("worktrees", "work");
  const log = place("calls.txt");
  const identity = Object.fromEntries(
    ["AUTHOR", "COMMITTER"].flatMap((role) => [
      [`GIT_${role}_NAME`, "test"],
      [`GIT_${role}_EMAIL`, "test@example.invalid"],
    ]),
  );
  const environment = {
    ...process.env,
    ...identity,
    FAKE_ANSWER: place("answer.json"),
    FAKE_LOG: log,
    FAKE_OFFLINE: "",
    GIT_CONFIG_GLOBAL: "/dev/null",
    GIT_CONFIG_NOSYSTEM: "1",
  };
  const git = (directory, ...rest) => {
    const result = spawnSync("git", ["-C", directory, ...rest], { encoding: "utf8", env: environment });
    assert.equal(result.status, 0, `git ${rest.join(" ")}: ${result.stderr}`);
    return result.stdout.trim();
  };
  const commit = (directory, file) => {
    writeFileSync(path.join(directory, file), `${file}\n`);
    git(directory, "add", file);
    git(directory, "commit", "--quiet", "--message", file);
    return git(directory, "rev-parse", "HEAD");
  };

  mkdirSync(checkout);
  git(root, "init", "--quiet", "--bare", "--initial-branch=main", place("origin.git"));
  git(checkout, "init", "--quiet", "--initial-branch=main");
  git(checkout, "remote", "add", "origin", place("origin.git"));
  commit(checkout, "start.txt");
  git(checkout, "push", "--quiet", "origin", "main");
  git(checkout, "worktree", "add", "--quiet", "-b", BRANCH, worktree, "origin/main");
  commit(worktree, "first.txt");
  const head = commit(worktree, "second.txt");
  git(worktree, "push", "--quiet", "origin", BRANCH, `HEAD:refs/pull/${NUMBER}/head`);
  git(checkout, "merge", "--quiet", "--squash", head);
  git(checkout, "commit", "--quiet", "--message", "squashed");
  git(checkout, "push", "--quiet", "origin", "main");

  const realGit = spawnSync("/bin/sh", ["-c", "command -v git"], { encoding: "utf8" }).stdout.trim();
  const programs = place("bin");
  mkdirSync(programs);
  writeFileSync(path.join(programs, "gh"), FAKE_GH);
  writeFileSync(
    path.join(programs, "git"),
    `#!/bin/sh\necho "git $*" >> "$FAKE_LOG"\nfor word in $FAKE_OFFLINE; do case " $* " in *" $word "*) echo "fatal: Could not resolve host" >&2; exit 128;; esac; done\nexec '${realGit}' "$@"\n`,
  );
  for (const program of ["gh", "git"]) {
    chmodSync(path.join(programs, program), 0o755);
  }
  const answer = (changes) =>
    writeFileSync(
      environment.FAKE_ANSWER,
      JSON.stringify({ headRefName: BRANCH, headRefOid: head, isCrossRepository: false, state: "MERGED", ...changes }),
    );
  answer({});
  const clean = (directory = checkout, changes = {}) => {
    const result = spawnSync(process.execPath, [script, "--repo", REPOSITORY, NUMBER], {
      cwd: directory,
      encoding: "utf8",
      env: { ...environment, ...changes, PATH: `${programs}${path.delimiter}${process.env.PATH}` },
    });
    // It never forces, whatever the case is.
    const calls = existsSync(log) ? readFileSync(log, "utf8") : "";
    assert.doesNotMatch(calls, / -D\b|--force(?!-with-lease=)| -f\b/u);
    for (const push of calls.split("\n").filter((call) => call.includes(" push "))) {
      assert.ok(push.includes(`--force-with-lease=refs/heads/${BRANCH}:${head}`), push);
    }
    return { ...result, all: `${result.stdout}${result.stderr}` };
  };
  const state = () => ({
    local: git(checkout, "branch", "--list", BRANCH) !== "",
    remote: git(checkout, "ls-remote", "origin", `refs/heads/${BRANCH}`) !== "",
    tracking: git(checkout, "branch", "--remotes", "--list", `origin/${BRANCH}`) !== "",
    worktree: existsSync(worktree),
  });
  return { answer, checkout, clean, commit, git, head, state, worktree };
};

const EVERYTHING = { local: true, remote: true, tracking: true, worktree: true };
const NOTHING = { local: false, remote: false, tracking: false, worktree: false };

test("the help names every option and a wrong call explains itself", () => {
  const call = (...rest) => spawnSync(process.execPath, [script, ...rest], { encoding: "utf8" });
  const help = call("--help");
  assert.equal(help.status, 0);
  for (const option of readFileSync(script, "utf8").matchAll(/(?<name>\w+): \{ type:/gu)) {
    assert.ok(help.stdout.includes(`--${option.groups.name}`), option.groups.name);
  }
  const wrong = [[], [NUMBER], ["--repo", REPOSITORY], ["--repo", "owner", NUMBER], ["--repo", REPOSITORY, "main"], ["--repo", REPOSITORY, NUMBER, "8"], ["--force", "--repo", REPOSITORY, NUMBER]];
  for (const rest of wrong) {
    const result = call(...rest);
    assert.equal(result.status, 2, rest.join(" "));
    assert.match(result.stderr, /usage: /u);
  }
});

test("after a squash merge the worktree, the local branch and the branch on GitHub are removed", (context) => {
  const { checkout, clean, git, state } = sandbox(context);
  const result = clean();
  assert.equal(result.status, 0, result.all);
  assert.deepEqual(state(), NOTHING);
  assert.equal(git(checkout, "worktree", "list").split("\n").length, 1);
  const again = clean();
  assert.equal(again.status, 0, again.all);
  assert.match(again.stdout, /no local branch[^]*already gone/u);
});

test("nothing is removed for a pull request that is not merged or comes from a fork", (context) => {
  const { answer, clean, state } = sandbox(context);
  for (const [changes, reason] of [
    [{ state: "OPEN" }, /is OPEN, not MERGED/u],
    [{ state: "CLOSED" }, /is CLOSED, not MERGED/u],
    [{ headRefName: "main", isCrossRepository: true }, /comes from a fork/u],
  ]) {
    answer(changes);
    const result = clean();
    assert.equal(result.status, 1);
    assert.match(result.stderr, reason);
    assert.deepEqual(state(), EVERYTHING);
  }
});

test("nothing is removed when origin is another repository", (context) => {
  const { answer, checkout, clean, git, state } = sandbox(context);
  answer({ headRefOid: git(checkout, "rev-parse", "main") });
  const result = clean();
  assert.equal(result.status, 1);
  assert.match(result.stderr, /Is origin the repository/u);
  assert.deepEqual(state(), EVERYTHING);
});

test("nothing is removed when the local branch has a commit of its own", (context) => {
  const { clean, commit, state, worktree } = sandbox(context);
  commit(worktree, "own.txt");
  const result = clean();
  assert.equal(result.status, 1);
  assert.match(result.stderr, /is not the merged commit/u);
  assert.deepEqual(state(), EVERYTHING);
});

test("a local branch that lacks the last commits is forwarded, with and without a worktree", (context) => {
  for (const checkedOut of [true, false]) {
    const { checkout, clean, git, state, worktree } = sandbox(context);
    git(worktree, "reset", "--quiet", "--hard", "HEAD~1");
    if (!checkedOut) {
      git(checkout, "worktree", "remove", worktree);
    }
    const result = clean();
    assert.equal(result.status, 0, result.all);
    assert.deepEqual(state(), NOTHING);
  }
});

test("a worktree with a changed or an untracked file, or a locked one, stops everything after it", (context) => {
  const untracked = ({ worktree }) => writeFileSync(path.join(worktree, "note.txt"), "note\n");
  const spoil = {
    changed: ({ worktree }) => writeFileSync(path.join(worktree, "first.txt"), "changed\n"),
    locked: ({ checkout, git, worktree }) => git(checkout, "worktree", "lock", worktree),
    "another worktree inside it": ({ checkout, git, worktree }) => {
      writeFileSync(path.join(checkout, ".git", "info", "exclude"), "inner/\n");
      git(checkout, "worktree", "add", "--quiet", "--detach", path.join(worktree, "inner"));
    },
    untracked,
    "untracked and hidden by the configuration": (place) => {
      place.git(place.checkout, "config", "status.showUntrackedFiles", "no");
      untracked(place);
    },
  };
  for (const [name, change] of Object.entries(spoil)) {
    const place = sandbox(context);
    change(place);
    const result = place.clean();
    assert.equal(result.status, 1, name);
    assert.match(result.stderr, /stays here, and nothing was deleted on GitHub[^]*fatal: |contains the worktree/u, name);
    assert.deepEqual(place.state(), EVERYTHING, name);
  }
});

test("it refuses to remove the worktree it runs in, and works from another one", (context) => {
  const { checkout, clean, git, state, worktree } = sandbox(context);
  const inside = clean(worktree);
  assert.equal(inside.status, 1);
  assert.match(inside.stderr, /runs inside/u);
  assert.deepEqual(state(), EVERYTHING);
  const other = `${worktree}-other`;
  git(checkout, "worktree", "add", "--quiet", "--detach", other);
  const result = clean(other);
  assert.equal(result.status, 0, result.all);
  assert.deepEqual(state(), NOTHING);
  assert.ok(existsSync(other));
});

test("a branch that the main worktree has checked out stays, with the way out", (context) => {
  const { checkout, clean, git, state, worktree } = sandbox(context);
  git(checkout, "worktree", "remove", worktree);
  git(checkout, "switch", "--quiet", BRANCH);
  const result = clean();
  assert.equal(result.status, 1);
  assert.match(result.stderr, /the main worktree [^]* Switch it to another branch/u);
  assert.deepEqual(state(), { ...EVERYTHING, worktree: false });
});

test("when origin does not fetch every branch, nothing is removed", (context) => {
  const { checkout, clean, git, state } = sandbox(context);
  git(checkout, "config", "remote.origin.fetch", "+refs/heads/main:refs/remotes/origin/main");
  const result = clean();
  assert.equal(result.status, 1);
  assert.match(result.stderr, /Nothing was removed: origin does not fetch every branch/u);
  assert.deepEqual(state(), EVERYTHING);
});

test("whatever Git is configured to do with tags, none is pushed or deleted", (context) => {
  for (const [name, value] of [
    ["push.followTags", "true"],
    ["fetch.pruneTags", "true"],
    ["remote.origin.pruneTags", "true"],
    ["remote.origin.fetch", "+refs/tags/*:refs/tags/*"],
  ]) {
    const { checkout, clean, git, state } = sandbox(context);
    git(checkout, "tag", "--annotate", "--message", "local", "v9.9.9", "origin/main");
    git(checkout, "config", "--add", name, value);
    const result = clean();
    assert.equal(result.status, 0, result.all);
    assert.deepEqual(state(), NOTHING, name);
    assert.equal(git(checkout, "tag"), "v9.9.9", name);
    assert.equal(git(checkout, "ls-remote", "--tags", "origin"), "", name);
  }
});

test("the remote-tracking refs of other branches and of pull requests stay", (context) => {
  const { checkout, clean, git, state } = sandbox(context);
  git(checkout, "config", "--add", "remote.origin.fetch", "+refs/pull/*/head:refs/remotes/origin/pr/*");
  git(checkout, "fetch", "--quiet", "origin");
  git(checkout, "update-ref", "refs/remotes/origin/gone", "main");
  const refs = () => git(checkout, "for-each-ref", "--format=%(refname:lstrip=3)", "refs/remotes/origin").split("\n");
  const before = refs();
  assert.ok(before.includes(`pr/${NUMBER}`));
  const result = clean();
  assert.equal(result.status, 0, result.all);
  assert.deepEqual(state(), NOTHING);
  assert.deepEqual(refs(), before.filter((ref) => ref !== BRANCH));
});

test("a worktree inside it whose folder is gone does not stop it", (context) => {
  const { checkout, clean, git, state, worktree } = sandbox(context);
  const inner = path.join(worktree, "inner");
  git(checkout, "worktree", "add", "--quiet", "--detach", inner);
  rmSync(inner, { recursive: true });
  const result = clean();
  assert.equal(result.status, 0, result.all);
  assert.deepEqual(state(), NOTHING);
});

test("without a remote called origin, it shows the error of Git", (context) => {
  const { checkout, clean, git } = sandbox(context);
  git(checkout, "remote", "rename", "origin", "upstream");
  const result = clean();
  assert.equal(result.status, 1);
  assert.match(result.stderr, /Nothing was removed[^]*fatal: 'origin' does not appear to be a git repository/u);
});

test("a tag and a branch named like the remote-tracking ref do not disturb it", (context) => {
  const { checkout, clean, git, state } = sandbox(context);
  git(checkout, "tag", `origin/${BRANCH}`, "main");
  git(checkout, "branch", `origin/${BRANCH}`, "main");
  const result = clean();
  assert.equal(result.status, 0, result.all);
  assert.deepEqual(state(), NOTHING);
});

test("when it stops, the remote-tracking ref shows the branch on GitHub", (context) => {
  const { answer, checkout, clean, commit, git, head, worktree } = sandbox(context);
  // A pull request from main, which has moved on since.
  answer({ headRefName: "main", headRefOid: head });
  const main = git(checkout, "rev-parse", "main");
  assert.equal(clean().status, 1);
  assert.equal(git(checkout, "rev-parse", "origin/main"), main);
  // A worktree that Git keeps, and a branch that moved on GitHub.
  answer({});
  writeFileSync(path.join(worktree, "note.txt"), "note\n");
  const moved = commit(checkout, "later.txt");
  git(checkout, "push", "--quiet", "--force", "origin", `HEAD:refs/heads/${BRANCH}`);
  assert.equal(clean().status, 1);
  assert.equal(git(checkout, "rev-parse", `origin/${BRANCH}`), moved);
});

test("every blocker is named when GitHub cannot be reached at the end", (context) => {
  // The words of a git call that fails.
  const { clean, state } = sandbox(context);
  for (const [offline, reasons] of [
    ["push +refs/heads/claude/work:refs/remotes/origin/claude/work", [/stays on GitHub: Git could not delete it/u, /origin\/claude\/work may be out of date/u]],
    ["refs/heads/claude/work", [/still there is not known/u, /origin\/claude\/work may be out of date/u]],
  ]) {
    const result = clean(undefined, { FAKE_OFFLINE: offline });
    assert.equal(result.status, 1);
    for (const reason of reasons) {
      assert.match(result.stderr, reason);
    }
  }
  assert.deepEqual(state(), { ...EVERYTHING, local: false, worktree: false });
  assert.equal(clean().status, 0);
  assert.deepEqual(state(), NOTHING);
});

test("a branch that moved on GitHub after the merge stays there", (context) => {
  const { checkout, clean, commit, git, state } = sandbox(context);
  const moved = commit(checkout, "later.txt");
  git(checkout, "push", "--quiet", "--force", "origin", `HEAD:refs/heads/${BRANCH}`);
  const result = clean();
  assert.equal(result.status, 1);
  assert.match(result.stderr, /stays on GitHub: it no longer stands at the merged commit/u);
  assert.deepEqual(state(), { ...NOTHING, remote: true, tracking: true });
  assert.equal(git(checkout, "rev-parse", `origin/${BRANCH}`), moved);
});

test("it works without a local branch, and when the branch is already gone on GitHub", (context) => {
  const withoutLocal = sandbox(context);
  withoutLocal.git(withoutLocal.checkout, "worktree", "remove", withoutLocal.worktree);
  withoutLocal.git(withoutLocal.checkout, "update-ref", "-d", `refs/heads/${BRANCH}`);
  assert.equal(withoutLocal.clean().status, 0);
  assert.deepEqual(withoutLocal.state(), NOTHING);

  const withoutRemote = sandbox(context);
  withoutRemote.git(withoutRemote.checkout, "push", "--quiet", "origin", "--delete", BRANCH);
  const result = withoutRemote.clean();
  assert.equal(result.status, 0, result.all);
  assert.match(result.stdout, /already gone on GitHub/u);
  assert.deepEqual(withoutRemote.state(), NOTHING);
});
