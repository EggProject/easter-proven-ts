// Reads what somebody wrote into a commit message, an issue or the description of a pull request: the text below a heading, the values of named lines, and whether a link leads out of this repository. scripts/evidence-check.mjs says what has to stand there.
import { REPOSITORY_ADDRESS } from "./settings.mjs";

// A code block, a comment and what nobody has filled in yet: GitHub does not show it, or it only quotes an example. As in CommonMark, a line with more backticks after the first ones opens no block, a block without an end goes to the end of the text, and a comment within a paragraph ends in it. Code within a line comes first, because no comment begins there; it stays.
const NOT_WRITTEN =
  /^ {0,3}(?<fence>`{3,}(?!.*`)|~{3,})[^]*?(?:^ {0,3}\k<fence>[`~]*[ \t]*$|$(?![^]))|(?<line>(?<!`)(?<code>`+)(?!`)(?:(?!\n[ \t]*\n)[^])*?(?<!`)\k<code>(?!`))|^ {0,3}<!--[^]*?(?:-->|$(?![^]))|<!--(?:(?!\n[ \t]*\n)[^])*?-->|\{\{.*?\}\}/gmu;
const { pathname: OWN_PATH } = new URL(`${REPOSITORY_ADDRESS}/`.toLowerCase());
// Where GitHub shows the content of a repository; api.github.com puts one more folder before its path.
const GITHUB = /^(?:(?:api\.|www\.)?github\.com|raw\.githubusercontent\.com)$/u;
const END_OF_SENTENCE = /[.,;:!?'"*_`]+$/u;
const LINK = /https?:\/\/[^\s<>()[\]]+/gu;
// The start of a line, also in a list.
const ITEM = String.raw`^[ \t]*(?:[*-][ \t]+)?`;
// What stands after "Found:", also in the lines below it, up to the next line with a name.
const RESULT = new RegExp(
  String.raw`${ITEM}Found:(?<result>[^]*?)(?=${ITEM}(?:Found|Searched|Unverified):|$(?![^]))`,
  "gmu",
);
// A line of a list, or one that begins with the number of an issue or says that there is none.
const DEFECT_LINE = /^(?<indentation>[ \t]*)(?<item>(?:[*-][ \t]+\S|\[?#\d|None\.?[ \t]*$).*)$/gmu;

/**
 * The text that somebody wrote, without what is not shown, quoted or not filled in.
 * @param {string} text - The text, as GitHub gives it.
 * @returns {string} The text that counts, with the line ends of Linux.
 */
const writtenText = (text) => text.replaceAll("\r\n", "\n").replaceAll(NOT_WRITTEN, "$<line>");

/**
 * What stands below a heading of the first or the second level, up to the next one. The same heading can stand in several comments.
 * @param {string} text - The text.
 * @param {string} heading - The heading.
 * @returns {string} The sections; an empty text when there is none.
 */
const sectionOf = (text, heading) => {
  const sections = writtenText(text).split(/^ {0,3}##?[ \t]+/mu);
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
  const place = `${pathname.replace(/^\/repos\//u, "/")}/`.toLowerCase();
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
 * What the search found, by the lines with the name Found.
 * @param {string} section - The section about the sources.
 * @returns {string[]} One text for each such line, with the lines below it.
 */
const resultsOf = (section) =>
  Array.from(section.matchAll(RESULT), ({ groups }) => groups?.result ?? "");

/**
 * The lines about moved defects. A list below such a line belongs to its reason.
 * @param {string} section - The section.
 * @returns {string[]} The lines with the smallest indentation, without it.
 */
const outerLines = (section) => {
  const lines = Array.from(section.matchAll(DEFECT_LINE), ({ groups }) => {
    const { indentation = "", item = "" } = groups ?? {};
    return { indentation: indentation.length, item };
  });
  const smallest = Math.min(...lines.map(({ indentation }) => indentation));
  return lines.filter(({ indentation }) => indentation === smallest).map(({ item }) => item);
};

export { ITEM, hasSource, outerLines, resultsOf, sectionOf, valuesOf };
