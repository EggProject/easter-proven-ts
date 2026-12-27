// The linter of the Go code, which mise installs (mise.toml).
import { GOLANGCI_LINT_VERSION, SUCCESS } from "./settings.mjs";
import { runCapturedBytes } from "./child-process.mjs";

const GOLANGCI_LINT = "golangci-lint";

/**
 * Finds the linter among the programs of this computer.
 * @returns {Promise<string>} The program.
 * @throws {Error} When there is none, or another version: its result would be stored as the one of the pinned version.
 */
const pinnedGolangciLint = async () => {
  const { output, status } = await runCapturedBytes(GOLANGCI_LINT, ["version", "--short"], {});
  if (status !== SUCCESS || output.trim() !== GOLANGCI_LINT_VERSION) {
    const found = status === SUCCESS ? `version ${output.trim()}` : "none";
    throw new Error(
      `golangci-lint ${GOLANGCI_LINT_VERSION} is needed, and PATH has ${found}: run "mise install" (README.md, Development)`,
    );
  }
  return GOLANGCI_LINT;
};

export { pinnedGolangciLint };
