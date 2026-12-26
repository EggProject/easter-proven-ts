// The repository the release tests work on: a remote and a checkout without the network, and the steps of the workflows, which run in it the way GitHub runs them. Git, semantic-release and commitlint are the real programs; tests/fake-github.mjs stands in for GitHub.
import {
  EMPTY_LENGTH,
  EXECUTABLE_MODE,
  REPOSITORY_ADDRESS,
  REPOSITORY_ROOT,
  SCRIPTS_PATH,
  SUCCESS,
  WORKFLOWS_PATH,
} from "#scripts/settings.mjs";
import { FAKE_GH, REPOSITORY_NAME, startGitHub } from "./fake-github.mjs";
import { copyFile, mkdir, readFile, symlink, writeFile } from "node:fs/promises";
import assert from "node:assert/strict";
import { parse } from "yaml";
import path from "node:path";
import { runCaptured } from "#scripts/child-process.mjs";
import { withDirectory } from "./setup-fakes.mjs";

/**
 * A step of a workflow, as far as the tests read it.
 * @typedef {{ readonly name?: string, readonly run?: string, readonly env?: Readonly<Record<string, string>>, readonly with?: Readonly<Record<string, unknown>> }} WorkflowStep
 */

/**
 * The variables of a process.
 * @typedef {Readonly<Record<string, string | undefined>>} Environment
 */

/**
 * What a test starts from: the released version, the messages of the commits after it, the version that has a tag but no release, and the messages of the commits after this tag.
 * @typedef {{ readonly released: string, readonly messages: readonly string[], readonly tagged?: string, readonly later?: readonly string[] }} History
 */

/**
 * A repository: the directory with its parts, the variables of the processes that work on it, and its GitHub.
 * @typedef {{ readonly directory: string, readonly environment: Environment, readonly gitHub: import("./fake-github.mjs").GitHub }} Repository
 */

const INSTALL_STEP = "Install the release tools";
const CHECKOUT = "checkout";
const REMOTE = "remote.git";
const PROGRAMS = "programs";
const TOKEN = "fake-token";
const CONFIGURATION = ".releaserc.json";

// Refuses every push to main, as the ruleset does.
const UPDATE_HOOK = `#!/bin/sh
[ "$1" != refs/heads/main ]
`;

/**
 * Reads the steps of a job of a workflow.
 * @param {string} name - The workflow, which its file is named after.
 * @param {string} [job] - The job; the only one of a workflow has the name of the workflow.
 * @returns {Promise<readonly WorkflowStep[]>} The steps.
 */
const stepsOf = async (name, job = name) => {
  const source = await readFile(path.join(WORKFLOWS_PATH, `${name}.yml`), "utf8");
  const { jobs } =
    /** @type {{ jobs: Readonly<Record<string, { steps: readonly WorkflowStep[] }>> }} */ (
      parse(source)
    );
  return jobs[job].steps;
};

/**
 * Runs a step of a workflow the way GitHub does.
 * @param {string} workflow - The workflow.
 * @param {string} name - The name of the step.
 * @param {{ readonly directory: string, readonly environment: Environment, readonly job?: string }} options - Where it runs, and its job when this is not named after the workflow.
 * @returns {Promise<{ readonly output: string, readonly status: number }>} What it prints and its exit status.
 */
const runStep = async (workflow, name, options) => {
  const steps = await stepsOf(workflow, options.job);
  const script = steps.find((step) => step.name === name)?.run ?? "";
  assert.notEqual(script, "", `${workflow} has no step ${name}`);
  // For a command whose input is a socket, as from Node.js, bash reads the settings of the person, because it takes itself for one that a remote shell started. GitHub hands over a file, for which it does not.
  const result = await runCaptured("bash", ["--norc", "-e", "-c", script], options);
  return result;
};

/**
 * The variables of the processes: no configuration of the machine, the directory of the remote in place of its address, and what GitHub sets in a run. semantic-release adds the token to the address when the plain one refuses its push.
 * @param {string} directory - The directory of the repository.
 * @param {string} gitHubAddress - The address of the interface of GitHub.
 * @returns {Environment} The variables.
 */
