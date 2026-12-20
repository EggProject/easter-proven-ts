// Resolves the Go toolchain bundled with ttsc and writes a go.work that
// mirrors the workspace ttsc generates when it builds the plugin, so
// `go test` / `go vet` run against exactly the pinned shims.
import { execFileSync } from "node:child_process";
import { existsSync, readdirSync, writeFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

export const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
export const pluginGoDir = path.join(root, "packages", "plugin", "go");

export function bundledGo() {
  const goBinary = path.join(root, "node_modules", "@ttsc", `${process.platform}-${process.arch}`, "bin", "go", "bin", process.platform === "win32" ? "go.exe" : "go");
  if (!existsSync(goBinary)) throw new Error(`bundled Go toolchain not found at ${goBinary}; run npm ci`);
  return goBinary;
}

function findGoModules(directory, found) {
  const entries = readdirSync(directory, { withFileTypes: true });
  if (entries.some((entry) => entry.isFile() && entry.name === "go.mod")) found.push(directory);
  for (const entry of entries) if (entry.isDirectory()) findGoModules(path.join(directory, entry.name), found);
}

export function writeGoWork() {
  const ttscRoot = path.join(root, "node_modules", "ttsc");
  const modules = [];
  for (const tree of ["shim", "bridge"]) findGoModules(path.join(ttscRoot, tree), modules);
  const replaces = modules.map((directory) => {
    const json = JSON.parse(execFileSync(bundledGo(), ["mod", "edit", "-json", path.join(directory, "go.mod")], { encoding: "utf8" }));
    return `replace ${json.Module.Path} => ${directory}`;
  });
  replaces.push(`replace github.com/samchon/ttsc/packages/ttsc v0.0.0 => ${ttscRoot}`);
  const text = `go 1.27\n\nuse (\n\t${pluginGoDir}\n\t${ttscRoot}\n)\n\n${replaces.sort().join("\n")}\n`;
  writeFileSync(path.join(root, "go.work"), text);
  return path.join(root, "go.work");
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  console.log(writeGoWork());
}
