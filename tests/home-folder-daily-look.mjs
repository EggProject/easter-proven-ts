// What the tests of the workflow reviews share: what GitHub answers, the run of the step, and the calls that it is to make.
import { readWorkflow, runWithGitHub } from "./home-folder-workflows.mjs";
import { EMPTY_LENGTH } from "#scripts/settings.mjs";
import assert from "node:assert/strict";

/**
 * What a command printed, and its exit status.
 * @typedef {import("#scripts/child-process.mjs").CapturedRun} CapturedRun
 */

/**
 * Texts by the number of their pull request.
 * @typedef {Readonly<Record<string, readonly string[]>>} Texts
 */

/**
 * A comment in the conversation of a pull request, and who wrote it.
 * @typedef {{ readonly body: string, readonly login: string }} Comment
 */

/**
 * What GitHub has: the texts of the reviews and of the review comments, the reviews and the pull requests that it does not return, the comments in the conversation of every pull request, and the text of the call that fails.
 * @typedef {{ readonly reviews?: Texts, readonly comments?: Texts, readonly missingReviews?: number, readonly missingPullRequests?: number, readonly conversation?: readonly Comment[], readonly outage?: string }} GitHub
 */

const REVIEWS_STEP = "Check the reviews of the last seven days for the path of a home folder";
const NONE_MISSING = 0;

/**
 * The address of a text.
 * @param {string} number - The pull request.
 * @param {string} text - Which text of it.
 * @returns {string} The address.
 */
const addressOf = (number, text) => `https://example.invalid/pull/${number}#${text}`;

/**
 * The reviews as GitHub answers, with every pull request on a page of its own.
 * @param {GitHub} gitHub - What GitHub has.
 * @returns {string} The pages.
 */
const answerReviews = ({
  missingPullRequests = NONE_MISSING,
  missingReviews = NONE_MISSING,
  reviews = {},
}) => {
  const nodes = Object.entries(reviews).map(([number, texts]) => {
    const answers = texts.map((body, index) => {
      const url = addressOf(number, `review-${index}`);
      return { body, url };
    });
    return { number, reviews: { nodes: answers, totalCount: texts.length + missingReviews } };
  });
  const pages = nodes.length === EMPTY_LENGTH ? [[]] : nodes.map((node) => [node]);
  const issueCount = nodes.length + missingPullRequests;
  return pages
    .map((page) => JSON.stringify({ data: { search: { issueCount, nodes: page } } }))
    .join("\n");
};

/**
 * The review comments as GitHub answers.
 * @param {GitHub} gitHub - What GitHub has.
 * @returns {string} The answer.
 */
const answerComments = ({ comments = {} }) => {
  const answers = Object.entries(comments).flatMap(([number, texts]) => {
    const pullRequest = `https://example.invalid/repos/owner/repository/pulls/${number}`;
    return texts.map((body, index) => {
      const address = addressOf(number, `comment-${index}`);
      return { body, html_url: address, pull_request_url: pullRequest };
    });
  });
  return JSON.stringify(answers);
};

/**
 * Runs the daily look at the reviews.
 * @param {GitHub} gitHub - What GitHub has.
 * @returns {Promise<CapturedRun & { readonly calls: string }>} What it prints, its exit status, and what it asked GitHub.
 */
const runReviews = async (gitHub) => {
  const conversation = (gitHub.conversation ?? []).map(({ body, login }) => {
    const user = { login };
    return { body, user };
  });
  const variables = {
    FAKE_COMMENTS: answerComments(gitHub),
    FAKE_CONVERSATION: JSON.stringify(conversation),
    FAKE_OUTAGE: gitHub.outage ?? "",
    FAKE_REVIEWS: answerReviews(gitHub),
  };
  const result = await runWithGitHub("reviews", REVIEWS_STEP, { variables });
  return result;
};

/**
 * The calls that write a label or a comment.
 * @param {string} calls - Every call.
 * @returns {string[]} The calls, of which each stands on a line.
 */
const writesOf = (calls) => calls.split("\n").filter((call) => call.includes("--silent"));

/**
 * What the workflow text tells whoever wrote a text with the path. The daily look has to say the same.
 * @returns {Promise<string>} The sentences.
 */
const readRepair = async () => {
  const { jobs } = await readWorkflow("text");
  const [repair] = /Whoever wrote the text.*?\.md\)\./u.exec(JSON.stringify(jobs.text)) ?? [""];
  assert.notEqual(repair, "", "the workflow text does not say what to do");
  return repair;
};

/**
 * The calls that mark a pull request.
 * @param {string} number - The pull request.
 * @param {readonly string[]} addresses - The addresses of its texts with the path.
 * @returns {Promise<string[]>} One call for the label and one for the comment.
 */
const marksOf = async (number, addresses) => {
  const repair = await readRepair();
  const issue = `api repos/owner/repository/issues/${number}`;
  return [
    `${issue}/labels --raw-field labels[]=path-leak --silent`,
    `${issue}/comments --silent --raw-field body=The path of a home folder stands in ${addresses.join(" ")}. ${repair}`,
  ];
};

export { REVIEWS_STEP, addressOf, marksOf, runReviews, writesOf };
