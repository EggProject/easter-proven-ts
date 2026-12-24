// Finds the path of the home folder of a person (HOME_FOLDER in scripts/settings.mjs) in what is about to be published or already is: in every commit of a pull request, in the staged files, in a text and in the event of a workflow. It reads the objects of Git and not the lines of a diff, because a diff hides a merge commit, a file with the attribute -diff and a file with a NUL byte. A finding names the place and never the path.
import { ARGUMENTS_START, EMPTY_LENGTH, HOME_FOLDER, SUCCESS } from "./settings.mjs";
import {
  changesOf,
  commitsOf,
  decode,
  findObjects,
  keptMessage,
  stagedChanges,
} from "./git-objects.mjs";
import { readFile } from "node:fs/promises";

const USAGE = `Usage: node scripts/home-folder-check.mjs <command>
  range <base> <head>  every commit that <head> has and <base> has not: its message, the names and the content of its changed files
  staged               the names and the content of the staged files
  message <file>       the message of a commit that Git is about to make
  text <file>...       the text of each file, such as an issue or a comment before it is sent
  event <file>         the new text in the event of a GitHub workflow, whose file GITHUB_EVENT_PATH names
Exit status: 0 nothing found, 1 the check could not run, 3 the path of a home folder found`;

// Node.js itself ends with 1 when it cannot run a script, so a finding has a status of its own.
const NOT_CHECKED = 1;
const FOUND = 3;
// The first line and the first text have the number one.
const FIRST_PLACE = 1;
// Stands in an error for each path, because the message of an error can name a file.
const PLACEHOLDER = "<home folder>";
const EVERY_HOME_FOLDER = new RegExp(HOME_FOLDER, "gu");
// What the variable GIT_EDITOR has in a hook when Git opens no editor (https://git-scm.com/docs/githooks).
const NO_EDITOR = ":";
const NUL = "\0";
const LINE_FEED = "\n";

/**
 * Whether a text contains the path of a home folder.
 * @param {string} text - The text.
 * @returns {boolean} True when it does.
 */
const hasHomeFolder = (text) => HOME_FOLDER.test(text);

/**
 * The texts that some bytes can stand for: UTF-8, and with a NUL byte also both orders of UTF-16.
 * @param {string} bytes - One character for each byte.
 * @returns {string[]} The texts.
 */
const textsOf = (bytes) => {
  const encodings = bytes.includes(NUL) ? ["utf8", "utf-16le", "utf-16be"] : ["utf8"];
  return encodings.map((encoding) => decode(bytes, encoding));
};

/**
 * Whether the name of a file contains the path of a home folder. Git writes the name without a slash at its start, also where it begins with the folder of the homes.
 * @param {string} file - The name.
 * @returns {boolean} True when it does.
 */
const hasHomeFolderInName = (file) => hasHomeFolder(`/${file}`);

/**
 * The objects of changed files that can be read, so not the commit of a submodule.
 * @param {readonly import("./git-objects.mjs").Change[]} changes - The changes.
 * @returns {string[]} The names of the objects.
 */
const readableObjects = (changes) =>
  changes.filter(({ isSubmodule }) => !isSubmodule).map(({ object }) => object);

/**
 * Whether the content of an object contains the path of a home folder.
 * @param {string} bytes - One character for each byte.
 * @returns {boolean} True when it does.
 */
const hasHomeFolderInside = (bytes) => textsOf(bytes).some((text) => hasHomeFolder(text));

/**
 * The findings in changed files. The name of a file is written as JSON, so that it stays on its line, and not at all when it contains the path itself.
 * @param {readonly import("./git-objects.mjs").Change[]} changes - The changes.
 * @param {readonly string[]} found - The objects that contain the path of a home folder.
 * @returns {string[]} One place per finding.
 */
const findingsOf = (changes, found) => {
  const places = changes.map(({ commit, file, object }) => {
    if (hasHomeFolderInName(file)) {
      return `${commit} the name of the file with the object ${object}`;
    }
    return found.includes(object) ? `${commit} ${JSON.stringify(file)}` : "";
  });
  return places.filter((place) => place !== "").map((place) => place.trim());
};

/**
 * Prints the findings.
 * @param {readonly string[]} findings - The places.
 * @param {{ readonly checked: string, readonly repair: string }} description - What was checked, and what to do about a finding.
 * @returns {number} The exit status.
 */
const report = (findings, { checked, repair }) => {
  if (findings.length === EMPTY_LENGTH) {
    console.log(`No path of a home folder in ${checked}.`);
    return SUCCESS;
  }
  for (const finding of findings) {
    console.error(`home folder in ${finding}`);
  }
  console.error(`FAILED: ${findings.length} places with the path of a home folder in ${checked}.`);
  console.error(repair);
  return FOUND;
};

/**
 * Checks every commit of a range, the merge commits too.
 * @param {string} base - The commit whose history is not checked.
 * @param {string} head - The last commit.
 * @returns {Promise<number>} The exit status.
 */
