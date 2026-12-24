// Tests of the places that run scripts/home-folder-check.mjs: the steps of the workflows, which run here as on GitHub, and the hooks of lefthook.yml.
import {
  EMPTY_LENGTH,
  EXECUTABLE_MODE,
  REPOSITORY_ROOT,
  SCRIPTS_PATH,
  SUCCESS,
} from "#scripts/settings.mjs";
import {
  ENVIRONMENT,
  FOUND,
  NOT_CHECKED,
  PERSON,
  SECRET,
  commit,
  git,
  stage,
  withRepository,
} from "./home-folder-repository.mjs";
import { copyFile, readFile, symlink, writeFile } from "node:fs/promises";
import { runStep, stepsOf } from "./release-history.mjs";
import assert from "node:assert/strict";
import { parse } from "yaml";
import path from "node:path";
import { runCaptured } from "#scripts/child-process.mjs";
import { test } from "node:test";
import { withDirectory } from "./setup-fakes.mjs";

/**
 * What a command printed, and its exit status.
 * @typedef {import("#scripts/child-process.mjs").CapturedRun} CapturedRun
 */

// Answers as GitHub does: the title and the description of the pull request 17, and what the person "writer" and every other one may do. It logs every call.
const FAKE_GH = `#!/bin/sh
echo "$*" >>"$FAKE_CALLS"
case "$*" in
  *pulls/17*) printf '%s\\n' "$FAKE_TEXT" ;;
  *collaborators/writer/permission*) echo admin ;;
  *collaborators/unanswered/*) echo "gh: Server Error (HTTP 503)" >&2; exit 1 ;;
  *collaborators/*) echo read ;;
esac
`;

/**
 * Runs a step that asks GitHub.
 * @param {string} workflow - The workflow.
 * @param {string} name - The step.
 * @param {{ readonly event?: unknown, readonly variables: Readonly<Record<string, string>> }} input - The event and the variables of the step.
 * @returns {Promise<CapturedRun & { readonly calls: string }>} What it prints, its exit status, and what it asked GitHub.
 */
const runWithGitHub = async (workflow, name, { event, variables }) => {
  const result = await withDirectory(async (directory) => {
    const calls = path.join(directory, "calls");
    const eventFile = path.join(directory, "event.json");
    await writeFile(calls, "");
    await writeFile(eventFile, JSON.stringify(event ?? {}));
    await writeFile(path.join(directory, "gh"), FAKE_GH, { mode: EXECUTABLE_MODE });
    const { output, status } = await runStep(workflow, name, {
      directory: REPOSITORY_ROOT,
      environment: {
        ...ENVIRONMENT,
        FAKE_CALLS: calls,
        GITHUB_EVENT_PATH: eventFile,
        GITHUB_REPOSITORY: "owner/repository",
        PATH: [directory, path.dirname(process.execPath), ENVIRONMENT.PATH].join(path.delimiter),
        RUNNER_TEMP: directory,
        ...variables,
      },
    });
    return { calls: await readFile(calls, "utf8"), output, status };
  });
  assert.ok(!`${result.output}${result.calls}`.includes(PERSON), "the path is written again");
  return result;
};

const CONFIGURATION = path.join(REPOSITORY_ROOT, "lefthook.yml");
const RANGE_STEP = "Check every commit for the path of a home folder";
const TITLE_STEP = "Check the title and the description for the path of a home folder";
const TEXT_STEP = "Check the text of a member for the path of a home folder";

/**
 * An expression as a workflow writes it.
 * @param {string} text - The expression.
 * @returns {string} The expression in its brackets.
 */
const expression = (text) => ["$", "{{ ", text, " }}"].join("");

/**
 * Runs the step of the job format.
 * @param {string} directory - The repository.
 * @param {string} head - The last commit; the first one is base.
 * @returns {Promise<CapturedRun>} What it prints and its exit status.
 */
const runRange = async (directory, head) => {
  const environment = { ...ENVIRONMENT, BASE: "base", HEAD: head };
  const result = await runStep("ci", RANGE_STEP, { directory, environment, job: "format" });
  return result;
};

/**
 * Runs the step of the workflow title.
 * @param {string} text - The title and the description.
 * @returns {Promise<CapturedRun>} What it prints and its exit status.
 */
const runTitle = async (text) => {
  const variables = { FAKE_TEXT: text, NUMBER: "17" };
  const result = await runWithGitHub("title", TITLE_STEP, { variables });
  return result;
};

