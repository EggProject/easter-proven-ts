// Tests of the workflow reviews, which looks once a day at the reviews and the review comments of the last days. Its step runs here as on GitHub, with a fake of the program gh.
// Node.js has Temporal, but the library of ES2026 in tsconfig.json does not name it.
/// <reference lib="esnext.temporal" />
import { FOUND, NOT_CHECKED, SECRET } from "./home-folder-repository.mjs";
import {
  REVIEWS_STEP,
  addressOf,
  marksOf,
  runReviews,
  writesOf,
} from "./home-folder-daily-look.mjs";
import { expression, readWorkflow } from "./home-folder-workflows.mjs";
import { SUCCESS } from "#scripts/settings.mjs";
import { access } from "node:fs/promises";
import assert from "node:assert/strict";
import path from "node:path";
import { test } from "node:test";
import { withDirectory } from "./setup-fakes.mjs";

// The checkout and Node.js.
const USED_ACTIONS = 2;
// Who writes the comments of a workflow.
const WORKFLOWS = "github-actions[bot]";
const LINE_SEPARATOR = "\u{2028}";
const ONE_MISSING = 1;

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

await test("the daily look asks for every review and every review comment of the last seven days", async () => {
  const earliest = sevenDaysAgo();
  const { calls } = await runReviews({});
  const latest = sevenDaysAgo();
  const time = /updated:>=(?<time>\S+)/u.exec(calls)?.groups?.time ?? "";
  assert.ok(earliest <= time && time <= latest, `${earliest} ${time} ${latest}`);
  // The fake answers whatever a query asks for, so the whole text of both calls is compared.
  const search = `repo:owner/repository is:pr updated:>=${time}`;
  const reviews = "reviews(last: 100) { totalCount nodes { url body } }";
  const answer = `issueCount pageInfo { hasNextPage endCursor } nodes { ... on PullRequest { number ${reviews} } }`;
  const query = `query($search: String!, $endCursor: String) { search(query: $search, type: ISSUE, first: 100, after: $endCursor) { ${answer} } }`;
  assert.equal(
    calls.replaceAll(/\s+/gu, " ").trim(),
    `api graphql --paginate --raw-field search=${search} --raw-field query=${query} api --paginate repos/owner/repository/pulls/comments?since=${time}&per_page=100`,
  );
});

await test("the daily look writes no second comment about a text that a workflow has named, and stays red", async () => {
  const [address, other] = [addressOf("7", "review-0"), addressOf("7", "comment-0")];
  const { calls, output, status } = await runReviews({
    comments: { 7: [SECRET] },
    conversation: [
      { body: `${address} contains the path of a home folder.`, login: WORKFLOWS },
      { body: `The path of a home folder stands in ${other}. Whoever`, login: WORKFLOWS },
    ],
    reviews: { 7: [SECRET] },
  });
  assert.equal(status, FOUND, output);
  const [label] = await marksOf("7", []);
  assert.deepEqual(writesOf(calls), [label]);
  assert.ok(output.includes(address), output);
  assert.match(output, /^home folder in text 1, line 1$/mu);
});

await test("the daily look names each text that no workflow has named yet", async () => {
  // The address of the second review begins with the address of the first one.
  const [first, second, third] = ["review-1", "review-10", "review-2"].map((text) =>
    addressOf("7", text),
  );
  const clean = Array.from({ length: 7 }, () => "clean");
  const { calls, output, status } = await runReviews({
    conversation: [
      { body: `The path of a home folder stands in ${second}. Whoever`, login: WORKFLOWS },
      { body: `${third} contains the path of a home folder.`, login: "somebody" },
    ],
    reviews: { 7: ["clean", SECRET, SECRET, ...clean, SECRET] },
  });
  assert.equal(status, FOUND, output);
  assert.deepEqual(writesOf(calls), await marksOf("7", [first, third]));
});

await test("the daily look marks the other pull requests when a request for one fails", async () => {
  const outages = ["issues/7/labels", "issues/7/comments?per_page", "issues/7/comments --silent"];
  await Promise.all(
    outages.map(async (outage) => {
      const result = await runReviews({
        missingPullRequests: ONE_MISSING,
        outage,
        reviews: { 6: [SECRET], 7: [SECRET], 8: [SECRET] },
      });
      assert.equal(result.status, NOT_CHECKED, result.output);
      const marks = await Promise.all(
        ["6", "8"].map(async (number) => {
          const calls = await marksOf(number, [addressOf(number, "review-0")]);
          return calls;
        }),
      );
      const others = writesOf(result.calls).filter((call) => !call.includes("issues/7/"));
      assert.deepEqual(new Set(others), new Set(marks.flat()));
      assert.match(result.output, /Not checked: GitHub returned 3 of 4 pull requests/u);
    }),
  );
});

await test("the daily look reads all reviews of each pull request that has more than GitHub returns at once, and loses no review comment", async () => {
  const { calls, output, status } = await runReviews({
    comments: { 9: [SECRET] },
    reviewLimit: 1,
    reviews: { 6: ["clean"], 7: [SECRET, SECRET], 8: [SECRET, "clean"] },
  });
  assert.equal(status, FOUND, output);
  const marks = await Promise.all([
    marksOf("7", [addressOf("7", "review-1"), addressOf("7", "review-0")]),
    marksOf("8", [addressOf("8", "review-0")]),
    marksOf("9", [addressOf("9", "comment-0")]),
  ]);
  assert.deepEqual(new Set(writesOf(calls)), new Set(marks.flat()));
  assert.doesNotMatch(calls, /pulls\/6\/reviews/u);
});

await test("the daily look is red and says why when GitHub does not return every pull request", async () => {
  const { output, status } = await runReviews({
    missingPullRequests: ONE_MISSING,
    reviews: { 7: ["clean"] },
  });
  assert.equal(status, NOT_CHECKED, output);
  assert.match(output, /Not checked: GitHub returned 1 of 2 pull requests/u);
});

await test("the daily look marks a finding also when GitHub does not return every pull request", async () => {
  const { calls, output, status } = await runReviews({
    missingPullRequests: ONE_MISSING,
    reviews: { 8: [SECRET] },
  });
  assert.equal(status, FOUND, output);
  assert.match(output, /Not checked: GitHub returned 1 of 2 pull requests/u);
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
  const [nothing, clean] = runs;
  assert.match(nothing.output, /\b0 lines of reviews and review comments since \d/u);
  assert.match(clean.output, /\b3 lines of reviews and review comments since \d/u);
});

await test("the daily look is red when a request fails", async (context) => {
  const outages = [
    "graphql",
    "pulls/comments",
    "pulls/7/reviews",
    "labels[]=",
    "/comments?per_page",
    "body=",
  ];
  await Promise.all(
    outages.map(async (outage) => {
      await context.test(outage, async () => {
        const { calls, output, status } = await runReviews({
          outage,
          reviewLimit: 1,
          reviews: { 7: [SECRET, SECRET] },
        });
        assert.equal(status, NOT_CHECKED, output);
        assert.match(output, /HTTP 503/u);
        assert.ok(calls.includes(outage), calls);
      });
    }),
  );
});
