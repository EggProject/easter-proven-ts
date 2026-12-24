#!/usr/bin/env node
// Removes what a merged pull request leaves behind: the worktrees of its branch, the local branch, the branch on GitHub and its remote-tracking ref. It never forces: whatever Git refuses to remove stays, and the output names it.
import { realpathSync } from "node:fs";
import path from "node:path";
import { parseArgs } from "node:util";
import { spawnSync } from "node:child_process";

const USAGE = `usage: node scripts/clean-merged.mjs --repo <owner>/<repository> <number>
  <number>  the merged pull request whose branch and worktrees are removed
  --repo    the repository of the pull request on GitHub
  --help    show this help
Run it in a checkout of that repository, outside of the worktree that is to be removed. The remote is origin, and it fetches every branch, as after git clone.
Exit codes: 0 everything is removed, 1 something was left in place and the output says why, 2 usage error.`;

const STOPPED = 1;
const USAGE_ERROR = 2;
// What git clone sets for origin.
const EVERY_BRANCH = "+refs/heads/*:refs/remotes/origin/*";

/** Something that has to stay in place, with its reason. */
class BlockerError extends Error {}

/** Arguments that name no pull request. */
class UsageError extends Error {}

// The answers of Git are matched, so they have to be in English.
const environment = { ...process.env, LC_ALL: "C" };

/**
 * Runs a program and returns its exit status and output.
 * @param {string} program - The program.
 * @param {readonly string[]} programArguments - Its arguments.
 * @returns {{ status: number, output: string, message: string }} The status, the standard output and, for messages, both streams.
 */
const run = (program, programArguments) => {
  const result = spawnSync(program, programArguments, { encoding: "utf8", env: environment });
  if (result.error) {
    throw new Error(`${program} cannot start: ${result.error.message}`);
  }
  return {
    message: `${result.stdout}${result.stderr}`.trim(),
    output: result.stdout.trim(),
    status: result.status ?? STOPPED,
  };
};

/**
 * Runs a program that has to succeed.
 * @param {string} program - The program.
 * @param {readonly string[]} programArguments - Its arguments.
 * @param {string} consequence - What stays in place when it fails.
 * @returns {string} The standard output.
 */
const required = (program, programArguments, consequence) => {
  const result = run(program, programArguments);
  if (result.status !== 0) {
    throw new BlockerError(
      `${consequence}. ${program} ${programArguments.join(" ")} answered:\n${result.message}`,
    );
  }
  return result.output;
};

/**
 * The pull request and the repository, from the command line.
 * @returns {{ number: string, repository: string, help: boolean }} The input.
 */
const readArguments = () => {
  let parsed;
  try {
    parsed = parseArgs({
      allowPositionals: true,
      options: { help: { type: "boolean" }, repo: { type: "string" } },
    });
  } catch (error) {
    throw new UsageError(error.message);
  }
  const { positionals, values } = parsed;
  if (values.help) {
    return { help: true, number: "", repository: "" };
  }
  const [number, ...rest] = positionals;
  if (!/^[1-9]\d*$/u.test(number ?? "") || rest.length > 0) {
    throw new UsageError("give the number of one pull request");
  }
  if (!/^[^/\s]+\/[^/\s]+$/u.test(values.repo ?? "")) {
    throw new UsageError("--repo needs <owner>/<repository>");
  }
  return { help: false, number, repository: values.repo };
};

/**
 * Every worktree of the repository.
 * @param {string} checkout - The main worktree.
 * @returns {{ folder: string, isGone: boolean, reference: string | undefined }[]} Their folders, whether the folder is gone, and the ref each has checked out.
 */
const allWorktrees = (checkout) =>
  required("git", ["-C", checkout, "worktree", "list", "--porcelain", "-z"], "Nothing was removed")
    .split("\0\0")
    .map((record) => record.split("\0"))
    .map(([first, ...rest]) => ({
      folder: first.replace(/^worktree /u, ""),
      isGone: rest.some((field) => field.startsWith("prunable")),
      reference: rest.find((field) => field.startsWith("branch "))?.slice("branch ".length),
    }));

/**
 * The merged pull request, when its branch may be removed.
 * @param {string} repository - The repository on GitHub.
 * @param {string} number - The number of the pull request.
 * @returns {{ branch: string, head: string }} Its branch and the commit that was merged.
 */
