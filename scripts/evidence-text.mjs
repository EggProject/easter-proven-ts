// Reads what somebody wrote into a commit message, an issue or the description of a pull request: the text below a heading, the values of named lines, and whether a link leads out of this repository. scripts/evidence-check.mjs says what has to stand there.
import { REPOSITORY_ADDRESS } from "./settings.mjs";

// A code block and a comment: GitHub does not show it, or it only quotes an example. A fence without an end hides nothing: where such a block ends depends on the list around it, and a wrong guess would hide a section that stands there. The fence of a block can stand behind the mark of a list. As in CommonMark, a line with more backticks after the first ones opens no block, and a comment within a paragraph ends in it. Code within a line comes first, because no comment begins there; it stays.
const NOT_SHOWN =
  /^[ \t]*(?:(?:[*+-]|\d+[.)])[ \t]+)*(?<fence>`{3,}(?!`)(?!.*`)|~{3,})[^]*?^[ \t]*\k<fence>[`~]*[ \t]*$|(?<line>(?<!`)(?<code>`+)(?!`)(?:(?!\n(?:[ \t]*\n|[ \t]*(?:(?:[*+-]|\d+[.)])[ \t]+)*(?:`{3}|~{3})))[^])*?(?<!`)\k<code>(?!`))|^ {0,3}<!--[^]*?(?:-->|$(?![^]))|<!--(?:(?!\n[ \t]*\n)[^])*?-->/gmu;
// What a form has in the place of the words that somebody has to write, and a tag of HTML, which is no word either. A link in angle brackets stays.
const PLACEHOLDER = /\{\{[^{}\n]*\}\}|<(?![^<>\n]*https?:)[^<>\n]*>/gu;
const { pathname: OWN_PATH } = new URL(`${REPOSITORY_ADDRESS}/`.toLowerCase());
// Where GitHub shows the content of a repository; api.github.com puts one more folder before its path.
const GITHUB = /^(?:(?:api\.|codeload\.|www\.)?github\.com|raw\.githubusercontent\.com)$/u;
const END_OF_SENTENCE = /[.,;:!?'"*_`]+$/u;
const LINK = /https?:\/\/[^\s<>()[\]]+/gu;
// The start of a line, also in a list.
const ITEM = String.raw`^[ \t]*(?:[*-][ \t]+)?`;
// The number of an issue or of a pull request, also as a link, and the reason after the colon.
const REASON = new RegExp(
  String.raw`${ITEM}\[?#(?<number>\d+)(?:\]\(${REPOSITORY_ADDRESS}\/(?:issues|pull)\/\k<number>\))?:(?<reason>.*)$`,
  "gmu",
);
// Where the text of a line with a name ends: at the next such line, at a heading, at the line that says which program wrote the text, or at the end of the text.
const END_OF_ENTRY = String.raw`(?=${ITEM}(?:Found|Searched|Unverified):|^ {0,3}#{1,6}[ \t]|^🤖|$(?![^]))`;
// A line that says something about moved defects: an item of a list, the word None, or any line that names an issue. A line with two or more spaces before it belongs to the line above it.
const DEFECT_LINE =
  /^ ?(?![ \t])(?<item>(?:(?:[*+-]|\d+[.)])[ \t]|None\.?[ \t]*$|.*(?:#|\/issues\/)\d).*)$/gimu;

/**
 * The text of a page on GitHub that somebody wrote, without what is not shown, quoted or not filled in.
 * @param {string} text - The text, as GitHub gives it.
 * @returns {string} The text that counts, with the line ends of Linux.
 */
const writtenText = (text) =>
  text.replaceAll("\r\n", "\n").replaceAll(NOT_SHOWN, "$<line>").replaceAll(PLACEHOLDER, "");

/**
 * What stands below a heading of the first or the second level, up to the next one. The same heading can stand in several comments.
 * @param {string} text - The text.
 * @param {string} heading - The heading.
 * @returns {string} The sections; an empty text when there is none.
 */
const sectionOf = (text, heading) => {
  const [, ...sections] = writtenText(text).split(/^ {0,3}##?[ \t]+/mu);
  const firstLine = new RegExp(String.raw`^${heading}[ \t]*#*[ \t]*(?:\n|$)`, "u");
  const wanted = sections.filter((section) => firstLine.test(section));
  return wanted.map((section) => section.slice(heading.length)).join("\n");
};

/**
 * Whether a link leads into this repository.
 * @param {string} link - The link.
 * @returns {boolean} True when it does.
 */
const isOwn = (link) => {
  const { hostname, pathname } = new URL(link);
  const address = `${pathname}/`.toLowerCase().replaceAll(/\/{2,}/gu, "/");
  const place = address.replace(/^\/(?:repos|wiki)\//u, "/").replace(/\.git\//u, "/");
  return GITHUB.test(hostname) && place.startsWith(OWN_PATH);
};

/**
 * Whether a text has a link that leads out of this repository.
 * @param {string} text - The text.
 * @returns {boolean} True when it does.
 */
const hasSource = (text) => {
  const links = (text.match(LINK) ?? []).map((link) => link.replace(END_OF_SENTENCE, ""));
  return links.some((link) => URL.canParse(link) && !isOwn(link));
};

/**
 * What the lines with a name have after it. A commit message is plain text, so nothing in it is a comment or a code block.
 * @param {string} text - The commit message.
 * @param {string} name - The name, which a colon follows.
 * @returns {string[]} One text per line.
 */
const valuesOf = (text, name) => {
  const line = new RegExp(`${ITEM}${name}:(?<value>.*)$`, "gmu");
  return Array.from(
    text.replaceAll(PLACEHOLDER, "").matchAll(line),
    ({ groups }) => groups?.value.trim() ?? "",
  );
};

/**
 * What a section about the sources has below a name.
 * @param {string} section - The section.
 * @param {string} name - The name, which a colon follows.
 * @returns {string[]} One text for each line with the name, with the lines below it.
 */
const entriesOf = (section, name) => {
  const entry = new RegExp(`${ITEM}${name}:(?<entry>[^]*?)${END_OF_ENTRY}`, "gmu");
  return Array.from(section.matchAll(entry), ({ groups }) => groups?.entry ?? "");
};

/**
 * The lines about moved defects.
 * @param {string} section - The section.
 * @returns {string[]} The lines, without the lines that belong to them.
 */
const defectLines = (section) =>
  Array.from(section.matchAll(DEFECT_LINE), ({ groups }) => groups?.item ?? "");

export { ITEM, REASON, defectLines, entriesOf, hasSource, sectionOf, valuesOf };
