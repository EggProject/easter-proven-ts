// Runs locally exactly what .github/workflows/ci.yml runs, with CI=true so
// that a missing tool fails instead of skipping. Mandatory before every push
// (see AGENTS.md): the repository has no GitHub Actions minutes.
import { spawnSync } from "node:child_process";

import { root } from "./go-environment.mjs";

const environment = { ...process.env, CI: "true" };
const steps = [
  ["npm", ["ci"]],
  ["npm", ["run", "z3:install"]],
  ["npm", ["test"]],
];
for (const [command, commandArguments] of steps) {
  console.log(`\n=== ci: ${command} ${commandArguments.join(" ")}`);
  const result = spawnSync(command, commandArguments, { cwd: root, stdio: "inherit", env: environment });
  if (result.status !== 0) {
    console.error(`\nci FAILED at: ${command} ${commandArguments.join(" ")} (exit ${result.status})`);
    process.exit(1);
  }
}
console.log("\nci: every step of .github/workflows/ci.yml passed locally with CI=true.");
