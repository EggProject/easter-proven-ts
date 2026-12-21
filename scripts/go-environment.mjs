// Resolves the Go toolchain bundled with ttsc and writes a go.work that mirrors the workspace ttsc generates when it builds the plugin, so go test and go vet run against exactly the pinned shims.
import { access, readFile, readdir, writeFile } from "node:fs/promises";
import path from "node:path";

const root = path.resolve(import.meta.dirname, "..");
const pluginGoDirectory = path.join(root, "packages", "plugin", "go");

/**
 * The path of the Go binary bundled with ttsc.
 * @returns {Promise<string>} The path.
 * @throws {Error} When the toolchain is not installed (`npm ci` installs it).
 */
const bundledGo = async () => {
  const executable = process.platform === "win32" ? "go.exe" : "go";
  const goBinary = path.join(
    root,
    "node_modules",
    "@ttsc",
    `${process.platform}-${process.arch}`,
    "bin",
    "go",
    "bin",
    executable,
  );
  try {
    await access(goBinary);
  } catch (error) {
    throw new Error(`bundled Go toolchain not found at ${goBinary}; run npm ci`, { cause: error });
  }
  return goBinary;
};

/**
 * Finds every directory with a go.mod below a directory.
 * @param {string} directory - Where to search.
 * @returns {Promise<string[]>} The module directories.
 */
const findGoModules = async (directory) => {
  const entries = await readdir(directory, { recursive: true, withFileTypes: true });
  return entries
    .filter((entry) => entry.isFile() && entry.name === "go.mod")
    .map((entry) => entry.parentPath);
};

/**
 * The replace directive of the go.work for one module, read from the module directive of its go.mod.
 * @param {string} directory - The directory of the module.
 * @returns {Promise<string>} The directive.
 * @throws {Error} When the go.mod has no module directive.
 */
const replaceDirective = async (directory) => {
  const goModule = await readFile(path.join(directory, "go.mod"), "utf8");
  const modulePath = /^module\s+"?(?<path>[^\s"]+)"?\s*$/mu.exec(goModule)?.groups?.path ?? "";
  if (modulePath === "") {
    throw new Error(`no module directive in ${path.join(directory, "go.mod")}`);
  }
  return `replace ${modulePath} => ${directory}`;
};

/**
 * Writes the go.work of the repository.
 * @returns {Promise<string>} Its path.
 */
const writeGoWork = async () => {
  const ttscRoot = path.join(root, "node_modules", "ttsc");
  const modules = await Promise.all(
    ["shim", "bridge"].map(async (tree) => findGoModules(path.join(ttscRoot, tree))),
  );
  const directives = await Promise.all(
    modules.flat().map(async (directory) => replaceDirective(directory)),
  );
  directives.push(`replace github.com/samchon/ttsc/packages/ttsc v0.0.0 => ${ttscRoot}`);
  const sorted = directives.toSorted(
    (first, second) => Number(first > second) - Number(first < second),
  );
  const goWork = path.join(root, "go.work");
  await writeFile(
    goWork,
    `go 1.27\n\nuse (\n\t${pluginGoDirectory}\n\t${ttscRoot}\n)\n\n${sorted.join("\n")}\n`,
  );
  return goWork;
};

const [, script] = process.argv;
if (script === import.meta.filename) {
  console.log(await writeGoWork());
}

export { bundledGo, pluginGoDirectory, root, writeGoWork };
