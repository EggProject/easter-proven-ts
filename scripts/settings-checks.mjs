// The checks that no code repeats a setting of a central file: neither its name nor its value. Each is a function of the texts of the files that returns its findings, so that tests/settings.test.mjs can put a fault in and expect the finding. The files that have to repeat a setting are checked by scripts/settings-copies.mjs.
import {
  FIXTURES_PATH,
  NOT_FOUND,
  PLUGIN_GO_PATH,
  REPOSITORY_ROOT,
  SHOWN_FINDING_LENGTH,
} from "./settings.mjs";
import path from "node:path";

/**
 * The text of each file, by its path in the repository.
 * @typedef {Readonly<Record<string, string>>} Files
 */

/**
 * A text that a file has to repeat, because it cannot read the central file.
 * @typedef {{ readonly file: string, readonly text: string }} Copy
 */

const PLUGIN_DIRECTORY = path.relative(REPOSITORY_ROOT, PLUGIN_GO_PATH);
const FIXTURES_DIRECTORY = path.relative(REPOSITORY_ROOT, FIXTURES_PATH);
const SETTINGS_OF_THE_PLUGIN = `${PLUGIN_DIRECTORY}/settings/settings.go`;
const CENTRAL_FILES = new Set([
  SETTINGS_OF_THE_PLUGIN,
  "examples/nextjs/settings.mjs",
  "scripts/settings.mjs",
]);
// The languages that are searched. A document or a configuration is checked by scripts/settings-copies.mjs.
const CODE_FILE = /\.(?:[cm]?js|go|sh|tsx?)$/u;
// The fixtures are the input of the plugin, and the skills have tests of their own.
const NOT_OUR_CODE = new RegExp(String.raw`^(?:\.agents|${FIXTURES_DIRECTORY})/`, "u");
// A test may state the value of a setting, because it compares with it, but not declare its name again.
const TEST_FILE = new RegExp(
  String.raw`^tests/|_test\.go$|^${PLUGIN_DIRECTORY}/internal/testenvironment/`,
  "u",
);
const SHARED_CONSTANTS = "// Shared constants";
// Where the shared constants of a central file are shared: an example is a project of its own, and the two languages count differently.
const SHARING_FILES = new Map([
  [SETTINGS_OF_THE_PLUGIN, new RegExp(`^${PLUGIN_DIRECTORY}/`, "u")],
  ["scripts/settings.mjs", /^(?:scripts|tests)\//u],
]);
const EVERY_FILE = /^/u;
const START = 0;
const FIRST_LINE = 1;

// The comments and the texts of a language: a mark for a comment inside a text starts none. In JavaScript a regular expression counts as a text.
const GO_PARTS = /\/\*[\s\S]*?\*\/|\/\/.*|"(?:\\.|[^"\\\n])*"|'(?:\\.|[^'\\\n])*'|`[^`]*`/gu;
const JAVASCRIPT_PARTS =
  /\/\*[\s\S]*?\*\/|(?<!:)\/\/.*|"(?:\\.|[^"\\\n])*"|'(?:\\.|[^'\\\n])*'|`(?:\\[\s\S]|[^\\`])*`|(?<=(?:=>|[!&(,:=?[{|])\s*)\/(?![*/])(?:\\.|\[(?:\\.|[^\\\]\n])*\]|[^\n/[\\])+\/[a-z]*/gu;
