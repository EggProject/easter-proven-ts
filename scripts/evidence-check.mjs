// Checks that a text names its evidence: the message of a commit and the description of a pull request that change the code of the plugin name what the web search found or that it found nothing, and a defect that was moved to an issue has the reason why it was not repaired in the same pull request, there and in the issue. It finds a missing text, not a wrong one: whether a source supports the change and a reason is good, the review judges.
import { ARGUMENTS_START, EMPTY_LENGTH, SUCCESS } from "./settings.mjs";
import { ITEM, defectLines, entriesOf, hasSource, sectionOf, valuesOf } from "./evidence-text.mjs";
import { changedNames, decode, isMerging, keptMessage } from "./git-objects.mjs";
import { readFile } from "node:fs/promises";
import { runCapturedBytes } from "./child-process.mjs";

const USAGE = `Usage: node scripts/evidence-check.mjs <command>
  commit <file>                       the message of a commit that Git is about to make: its sources, when the staged files change the code of the plugin
  sources <base> <head> <file>        the description of a pull request: its sources, when <head> changes the code of the plugin since it left <base>
  moved-defects <number> <file>       the description of the pull request <number>: the reason for each defect that was moved to an issue, also in the issue, which it reads with gh
Exit status: 0 nothing is missing, 1 the check could not run, 3 something is missing`;

// Node.js itself ends with 1 when it cannot run a script, so a finding has a status of its own.
const NOT_CHECKED = 1;
const FOUND = 3;
// How many issues one description can name, because GitHub is asked about all of them at once, and anyone can write a description.
const MOST_ISSUES = 20;
// One line about moved defects.
const SINGLE = 1;
// The code of the plugin is everything in packages/ except what an update of a dependency changes, and texts for people.
const PLUGIN_CODE = /^packages\/(?!(?:.*\/)?(?:package(?:-lock)?\.json|LICENSE\.txt|[^/]*\.md)$)/u;
const WORD = /[\p{L}\p{N}]/u;
const SEARCHED_IN_VAIN = /^ *searched (?<words>.+), nothing found\.?$/u;
const FOUND_NOTHING = /^ *nothing\.?[ \t]*(?:\n|$)/iu;
const LETTER = /\p{L}/u;
const NO_DEFECT = new RegExp(String.raw`${ITEM}None\.?[ \t]*$`, "imu");
// The number of an issue or of a pull request, also as a link, and the reason after the colon.
const REASON = new RegExp(
  String.raw`${ITEM}\[?#(?<number>\d+)(?:\]\([^)\s]*\))?:(?<reason>.*)$`,
  "gmu",
);
const SOURCES_HEADING = "Sources";
const DEFECTS_HEADING = "Defects moved to an issue";
const DEFECTS_FORM = `## ${DEFECTS_HEADING}
- #<issue>: <what exactly prevents the repair in this pull request>`;
// The heading of the issue template, which is Hungarian (.agents/templates/issue/base/issue.md).
const ISSUE_HEADING = "Miért külön issue";

/**
 * The changed files that are code of the plugin.
 * @param {readonly string[]} compared - What Git compares.
 * @returns {Promise<string[]>} Their names.
 */
const changedPluginCode = async (compared) => {
  const names = await changedNames(compared);
  return names.filter((name) => PLUGIN_CODE.test(name));
};

/**
 * Prints what is missing.
 * @param {readonly string[]} missing - One text for each.
 * @param {string} complete - What to print when nothing is missing.
 * @returns {number} The exit status.
 */
const report = (missing, complete) => {
  if (missing.length === EMPTY_LENGTH) {
    console.log(complete);
    return SUCCESS;
  }
  for (const text of missing) {
    console.error(`FAILED: ${text}`);
  }
  return FOUND;
};

/**
 * The message that a commit gets. Below a message in an editor Git shows a diff with --verbose, which is no part of it.
 * @param {string} file - The file with the message.
 * @returns {Promise<string>} The message.
 */
const readMessage = async (file) => {
  const message = await readFile(file, "latin1");
  return decode(await keptMessage(message));
};

/**
 * Checks the message of a commit that Git is about to make. A merge brings in commits that have their own messages. Git does not tell the hook that a commit replaces the last one, so an amend is judged by its staged files alone.
 * @param {string} file - The file with the message.
 * @returns {Promise<number>} The exit status.
 */
