// The tables of docs/coverage list every construct of TypeScript with its status and a link to the probe that shows it, one file per topic. This test fails when docs/coverage.md does not link every one of them, when the last cell of a row is empty or cut off in the middle of a sentence, when a row that starts with Evidence: lacks its sources or its attempt, when the row of a known defect links no issue, when a linked probe is missing, when a probe of a coverage or known-hole fixture is not linked by exactly one row, or when the result the expect.json of its fixture records for the probe does not match the status of its row. tests/fixtures.test.mjs fails when an expect.json is not what the plugin does, so the two together compare every status with the actual result.
import {
  FIXTURES_PATH,
  ISSUES_ADDRESS,
  KNOWN_HOLE_PREFIX,
  REPOSITORY_ROOT,
} from "#scripts/settings.mjs";
import { access, readFile, readdir } from "node:fs/promises";
import { allProbes, cellsOf, compareText } from "./coverage-probes.mjs";
import assert from "node:assert/strict";
import path from "node:path";
import { test } from "node:test";

/**
 * @typedef {import("#scripts/ttsc-diagnostics.mjs").Expectation} Expectation
 */

/**
 * A row of a table in docs/coverage: the construct, its status, the probe it links to (an empty text for none) and the planned approach or evidence.
 * @typedef {{ readonly construct: string, readonly status: string, readonly probe: string, readonly plan: string }} CoverageRow
 */

const indexPath = path.join(REPOSITORY_ROOT, "docs", "coverage.md");
const listsDirectory = path.join(REPOSITORY_ROOT, "docs", "coverage");
const COLUMN_COUNT = 4;
const HEADER = ["Construct", "Status", "Probe", "Planned approach or evidence"].join("|");
const NOT_PROBED = "NOT PROBED";
// The emitted code of a correct program throws, so its call looks like one a check stops.
const FALSE_VIOLATION_PREFIX = `${KNOWN_HOLE_PREFIX}false-violation-`;
// CP401, CP402 and CP403: a value is used after it was moved, or has two holders whose types do not fit.
const OWNERSHIP_CODES = "CP4";
const HOLE_STATUSES = new Set(["BUG", "SILENT"]);
const LINK_TARGET = /\]\((?<target>[^)\s]+)\)/gu;
// A row says this when only a check at run time can find the wrong value, so there is nothing to repair.
const BY_NATURE = /\bby nature\b/iu;
const STATUSES = new Set([
  "PROVEN",
  "CP200",
  "CP200-BY-DESIGN",
  "RUNTIME-ONLY",
  "SILENT",
  "BUG",
  NOT_PROBED,
]);
// The result each status stands for: an untrusted value that needs a guard is a CP200 too.
const RESULT_OF_STATUS = new Map([["CP200-BY-DESIGN", "CP200"]]);
const EVIDENCE = "Evidence:";
// A primary source and two confirmations; a claim without them is called unverified and still names one source (AGENTS.md, web research).
const CONFIRMED_LINK_COUNT = 3;
const UNVERIFIED_LINK_COUNT = 1;

/**
 * Whether a line of a Markdown table is its header or the line below the header.
 * @param {string} line - The line.
 * @returns {boolean} True for the header and the delimiter row.
 */
const isHeading = (line) => {
  const cells = cellsOf(line);
  return cells.join("|") === HEADER || cells.every((cell) => /^:?-+:?$/u.test(cell));
};

/**
 * The lists of the topics, as absolute paths.
 * @returns {Promise<string[]>} The files of docs/coverage.
 */
const listPaths = async () => {
  const files = await readdir(listsDirectory);
  return files.toSorted(compareText).map((file) => path.join(listsDirectory, file));
};

/**
 * Reads the rows of the table of one topic.
 * @param {string} listPath - The file.
 * @returns {Promise<CoverageRow[]>} The rows, in their order.
 */
const readRows = async (listPath) => {
  const list = await readFile(listPath, "utf8");
  const lines = list.split("\n").filter((line) => line.startsWith("|") && !isHeading(line));
  return lines.map((line) => {
    const cells = cellsOf(line);
    assert.equal(
      cells.length,
      COLUMN_COUNT,
      `a row of ${listPath} has ${COLUMN_COUNT} cells: ${line}`,
    );
    const [construct = "", status = "", probeCell = "", plan = ""] = cells;
    const link = /^\[[^\]]+\]\((?<target>[^)]+)\)$/u.exec(probeCell)?.groups?.target ?? "";
    const probe = link === "" ? "" : path.resolve(path.dirname(listPath), link);
    assert.ok(
      link !== "" || probeCell === "none",
      `the probe of ${construct} is a link or none: ${probeCell}`,
    );
    return { construct, plan, probe, status };
  });
};

