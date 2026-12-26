// This test compares the documents of docs/coverage-elements with the installed programs. They name a probe, or the reason for none, for every kind of node the installed TypeScript parses and for every built-in function and value of the installed Node.js. The test fails when one of them is missing in them, when its probe does not contain it, and when a kind without a probe stands in a probe after all. For a member it compares only the name in the code of the probe, not the type of the object the member is read from: `slice` of a text also counts as `slice` of an array, so whoever writes a row checks the object. tests/coverage.test.mjs compares the status of each probe with its result.
import { EMPTY_LENGTH, PROJECT_NAME, REPOSITORY_ROOT } from "#scripts/settings.mjs";
import {
  SyntaxKind,
  getChildren,
  isElementAccessExpression,
  isIdentifier,
  isPropertyAccessExpression,
  isStringLiteral,
} from "typescript/ast";
import { allProbes, cellsOf, compareText } from "./coverage-probes.mjs";
import { mkdir, mkdtemp, readFile, readdir, rm, writeFile } from "node:fs/promises";
import { API } from "typescript/sync";
import assert from "node:assert/strict";
import os from "node:os";
import path from "node:path";
import { runInNewContext } from "node:vm";
import { test } from "node:test";

/**
 * What a probe contains: the kinds of its nodes and tokens, the names in its code, and the members it reads, as `object.member` or `object["member"]`. A comment gives none of them.
 * @typedef {{ readonly kinds: ReadonlySet<string>, readonly names: ReadonlySet<string>, readonly members: ReadonlySet<string> }} ProbeContent
 */

/**
 * A row of a document in docs/coverage-elements: the names of the elements in its first and second cell, and the first probe it links, as an absolute path (an empty text for none).
 * @typedef {{ readonly first: readonly string[], readonly second: readonly string[], readonly probe: string }} ElementRow
 */

const elementsDirectory = path.join(REPOSITORY_ROOT, "docs", "coverage-elements");
const elementsFiles = await readdir(elementsDirectory);
const elementsTexts = await Promise.all(
  elementsFiles.map(async (file) => {
    const text = await readFile(path.join(elementsDirectory, file), "utf8");
    return text;
  }),
);
const elementsDocument = elementsTexts.join("\n");
// The lines of a table above its first row: the names of the columns and the line below them.
const TABLE_HEAD_LENGTH = 2;
// A text that starts with a heading, split at its headings: the empty part before the first one, and its section. The rest is left out.
const PARTS_UP_TO_SECTION = 2;
// How many parts of a name are kept when it is split at its points. Only the first one, the object, is read.
const PARTS_OF_MEMBER_NAME = 2;

/**
 * The absolute paths of the probes a text links.
 * @param {string} text - The text.
 * @returns {string[]} The probes, in their order.
 */
const linkedProbes = (text) => {
  return text
    .matchAll(/\]\((?<target>\.\.\/\.\.\/tests\/[^)]+)\)/gu)
    .map((match) => path.resolve(elementsDirectory, match.groups?.target ?? ""))
    .toArray();
};

/**
 * The names a cell holds as code.
 * @param {string} cell - The cell.
 * @returns {string[]} The names; one that contains a backtick is written between double ones.
 */
const namesOf = (cell) => {
  return cell
    .matchAll(/`` (?<quoted>.+?) ``|`(?<plain>[^`]+)`/gu)
    .map((match) => match.groups?.quoted ?? match.groups?.plain ?? "")
    .toArray();
};

/**
 * The rows of the table below a heading of the documents in docs/coverage-elements.
 * @param {string} heading - The text of the heading.
 * @returns {ElementRow[]} The rows.
 */
const elementRows = (heading) => {
  const start = elementsDocument.search(new RegExp(`^#+ ${heading}$`, "mu"));
  const [, section = ""] = elementsDocument.slice(start).split(/^#+ /mu, PARTS_UP_TO_SECTION);
  const lines = section.split("\n").filter((line) => line.startsWith("|"));
  return lines.slice(TABLE_HEAD_LENGTH).map((line) => {
    const [first = "", second = ""] = cellsOf(line);
    const [probe = ""] = linkedProbes(line);
    return { first: namesOf(first), probe, second: namesOf(second) };
  });
};

