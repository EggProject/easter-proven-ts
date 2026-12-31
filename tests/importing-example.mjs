// Builds a copy of an example that imports a file which "include" does not name, and a package of the workspace, which a bundler finds through a link. The plugin has to name both to the bundler, or the build stops.
import { appendFile, mkdir, mkdtemp, rm, symlink, writeFile } from "node:fs/promises";
import { copyExample, execute, expectStep, temporaryFolder } from "./example-runs.mjs";
import path from "node:path";

/**
 * @import { ExampleDescription, ImportingVariant } from "./example-runs.mjs"
 */

const PACKAGE_NAME = "workspace-price";
const APPLICATION_FOLDER = "application";
const LINK = path.join("node_modules", PACKAGE_NAME);
const PACKAGE_FOLDER = path.join("packages", PACKAGE_NAME);
const IMPORTS = `import { label } from "../outside/label";
import { price } from "${PACKAGE_NAME}";
console.log(label(), price());
`;

/**
 * An imported file: its path in the folder of the variant, how a message names it, its correct text, and one whose function can return undefined in place of a string.
 * @typedef {{ readonly file: string, readonly named: string, readonly correct: string, readonly wrong: string }} ImportedFile
 */

/**
 * The two imported files.
 * @type {readonly ImportedFile[]}
 */
const IMPORTED_FILES = [
  {
    correct: 'export const label = (): string => "price";\n',
    file: path.join(APPLICATION_FOLDER, "outside", "label.ts"),
    named: "outside/label.ts",
    wrong: "export const label = (texts: readonly string[] = []): string => texts[0]!;\n",
  },
  {
    correct: 'export const price = (): string => "one";\n',
    file: path.join(PACKAGE_FOLDER, "index.ts"),
    named: `${PACKAGE_NAME}/index.ts`,
    wrong: "export const price = (texts: readonly string[] = []): string => texts[0]!;\n",
  },
];

/**
 * A copy of an example that imports the files: the variant, the name of the example and the folder of the copy.
 * @typedef {{ readonly importing: ImportingVariant, readonly name: string, readonly folder: string }} ImportingCopy
 */

/**
 * Writes the imported files.
 * @param {string} folder - The folder of the variant.
 * @param {"correct" | "wrong"} kind - Which of their texts.
 * @returns {Promise<void>} When they are written.
 */
const writeTexts = async (folder, kind) => {
  await Promise.all(
    IMPORTED_FILES.map(async (imported) =>
      writeFile(path.join(folder, imported.file), imported[kind]),
    ),
  );
};

/**
 * Writes the imported files and the package of the workspace, and imports them in the copy of the example.
 * @param {ImportingCopy} copy - The copy.
 * @returns {Promise<void>} When the copy is ready.
 */
const writeImports = async ({ folder, importing }) => {
  await Promise.all(
    [...IMPORTED_FILES.map(({ file }) => path.dirname(file)), path.dirname(LINK)].map(
      async (directory) => mkdir(path.join(folder, directory), { recursive: true }),
    ),
  );
  await Promise.all([
    writeTexts(folder, "correct"),
    appendFile(path.join(folder, APPLICATION_FOLDER, importing.file), IMPORTS),
    writeFile(
      path.join(folder, PACKAGE_FOLDER, "package.json"),
      JSON.stringify({ exports: "./index.ts", name: PACKAGE_NAME, type: "module" }),
    ),
    symlink(path.join(folder, PACKAGE_FOLDER), path.join(folder, LINK), "dir"),
  ]);
};

/**
 * Builds the copy.
 * @param {ImportingCopy} copy - The copy.
 * @param {{ readonly label: string, readonly exit: number, readonly contains?: readonly string[] }} expected - What is built, and how the build must end.
 * @returns {Promise<void>} When it ended so.
 */
const build = async ({ folder, importing, name }, expected) => {
  console.log(`[${name}] ${expected.label}: $ ${importing.command.join(" ")}`);
  const result = await execute(importing.command, path.join(folder, APPLICATION_FOLDER));
  expectStep({ ...expected, command: importing.command }, result, `${name}: ${expected.label}`);
};

/**
 * Builds a copy of an example with the two imports: it must pass, and report both imported files after they became wrong, also with what the bundler kept of the build before.
 * @param {ExampleDescription} description - The example.json of the example.
 * @param {ImportingVariant} importing - The variant.
 * @param {{ readonly name: string, readonly directory: string }} example - The example and its directory.
 * @returns {Promise<void>} When every build ended as it must.
 */
const checkImporting = async (description, importing, { directory, name }) => {
  const folder = await mkdtemp(path.join(temporaryFolder, `${name}-importing-`));
  const copy = { folder, importing, name };
  try {
    await copyExample(description, { copy: path.join(folder, APPLICATION_FOLDER), directory });
    await writeImports(copy);
    await build(copy, { exit: 0, label: "imports outside of include" });
    await writeTexts(folder, "wrong");
    await build(copy, {
      contains: ["[CP100]", ...IMPORTED_FILES.map(({ named }) => named)],
      exit: importing.exit,
      label: "wrong imports outside of include",
    });
  } finally {
    await rm(folder, { force: true, recursive: true });
  }
};

export { checkImporting };
