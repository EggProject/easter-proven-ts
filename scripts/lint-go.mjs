// Runs the pinned golangci-lint (configuration: .golangci.yml) over the Go plugin with the Go toolchain bundled with ttsc.
import { GO_LINT_CONFIGURATION_PATH, PLUGIN_GO_PATH } from "./settings.mjs";
import { bundledGo, writeGoWork } from "./go-environment.mjs";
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
  ["run", "--config", GO_LINT_CONFIGURATION_PATH, "./..."],
  {
    directory: PLUGIN_GO_PATH,
    environment: {
      ...process.env,
      GOWORK: goWork,
      PATH: `${path.dirname(goBinary)}${path.delimiter}${process.env.PATH ?? ""}`,
    },
  },
);