/**
 * What a row that starts with Evidence: lacks: the attempt of our own, or the links to its sources.
 * @param {string} plan - The last cell of the row.
 * @returns {string[]} The missing parts, empty when the row is complete or starts with something else.
 */
const missingEvidence = (plan) => {
  if (!plan.startsWith(EVIDENCE)) {
    return [];
  }
  const links = new Set(plan.match(/https:\/\/[^\s)]+/gu));
  const required = plan.includes("unverified") ? UNVERIFIED_LINK_COUNT : CONFIRMED_LINK_COUNT;
  return [
    ...(plan.includes("Tried:") ? [] : ["Tried:"]),
    ...(links.size >= required ? [] : [`${required} links`]),
  ];
};

/**
 * Whether a row states a known defect without the issue that repairs it. The issue has the proof and the plan, and a list of defects without issues is work that nobody takes.
 * @param {Pick<CoverageRow, "plan" | "status">} row - The row.
 * @returns {boolean} True when the row needs an issue and links none.
 */
const isWithoutIssue = ({ plan, status }) => {
  const isDefect =
    HOLE_STATUSES.has(status) || (status === "RUNTIME-ONLY" && !BY_NATURE.test(plan));
  const links = plan.matchAll(LINK_TARGET).map((match) => match.groups?.target ?? "");
  const hasIssue = links.some((link) => {
    const number = link.startsWith(ISSUES_ADDRESS) ? link.slice(ISSUES_ADDRESS.length) : "";
    return /^[1-9]\d*(?:#|$)/u.test(number);
  });
  return isDefect && !hasIssue;
};

/**
 * The result the runtime calls of a fixture record for the module of a probe without a diagnostic: RUNTIME-ONLY when a call throws or rejects with a contract violation, and SILENT when nothing stops the wrong program.
 * @param {Expectation} expectation - The expect.json of the fixture.
 * @param {string} file - The probe, relative to the fixture.
 * @returns {string} The result.
 */
const runtimeResult = (expectation, file) => {
  const emittedModule = path.relative("src", file).replace(/\.tsx?$/u, ".js");
  const calls = (expectation.runtime ?? []).filter((call) => call.module === emittedModule);
  const isStopped = calls.some(
    (call) => call.throws === "ContractViolation" || call.rejects === "ContractViolation",
  );
  return isStopped ? "RUNTIME-ONLY" : "SILENT";
};

/**
 * The result the expect.json of a fixture records for one probe of it: BUG when the check crashes or a known-hole fixture records a disproof (a false CP100) or a false violation, CP200 or PROVEN by the errors of the probe's file (a wrong owner and a type error that a comment hides count like a CP100, and a warning is no failing result), and otherwise the result of its runtime calls.
 * @param {Expectation} expectation - The expect.json of the fixture.
 * @param {string} fixture - The name of the fixture.
 * @param {string} file - The probe, relative to the fixture.
 * @returns {string} The result.
 */
const recordedResult = (expectation, fixture, file) => {
  const codes = new Set(
    expectation.check.diagnostics
      .filter((diagnostic) => diagnostic.file === file && diagnostic.severity !== "warning")
      .map((diagnostic) => diagnostic.code),
  );
  const isKnownHole = fixture.startsWith(KNOWN_HOLE_PREFIX);
  if (
    "crashes" in expectation.check ||
    fixture.startsWith(FALSE_VIOLATION_PREFIX) ||
    (isKnownHole && codes.has("CP100"))
  ) {
    return "BUG";
  }
  if (codes.has("CP200")) {
    return "CP200";
  }
  const isWrong = codes
    .values()
    .some((code) => code === "CP100" || code.startsWith(OWNERSHIP_CODES) || code.startsWith("TS"));
  return isWrong ? "PROVEN" : runtimeResult(expectation, file);
};

/**
 * Reads the expect.json of a fixture.
 * @param {string} fixture - The name of the fixture.
 * @returns {Promise<Expectation>} Its expect.json.
 */
const readExpectation = async (fixture) => {
  const expectation = /** @type {Expectation} */ (
    JSON.parse(await readFile(path.join(FIXTURES_PATH, fixture, "expect.json"), "utf8"))
  );
  return expectation;
};

const lists = await listPaths();
const rowsOfLists = await Promise.all(
  lists.map(async (listPath) => {
    const rowsOfList = await readRows(listPath);
    return rowsOfList;
  }),
);
const rows = rowsOfLists.flat();

await test("docs/coverage.md links the list of every topic", async () => {
  const index = await readFile(indexPath, "utf8");
  const links = index
    .matchAll(/\]\((?<target>coverage\/[^)]+)\)/gu)
    .map((match) => path.resolve(path.dirname(indexPath), match.groups?.target ?? ""))
    .toArray();
  assert.deepEqual(links.toSorted(compareText), lists);
});