/**
 * The names of the kinds of nodes and tokens of the installed TypeScript, by their number. A number with several names, such as the first and the last of a range, has its first one.
 * @returns {Map<number, string>} The names.
 */
const syntaxKindNames = () => {
  const names = /** @type {Map<number, string>} */ (new Map());
  for (const [name, kind] of Object.entries(SyntaxKind)) {
    if (typeof kind === "number" && !names.has(kind)) {
      names.set(kind, name);
    }
  }
  return names;
};

const kindNames = syntaxKindNames();

/**
 * The names of every built-in object and of its members, read from a fresh global object of the installed Node.js: `Name`, `Name.member` and `Name.prototype.member`. A member that is a constructor or an object of functions, such as `Intl.Collator` and `Temporal.Now`, is a built-in object too, so its members follow it. A member whose key is a well-known symbol is written as `[Symbol.name]`.
 * @returns {string[]} The names.
 */
const builtInNames = () => {
  const names = /** @type {unknown} */ (
    runInNewContext(`
      const text = (key) => typeof key === "symbol" ? "[" + key.description + "]" : key;
      const constructorOf = (value) => Object.getPrototypeOf(value).constructor;
      const generator = function* () {};
      const asyncGenerator = async function* () {};
      const objects = {
        ...Object.fromEntries(Reflect.ownKeys(globalThis).map((key) => [text(key), globalThis[key]])),
        TypedArray: Object.getPrototypeOf(Int8Array),
        GeneratorFunction: constructorOf(generator),
        AsyncGeneratorFunction: constructorOf(asyncGenerator),
        AsyncFunction: constructorOf(async () => {}),
        Generator: { prototype: Object.getPrototypeOf(generator).prototype },
        AsyncGenerator: { prototype: Object.getPrototypeOf(asyncGenerator).prototype },
        Segments: { prototype: Object.getPrototypeOf(new Intl.Segmenter().segment("")) },
      };
      const isObject = (value) => value !== globalThis && Object(value) === value;
      const withNested = ([name, value]) => [
        [name, value],
        ...(isObject(value) ? Reflect.ownKeys(value) : [])
          .filter((key) => key !== "prototype" && key !== "constructor")
          .map((key) => [name + "." + text(key), Object.getOwnPropertyDescriptor(value, key).value])
          .filter(([, member]) => isObject(member) && (typeof member === "object" || Object.hasOwn(member, "prototype")))
          .flatMap(withNested),
      ];
      const membersOf = (name, value, skipped) =>
        isObject(value)
          ? Reflect.ownKeys(value).filter((key) => !skipped.includes(key)).map((key) => name + "." + text(key))
          : [];
      Object.entries(objects).flatMap(withNested).flatMap(([name, value]) => [
        name,
        ...membersOf(name, value, ["length", "name", "prototype"]),
        ...membersOf(name + ".prototype", value?.prototype, ["constructor"]),
      ]);
    `)
  );
  assert.ok(Array.isArray(names));
  // The array belongs to the fresh global object, whose arrays are never deeply equal to ours.
  return Array.from(names, String);
};

/**
 * Parses every probe with the installed TypeScript.
 * @param {readonly string[]} probes - The probes, as absolute paths.
 * @returns {Promise<Map<string, ProbeContent>>} What each one contains.
 */
const contentsOf = async (probes) => {
  const texts = await Promise.all(
    probes.map(async (probe) => {
      const text = await readFile(probe, "utf8");
      return { probe, text };
    }),
  );
  using compiler = new API();
  return new Map(
    texts.map(({ probe, text }) => {
      const { sourceFile } = compiler.createSourceFile(probe, text);
      /**
       * The nodes of the tree, from the file downwards.
       * @type {import("typescript/ast").Node[]}
       */
      const nodes = [];
      /**
       * The nodes of the level of the tree that is read next.
       * @type {readonly import("typescript/ast").Node[]}
       */
      let level = [sourceFile];
      while (level.length > EMPTY_LENGTH) {
        nodes.push(...level);
        level = level.flatMap((node) => getChildren(node, sourceFile));
      }
      const properties = nodes.filter((node) => isPropertyAccessExpression(node));
      const keys = nodes
        .filter((node) => isElementAccessExpression(node))
        .map((node) => node.argumentExpression)
        .filter((key) => isStringLiteral(key));
      const content = {
        kinds: new Set(nodes.map((node) => kindNames.get(node.kind) ?? String(node.kind))),
        members: new Set(
          [...properties.map((node) => node.name), ...keys].map((name) => name.text),
        ),
        names: new Set(nodes.filter((node) => isIdentifier(node)).map((node) => node.text)),
      };
      return [probe, content];
    }),
  );
};