const mergedPullRequest = (repository, number) => {
  const fields = "headRefName,headRefOid,isCrossRepository,state";
  const answer = required(
    "gh",
    ["pr", "view", number, "--repo", repository, "--json", fields],
    "Nothing was removed",
  );
  const { headRefName: branch, headRefOid: head, isCrossRepository, state } = JSON.parse(answer);
  if (state !== "MERGED") {
    throw new BlockerError(`Nothing was removed: pull request ${number} is ${state}, not MERGED.`);
  }
  // The branch of a fork can have any name, also the name of a branch of this repository.
  if (isCrossRepository) {
    throw new BlockerError(
      `Nothing was removed: pull request ${number} comes from a fork, so its branch is not in this repository.`,
    );
  }
  return { branch, head };
};

/**
 * Brings the local branch to the merged commit when it only lacks the last commits, and stops when it holds anything else.
 * @param {string} checkout - The main worktree.
 * @param {{ branch: string, head: string, number: string }} merged - The merged pull request.
 * @param {readonly string[]} worktrees - The worktrees that have the branch checked out.
 */
const requireMergedBranch = (checkout, { branch, head, number }, worktrees) => {
  const localHead = () =>
    required("git", ["-C", checkout, "rev-parse", `refs/heads/${branch}`], "Nothing was removed");
  if (localHead() === head) {
    return;
  }
  const [worktree] = worktrees;
  const forward = worktree
    ? run("git", ["-C", worktree, "merge", "--ff-only", head])
    : run("git", ["-C", checkout, "fetch", "origin", `refs/pull/${number}/head:refs/heads/${branch}`]);
  if (localHead() !== head) {
    throw new BlockerError(
      `Nothing was removed: the local branch ${branch} is not the merged commit ${head}, and Git cannot fast-forward it:\n${forward.message}`,
    );
  }
};

/**
 * Removes the worktrees and the local branch. It stops at the first refusal of Git, before the branch is deleted.
 * @param {string} checkout - The main worktree.
 * @param {{ branch: string, head: string, number: string }} merged - The merged pull request.
 */
const removeLocal = (checkout, merged) => {
  const { branch } = merged;
  const reference = `refs/heads/${branch}`;
  if (run("git", ["-C", checkout, "show-ref", "--verify", "--quiet", reference]).status !== 0) {
    console.log(`no local branch ${branch}`);
    return;
  }
  const everyWorktree = allWorktrees(checkout);
  const worktrees = everyWorktree.filter((worktree) => worktree.reference === reference).map(({ folder }) => folder);
  if (worktrees.includes(checkout)) {
    throw new BlockerError(
      `Nothing was removed: the main worktree ${checkout} has the branch ${branch} checked out, and Git never removes the main worktree. Switch it to another branch, then run this again.`,
    );
  }
  const directory = `${realpathSync(process.cwd())}${path.sep}`;
  const current = worktrees.find((worktree) => directory.startsWith(`${worktree}${path.sep}`));
  if (current) {
    throw new BlockerError(
      `Nothing was removed: this command runs inside ${current}, which is to be removed. Run it in another checkout.`,
    );
  }
  // Git removes it together with the outer one, without a word, when a rule of .gitignore hides it.
  for (const worktree of worktrees) {
    const inner = everyWorktree.find(({ folder, isGone }) => !isGone && folder.startsWith(`${worktree}/`));
    if (inner) {
      throw new BlockerError(
        `Nothing was removed: the worktree ${worktree} contains the worktree ${inner.folder}. Move that one with git worktree move, then run this again.`,
      );
    }
  }
  requireMergedBranch(checkout, merged, worktrees);
  // git branch -d compares a branch with the ref it follows, and after a squash merge only the own remote-tracking ref holds its commits. The ref can be stale or gone, so it is set to the merged commit. The full name is not ambiguous when a tag or a branch is called origin/<branch>.
  const tracking = `refs/remotes/origin/${branch}`;
  required("git", ["-C", checkout, "update-ref", tracking, merged.head], "Nothing was removed");
  required("git", ["-C", checkout, "branch", `--set-upstream-to=${tracking}`, branch], "Nothing was removed");
  const kept = `The branch ${branch} stays here, and nothing was deleted on GitHub`;
  for (const worktree of worktrees) {
    // With status.showUntrackedFiles=no in a configuration of Git, it would not see an untracked file and delete it.
    const showUntracked = ["-c", "status.showUntrackedFiles=normal"];
    required("git", [...showUntracked, "-C", checkout, "worktree", "remove", worktree], kept);
    console.log(`removed the worktree ${worktree}`);
  }
  required("git", ["-C", checkout, "branch", "-d", branch], kept);
  console.log(`removed the local branch ${branch}`);
};