const checkRange = async (base, head) => {
  const commits = await commitsOf(base, head);
  const changes = await changesOf(commits);
  const objects = [...commits, ...readableObjects(changes)];
  const found = await findObjects(objects, hasHomeFolderInside);
  const messages = commits
    .filter((commit) => found.includes(commit))
    .map((commit) => `${commit} the commit message`);
  const findings = [...messages, ...findingsOf(changes, found)];
  return report(findings, {
    checked: `${commits.length} commits and ${changes.length} changed files`,
    repair:
      "A further commit does not remove it: rewrite the history of the branch, so that no commit contains it (.agents/skills/pull-requests/SKILL.md, Checks).",
  });
};

/**
 * Checks the staged files.
 * @returns {Promise<number>} The exit status.
 */
const checkStaged = async () => {
  const changes = await stagedChanges();
  const found = await findObjects(readableObjects(changes), hasHomeFolderInside);
  return report(findingsOf(changes, found), {
    checked: `${changes.length} staged files`,
    repair:
      "Nothing is committed yet: name the folder by its role, stage the file and commit again.",
  });
};

/**
 * The lines of a text that contain the path of a home folder.
 * @param {string} name - How a finding names the text.
 * @param {string} text - The text.
 * @returns {string[]} One place per line.
 */
const findingsInText = (name, text) => {
  const lines = text.split(LINE_FEED).map((line, index) => ({ line, place: index + FIRST_PLACE }));
  return lines
    .filter(({ line }) => hasHomeFolder(line))
    .map(({ place }) => `${name}, line ${place}`);
};

/**
 * Checks the text of files.
 * @param {readonly string[]} files - The files.
 * @param {(bytes: string) => Promise<string> | string} [select] - Selects the part of a text that is checked; without it that is the whole text.
 * @returns {Promise<number>} The exit status.
 */
const checkText = async (files, select = (bytes) => bytes) => {
  const findings = await Promise.all(
    files.map(async (file, index) => {
      const bytes = await readFile(file, "latin1");
      const texts = textsOf(await select(bytes));
      return texts.flatMap((text) => findingsInText(`text ${index + FIRST_PLACE}`, text));
    }),
  );
  return report(findings.flat(), {
    checked: `${files.length} texts`,
    repair: "Name the folder by its role and check the text again before it is sent.",
  });
};

/**
 * Checks the message of a commit that Git is about to make. Below a message in an editor Git shows the changed files and, with --verbose, a diff, and cuts them off after the hook; without an editor it keeps the whole text. A setting that makes it keep comments, and a line with scissors that somebody wrote in the editor without --verbose, are left to the CI, which reads the finished commit.
 * @param {string} file - The file with the message.
 * @returns {Promise<number>} The exit status.
 */
const checkMessage = async (file) =>
  process.env.GIT_EDITOR === NO_EDITOR ? checkText([file]) : checkText([file], keptMessage);

/**
 * What the event of a workflow has of an issue, a review or a comment.
 * @typedef {{ readonly title?: string, readonly body?: string | null }} WrittenText
 */

/**
 * Checks the text that an event has brought. The other texts of the event are older: the issue of a comment, and what stood there before an edit.
 * @param {string} file - The file with the event.
 * @returns {Promise<number>} The exit status.
 * @throws {Error} When the event has no text.
 */
const checkEvent = async (file) => {
  const event =
    /** @type {{ readonly comment?: WrittenText, readonly review?: WrittenText, readonly issue?: WrittenText }} */ (
      JSON.parse(await readFile(file, "utf8"))
    );
  const written = event.comment ?? event.review ?? event.issue;
  if (!written) {
    throw new Error("the event has neither a comment nor a review nor an issue");
  }
  const findings = [
    ...findingsInText("the title", written.title ?? ""),
    ...findingsInText("the text", written.body ?? ""),
  ];
  return report(findings, {
    checked: "the new text",
    repair:
      "It is public already: remove the text and its earlier versions, and send it again without the path.",
  });
};

/**
 * Runs the command the arguments name.
 * @param {readonly string[]} commandArguments - The arguments.
 * @returns {Promise<number>} The exit status.
 * @throws {Error} When the arguments name no command.
 */
const run = async ([command, ...values]) => {
  const [first, second] = values;
  switch (`${command} ${values.length}`) {
    case "event 1": {
      return checkEvent(first);
    }
    case "message 1": {
      return checkMessage(first);
    }
    case "range 2": {
      return checkRange(first, second);
    }
    case "staged 0": {
      return checkStaged();
    }
    default: {
      if (command === "text" && values.length > EMPTY_LENGTH) {
        return checkText(values);
      }
      throw new Error(USAGE);
    }
  }
};

try {
  process.exitCode = await run(process.argv.slice(ARGUMENTS_START));
} catch (error) {
  const message = Error.isError(error) ? error.message : String(error);
  console.error(message.replaceAll(EVERY_HOME_FOLDER, () => PLACEHOLDER));
  process.exitCode = NOT_CHECKED;
}