const variablesOf = (directory, gitHubAddress) => {
  const { host, pathname } = new URL(REPOSITORY_ADDRESS);
  return {
    FAKE_CALLS: path.join(directory, "calls"),
    FAKE_NOTES: path.join(directory, "notes"),
    FAKE_RELEASES: path.join(directory, "releases"),
    GITHUB_ACTION: "release",
    GITHUB_ACTIONS: "true",
    GITHUB_API_URL: gitHubAddress,
    GITHUB_REF: "refs/heads/main",
    GITHUB_REPOSITORY: REPOSITORY_NAME,
    GITHUB_TOKEN: TOKEN,
    GIT_AUTHOR_EMAIL: "test@example.invalid",
    GIT_AUTHOR_NAME: "Test",
    GIT_COMMITTER_EMAIL: "test@example.invalid",
    GIT_COMMITTER_NAME: "Test",
    GIT_CONFIG_COUNT: "2",
    GIT_CONFIG_GLOBAL: "/dev/null",
    GIT_CONFIG_KEY_0: `url.${path.join(directory, REMOTE)}.insteadOf`,
    GIT_CONFIG_KEY_1: `url.${path.join(directory, REMOTE)}.insteadOf`,
    GIT_CONFIG_NOSYSTEM: "1",
    GIT_CONFIG_VALUE_0: REPOSITORY_ADDRESS,
    GIT_CONFIG_VALUE_1: `https://x-access-token:${TOKEN}@${host}${pathname}`,
    HOME: directory,
    PATH: `${path.join(directory, PROGRAMS)}${path.delimiter}${process.env.PATH ?? ""}`,
    TMPDIR: directory,
  };
};

/**
 * Runs Git in the checkout of a repository.
 * @param {Repository} repository - The repository.
 * @param {readonly string[]} commandArguments - The arguments.
 * @returns {Promise<string>} What it prints.
 */
const git = async ({ directory, environment }, commandArguments) => {
  const options = { directory: path.join(directory, CHECKOUT), environment };
  const { output, status } = await runCaptured("git", commandArguments, options);
  assert.equal(status, SUCCESS, output);
  return output.trim();
};

/**
 * Commits messages without a change, one after the other.
 * @param {Repository} repository - The repository.
 * @param {readonly string[]} messages - The messages.
 * @returns {Promise<void>} When they are committed.
 */
const commit = async (repository, messages) => {
  if (messages.length === EMPTY_LENGTH) {
    return;
  }
  const [message, ...rest] = messages;
  await git(repository, ["commit", "--quiet", "--allow-empty", "--message", message]);
  await commit(repository, rest);
};

/**
 * Commits the history in the checkout, and pushes it to the remote.
 * @param {Repository} repository - The repository, without a commit.
 * @param {History} history - The history.
 * @returns {Promise<void>} When it is pushed.
 */
const writeHistory = async (repository, history) => {
  await git(repository, ["add", CONFIGURATION]);
  await git(repository, ["commit", "--quiet", "--message", `chore: start at ${history.released}`]);
  await git(repository, ["tag", `v${history.released}`]);
  await commit(repository, history.messages);
  if ("tagged" in history) {
    await git(repository, ["tag", `v${history.tagged}`]);
  }
  await commit(repository, history.later ?? []);
  await git(repository, ["push", "--quiet", "--tags", "origin", "main"]);
};

/**
 * Makes an empty remote, a checkout of it with the configuration and the scripts, and the fake programs.
 * @param {Repository} repository - The repository, whose directory is empty.
 * @returns {Promise<void>} When they are made.
 */
const makeParts = async ({ directory, environment }) => {
  const remote = path.join(directory, REMOTE);
  const checkout = path.join(directory, CHECKOUT);
  const program = path.join(directory, PROGRAMS, "gh");
  await mkdir(path.dirname(program));
  await writeFile(program, FAKE_GH, { mode: EXECUTABLE_MODE });
  const options = { directory, environment };
  await runCaptured("git", ["init", "--quiet", "--bare", "--initial-branch=main", remote], options);
  await runCaptured("git", ["clone", "--quiet", REPOSITORY_ADDRESS, checkout], options);
  await copyFile(path.join(REPOSITORY_ROOT, CONFIGURATION), path.join(checkout, CONFIGURATION));
  await symlink(SCRIPTS_PATH, path.join(checkout, "scripts"));
};

/**
 * Runs an action on a new repository and its GitHub, and deletes both.
 * @param {History} history - What the repository has.
 * @param {(repository: Repository) => Promise<void>} action - The action.
 * @returns {Promise<void>} When everything is deleted.
 */
const withRepository = async (history, action) => {
  await withDirectory(async (directory) => {
    using gitHub = await startGitHub();
    const repository = { directory, environment: variablesOf(directory, gitHub.address), gitHub };
    await makeParts(repository);
    await writeHistory(repository, history);
    const hook = path.join(directory, REMOTE, "hooks", "update");
    await writeFile(hook, UPDATE_HOOK, { mode: EXECUTABLE_MODE });
    await action(repository);
  });
};

/**
 * Runs a step of the workflow release in the checkout.
 * @param {Repository} repository - The repository.
 * @param {string} name - The name of the step.
 * @param {Environment} [variables] - Further variables.
 * @returns {Promise<{ readonly output: string, readonly status: number }>} What it prints and its exit status.
 */
const releaseStep = async ({ directory, environment }, name, variables = {}) => {
  const result = await runStep("release", name, {
    directory: path.join(directory, CHECKOUT),
    environment: { ...environment, ...variables },
  });
  return result;
};

export { INSTALL_STEP, git, releaseStep, runStep, stepsOf, withRepository };
