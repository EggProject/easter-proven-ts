// Tests of the workflow reviews, which looks once a day at the reviews and the review comments of the last days. Its step runs here as on GitHub, with a fake of the program gh.
// Node.js has Temporal, but the library of ES2026 in tsconfig.json does not name it.
/// <reference lib="esnext.temporal" />
import { EMPTY_LENGTH, SUCCESS } from "#scripts/settings.mjs";
import { FOUND, NOT_CHECKED, SECRET } from "./home-folder-repository.mjs";
import { expression, readWorkflow, runWithGitHub } from "./home-folder-workflows.mjs";
import { access } from "node:fs/promises";
import assert from "node:assert/strict";
import path from "node:path";
import { test } from "node:test";
import { withDirectory } from "./setup-fakes.mjs";

/**
 * What a command printed, and its exit status.
 * @typedef {import("#scripts/child-process.mjs").CapturedRun} CapturedRun
 */

/**
 * Texts by the number of their pull request.
 * @typedef {Readonly<Record<string, readonly string[]>>} Texts
 */

/**
 * What GitHub has: the texts of the reviews and of the review comments, the reviews and the pull requests that it does not return, the labels of every pull request, and the text of the call that fails.
 * @typedef {{ readonly reviews?: Texts, readonly comments?: Texts, readonly missingReviews?: number, readonly missingPullRequests?: number, readonly labels?: readonly string[], readonly outage?: string }} GitHub
 */