const checkCommit = async (file) => {
  const [message, names, merging] = await Promise.all([
    readMessage(file),
    changedPluginCode(["--cached"]),
    isMerging(),
  ]);
  if (merging || names.length === EMPTY_LENGTH) {
    return report(
      [],
      "The commit needs no source: it is a merge or changes no code of the plugin.",
    );
  }
  const [firstName] = names;
  const isNamed = valuesOf(message, "Research").some((source) => {
    const words = SEARCHED_IN_VAIN.exec(source)?.groups?.words ?? "";
    return hasSource(source) || WORD.test(words);
  });
  const missing = `the commit changes the code of the plugin (${JSON.stringify(firstName)}), and its message names no source.
Search the web for the problem first. Then add a line of its own to the message, in one of these forms:
Research: <the link to what the search found, outside of this repository>
Research: searched "<the words>", nothing found`;
  return report(isNamed ? [] : [missing], "The message names its sources.");
};

/**
 * Checks the sources of a pull request.
 * @param {string} base - The commit that the pull request is compared with.
 * @param {string} head - Its last commit.
 * @param {string} file - The file with the description.
 * @returns {Promise<number>} The exit status.
 */
const checkSources = async (base, head, file) => {
  const [text, names] = await Promise.all([
    readFile(file, "utf8"),
    changedPluginCode([`${base}...${head}`]),
  ]);
  if (names.length === EMPTY_LENGTH) {
    return report([], "The pull request changes no code of the plugin, so no source is required.");
  }
  const [firstName] = names;
  const section = sectionOf(text, SOURCES_HEADING);
  const isSearched = entriesOf(section, "Searched").some((words) => WORD.test(words));
  const isAnswered = entriesOf(section, "Found").some(
    (result) => hasSource(result) || FOUND_NOTHING.test(result),
  );
  const missing = `the pull request changes the code of the plugin (${JSON.stringify(firstName)}), and its description does not say what the web search found.
Fill in this section of the description in exactly this form, without emphasis and outside of a code block:
## ${SOURCES_HEADING}
- Searched: <the words>
- Found: <claim>: <primary link>, <confirmation>, <confirmation>
When the search found nothing, write "- Found: nothing". A link into this repository is no source.`;
  return report(isSearched && isAnswered ? [] : [missing], "The description names its sources.");
};

/**
 * The reasons in a section.
 * @param {string} section - The section.
 * @returns {{ readonly number: string, readonly hasReason: boolean }[]} The number of each line, and whether a reason follows it.
 */
const reasonsIn = (section) => {
  const lines = section.matchAll(REASON);
  return Array.from(lines, ({ groups }) => {
    const { number = "", reason = "" } = groups ?? {};
    return { hasReason: LETTER.test(reason), number };
  });
};

/**
 * Whether a line names one issue and a reason.
 * @param {string} line - The line.
 * @returns {boolean} True when it does.
 */
const hasReasonForOne = (line) => {
  const reasons = Array.from(line.matchAll(REASON), ({ groups }) => groups?.reason ?? "");
  return reasons.some((reason) => LETTER.test(reason));
};

/**
 * Asks GitHub about this repository, which gh takes from the remote of the checkout.
 * @param {readonly string[]} commandArguments - The path and the options.
 * @returns {Promise<string>} The answer.
 * @throws {Error} When GitHub gives none.
 */
const askGitHub = async (commandArguments) => {
  const { errors, output, status } = await runCapturedBytes("gh", ["api", ...commandArguments], {});
  if (status !== SUCCESS) {
    throw new Error(`gh api ${commandArguments.join(" ")} failed: ${errors.trim()}`);
  }
  return decode(output);
};

/**
 * What is missing in an issue that took a defect.
 * @param {string} issue - The number of the issue.
 * @param {string} pullRequest - The number of the pull request that did not repair the defect.
 * @returns {Promise<string[]>} One text when the reason is missing.
 */