const probePaths = await allProbes();
const contents = await contentsOf(probePaths);

await test("every syntax kind of the installed TypeScript has a probe that contains it, or a reason why no probe does", () => {
  const listed = elementRows("Syntax kinds");
  const omitted = elementRows("Syntax kinds without a probe").flatMap((row) => row.first);
  assert.deepEqual(
    [...listed.flatMap((row) => row.first), ...omitted].toSorted(compareText),
    kindNames.values().toArray().toSorted(compareText),
    "docs/coverage-elements names every syntax kind once",
  );
  const missing = listed.filter((row) => {
    const kinds = contents.get(row.probe)?.kinds ?? new Set();
    return row.first.some((name) => !kinds.has(name));
  });
  assert.deepEqual(missing, [], "the linked probe contains the syntax kind");
  const written = new Set(contents.values().flatMap((content) => content.kinds));
  assert.deepEqual(
    omitted.filter((name) => written.has(name)),
    [],
    "a syntax kind that stands in a probe needs a row with it",
  );
});

const memberRows = elementRows("Built-in functions and values");
const omittedMembers = elementRows("Built-in functions and values without a probe").flatMap(
  (row) => row.first,
);
const objectNames = memberRows.flatMap((row) =>
  row.first.map((object) => object.replace(/\.prototype$/u, "")),
);

await test("every built-in function and value has a probe or a reason why it has none", () => {
  const objects = memberRows.flatMap((row) => row.first);
  const members = memberRows.flatMap((row) =>
    row.first.flatMap((object) => row.second.map((member) => `${object}.${member}`)),
  );
  const listed = new Set(Iterator.concat(objects, objectNames, members, omittedMembers));
  const names = builtInNames();
  assert.deepEqual(
    names.filter((name) => {
      const [object = ""] = name.split(".", PARTS_OF_MEMBER_NAME);
      return !listed.has(name) && !omittedMembers.includes(object);
    }),
    [],
    "docs/coverage-elements names every built-in function and value",
  );
  const parents = names.map((name) => name.replace(/\.[^.]+$/u, ""));
  const existing = new Set(Iterator.concat(names, parents));
  assert.deepEqual(
    listed
      .values()
      .filter((name) => !existing.has(name))
      .toArray(),
    [],
    "every name in docs/coverage-elements exists",
  );
});

await test("a built-in object without a probe has no member with one", () => {
  const known = new Set(objectNames);
  assert.deepEqual(
    omittedMembers.filter((name) => known.has(name)),
    [],
  );
});

await test("the code of the probe of a built-in function or value names it", () => {
  const missing = memberRows.filter((row) => {
    const { members = new Set(), names = new Set() } = contents.get(row.probe) ?? {};
    return row.second.length === EMPTY_LENGTH
      ? row.first.some((name) => !names.has(name))
      : row.second.some((name) => !members.has(name));
  });
  assert.deepEqual(missing, []);
});

await test("every probe docs/coverage-elements links exists", () => {
  const probes = new Set(probePaths);
  assert.deepEqual(
    linkedProbes(elementsDocument).filter((probe) => !probes.has(probe)),
    [],
  );
});

await test("a folder that only holds the log of a removed fixture has no probes", async () => {
  const directory = await mkdtemp(path.join(os.tmpdir(), `${PROJECT_NAME}-`));
  try {
    const source = path.join(directory, "coverage-kept", "src");
    await mkdir(path.join(directory, "coverage-removed", ".turbo"), { recursive: true });
    await mkdir(source, { recursive: true });
    await writeFile(path.join(directory, "coverage-kept", "expect.json"), "{}");
    await writeFile(path.join(source, "probe.ts"), "");
    assert.deepEqual(await allProbes(directory), [path.join(source, "probe.ts")]);
  } finally {
    await rm(directory, { force: true, recursive: true });
  }
});
