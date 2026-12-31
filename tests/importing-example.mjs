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
// The message names a file from the folder of the application, so only its last folder and its name are the same for both.
const NAMED_PARTS = 2;
const IMPORTS = `import { label } from "../outside/label";
import { price } from "${PACKAGE_NAME}";
console.log(label(), price());
`;

/**
 * An imported file: its path in the folder of the variant, its correct text, and one whose function can return undefined in place of a string.
 * @typedef {{ readonly file: string, readonly correct: string, readonly wrong: string }} ImportedFile
 */

/**
 * The two imported files.
 * @type {readonly [ImportedFile, ImportedFile]}
 */
const IMPORTED_FILES = [
  {
    correct: 'export const label = (): string => "price";\n',
    file: path.join(APPLICATION_FOLDER, "outside", "label.ts"),
    wrong: "export const label = (texts: readonly string[] = []): string => texts[0]!;\n",
  },
  {
    correct: 'export const price = (): string => "one";\n',
    file: path.join(PACKAGE_FOLDER, "index.ts"),
    wrong: "export const price = (texts: readonly string[] = []): string => texts[0]!;\n",
  },
];

/**
 * A copy of an example that imports the files: the variant, the name of the example and the folder of the copy.
 * @typedef {{ readonly importing: ImportingVariant, readonly name: string, readonly folder: string }} ImportingCopy
 */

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
    ...IMPORTED_FILES.map(async ({ correct, file }) => writeFile(path.join(folder, file), correct)),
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
 * Makes an imported file wrong, expects the build to fail in it, and makes it correct again.
 * @param {ImportingCopy} copy - The copy.
 * @param {ImportedFile} imported - The file.
 * @returns {Promise<void>} When the build failed.
 */
const expectFailure = async (copy, imported) => {
  const file = path.join(copy.folder, imported.file);
  await writeFile(file, imported.wrong);
  await build(copy, {
    contains: ["[CP100]", path.join(...imported.file.split(path.sep).slice(-NAMED_PARTS))],
    exit: copy.importing.exit,
    label: `wrong ${imported.file}`,
  });
  await writeFile(file, imported.correct);
};

/**
 * Builds a copy of an example with the two imports: it must pass, and fail after each imported file became wrong, also with what the bundler kept of the build before.
 * @param {ExampleDescription} description - The example.json of the example.
 * @param {ImportingVariant} importing - The variant.
 * @param {{ readonly name: string, readonly directory: string }} example - The example and its directory.
 * @returns {Promise<void>} When every build ended as it must.
 */
const checkImporting = async (description, importing, { directory, name }) => {
  const folder = await mkdtemp(path.join(temporaryFolder, `${name}-importing-`));
  const copy = { folder, importing, name };
  const [outside, workspace] = IMPORTED_FILES;
  try {
    await copyExample(description, { copy: path.join(folder, APPLICATION_FOLDER), directory });
    await writeImports(copy);
    await build(copy, { exit: 0, label: "imports outside of include" });
    await expectFailure(copy, outside);
    await expectFailure(copy, workspace);
  } finally {
    await rm(folder, { force: true, recursive: true });
  }
};

export { checkImporting };
