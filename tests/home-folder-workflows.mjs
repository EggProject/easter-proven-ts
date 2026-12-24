// What the tests of the workflows that look for the path of a home folder share: a fake of the program gh, the run of a step that asks GitHub, and the workflow text.
import { ENVIRONMENT, PERSON } from "./home-folder-repository.mjs";
import { EXECUTABLE_MODE, REPOSITORY_ROOT, WORKFLOWS_PATH } from "#scripts/settings.mjs";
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
 * The workflow text, as far as the tests read it.
 * @typedef {{ readonly on: Readonly<Record<string, unknown>>, readonly permissions: unknown, readonly env: Readonly<Record<string, string>>, readonly jobs: Readonly<Record<"reviews" | "text", { readonly if: string, readonly permissions: unknown, readonly steps: readonly import("./release-history.mjs").WorkflowStep[] }>> }} TextWorkflow
 */

// Answers as GitHub does: what the call asks for of the title and the description of the pull request 17, the reviews and the review comments when the call asks for every page, and the labels of an issue. It logs every call, and the call that has the text FAKE_OUTAGE fails.
const FAKE_GH = `#!/bin/sh
echo "$*" >>"$FAKE_CALLS"
case "$*" in
  *"\${FAKE_OUTAGE:-no outage}"*)
    echo "HTTP 503" >&2
    exit 1
    ;;
  "api graphql --paginate "*) printf '%s\\n' "$FAKE_REVIEWS" ;;
  "api --paginate repos/owner/repository/pulls/comments?"*) printf '%s\\n' "$FAKE_COMMENTS" ;;
  *"/labels?per_page=100 --jq "*)
    for filter; do :; done
    printf '%s\\n' "$FAKE_LABELS" | jq "$filter"
    ;;
  *"pulls/17 --jq .title, .body") printf '%s\\n' "$FAKE_TITLE" "$FAKE_DESCRIPTION" ;;
  *"pulls/17 --jq .title") printf '%s\\n' "$FAKE_TITLE" ;;
  *"pulls/17 --jq .body") printf '%s\\n' "$FAKE_DESCRIPTION" ;;
esac
`;

/**
 * Runs a step that asks GitHub.
 * @param {string} workflow - The workflow.
 * @param {string} name - The step.
 * @param {{ readonly event?: unknown, readonly job?: string, readonly variables: Readonly<Record<string, string>> }} input - The event, the job when it is not named after the workflow, and the variables of the step.
 * @returns {Promise<CapturedRun & { readonly calls: string }>} What it prints, its exit status, and what it asked GitHub.
 */
const runWithGitHub = async (workflow, name, { event, job, variables }) => {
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
        GITHUB_WORKSPACE: REPOSITORY_ROOT,
        PATH: [directory, path.dirname(process.execPath), ENVIRONMENT.PATH].join(path.delimiter),
        RUNNER_TEMP: directory,
        ...variables,
      },
      job,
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
 * Reads the workflow text.
 * @returns {Promise<TextWorkflow>} The workflow.
 */
const readTextWorkflow = async () => {
  const source = await readFile(path.join(WORKFLOWS_PATH, "text.yml"), "utf8");
  return /** @type {TextWorkflow} */ (parse(source));
};

export { expression, readTextWorkflow, runWithGitHub };
