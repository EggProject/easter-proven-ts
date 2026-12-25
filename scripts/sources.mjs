// Finds the sources of packages that npm reads in another way on another computer, for scripts/installed-packages.mjs. On Windows npm takes a text with a backslash for a folder, elsewhere for a range of versions; and the root folder and the home folder of each computer have other packages in them.

/**
 * The field overrides of a package.json. A key names a package and can say which versions of it, a value says what replaces them.
 * @typedef {{ readonly [name: string]: string | Overrides }} Overrides
 */

// A version, a range, a tag, the name of another package, or a folder that is named from the package.json, with the characters that these need. The sign $ refers to another dependency. A sign ~ before a slash or at the end is the home folder.
const SOURCE = /^(?!.*~(?:\/|$))(?:(?:file|npm):)?(?!\/)[\w @$^~<>=|*+./-]*$/u;

/**
 * Names a package that asks for another one.
 * @param {string} location - The folder that it is installed in.
 * @returns {string} The name.
 */
const placeOf = (location) => (["", "."].includes(location) ? "the root project" : location);

/**
 * Lists the names and the sources in the field overrides.
 * @param {Overrides} overrides - The field.
 * @returns {string[]} The texts.
 */
const textsOf = (overrides) => {
  const entries = Object.entries(overrides);
  return entries.flatMap(([name, value]) => {
    const texts = typeof value === "string" ? [value] : textsOf(value);
    return [name, texts].flat();
  });
};

/**
 * Finds the sources that another computer can read in another way.
 * @param {import("./installed-packages.mjs").Tree} tree - What npm installs.
 * @returns {string[]} A line about each of them.
 */
const findOtherReadings = ({ inventory, package: { overrides = {} } }) => {
  // The source of a workspace is the full path that npm works out from the field workspaces.
  const edges = inventory
    .values()
    .flatMap(({ edgesOut }) => edgesOut.values())
    .filter(({ type }) => type !== "workspace");
  const asked = edges.flatMap(({ accept = "", from, rawSpec, spec }) => {
    const place = placeOf(from.location);
    return [accept, rawSpec, spec].map((text) => ({ place, text }));
  });
  const replaced = textsOf(overrides).map((text) => ({ place: "the field overrides", text }));
  const others = Iterator.concat(asked, replaced).filter(({ text }) => !SOURCE.test(text));
  const lines = others.map(({ place, text }) => `  ${JSON.stringify(text)} from ${place}`);
  return [...new Set(lines)].map((line) => `${line}: another computer can read it in another way`);
};

export { findOtherReadings, placeOf };
