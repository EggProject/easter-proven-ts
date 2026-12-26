// Resolves the Go toolchain bundled with ttsc and writes a go.work that mirrors the workspace ttsc generates when it builds the plugin, so go test and go vet run against exactly the pinned shims.
import {
  BUNDLED_MODULE_VERSION,
  GO_VERSION,
  GO_WORK_PATH,
  NODE_MODULES_PATH,
  PLUGIN_GO_PATH,
  TTSC_MODULE,
  TTSC_PACKAGE_PATH,
} from "./settings.mjs";
import { access, readFile, readdir, rename, writeFile } from "node:fs/promises";
import path from "node:path";

/**
 * The path of the Go binary bundled with ttsc.
 * @returns {Promise<string>} The path.
 * @throws {Error} When the toolchain is not installed (`npm ci` installs it).
 */
const bundledGo = async () => {
  const executable = process.platform === "win32" ? "go.exe" : "go";
  const goBinary = path.join(
    NODE_MODULES_PATH,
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
 * The go.work that is in place.
 * @returns {Promise<string>} Its text; empty when there is none.
 */
const currentGoWork = async () => {
  try {
    return await readFile(GO_WORK_PATH, "utf8");
  } catch {
    return "";
  }
};

/**
 * Replaces the go.work in one step: tasks run side by side, and Go must never read a file that another one has begun to write.
 * @param {string} text - The new text.
 * @returns {Promise<void>} When it is in place.
 */
const replaceGoWork = async (text) => {
  const written = `${GO_WORK_PATH}.${String(process.pid)}`;
  await writeFile(written, text);
  await rename(written, GO_WORK_PATH);
};

/**
 * Writes the go.work of the repository when its text is another one. The build of the plugin looks at this file, and ttsc discards a build during which it is replaced.
 * @returns {Promise<string>} Its path.
 */
const writeGoWork = async () => {
  const modules = await Promise.all(
    ["shim", "bridge"].map(async (tree) => findGoModules(path.join(TTSC_PACKAGE_PATH, tree))),
  );
  const directives = await Promise.all(
    modules.flat().map(async (directory) => replaceDirective(directory)),
  );
  directives.push(`replace ${TTSC_MODULE} ${BUNDLED_MODULE_VERSION} => ${TTSC_PACKAGE_PATH}`);
  const sorted = directives.toSorted(
    (first, second) => Number(first > second) - Number(first < second),
  );
  const text = `go ${GO_VERSION}\n\nuse (\n\t${PLUGIN_GO_PATH}\n\t${TTSC_PACKAGE_PATH}\n)\n\n${sorted.join("\n")}\n`;
  if ((await currentGoWork()) !== text) {
    await replaceGoWork(text);
  }
  return GO_WORK_PATH;
};

if (import.meta.main) {
  console.log(await writeGoWork());
}

export { bundledGo, writeGoWork };
