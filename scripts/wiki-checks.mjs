// The checks of docs/wiki, the source of the wiki, without the network. Each is a function of the pages that returns its findings, so that tests/wiki.test.mjs can put a fault in and expect the finding.
import {
  DIRECTORIES_ADDRESS,
  FILES_ADDRESS,
  KNOWN_HOLE_PREFIX,
  REPOSITORY_ROOT,
  WIKI_ADDRESS,
} from "./settings.mjs";
import { access, readFile } from "node:fs/promises";
import path from "node:path";

/**
 * The text of each page, by its name without the extension.
 * @typedef {Readonly<Record<string, string>>} Pages
 */

const FILE_ADDRESSES = [FILES_ADDRESS, DIRECTORIES_ADDRESS];
const ERROR_PAGE = "Reading-an-Error";
const HOME = "Home";
const SIDEBAR = "_Sidebar";
const NO_FAULT = "";
const PARTS_OF_A_LINK = 2;
const LINK_TARGET = /\]\((?<target>[^)\s]+)\)/gu;
const FENCED_BLOCK = /^(?<indent> *)```(?<language>\w*)\n(?<body>[\s\S]*?)^ *```$/gmu;

/**
 * The anchors GitHub gives the headings of a Markdown text.
 * @param {string} markdown - The text.
 * @returns {string[]} The anchors.
 */
const anchorsOf = (markdown) => {
  const headings = markdown.replaceAll(FENCED_BLOCK, "").matchAll(/^#+ (?<title>.+)$/gmu);
  return headings
    .map((heading) => {
      const title = (heading.groups?.title ?? "").toLowerCase();
      return title.replaceAll(/[^\p{Letter}\p{Number}\s_-]/gu, "").replaceAll(" ", "-");
    })
    .toArray();
};

/**
 * The targets of the links of a page, without those in code blocks.
 * @param {string} markdown - The page.
 * @returns {string[]} The targets.
 */
const linksOf = (markdown) => {
  const links = markdown.replaceAll(FENCED_BLOCK, "").matchAll(LINK_TARGET);
  return links.map((link) => link.groups?.target ?? "").toArray();
};

/**
 * Says whether a text has a heading.
 * @param {string} markdown - The text.
 * @param {string} heading - The anchor of the heading; an empty one asks for none.
 * @returns {string} The fault, or an empty text.
 */
const headingFault = (markdown, heading) =>
  heading === "" || anchorsOf(markdown).includes(heading) ? NO_FAULT : "no such heading";

/**
 * Says what is wrong with a link to a file of the repository.
 * @param {string} file - The file or directory, relative to the root.
 * @param {string} heading - The anchor in it, or an empty text.
 * @returns {Promise<string>} The fault, or an empty text.
 */
const fileFault = async (file, heading) => {
  const target = path.join(REPOSITORY_ROOT, file);
  try {
    await access(target);
  } catch {
    return "no such file";
  }
  return heading === "" ? NO_FAULT : headingFault(await readFile(target, "utf8"), heading);
};

/**
 * Says what is wrong with a link.
 * @param {Pages} pages - The pages.
 * @param {string} page - The page the link stands on.
 * @param {string} link - The target of the link.
 * @returns {Promise<string>} The fault, or an empty text.
 */
const linkFault = async (pages, page, link) => {
  const [address = "", heading = ""] = link.split("#", PARTS_OF_A_LINK);
  const start = FILE_ADDRESSES.find((prefix) => address.startsWith(prefix)) ?? "";
  if (start !== "") {
    return fileFault(address.replace(start, ""), heading);
  }
  if (address === "" || address.startsWith(WIKI_ADDRESS)) {
    const name = address === "" ? page : address.replace(WIKI_ADDRESS, "");
    return Object.hasOwn(pages, name) ? headingFault(pages[name], heading) : "no such page";
  }
  return address.startsWith("https://") ? NO_FAULT : "not a full https address";
};

/**
 * The links that lead nowhere.
 * @param {Pages} pages - The pages.
 * @returns {Promise<string[]>} One finding per link.
 */
const brokenLinks = async (pages) => {
  const links = Object.entries(pages).flatMap(([page, markdown]) =>
    linksOf(markdown).map((link) => ({ link, page })),
  );
  const findings = await Promise.all(
    links.map(async ({ link, page }) => {
      const fault = await linkFault(pages, page, link);
      return fault === NO_FAULT ? NO_FAULT : `${page}: ${link}: ${fault}`;
    }),
  );
  return findings.filter((finding) => finding !== NO_FAULT);
};

/**
 * The pages the sidebar or Home does not link to.
 * @param {Pages} pages - The pages.
 * @returns {string[]} One finding per missing link.
 */
const unlistedPages = (pages) => {
  return [SIDEBAR, HOME].flatMap((index) => {
    const links = new Set(linksOf(pages[index]));
    return Object.keys(pages)
      .filter((name) => !name.startsWith("_") && name !== index && !links.has(WIKI_ADDRESS + name))
      .map((name) => `${index}: no link to ${name}`);
  });
};

/**
 * The codes without a heading of their own on the error page.
 * @param {Pages} pages - The pages.
 * @param {readonly string[]} codes - The codes the plugin emits.
 * @returns {string[]} The codes.
 */
const undocumentedCodes = (pages, codes) => {
  const anchors = new Set(anchorsOf(pages[ERROR_PAGE]));
  return codes.filter((code) => !anchors.has(code.toLowerCase()));
};

/**
 * The fenced blocks of some languages that are not part of any of the texts.
 * @param {Pages} pages - The pages.
 * @param {readonly string[]} languages - The languages.
 * @param {readonly string[]} texts - The texts.
 * @returns {string[]} One finding per block.
 */
const unknownBlocks = (pages, languages, texts) => {
  return Object.entries(pages).flatMap(([page, markdown]) => {
    const blocks = markdown.matchAll(FENCED_BLOCK).toArray();
    return blocks
      .filter((block) => languages.includes(block.groups?.language ?? ""))
      .map((block) => {
        const indent = new RegExp(`^${block.groups?.indent ?? ""}`, "gmu");
        return (block.groups?.body ?? "").replaceAll(indent, "").trimEnd();
      })
      .filter((body) => texts.every((text) => !text.includes(body)))
      .map((body) => `${page}: ${body}`);
  });
};

/**
 * The links to the probe of a known defect. A defect belongs to an issue, whose link a page names in its place: a list on a page has no status and no plan, so nobody takes work from it.
 * @param {Pages} pages - The pages.
 * @returns {string[]} One finding per link.
 */
const defectLinks = (pages) => {
  const findings = Object.entries(pages).map(([name, text]) => {
    const links = text.matchAll(LINK_TARGET);
    return links
      .map((link) => link.groups?.target ?? "")
      .filter((target) => target.includes(`/${KNOWN_HOLE_PREFIX}`))
      .map((probe) => `${name}: ${probe}: link the issue of the defect, not its probe`)
      .toArray();
  });
  return findings.flat();
};

export { brokenLinks, defectLinks, undocumentedCodes, unknownBlocks, unlistedPages };