await test("the job format reads every commit of a pull request with its whole history", async () => {
  const steps = await stepsOf("ci", "format");
  const [checkout] = steps;
  const step = steps.find(({ name }) => name === RANGE_STEP);
  assert.equal(checkout.with?.["fetch-depth"], EMPTY_LENGTH);
  // Not the commit that GitHub makes of the pull request and main, whose parents the range would name in another order.
  assert.deepEqual(step?.env, {
    BASE: expression("github.event_name == 'push' && github.event.before || 'origin/main'"),
    HEAD: expression("github.event.pull_request.head.sha || github.sha"),
  });
  await withRepository(async (directory) => {
    await commit(directory, SECRET);
    await symlink(SCRIPTS_PATH, path.join(directory, "scripts"));
    const [found, clean] = await Promise.all([
      runRange(directory, "HEAD"),
      runRange(directory, "base"),
    ]);
    assert.equal(found.status, FOUND, found.output);
    assert.equal(clean.status, SUCCESS, clean.output);
  });
});

await test("the job title refuses the path in the title or in the description", async () => {
  const [found, clean] = await Promise.all([runTitle(`title\n${SECRET}`), runTitle("title\ntext")]);
  assert.equal(found.status, FOUND, found.output);
  assert.equal(clean.status, SUCCESS, clean.output);
});

/**
 * Runs the workflow for a text.
 * @param {{ readonly association?: string, readonly author: string }} person - Who wrote it, and what the event calls this person.
 * @param {unknown} event - The event.
 * @returns {Promise<CapturedRun & { readonly calls: string }>} What it prints, its exit status, and what it asked GitHub.
 */
const runText = async ({ association = "CONTRIBUTOR", author }, event) => {
  const result = await runWithGitHub("text", TEXT_STEP, {
    event,
    variables: {
      ADDRESS: "https://example.invalid/comment",
      ASSOCIATION: association,
      AUTHOR: author,
      NUMBER: "5",
    },
  });
  return result;
};

await test("the workflow text marks the issue of a member's text with the path", async (context) => {
  const events = {
    comment: { comment: { body: SECRET }, issue: { body: "clean", title: "clean" } },
    issue: { issue: { body: SECRET, title: "clean" } },
    review: { review: { body: SECRET } },
    title: { issue: { title: SECRET } },
  };
  await Promise.all(
    Object.entries(events).map(async ([name, event]) => {
      await context.test(name, async () => {
        const { calls, output, status } = await runText({ author: "writer" }, event);
        assert.equal(status, FOUND, output);
        assert.match(calls, /issues\/5\/labels .*path-leak/u);
        assert.match(calls, /issues\/5\/comments .*https:\/\/example\.invalid\/comment/u);
      });
    }),
  );
});

await test("the workflow text checks a member who can only read", async () => {
  const event = { comment: { body: SECRET } };
  const runs = await Promise.all(
    ["MEMBER", "OWNER"].map(async (association) =>
      runText({ association, author: "stranger" }, event),
    ),
  );
  assert.deepEqual(
    runs.map(({ status }) => status),
    [FOUND, FOUND],
  );
});

await test("the workflow text writes nothing about a clean text, a stranger's text and an older text", async () => {
  const older = { comment: { body: "clean" }, issue: { body: SECRET, title: SECRET } };
  const runs = await Promise.all([
    runText({ author: "writer" }, older),
    runText({ author: "stranger" }, { comment: { body: SECRET } }),
  ]);
  for (const { calls, output, status } of runs) {
    assert.equal(status, SUCCESS, output);
    assert.doesNotMatch(calls, /labels|comments/u);
  }
});

await test("the workflow text fails without a mark when it cannot check", async () => {
  const runs = await Promise.all([
    runText({ author: "unanswered" }, { comment: { body: "clean" } }),
    runText({ author: "writer" }, {}),
  ]);
  for (const { calls, output, status } of runs) {
    assert.equal(status, NOT_CHECKED, output);
    assert.doesNotMatch(calls, /labels|comments/u);
  }
});

/**
 * Installs the hooks of lefthook.yml in a repository.
 * @param {string} directory - The repository.
 * @returns {Promise<(commandArguments: readonly string[]) => Promise<CapturedRun>>} Commits with the hooks.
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
    const result = await runCaptured("git", ["commit", ...commandArguments], options);
    return result;
  };
};

await test("the hooks of lefthook stop a commit with the path in a file or in the message", async () => {
  await withRepository(async (directory) => {
    const run = await installHooks(directory);
    await stage(directory, {});
    const clean = await run(["--message", "clean"]);
    assert.equal(clean.status, SUCCESS, clean.output);
    const message = await run(["--allow-empty", "--message", SECRET]);
    assert.match(message.output, /home folder in text 1, line 1/u);
    await stage(directory, { "kept.txt": SECRET });
    const file = await run(["--message", "clean"]);
    assert.match(file.output, /home folder in "kept\.txt"/u);
    assert.equal(await git(directory, ["rev-list", "--count", "base..HEAD"]), "1");
  });
});

await test("a missing lefthook stops the commit", async () => {
  const configuration = /** @type {Readonly<Record<string, unknown>>} */ (
    parse(await readFile(CONFIGURATION, "utf8"))
  );
  assert.equal(configuration.assert_lefthook_installed, true);
});
