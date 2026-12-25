// Reads the changed files, the state of a merge and the objects of the Git repository in the working directory, and a commit message as Git keeps it. Git writes bytes, so a text of this file has one character for each byte (latin1) until decode turns it into the text it stands for.
import { EMPTY_LENGTH, NOT_FOUND, SUCCESS } from "./settings.mjs";
import { runCapturedBytes } from "./child-process.mjs";

// The arguments of Git that list changed files with the names of their objects, one file per record. Without the last one, the configuration and the file .gitmodules can hide a submodule.
const RAW_CHANGES = ["--raw", "--no-renames", "--no-abbrev", "-z", "--ignore-submodules=none"];
// The mode of a submodule, whose object stands in another repository.
const SUBMODULE = "160000";
const NO_OBJECT = /^0+$/u;
// The line that Git writes below a message in the editor when it shows a diff. The character for a comment before it can be configured.
const BELOW_SCISSORS = /^\S+ -{24} >8 -{24}\n[^]*/mu;
const RECORD_START = /^(?<parents>:+)/u;
const OBJECT_HEADER = /^[\da-f]+ [a-z]+ (?<size>\d+)$/u;
const NUL = "\0";
const LINE_FEED = "\n";
const NEXT = 1;

/**
 * A changed file: the commit that changed it, or an empty text for a staged file, its name, the name of its object, and whether it is a submodule, whose object cannot be read here.
 * @typedef {{ readonly commit: string, readonly file: string, readonly isSubmodule: boolean, readonly object: string }} Change
 */

/**
 * Turns the bytes of a text into the text.
 * @param {string} bytes - One character for each byte.
 * @param {string} [encoding] - Its encoding.
 * @returns {string} The text.
 */
const decode = (bytes, encoding = "utf8") => {
  const decoder = new TextDecoder(encoding);
  return decoder.decode(Buffer.from(bytes, "latin1"));
};

/**
 * Runs Git and returns the bytes of its output.
 * @param {readonly string[]} commandArguments - The arguments.
 * @param {string} [input] - What it reads from its standard input.
 * @returns {Promise<string>} The output, one character for each byte.
 * @throws {Error} When Git fails.
 */
const git = async (commandArguments, input = "") => {
  const { errors, output, status } = await runCapturedBytes("git", commandArguments, { input });
  if (status !== SUCCESS) {
    throw new Error(`Git failed at ${commandArguments.join(" ")}: ${errors.trim()}`);
  }
  return output;
};

/**
 * The new version of a file, from a record of the raw format of Git: a colon, a mode and an object for each parent, then the new mode, the new object and the status.
 * @param {string} record - The record.
 * @returns {Pick<Change, "isSubmodule" | "object">} Its object, which is an empty text for a deleted file, and whether it is a submodule.
 */
const versionOf = (record) => {
  const parents = RECORD_START.exec(record)?.groups?.parents.length ?? EMPTY_LENGTH;
  const fields = record.slice(parents).split(" ");
  // The objects of the parents stand between the mode and the object.
  const object = fields.slice(parents + parents).at(NEXT) ?? "";
  return {
    isSubmodule: fields[parents] === SUBMODULE,
    object: NO_OBJECT.test(object) ? "" : object,
  };
};

/**
 * Reads the changed files from the raw format of Git, without the deleted ones.
 * @param {string} output - The output of Git.
 * @returns {Change[]} The changes.
 */
const readChanges = (output) => {
  /**
   * The changes so far.
   * @type {Change[]}
   */
  const changes = [];
  const parts = output.split(NUL).values();
  let commit = "";
  for (const part of parts) {
    if (part.startsWith(":")) {
      const file = decode(parts.next().value ?? "");
      changes.push({ commit, file, ...versionOf(part) });
    } else {
      commit = part;
    }
  }
  return changes.filter(({ object }) => object !== "");
};

/**
 * The commits that one commit has and another has not.
 * @param {string} base - The commit whose history is left out.
 * @param {string} head - The last commit.
 * @returns {Promise<string[]>} The names of the commits.
 * @throws {Error} When the history is incomplete or a commit is missing.
 */
const commitsOf = async (base, head) => {
  const shallow = await git(["rev-parse", "--is-shallow-repository"]);
  if (shallow.trim() !== "false") {
    throw new Error("the history is shallow, so commits are missing; fetch all of it");
  }
  const list = await git(["rev-list", "--end-of-options", `${base}..${head}`]);
  return list.split(LINE_FEED).filter((commit) => commit !== "");
};