/**
 * Lets the remote-tracking ref of the branch show what GitHub has. It names this one ref, because git fetch --prune can also delete local tags and the refs of pull requests, as Git is configured.
 * @param {string} checkout - The main worktree.
 * @param {string} branch - The branch.
 */
const refreshTracking = (checkout, branch) => {
  const reference = `refs/heads/${branch}`;
  const tracking = `refs/remotes/origin/${branch}`;
  const outdated = `${tracking} may be out of date`;
  if (required("git", ["-C", checkout, "ls-remote", "origin", reference], outdated) === "") {
    required("git", ["-C", checkout, "update-ref", "-d", tracking], outdated);
    return;
  }
  required("git", ["-C", checkout, "fetch", "origin", `+${reference}:${tracking}`], outdated);
};

/**
 * Deletes the branch on GitHub, only while it stands at the merged commit.
 * @param {string} checkout - The main worktree.
 * @param {{ branch: string, head: string }} merged - The merged pull request.
 */
const removeRemote = (checkout, { branch, head }) => {
  const reference = `refs/heads/${branch}`;
  const unknown = `Nothing was deleted on GitHub, and whether the branch ${branch} is still there is not known`;
  if (required("git", ["-C", checkout, "ls-remote", "origin", reference], unknown) === "") {
    console.log(`the branch ${branch} is already gone on GitHub`);
    return;
  }
  // The lease forces nothing: it makes Git refuse when somebody pushed after the merge, also after the question above.
  const lease = `--force-with-lease=${reference}:${head}`;
  // With push.followTags in a configuration of Git, it would push local tags too, and a pushed tag stays for ever.
  const deletion = run("git", ["-C", checkout, "push", "--no-follow-tags", "origin", "--delete", lease, reference]);
  if (deletion.status === 0) {
    console.log(`removed the branch ${branch} on GitHub`);
    return;
  }
  const reason = deletion.message.includes("stale info")
    ? `it no longer stands at the merged commit ${head}, so it holds other work`
    : "Git could not delete it";
  throw new BlockerError(`The branch ${branch} stays on GitHub: ${reason}. Git answered:\n${deletion.message}`);
};

const main = () => {
  const { help, number, repository } = readArguments();
  if (help) {
    console.log(USAGE);
    return;
  }
  const { branch, head } = mergedPullRequest(repository, number);
  // The first record is the main worktree. It stays, also when the command runs in a linked one.
  const [checkout] = required("git", ["worktree", "list", "--porcelain", "-z"], "Nothing was removed")
    .split("\0")
    .map((field) => field.replace(/^worktree /u, ""));
  const source = `refs/pull/${number}/head`;
  const [found] = required("git", ["-C", checkout, "ls-remote", "origin", source], "Nothing was removed").split("\t");
  if (found !== head) {
    throw new BlockerError(
      `Nothing was removed: origin has ${found || "nothing"} for pull request ${number}, GitHub names ${head}. Is origin the repository ${repository}?`,
    );
  }
  const fetched = run("git", ["-C", checkout, "config", "--get-all", "remote.origin.fetch"]).output.split("\n");
  if (!fetched.includes(EVERY_BRANCH)) {
    throw new BlockerError(
      `Nothing was removed: origin does not fetch every branch into refs/remotes/origin. Run git remote set-branches origin "*", then run this again.`,
    );
  }
  required("git", ["-C", checkout, "fetch", "origin", source], "Nothing was removed");
  const blockers = [];
  // The second step also runs after a blocker, because the first one can set the remote-tracking ref to the merged commit.
  for (const step of [
    () => {
      removeLocal(checkout, { branch, head, number });
      removeRemote(checkout, { branch, head });
    },
    () => refreshTracking(checkout, branch),
  ]) {
    try {
      step();
    } catch (error) {
      if (!(error instanceof BlockerError)) {
        throw error;
      }
      blockers.push(error.message);
    }
  }
  if (blockers.length > 0) {
    throw new BlockerError(blockers.join("\n"));
  }
};

try {
  main();
} catch (error) {
  if (error instanceof UsageError) {
    console.error(`${error.message}\n${USAGE}`);
    process.exitCode = USAGE_ERROR;
  } else if (error instanceof BlockerError) {
    console.error(error.message);
    process.exitCode = STOPPED;
  } else {
    throw error;
  }
}
