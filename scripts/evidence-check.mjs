// Checks that a text names its evidence: the message of a commit and the description of a pull request that change the code of the plugin name what the web search found or that it found nothing, and a defect that was moved to an issue has the reason why it was not repaired in the same pull request, there and in the issue. It finds a missing text, not a wrong one: whether a source supports the change and a reason is good, the review judges.
import { ARGUMENTS_START, EMPTY_LENGTH, REPOSITORY_ADDRESS, SUCCESS } from "./settings.mjs";
import { changedNames, isMerging } from "./git-objects.mjs";
import { readFile } from "node:fs/promises";
import { runCaptured } from "./child-process.mjs";

const USAGE = `Usage: node scripts/evidence-check.mjs <command>
  commit <file>                       the message of a commit that Git is about to make: its sources, when the staged files change the code of the plugin
  sources <base> <head> <file>        the description of a pull request: its sources, when <head> changes the code of the plugin since it left <base>
  moved-defects <number> <file>       the description of the pull request <number>: the reason for each defect that was moved to an issue, also in the issue, which it reads with gh
Exit status: 0 nothing is missing, 1 the check could not run, 3 something is missing`;

// Node.js itself ends with 1 when it cannot run a script, so a finding has a status of its own.
const NOT_CHECKED = 1;
const FOUND = 3;
// The code of the plugin is everything in packages/ except what an update of a dependency changes, and texts for people.
const PLUGIN_CODE = /^packages\/(?!(?:.*\/)?(?:package(?:-lock)?\.json|LICENSE\.txt|[^/]*\.md)$)/u;
// What GitHub does not show, what only quotes an example, and what nobody has filled in yet.
const NOT_WRITTEN = /<!--[^]*?-->|^ *(?<fence>`{3,}|~{3,})[^]*?^ *\k<fence>|\{\{[^]*?\}\}/gmu;
const LINK = /https?:\/\/[^\s<>()[\]]+/gu;
const WORD = /[\p{L}\p{N}]/u;
const ITEM = String.raw`^[ \t]*(?:[*-][ \t]+)?`;
const SEARCHED_IN_VAIN = /^ *searched (?<words>.+), nothing found\.?$/u;
const FOUND_NOTHING = /^ *nothing\.?$/iu;
const NO_DEFECT = new RegExp(String.raw`${ITEM}None\.?[ \t]*$`, "mu");
// The number of an issue or of a pull request, also as a link, and the reason after it.
const REASON = new RegExp(
  String.raw`${ITEM}\[?#(?<number>\d+)(?:\]\([^)\s]*\))?(?<reason>.*)$`,
  "gmu",
);
const SOURCES_HEADING = "Sources";
const DEFECTS_HEADING = "Defects moved to an issue";
// The heading of the issue template, which is Hungarian (.agents/templates/issue/base/issue.md).
const ISSUE_HEADING = "Miért külön issue";

/**
 * The text that somebody wrote, without what is not shown, quoted or not filled in.
 * @param {string} text - The text, as GitHub gives it.
 * @returns {string} The text that counts, with the line ends of Linux.
 */
const writtenText = (text) => text.replaceAll("\r\n", "\n").replaceAll(NOT_WRITTEN, "");

/**
 * What stands below a heading of the first or the second level, up to the next one. The same heading can stand in several comments.
 * @param {string} text - The text.
 * @param {string} heading - The heading.
 * @returns {string} The sections; an empty text when there is none.
 */
const sectionOf = (text, heading) => {
  const sections = writtenText(text).split(/^##?[ \t]+/mu);
  const firstLine = new RegExp(String.raw`^${heading}[ \t]*(?:\n|$)`, "u");
  const wanted = sections.filter((section) => firstLine.test(section));
  return wanted.map((section) => section.slice(heading.length)).join("\n");
};

/**
 * Whether a text has a link that leads out of this repository.
 * @param {string} text - The text.
 * @returns {boolean} True when it does.
 */
const hasSource = (text) => {
  const own = REPOSITORY_ADDRESS.toLowerCase();
  const links = text.match(LINK) ?? [];
  return links.some((link) => URL.canParse(link) && !link.toLowerCase().startsWith(own));
};

/**
 * What the lines with a name have after it.
 * @param {string} text - The text.
 * @param {string} name - The name, which a colon follows.
 * @returns {string[]} One text per line.
 */
const valuesOf = (text, name) => {
  const line = new RegExp(`${ITEM}${name}:(?<value>.*)$`, "gmu");
  return Array.from(text.matchAll(line), ({ groups }) => groups?.value.trim() ?? "");
};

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
 * Checks the message of a commit that Git is about to make. A merge brings in commits that have their own messages.
 * @param {string} file - The file with the message.
 * @returns {Promise<number>} The exit status.
 */
const checkCommit = async (file) => {
  const [message, names, merging] = await Promise.all([
    readFile(file, "utf8"),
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
  const isSearched = valuesOf(section, "Searched").some((words) => WORD.test(words));
  const isAnswered = valuesOf(section, "Found").some(
    (source) => hasSource(source) || FOUND_NOTHING.test(source),
  );
  const missing = `the pull request changes the code of the plugin (${JSON.stringify(firstName)}), and its description does not say what the web search found.
Fill in this section of the description, outside of a code block:
## ${SOURCES_HEADING}
- Searched: <the words>
- Found: <claim>: <primary link>, <confirmation>, <confirmation>
When the search found nothing, write "- Found: nothing". A link into this repository is no source.`;
  return report(isSearched && isAnswered ? [] : [missing], "The description names its sources.");
};

/**
 * The reasons below a heading.
 * @param {string} text - The text.
 * @param {string} heading - The heading.
 * @returns {{ readonly number: string, readonly hasReason: boolean }[]} The number of each line, and whether a reason follows it.
 */
const reasonsIn = (text, heading) => {
  const lines = sectionOf(text, heading).matchAll(REASON);
  return Array.from(lines, ({ groups }) => {
    const { number = "", reason = "" } = groups ?? {};
    return { hasReason: WORD.test(reason), number };
  });
};

/**
 * Asks GitHub about this repository, which gh takes from the remote of the checkout.
 * @param {readonly string[]} commandArguments - The path and the options.
 * @returns {Promise<string>} The answer.
 * @throws {Error} When GitHub gives none.
 */
const askGitHub = async (commandArguments) => {
  const { output, status } = await runCaptured("gh", ["api", ...commandArguments], {});
  if (status !== SUCCESS) {
    throw new Error(`gh api ${commandArguments.join(" ")} failed: ${output.trim()}`);
  }
  return output;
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
    askGitHub([address, "--jq", ".body"]),
    askGitHub(["--paginate", `${address}/comments?per_page=100`, "--jq", ".[].body"]),
  ]);
  const reasons = texts.flatMap((text) => reasonsIn(text, ISSUE_HEADING));
  return reasons.some(({ hasReason, number }) => hasReason && number === pullRequest)
    ? []
    : [
        `the issue #${issue} does not say why its defect was not repaired in the pull request #${pullRequest}.
Add this section to the issue, or to a comment there when the issue existed before. An edit of the issue starts no check: start the failed run again after it.
## ${ISSUE_HEADING}
- #${pullRequest}: <what exactly prevents the repair there>`,
      ];
};

/**
 * Checks the reasons for the defects that a pull request moved to an issue.
 * @param {string} pullRequest - The number of the pull request.
 * @param {string} file - The file with the description.
 * @returns {Promise<number>} The exit status.
 */
const checkMovedDefects = async (pullRequest, file) => {
  const text = await readFile(file, "utf8");
  const reasons = reasonsIn(text, DEFECTS_HEADING);
  const form = `## ${DEFECTS_HEADING}
- #<issue>: <what exactly prevents the repair in this pull request>`;
  if (reasons.length === EMPTY_LENGTH && !NO_DEFECT.test(sectionOf(text, DEFECTS_HEADING))) {
    const missing = `the description does not say which defects were found and moved to an issue.
Fill in this section of the description, outside of a code block, with one line for each issue:
${form}
When there is none, write "- None".`;
    return report([missing], "");
  }
  const unexplained = reasons
    .filter(({ hasReason }) => !hasReason)
    .map(
      ({ number }) =>
        `the description names the issue #${number} without the reason why its defect is not repaired here.\n${form}`,
    );
  const issues = [...new Set(reasons.map(({ number }) => number))];
  const inIssues = await Promise.all(
    issues.map(async (issue) => missingInIssue(issue, pullRequest)),
  );
  return report(
    [...unexplained, ...inIssues.flat()],
    `Every defect that was moved to an issue has its reason: ${issues.length} issues.`,
  );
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
