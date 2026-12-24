// Publishes the GitHub release of the latest version tag when it is missing. semantic-release pushes the tag before it publishes the release, and when a run stops between the two, no later run of it makes up for the release (https://github.com/semantic-release/semantic-release/issues/3178). The workflow release runs this script before semantic-release, in the checkout whose tag it looks for.
import { EMPTY_LENGTH, RELEASE_TOOLS_PATH, REPOSITORY_ADDRESS, SUCCESS } from "./settings.mjs";
import { createRequire } from "node:module";
import path from "node:path";
import { pathToFileURL } from "node:url";
import { readFile } from "node:fs/promises";
import { runCaptured } from "./child-process.mjs";

/**
 * A plugin of semantic-release that writes the notes of a release.
 * @typedef {{ readonly generateNotes: (options: unknown, context: unknown) => Promise<string> }} NotesGenerator
 */

const GENERATOR = "@semantic-release/release-notes-generator";
// The generator is installed with the other tools of the release, not in the root.
const tools = createRequire(path.join(RELEASE_TOOLS_PATH, "package.json"));
// Other tags are no releases, and semantic-release ignores them too.
const VERSION_TAG = /^v(?<version>\d+\.\d+\.\d+)$/u;
const RELEASE_MISSING = "release not found";

/**
 * Runs a program in the checkout.
 * @param {string} command - The program.
 * @param {readonly string[]} commandArguments - Its arguments.
 * @param {string} [input] - What it reads from its standard input.
 * @returns {Promise<string>} What it prints.
 * @throws {Error} When it fails.
 */
const run = async (command, commandArguments, input) => {
  const { output, status } = await runCaptured(command, commandArguments, { input });
  if (status !== SUCCESS) {
    throw new Error(`${command} ${commandArguments.join(" ")} failed: ${output}`);
  }
  return output;
};

/**
 * The tag of the highest version in the history of a commit, the one semantic-release starts from.
 * @param {string} revision - The commit.
 * @returns {Promise<string>} The tag.
 * @throws {Error} When the history has no version tag.
 */
const latestTag = async (revision) => {
  const tags = await run("git", ["tag", "--merged", revision, "--sort=-version:refname"]);
  const latest = tags.split("\n").find((tag) => VERSION_TAG.test(tag)) ?? "";
  if (latest === "") {
    throw new Error(`The history of ${revision} has no version tag`);
  }
  return latest;
};

/**
 * Whether a tag has its release on GitHub.
 * @param {string} tag - The tag.
 * @returns {Promise<boolean>} False only when GitHub says that there is none.
 * @throws {Error} When GitHub gives no answer.
 */
const hasRelease = async (tag) => {
  const { output, status } = await runCaptured("gh", ["release", "view", tag], {});
  if (status !== SUCCESS && output.trim() !== RELEASE_MISSING) {
    throw new Error(`Cannot read the release of ${tag}: ${output}`);
  }
  return status === SUCCESS;
};

/**
 * The options that .releaserc.json gives the generator of the notes.
 * @returns {Promise<unknown>} The options.
 * @throws {Error} When the generator is not configured there.
 */
const generatorOptions = async () => {
  const text = await readFile(".releaserc.json", "utf8");
  const { plugins } = /** @type {{ readonly plugins: readonly (readonly [string, unknown])[] }} */ (
    JSON.parse(text)
  );
  const [configured, ...others] = plugins.filter(([name]) => name === GENERATOR);
  if (others.length > EMPTY_LENGTH || !Array.isArray(configured)) {
    throw new Error(`.releaserc.json does not configure ${GENERATOR} once`);
  }
  const [, options] = configured;
  return options;
};

/**
 * The commits between two tags, as semantic-release gives them to the generator.
 * @param {string} previous - The older tag.
 * @param {string} tag - The newer tag.
 * @returns {Promise<{ readonly hash: string, readonly message: string }[]>} The commits.
 */
const commitsBetween = async (previous, tag) => {
  const log = await run("git", ["log", "-z", "--format=%H%n%B", `${previous}..${tag}`]);
  return log.split("\0").map((entry) => {
    const [hash, ...message] = entry.split("\n");
    return { hash, message: message.join("\n").trim() };
  });
};

/**
 * The notes the stopped run would have published, except for the date in the heading, which is the day of the publication: the same generator, options and commits give the same entries.
 * @param {string} tag - The tag of the release.
 * @returns {Promise<string>} The notes.
 */
const releaseNotes = async (tag) => {
  const previous = await latestTag(`${tag}^`);
  const [commits, options] = await Promise.all([commitsBetween(previous, tag), generatorOptions()]);
  const { generateNotes } = /** @type {NotesGenerator} */ (
    await import(pathToFileURL(tools.resolve(GENERATOR)).href)
  );
  return generateNotes(options, {
    commits,
    cwd: process.cwd(),
    lastRelease: { gitTag: previous },
    nextRelease: { gitTag: tag, version: VERSION_TAG.exec(tag)?.groups?.version },
    options: { repositoryUrl: REPOSITORY_ADDRESS },
  });
};

const tag = await latestTag("HEAD");
if (await hasRelease(tag)) {
  console.log(`${tag} has its release.`);
} else {
  const notes = await releaseNotes(tag);
  await run(
    "gh",
    ["release", "create", tag, "--verify-tag", "--title", tag, "--notes-file", "-"],
    notes,
  );
  console.log(`The missing release of ${tag} is published.`);
}
