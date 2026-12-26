// What the tests of the workflows that check a text on GitHub share: a fake of the program gh, the run of a step that asks GitHub, and the reading of a workflow.
import {
  COMMAND_FAILED,
  EXECUTABLE_MODE,
  REPOSITORY_ROOT,
  WORKFLOWS_PATH,
} from "#scripts/settings.mjs";
import { ENVIRONMENT, PERSON } from "./home-folder-repository.mjs";
import { readFile, writeFile } from "node:fs/promises";
import assert from "node:assert/strict";
import { parse } from "yaml";
import path from "node:path";
import { runStep } from "./release-history.mjs";
import { withDirectory } from "./setup-fakes.mjs";

/**
 * What a command printed, and its exit status.
 * @typedef {import("#scripts/child-process.mjs").CapturedRun} CapturedRun
 */

/**
 * A workflow with one job, which is named after it, as far as the tests read it.
 * @typedef {{ readonly on: Readonly<Record<string, unknown>>, readonly permissions: unknown, readonly jobs: Readonly<Record<string, { readonly permissions: unknown, readonly steps: readonly import("./release-history.mjs").WorkflowStep[] }>> }} Workflow
 */

// Answers as GitHub does: what the call asks for of the title and the description of the pull request 17, the reviews, all reviews of one pull request and the review comments when the call asks for every page, the comments of an issue and its text. It logs every call, and the call that has the text FAKE_OUTAGE fails.
const FAKE_GH = `#!/bin/sh
echo "$*" >>"$FAKE_CALLS"
case "$*" in
  *"\${FAKE_OUTAGE:-no outage}"*)
    echo "HTTP 503" >&2
    exit 1
    ;;
  "api graphql --paginate "*) printf '%s\\n' "$FAKE_REVIEWS" ;;
  "api --paginate repos/owner/repository/pulls/comments?"*) printf '%s\\n' "$FAKE_COMMENTS" ;;
  "api --paginate repos/owner/repository/pulls/"*"/reviews?per_page=100")
    pull_request="https://example.invalid/\${3%/reviews*}"
    printf '%s\\n' "$FAKE_ALL_REVIEWS" | jq --arg address "$pull_request" 'map(select(.pull_request_url == $address))'
    ;;
  "api --paginate "*"/comments?per_page=100 --jq "*)
    for filter; do :; done
    printf '%s\\n' "$FAKE_CONVERSATION" | jq --raw-output "$filter"
    ;;
  *"pulls/17 --jq .title, .body") printf '%s\\n' "$FAKE_TITLE" "$FAKE_DESCRIPTION" ;;
  *"pulls/17 --jq .title") printf '%s\\n' "$FAKE_TITLE" ;;
  *"/issues/"*" --jq .body | @json") printf '%s' "$FAKE_ISSUE" | jq --raw-input --slurp . --compact-output ;;
  *"pulls/17 --jq .body") printf '%s\\n' "$FAKE_DESCRIPTION" ;;
esac
`;

/**
 * Runs a step that asks GitHub.
 * @param {string} workflow - The workflow.
 * @param {string} name - The step.
 * @param {{ readonly directory?: string, readonly event?: unknown, readonly variables: Readonly<Record<string, string>> }} input - The checkout, which is this repository unless it is named, the event and the variables of the step.
 * @returns {Promise<CapturedRun & { readonly calls: string }>} What it prints, its exit status, and what it asked GitHub.
 */
const runWithGitHub = async (workflow, name, input) => {
  const { directory: checkout = REPOSITORY_ROOT, event, variables } = input;
  const result = await withDirectory(async (directory) => {
    const calls = path.join(directory, "calls");
    const eventFile = path.join(directory, "event.json");
    await writeFile(calls, "");
    await writeFile(eventFile, JSON.stringify(event ?? {}));
    await writeFile(path.join(directory, "gh"), FAKE_GH, { mode: EXECUTABLE_MODE });
    // Settings for bash that would end the step before it checks anything: no step may read them.
    await writeFile(path.join(directory, ".bashrc"), `exit ${String(COMMAND_FAILED)}\n`);
    const { output, status } = await runStep(workflow, name, {
      directory: checkout,
      environment: {
        ...ENVIRONMENT,
        FAKE_CALLS: calls,
        GITHUB_EVENT_PATH: eventFile,
        GITHUB_REPOSITORY: "owner/repository",
        GITHUB_WORKSPACE: REPOSITORY_ROOT,
        HOME: directory,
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

/**
 * An expression as a workflow writes it.
 * @param {string} text - The expression.
 * @returns {string} The expression in its brackets.
 */
const expression = (text) => ["$", "{{ ", text, " }}"].join("");

/**
 * Reads a workflow.
 * @param {string} name - The workflow, which its file is named after.
 * @returns {Promise<Workflow>} The workflow.
 */
const readWorkflow = async (name) => {
  const source = await readFile(path.join(WORKFLOWS_PATH, `${name}.yml`), "utf8");
  return /** @type {Workflow} */ (parse(source));
};

export { expression, readWorkflow, runWithGitHub };