const missingInIssue = async (issue, pullRequest) => {
  const address = ["repos/{owner}/{repo}/issues", issue].join("/");
  const texts = await Promise.all([
    askGitHub([address, "--jq", ".body | @json"]),
    askGitHub(["--paginate", `${address}/comments?per_page=100`, "--jq", ".[].body | @json"]),
  ]);
  // One line for each text, because a text that ends within a code block must not hide the next one.
  const bodies = texts.join("\n").split("\n").filter(Boolean);
  const reasons = bodies.flatMap((body) =>
    reasonsIn(sectionOf(/** @type {string | null} */ (JSON.parse(body)) ?? "", ISSUE_HEADING)),
  );
  return reasons.some(({ hasReason, number }) => hasReason && number === pullRequest)
    ? []
    : [
        `the issue #${issue} does not say why its defect was not repaired in the pull request #${pullRequest}.
Add this section to the issue, or to a comment there when the issue existed before. On an issue with the label needs-human write no comment, because it counts as an answer: add the section to its description. An edit of the issue starts no check: start the failed run again after it.
## ${ISSUE_HEADING}
- #${pullRequest}: <what exactly prevents the repair there>`,
      ];
};

/**
 * What is missing in the issues that took a defect. An issue that GitHub does not return hides nothing about the others.
 * @param {readonly string[]} issues - Their numbers.
 * @param {string} pullRequest - The number of the pull request.
 * @returns {Promise<{ readonly failures: string[], readonly missing: string[] }>} What GitHub did not answer, and what is missing.
 */
const missingInIssues = async (issues, pullRequest) => {
  if (issues.length > MOST_ISSUES) {
    return { failures: [`the description names more than ${MOST_ISSUES} issues.`], missing: [] };
  }
  const answers = await Promise.allSettled(
    issues.map(async (issue) => missingInIssue(issue, pullRequest)),
  );
  return {
    failures: answers.flatMap((answer) =>
      answer.status === "rejected" ? [String(answer.reason)] : [],
    ),
    missing: answers.flatMap((answer) => (answer.status === "fulfilled" ? answer.value : [])),
  };
};

/**
 * What is missing in the section of the description about the moved defects.
 * @param {string} section - The section.
 * @returns {string[]} One text for each.
 */
const missingInSection = (section) => {
  const lines = defectLines(section);
  if (lines.length === EMPTY_LENGTH) {
    return [
      `the description does not say which defects were found and moved to an issue.
Fill in this section of the description in exactly this form, without emphasis and outside of a code block, with one line for each issue; a reason begins on the line of its issue, and a second line of it with two spaces:
${DEFECTS_FORM}
When there is none, write "- None".`,
    ];
  }
  const everyLine = defectLines(section.replaceAll(/^[ \t]+/gmu, ""));
  if (everyLine.length > SINGLE && lines.some((line) => NO_DEFECT.test(line))) {
    return [
      `the description says that no defect was moved, and more in the same section. Let "- None" stand alone, or delete it and give each issue a line of its own:\n${DEFECTS_FORM}`,
    ];
  }
  return lines
    .filter((line) => !NO_DEFECT.test(line) && !hasReasonForOne(line))
    .map(
      (line) =>
        `this line of the description does not name one issue and the reason why its defect is not repaired here: ${line.trim()}\n${DEFECTS_FORM}`,
    );
};

/**
 * Checks the reasons for the defects that a pull request moved to an issue.
 * @param {string} pullRequest - The number of the pull request.
 * @param {string} file - The file with the description.
 * @returns {Promise<number>} The exit status.
 */
const checkMovedDefects = async (pullRequest, file) => {
  const text = await readFile(file, "utf8");
  const section = sectionOf(text, DEFECTS_HEADING);
  const numbers = reasonsIn(defectLines(section).join("\n")).map(({ number }) => number);
  const issues = [...new Set(numbers)];
  const { failures, missing } = await missingInIssues(issues, pullRequest);
  const status = report(
    [...missingInSection(section), ...missing, ...failures],
    `Every defect that was moved to an issue has its reason: ${issues.length} issues.`,
  );
  return failures.length === EMPTY_LENGTH ? status : NOT_CHECKED;
};

/**
 * Runs the command the arguments name.
 * @param {readonly string[]} commandArguments - The arguments.
 * @returns {Promise<number>} The exit status.
 * @throws {Error} When the arguments name no command.
 */
const run = async ([command, ...values]) => {
  const [first, second, third] = values;
  switch (`${command} ${values.length}`) {
    case "commit 1": {
      return checkCommit(first);
    }
    case "moved-defects 2": {
      return checkMovedDefects(first, second);
    }
    case "sources 3": {
      return checkSources(first, second, third);
    }
    default: {
      throw new Error(USAGE);
    }
  }
};

try {
  process.exitCode = await run(process.argv.slice(ARGUMENTS_START));
} catch (error) {
  console.error(Error.isError(error) ? error.message : String(error));
  process.exitCode = NOT_CHECKED;
}
