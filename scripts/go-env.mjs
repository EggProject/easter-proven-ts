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
  const p = path.join(root, "node_modules", "@ttsc", `${process.platform}-${process.arch}`, "bin", "go", "bin", process.platform === "win32" ? "go.exe" : "go");
  if (!existsSync(p)) throw new Error(`bundled Go toolchain not found at ${p}; run npm ci`);
  return p;
}

function findGoMods(dir, out) {
  const entries = readdirSync(dir, { withFileTypes: true });
  if (entries.some((e) => e.isFile() && e.name === "go.mod")) out.push(dir);
  for (const e of entries) if (e.isDirectory()) findGoMods(path.join(dir, e.name), out);
}

export function writeGoWork() {
  const ttscRoot = path.join(root, "node_modules", "ttsc");
  const mods = [];
  for (const tree of ["shim", "bridge"]) findGoMods(path.join(ttscRoot, tree), mods);
  const replaces = mods.map((dir) => {
    const json = JSON.parse(execFileSync(bundledGo(), ["mod", "edit", "-json", path.join(dir, "go.mod")], { encoding: "utf8" }));
    return `replace ${json.Module.Path} => ${dir}`;
  });
  replaces.push(`replace github.com/samchon/ttsc/packages/ttsc v0.0.0 => ${ttscRoot}`);
  const text = `go 1.27\n\nuse (\n\t${pluginGoDir}\n\t${ttscRoot}\n)\n\n${replaces.sort().join("\n")}\n`;
  writeFileSync(path.join(root, "go.work"), text);
  return path.join(root, "go.work");
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  console.log(writeGoWork());
}