// In a shell a number sign starts a comment only at the start of a word.
const SHELL_COMMENT = /(?<=^|\s)#.*$/gmu;
const COMMENT = /^\/[*/]/u;
// What a module imports is a name fixed by another file.
const IMPORTS = /^import \([^)]*\)|^import .*$|(?<=\bfrom )"[^"\n]*"|(?<=\bimport\()"[^"\n]*"/gmu;

// What declares a name. The name of a parameter, of a function of Go or of a part of a destructuring in JavaScript is none for these patterns.
const GO_DECLARATIONS = [
  String.raw`^\t*(?:const|var)[ \t]+(?<names>\w+(?:, \w+)*)`,
  String.raw`^\t*(?:(?:if|for|switch) )?(?<names>\w+(?:, \w+)*) :=`,
];
// A block ends at the parenthesis with the indentation of its start, and its names stand one tab deeper.
const GO_BLOCK = /^(?<indentation>\t*)(?:const|var) \((?<block>[\s\S]*?)^\k<indentation>\)/gmu;
const GO_BLOCK_NAMES = String.raw`\t(?<names>\w+(?:, \w+)*)`;
const JAVASCRIPT_DECLARATIONS = [String.raw`\b(?:const|let|var|function|class)\s+(?<names>\w+)`];
// A variable that takes a setting from the central file declares nothing.
const SHELL_DECLARATIONS = [
  String.raw`^\s*(?:(?:export|local|readonly) )?(?<names>\w+)=(?!\$\(setting )`,
];

// The kinds of values that are always settings: a version has three numbers or stands after the word go. A number is not among them, because the text does not show whether it is a setting; one without a name is reported by the linters.
const SETTING_VALUES = [
  { kind: "a version", pattern: /(?<![\w.])v?\d+\.\d+\.\d+(?!\w)|\bgo \d+\.\d+/u },
  { kind: "a web address", pattern: /https?:\/\/[\w$[]/u },
  { kind: "a SHA-256 digest", pattern: /(?<![\da-f])[\da-f]{64}(?![\da-f])/iu },
];

/**
 * Replaces a text with empty lines, so that the lines after it keep their numbers.
 * @param {string} text - The text.
 * @returns {string} Its line breaks.
 */
const blank = (text) => text.replaceAll(/[^\n]/gu, "");

/**
 * The code of a file without its comments.
 * @param {string} file - The path of the file, whose extension names the language.
 * @param {string} text - The text of the file.
 * @param {boolean} hasTexts - Whether the texts in the code stay.
 * @returns {string} The code, with the line numbers of the file.
 */
const codeOf = (file, text, hasTexts) => {
  if (file.endsWith(".sh")) {
    return text.replaceAll(SHELL_COMMENT, "");
  }
  const parts = file.endsWith(".go") ? GO_PARTS : JAVASCRIPT_PARTS;
  return text.replaceAll(parts, (part) => {
    if (COMMENT.test(part)) {
      return blank(part);
    }
    return hasTexts ? part : `""${blank(part)}`;
  });
};

/**
 * The files of our own code, without the central ones.
 * @param {Files} files - The files.
 * @returns {[string, string][]} The path and the text of each.
 */
const otherCode = (files) => {
  return Object.entries(files).filter(
    ([file]) => CODE_FILE.test(file) && !CENTRAL_FILES.has(file) && !NOT_OUR_CODE.test(file),
  );
};

/**
 * The names that match a pattern, in the order of the text.
 * @param {string} code - The code.
 * @param {readonly string[]} patterns - The sources of the regular expressions, each with the group names.
 * @returns {string[]} The names.
 */
const matchedNames = (code, patterns) => {
  const matches = patterns.flatMap((pattern) =>
    code.matchAll(new RegExp(pattern, "gmu")).toArray(),
  );
  return matches.flatMap(({ groups }) => (groups?.names ?? "").split(", "));
};

/**
 * The part of a central file with the settings, before the shared constants.
 * @param {string} text - The text of the file.
 * @returns {string} The part.
 */
const settingsPart = (text) => {
  const [settings] = text.split(SHARED_CONSTANTS);
  return settings;
};

/**
 * The names a file declares.
 * @param {string} file - The path of the file.
 * @param {string} text - Its text.
 * @returns {string[]} The names.
 */
const declaredNames = (file, text) => {
  const code = codeOf(file, text, file.endsWith(".sh"));
  if (file.endsWith(".sh")) {
    return matchedNames(code, SHELL_DECLARATIONS);
  }
  if (!file.endsWith(".go")) {
    return matchedNames(code, JAVASCRIPT_DECLARATIONS);
  }
  const blockNames = Array.from(code.matchAll(GO_BLOCK), ({ groups }) =>
    matchedNames(groups?.block ?? "", [`^${groups?.indentation ?? ""}${GO_BLOCK_NAMES}`]),
  );
  return [...matchedNames(code, GO_DECLARATIONS), ...blockNames.flat()];
};

/**
 * A name without what the languages write differently: resourceLimit, ResourceLimit and RESOURCE_LIMIT are the same.
 * @param {string} name - The name.
 * @returns {string} The name in lower case without underscores.
 */
const plainName = (name) => name.replaceAll("_", "").toLowerCase();

/**
 * The names of the central files, each with the files it is taken from there: a setting by all, a shared constant by those that share it.
 * @param {Files} files - The files.
 * @returns {{ readonly name: string, readonly sharing: RegExp }[]} The names in their plain form.
 */
const centralNames = (files) => {
  const central = Object.entries(files).filter(([file]) => CENTRAL_FILES.has(file));
  return central.flatMap(([file, text]) => {
    const settings = new Set(declaredNames(file, settingsPart(text)));
    const shared = SHARING_FILES.get(file) ?? EVERY_FILE;
    return declaredNames(file, text).map((name) => {
      const sharing = settings.has(name) ? EVERY_FILE : shared;
      return { name: plainName(name), sharing };
    });
  });
};

/**
 * The names of the central files that another file declares again.
 * @param {Files} files - The files.
 * @returns {string[]} One finding per declaration.
 */
const namesDeclaredAgain = (files) => {
  const names = centralNames(files);
  return otherCode(files).flatMap(([file, text]) => {
    const central = new Set(
      names.filter(({ sharing }) => sharing.test(file)).map(({ name }) => name),
    );
    return declaredNames(file, text)
      .filter((name) => central.has(plainName(name)))
      .map((name) => `${file}: ${name} is a name of the central settings`);
  });
};

/**
 * The value of a constant that joins texts and other constants with a plus sign.
 * @param {string} expression - The right side of the declaration.
 * @param {Readonly<Record<string, string>>} known - The values of the constants before it.
 * @returns {string} The text, or an empty text when it is no text.
 */
const textValue = (expression, known) => {
  const parts = expression
    .split(" + ")
    .map((part) =>
      part.startsWith('"') ? /** @type {string} */ (JSON.parse(part)) : (known[part] ?? ""),
    );
  return parts.includes("") ? "" : parts.join("");
};

/**
 * The texts among the settings of the plugin, without the shared constants, which are no settings. A text in a list or in a map is not among them.
 * @param {Files} files - The files, with the central file of the plugin.
 * @returns {Readonly<Record<string, string>>} The texts, by the name of the setting.
 */
const pluginTexts = (files) => {
  const settings = settingsPart(files[SETTINGS_OF_THE_PLUGIN]);
  /**
   * The texts read so far.
   * @type {Record<string, string>}
   */
  const texts = {};
  const declarations = settings.matchAll(
    /^\t(?<name>\w+)\s+= (?<expression>(?:"(?:\\.|[^"\\])*"|\w+)(?: \+ (?:"(?:\\.|[^"\\])*"|\w+))*)/gmu,
  );
  for (const { groups } of declarations) {
    const value = textValue(groups?.expression ?? "", texts);
    if (value !== "") {
      texts[groups?.name ?? ""] = value;
    }
  }
  return texts;
};

/**
 * What a line of code states that belongs into a central file.
 * @param {string} line - The line.
 * @param {readonly string[]} texts - The text values of the settings.
 * @returns {string[]} The kinds of the values.
 */
const settingsIn = (line, texts) => {
  // A regular expression writes a point and a slash with a backslash.
  const plain = line.replaceAll(/\\(?=[./-])/gu, "");
  const kinds = SETTING_VALUES.filter(({ pattern }) => pattern.test(plain)).map(({ kind }) => kind);
  const index = texts.findIndex((text) => plain.includes(text));
  return index === NOT_FOUND ? kinds : [...kinds, `the setting ${JSON.stringify(texts[index])}`];
};

/**
 * The lines of a file in which a value of a setting can stand: without its comments, its imports and what it has to repeat.
 * @param {string} file - The path of the file.
 * @param {string} text - Its text.
 * @param {readonly Copy[]} copies - What the files have to repeat.
 * @returns {string[]} The lines.
 */
const searchedLines = (file, text, copies) => {
  let code = codeOf(file, text, true).replaceAll(IMPORTS, (part) => blank(part));
  for (const copy of copies) {
    code = copy.file === file ? code.replace(copy.text, "") : code;
  }
  return code.split("\n");
};

/**
 * The values in our code, without the tests, that belong into a central file: the text of a setting, a version, a web address and a SHA-256 digest. A text that the code joins from parts, such as a path, is not searched for.
 * @param {Files} files - The files.
 * @param {readonly string[]} texts - The text values of the settings. Of one with line breaks each line is searched, because the code is searched line by line.
 * @param {readonly Copy[]} copies - What the files have to repeat; it is no finding there.
 * @returns {string[]} One finding per value.
 */
const strayValues = (files, texts, copies) => {
  const searched = otherCode(files).filter(([file]) => !TEST_FILE.test(file));
  const searchedTexts = texts
    .flatMap((text) => text.split("\n"))
    .filter((text) => text.trim() !== "");
  return searched.flatMap(([file, text]) => {
    return searchedLines(file, text, copies).flatMap((line, index) => {
      const place = `${file}:${index + FIRST_LINE}`;
      const shown = line.trim().slice(START, SHOWN_FINDING_LENGTH);
      return settingsIn(line, searchedTexts).map((what) => `${place}: ${what}: ${shown}`);
    });
  });
};

export { namesDeclaredAgain, pluginTexts, strayValues };