await test("a row that starts with Evidence: names its sources and the attempt of our own", () => {
  const incomplete = rows.flatMap((row) =>
    missingEvidence(row.plan).map((part) => `${row.construct}: ${part} is missing`),
  );
  assert.deepEqual(incomplete, []);
  const sources = "https://a.example https://b.example";
  assert.deepEqual(missingEvidence(`${EVIDENCE} ${sources}`), ["Tried:", "3 links"]);
  assert.deepEqual(missingEvidence(`${EVIDENCE} ${sources} https://c.example Tried: x`), []);
  assert.deepEqual(missingEvidence(`${EVIDENCE} unverified. Tried: x`), ["1 links"]);
  assert.deepEqual(missingEvidence(`${EVIDENCE} unverified, ${sources}. Tried: x`), []);
});

await test("the row of every known defect links its issue", () => {
  const withoutIssue = rows.filter((row) => isWithoutIssue(row)).map((row) => row.construct);
  assert.deepEqual(withoutIssue, []);
});

await test("the row of a known defect without the link to an issue is found", () => {
  const linked = `Planned: x. Issue: [#33](${ISSUES_ADDRESS}33).`;
  for (const status of ["BUG", "RUNTIME-ONLY", "SILENT"]) {
    assert.equal(isWithoutIssue({ plan: "Planned: x.", status }), true, status);
    assert.equal(isWithoutIssue({ plan: "Planned: x, as in #33.", status }), true, status);
    assert.equal(
      isWithoutIssue({ plan: `Planned: [x](${ISSUES_ADDRESS}).`, status }),
      true,
      status,
    );
    assert.equal(isWithoutIssue({ plan: linked, status }), false, status);
  }
  assert.equal(isWithoutIssue({ plan: "By nature: x.", status: "SILENT" }), true);
  assert.equal(isWithoutIssue({ plan: "By nature: x.", status: "RUNTIME-ONLY" }), false);
  assert.equal(isWithoutIssue({ plan: "Planned: x.", status: "CP200" }), false);
});

await test("every row of docs/coverage has a known status, a planned approach or evidence, and an existing probe unless it is not probed", async () => {
  for (const row of rows) {
    assert.ok(STATUSES.has(row.status), `${row.construct}: unknown status ${row.status}`);
    assert.ok(
      row.plan.endsWith("."),
      `${row.construct}: the planned approach or evidence is missing or ends in the middle of a sentence: ${row.plan}`,
    );
    assert.equal(
      row.probe === "",
      row.status === NOT_PROBED,
      `${row.construct}: only a row that is not probed has no probe`,
    );
  }
  const probed = rows.filter((row) => row.probe !== "");
  await Promise.all(
    probed.map(async (row) => {
      await assert.doesNotReject(
        access(row.probe),
        `${row.construct}: the probe ${row.probe} is missing`,
      );
    }),
  );
});

await test("every probe of a coverage or known-hole fixture is linked by exactly one row", async () => {
  const linked = rows.map((row) => row.probe).filter((probe) => probe !== "");
  const probes = await allProbes();
  assert.deepEqual(
    linked.toSorted(compareText),
    probes.toSorted(compareText),
    "the linked probes differ from the probes of the coverage and known-hole fixtures",
  );
});

await test("the result each probe records is the status of its row", async () => {
  const probed = rows.filter((row) => row.probe !== "");
  const mismatches = await Promise.all(
    probed.map(async (row) => {
      const relative = path.relative(FIXTURES_PATH, row.probe).split(path.sep);
      const [fixture = "", ...rest] = relative;
      const expectation = await readExpectation(fixture);
      const expected = RESULT_OF_STATUS.get(row.status) ?? row.status;
      const actual = recordedResult(expectation, fixture, rest.join("/"));
      const isInKnownHole = fixture.startsWith(KNOWN_HOLE_PREFIX);
      const isPlaced = isInKnownHole === HOLE_STATUSES.has(row.status);
      return actual === expected && isPlaced
        ? []
        : [`${row.construct}: ${row.status} in docs/coverage, ${actual} in ${fixture}`];
    }),
  );
  assert.deepEqual(mismatches.flat(), []);
});
