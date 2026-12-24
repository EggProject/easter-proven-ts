// Tests of the places that run scripts/home-folder-check.mjs: the steps of the workflows, which run here as on GitHub. tests/home-folder-hooks.test.mjs tests the hooks.
import {
  EMPTY_LENGTH,
  EXECUTABLE_MODE,
  REPOSITORY_ROOT,
  SCRIPTS_PATH,
  SUCCESS,
  WORKFLOWS_PATH,
} from "#scripts/settings.mjs";
import {
  ENVIRONMENT,
  FOUND,
  NOT_CHECKED,
  PERSON,
  SECRET,
  commit,
  withRepository,
} from "./home-folder-repository.mjs";
import { readFile, symlink, writeFile } from "node:fs/promises";
import { runStep, stepsOf } from "./release-history.mjs";
import assert from "node:assert/strict";
import { parse } from "yaml";
import path from "node:path";
import { test } from "node:test";
import { withDirectory } from "./setup-fakes.mjs";

/**
 * What a command printed, and its exit status.
 * @typedef {import("#scripts/child-process.mjs").CapturedRun} CapturedRun
 */

/**
 * The workflow text, as far as the tests read it.
 * @typedef {{ readonly on: unknown, readonly permissions: unknown, readonly jobs: { readonly text: { readonly permissions: unknown, readonly steps: readonly import("./release-history.mjs").WorkflowStep[] } } }} TextWorkflow
 */

// Answers as GitHub does: what the call asks for of the title and the description of the pull request 17, and what a person may do. It logs every call.
const FAKE_GH = `#!/bin/sh
echo "$*" >>"$FAKE_CALLS"
case "$*" in
  *"pulls/17 --jq .title, .body") printf '%s\\n' "$FAKE_TITLE" "$FAKE_DESCRIPTION" ;;
  *"pulls/17 --jq .title") printf '%s\\n' "$FAKE_TITLE" ;;
  *"pulls/17 --jq .body") printf '%s\\n' "$FAKE_DESCRIPTION" ;;
  *collaborators/administrator/permission*) echo admin ;;
  *collaborators/writer/permission*) echo write ;;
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
 * The expression that reads a value of the text an event has brought. The event of a comment has its issue too, so the comment stands first.
 * @param {string} name - The value.
 * @returns {string} The expression.
 */
const firstOf = (name) => {
  const values = ["comment", "review", "issue"].map((text) => `github.event.${text}.${name}`);
  return expression(values.join(" || "));
};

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
 * @param {string} title - The title.
 * @param {string} description - The description.
 * @returns {Promise<CapturedRun>} What it prints and its exit status.
 */
const runTitle = async (title, description) => {
  const variables = { FAKE_DESCRIPTION: description, FAKE_TITLE: title, NUMBER: "17" };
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
  const runs = await Promise.all([
    runTitle(SECRET, "text"),
    runTitle("title", SECRET),
    runTitle("title", "text"),
  ]);
  assert.deepEqual(
    runs.map(({ status }) => status),
    [FOUND, FOUND, SUCCESS],
  );
});

await test("the workflow title starts for every new and edited pull request", async () => {
  const workflow = /** @type {{ readonly on: unknown }} */ (
    parse(await readFile(path.join(WORKFLOWS_PATH, "title.yml"), "utf8"))
  );
  assert.deepEqual(workflow.on, {
    pull_request: { types: ["opened", "edited", "synchronize", "reopened", "ready_for_review"] },
  });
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

await test("the workflow text starts for every new and edited text, runs the script of the default branch, and reads each value from every kind of event", async () => {
  const workflow = /** @type {TextWorkflow} */ (
    parse(await readFile(path.join(WORKFLOWS_PATH, "text.yml"), "utf8"))
  );
  assert.deepEqual(workflow.on, {
    issue_comment: { types: ["created", "edited"] },
    issues: { types: ["opened", "edited"] },
    pull_request_review: { types: ["submitted", "edited"] },
    pull_request_review_comment: { types: ["created", "edited"] },
  });
  assert.deepEqual(workflow.permissions, {});
  assert.deepEqual(workflow.jobs.text.permissions, {
    contents: "read",
    issues: "write",
    "pull-requests": "write",
  });
  const [checkout, , step] = workflow.jobs.text.steps;
  assert.deepEqual(Object.entries(checkout.with ?? {}), [
    ["persist-credentials", false],
    ["ref", expression("github.event.repository.default_branch")],
  ]);
  assert.equal(step.name, TEXT_STEP);
  // Neither if nor continue-on-error: the step always runs, and its failure is the failure of the run. tests/scripts.test.mjs tests this for ci.yml and title.yml.
  assert.deepEqual(Object.keys(step), ["name", "env", "run"]);
  assert.deepEqual(Object.keys(workflow.jobs.text), [
    "runs-on",
    "timeout-minutes",
    "permissions",
    "steps",
  ]);
  assert.deepEqual(step.env, {
    ADDRESS: firstOf("html_url"),
    ASSOCIATION: firstOf("author_association"),
    AUTHOR: firstOf("user.login"),
    GH_TOKEN: expression("github.token"),
    NUMBER: expression("github.event.issue.number || github.event.pull_request.number"),
  });
});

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

await test("the workflow text checks a member who can only read, and whoever can write", async () => {
  const event = { comment: { body: SECRET } };
  const runs = await Promise.all([
    runText({ association: "MEMBER", author: "stranger" }, event),
    runText({ association: "OWNER", author: "stranger" }, event),
    runText({ author: "administrator" }, event),
    runText({ author: "writer" }, event),
  ]);
  assert.deepEqual(
    runs.map(({ status }) => status),
    [FOUND, FOUND, FOUND, FOUND],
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
