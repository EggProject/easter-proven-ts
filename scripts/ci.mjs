// Runs locally exactly what .github/workflows/ci.yml runs (scripts/ci-steps.mjs), with CI=true so that a missing tool fails instead of skipping. Mandatory before every push (see AGENTS.md): the repository has no GitHub Actions minutes.
import { root } from "./go-environment.mjs";
import { runInherited } from "./child-process.mjs";
import { steps } from "./ci-steps.mjs";

const SUCCESS = 0;
const EMPTY_LENGTH = 0;

/**
 * Runs the steps one after the other and stops at the first that fails.
 * @param {readonly (readonly string[])[]} remaining - The steps still to run.
 * @returns {Promise<boolean>} True when every step passed.
 */
const runSteps = async (remaining) => {
  if (remaining.length === EMPTY_LENGTH) {
    return true;
  }
  const [step, ...rest] = remaining;
  const [command, ...commandArguments] = step;
  console.log(`\n=== ci: ${step.join(" ")}`);
  const status = await runInherited(command, commandArguments, {
    directory: root,
    environment: { ...process.env, CI: "true" },
  });
  if (status !== SUCCESS) {
    console.error(`\nci FAILED at: ${step.join(" ")} (exit ${status})`);
    return false;
  }
  return runSteps(rest);
};

if (await runSteps(steps)) {
  console.log("\nci: every step of .github/workflows/ci.yml passed locally with CI=true.");
} else {
  process.exitCode = 1;
}