/**
 * The files that commits changed. Of a merge commit, the files that differ from every parent, so what the merge itself wrote.
 * @param {readonly string[]} commits - The names of the commits.
 * @returns {Promise<Change[]>} The changes.
 */
const changesOf = async (commits) => {
  const options = ["diff-tree", "--stdin", "--root", "-r", "-c", ...RAW_CHANGES];
  const output = await git(options, [...commits, ""].join(LINE_FEED));
  return readChanges(output);
};

/**
 * The staged files.
 * @returns {Promise<Change[]>} The changes.
 */
const stagedChanges = async () => {
  const output = await git(["diff", "--cached", ...RAW_CHANGES]);
  return readChanges(output);
};

/**
 * The names in a list of Git.
 * @param {string} output - The list, with a NUL byte after each name.
 * @returns {string[]} The names.
 */
const namesIn = (output) => {
  const names = output.split(NUL).filter((name) => name !== "");
  return names.map((name) => decode(name));
};

/**
 * The names of the files that differ, also of the deleted ones. A renamed file counts with both names.
 * @param {readonly string[]} compared - What Git compares: "--cached" for the staged files, or a range.
 * @returns {Promise<string[]>} The names.
 */
const changedNames = async (compared) => {
  const output = await git(["diff", "--name-only", "--no-renames", "-z", ...compared, "--"]);
  return namesIn(output);
};

/**
 * The names of the files that the last commit changed, as changedNames gives them. A merge commit changes none.
 * @returns {Promise<string[]>} The names.
 */
const lastChangedNames = async () => {
  const list = ["--name-only", "--no-renames", "--no-commit-id", "-r", "-z"];
  const output = await git(["diff-tree", "--root", ...list, "HEAD"]);
  return namesIn(output);
};

/**
 * Whether Git is making a merge commit: it writes MERGE_HEAD before the hook commit-msg runs, also for a merge without a conflict.
 * @returns {Promise<boolean>} True when it is.
 */
const isMerging = async () => {
  const { status } = await runCapturedBytes(
    "git",
    ["rev-parse", "--quiet", "--verify", "MERGE_HEAD"],
    {},
  );
  return status === SUCCESS;
};

/**
 * Finds the objects whose content fulfils a condition. An object that is named more than once is read once.
 * @param {readonly string[]} objects - The names of the objects.
 * @param {(content: string) => boolean} isWanted - The condition on the content, which has one character for each byte.
 * @returns {Promise<string[]>} The names of the objects that fulfil it.
 * @throws {Error} When an object is missing.
 */
const findObjects = async (objects, isWanted) => {
  const names = [...new Set(objects)];
  const output = await git(["cat-file", "--batch"], [...names, ""].join(LINE_FEED));
  let position = EMPTY_LENGTH;
  /**
   * Reads the next object of the output.
   * @param {string} object - Its name.
   * @returns {string} Its content.
   * @throws {Error} When it is missing.
   */
  const next = (object) => {
    const headerEnd = output.indexOf(LINE_FEED, position);
    const header = headerEnd === NOT_FOUND ? "" : output.slice(position, headerEnd);
    const size = OBJECT_HEADER.exec(header)?.groups?.size ?? "";
    if (size === "") {
      throw new Error(`the object ${object} is missing`);
    }
    const start = headerEnd + LINE_FEED.length;
    const end = start + Number(size);
    position = end + LINE_FEED.length;
    return output.slice(start, end);
  };
  return names.filter((object) => isWanted(next(object)));
};

/**
 * What Git keeps of a commit message that was written in an editor: nothing from the line with the scissors on, and no comment. The settings that make Git keep more, such as commit.cleanup, are not read.
 * @param {string} message - The message, one character for each byte.
 * @returns {Promise<string>} What it keeps.
 */
const keptMessage = async (message) => {
  const kept = await git(["stripspace", "--strip-comments"], message.replace(BELOW_SCISSORS, ""));
  return kept;
};

export {
  changedNames,
  changesOf,
  commitsOf,
  decode,
  findObjects,
  isMerging,
  keptMessage,
  lastChangedNames,
  stagedChanges,
};
