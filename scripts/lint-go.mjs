// Runs the pinned golangci-lint (configuration: .golangci.yml) over the Go
// plugin with the Go toolchain bundled with ttsc.
import { spawnSync } from "node:child_process";
import path from "node:path";

import { bundledGo, pluginGoDir, root, writeGoWork } from "./go-environment.mjs";
import { installGolangciLint } from "./install-golangci-lint.mjs";

const linter = await installGolangciLint();
const goWork = writeGoWork();
const result = spawnSync(linter, ["run", "--config", path.join(root, ".golangci.yml"), "./..."], {
  cwd: pluginGoDir,
  stdio: "inherit",
  env: { ...process.env, GOWORK: goWork, PATH: `${path.dirname(bundledGo())}${path.delimiter}${process.env.PATH}` },
});
process.exit(result.status ?? 1);
