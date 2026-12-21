// Runs the pinned golangci-lint (configuration: .golangci.yml) over the Go plugin with the Go toolchain bundled with ttsc.
import { bundledGo, pluginGoDirectory, root, writeGoWork } from "./go-environment.mjs";
import { installGolangciLint } from "./install-golangci-lint.mjs";
import path from "node:path";
import { runInherited } from "./child-process.mjs";

const [linter, goWork, goBinary] = await Promise.all([
  installGolangciLint(),
  writeGoWork(),
  bundledGo(),
]);
process.exitCode = await runInherited(
  linter,
  ["run", "--config", path.join(root, ".golangci.yml"), "./..."],
  {
    directory: pluginGoDirectory,
    environment: {
      ...process.env,
      GOWORK: goWork,
      PATH: `${path.dirname(goBinary)}${path.delimiter}${process.env.PATH ?? ""}`,
    },
  },
);