const REVIEWS_STEP = "Check the reviews of the last seven days for the path of a home folder";
// The checkout and Node.js.
const USED_ACTIONS = 2;
const LINE_SEPARATOR = "\u{2028}";
const NONE_MISSING = 0;
const ONE_MISSING = 1;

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
  const labels = (gitHub.labels ?? []).map((name) => ({ name }));
  const variables = {
    FAKE_COMMENTS: answerComments(gitHub),
    FAKE_LABELS: JSON.stringify(labels),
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

/**
 * The time seven days ago, in whole seconds, as GitHub writes it.
 * @returns {string} The time; an earlier one also stands earlier in the alphabet.
 */
const sevenDaysAgo = () => {
  const time = Temporal.Now.zonedDateTimeISO("UTC").subtract({ days: 7 }).toInstant();
  return time.toString({ roundingMode: "floor", smallestUnit: "second" });
};

await test("the daily look starts once a day and by hand, and for no other event", async () => {
  const { on: events } = await readWorkflow("reviews");
  // A run by hand has no input.
  assert.equal(
    JSON.stringify(events),
    '{"schedule":[{"cron":"23 3 * * *"}],"workflow_dispatch":null}',
  );
});

await test("the daily look has the rights of the check of one text, and runs the script of the default branch", async () => {
  const [reviews, text] = await Promise.all([readWorkflow("reviews"), readWorkflow("text")]);
  const [checkout, setup] = reviews.jobs.reviews.steps;
  const [checkoutOfText] = text.jobs.text.steps;
  assert.deepEqual(reviews.permissions, {});
  assert.deepEqual(reviews.jobs.reviews.permissions, text.jobs.text.permissions);
  assert.deepEqual(checkout, checkoutOfText);
  assert.equal(setup.with?.["package-manager-cache"], false);
});

await test("the daily look ignores no failure, and no expression stands in its commands", async () => {
  const [{ jobs }, text] = await Promise.all([readWorkflow("reviews"), readWorkflow("text")]);
  assert.deepEqual(Object.keys(jobs), ["reviews"]);
  assert.deepEqual(Object.keys(jobs.reviews), Object.keys(text.jobs.text));
  const [step, ...others] = jobs.reviews.steps.slice(USED_ACTIONS);
  assert.deepEqual(others, []);
  assert.equal(step.name, REVIEWS_STEP);
  assert.deepEqual(Object.keys(step), ["name", "env", "run"]);
  assert.deepEqual(step.env, { GH_TOKEN: expression("github.token") });
  assert.doesNotMatch(step.run ?? "", /\$\{\{/u);
});

await test("the daily look marks every pull request that has the path in an earlier review or review comment, each with one comment", async () => {
  const { calls, output, status } = await runReviews({
    comments: { 7: [`clean\n${SECRET}\n${SECRET}`], 8: ["clean", SECRET], 9: ["clean"] },
    reviews: { 6: ["", "clean"], 7: ["clean", `"${SECRET}"`] },
  });
  assert.equal(status, FOUND, output);
  const [review, comment, other] = [
    addressOf("7", "review-1"),
    addressOf("7", "comment-0"),
    addressOf("8", "comment-1"),
  ];
  const marks = await Promise.all([marksOf("7", [review, comment]), marksOf("8", [other])]);
  const writes = writesOf(calls);
  assert.deepEqual(new Set(writes), new Set(marks.flat()));
  assert.equal(writes.length, marks.flat().length, calls);
});

await test("the daily look finds the address of a text, whatever character breaks its lines", async () => {
  const [first, second, third] = ["\r", "\r\n", LINE_SEPARATOR].map((lineBreak) => {
    const clean = ["clean", "clean", ""].join(lineBreak);
    const found = `${clean}${SECRET}${lineBreak}clean`;
    return [found, clean, found];
  });
  const { calls, output, status } = await runReviews({
    comments: { 8: third },
    reviews: { 6: first, 7: second },
  });
  assert.equal(status, FOUND, output);
  const marks = await Promise.all([
    marksOf("6", [addressOf("6", "review-0"), addressOf("6", "review-2")]),
    marksOf("7", [addressOf("7", "review-0"), addressOf("7", "review-2")]),
    marksOf("8", [addressOf("8", "comment-0"), addressOf("8", "comment-2")]),
  ]);
  assert.deepEqual(new Set(writesOf(calls)), new Set(marks.flat()));
});

await test("the daily look asks for the reviews and the review comments of the last seven days", async () => {
  const earliest = sevenDaysAgo();
  const { calls } = await runReviews({});
  const latest = sevenDaysAgo();
  for (const pattern of [/updated:>=(?<time>\S+)/u, /since=(?<time>[^&]+)&/u]) {
    const time = pattern.exec(calls)?.groups?.time ?? "";
    assert.ok(earliest <= time && time <= latest, `${earliest} ${time} ${latest}`);
  }
});

await test("the daily look writes no second comment on a pull request that has the label, and stays red", async () => {
  const { calls, output, status } = await runReviews({
    labels: ["area/ci", "path-leak"],
    reviews: { 7: [SECRET] },
  });
  assert.equal(status, FOUND, output);
  assert.deepEqual(writesOf(calls), []);
  assert.ok(output.includes(addressOf("7", "review-0")), output);
});

await test("the daily look is red and says why when a pull request has more reviews than GitHub returns", async () => {
  const { calls, output, status } = await runReviews({
    missingReviews: ONE_MISSING,
    reviews: { 7: ["clean"] },
  });
  assert.equal(status, NOT_CHECKED, output);
  assert.match(output, /Not checked: of pull request 7: 1 of 2 reviews/u);
  assert.deepEqual(writesOf(calls), []);
});

await test("the daily look is red and says why when GitHub does not return every pull request", async () => {
  const { output, status } = await runReviews({
    missingPullRequests: ONE_MISSING,
    reviews: { 7: ["clean"] },
  });
  assert.equal(status, NOT_CHECKED, output);
  assert.match(output, /Not checked: GitHub returned 1 of 2 pull requests/u);
});

await test("the daily look marks a finding also when GitHub does not return every review", async () => {
  const { calls, output, status } = await runReviews({
    missingReviews: ONE_MISSING,
    reviews: { 7: ["clean"], 8: [SECRET] },
  });
  assert.equal(status, FOUND, output);
  assert.match(output, /Not checked: of pull request 7/u);
  assert.deepEqual(writesOf(calls), await marksOf("8", [addressOf("8", "review-0")]));
});

await test("the daily look runs no command that stands in a text, and does not print the text", async () => {
  await withDirectory(async (directory) => {
    const marker = path.join(directory, "marker");
    const command = `touch ${marker}`;
    const body = `$(${command}) \`${command}\` "; ${command}; ' ; ${command} #\n${command}\n${SECRET}`;
    const { calls, output, status } = await runReviews({
      comments: { 8: [body] },
      reviews: { 7: [body] },
    });
    assert.equal(status, FOUND, output);
    assert.ok(!`${output}${calls}`.includes(marker), "the text is written again");
    await assert.rejects(access(marker), { code: "ENOENT" });
  });
});

await test("the daily look is green and writes nothing about clean texts", async () => {
  const runs = await Promise.all([
    runReviews({}),
    runReviews({ comments: { 8: ["clean"] }, reviews: { 7: ["", "clean\nclean"] } }),
  ]);
  for (const { calls, output, status } of runs) {
    assert.equal(status, SUCCESS, output);
    assert.doesNotMatch(calls, /issues\//u);
  }
});

await test("the daily look is red when a request fails", async (context) => {
  const outages = ["graphql", "pulls/comments", "labels?per_page", "labels[]=", "body="];
  await Promise.all(
    outages.map(async (outage) => {
      await context.test(outage, async () => {
        const { calls, output, status } = await runReviews({ outage, reviews: { 7: [SECRET] } });
        assert.equal(status, NOT_CHECKED, output);
        assert.match(output, /HTTP 503/u);
        assert.ok(calls.includes(outage), calls);
      });
    }),
  );
});
