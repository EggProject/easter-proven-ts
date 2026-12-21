// The commands of .github/workflows/ci.yml, in its order. scripts/ci.mjs runs them locally; tests/scripts.test.mjs checks that they match the workflow.

/**
 * The commands of the workflow, in its order.
 * @type {readonly (readonly string[])[]}
 */
const steps = [
  ["npm", "ci"],
  ["npm", "run", "format:check"],
  ["npm", "run", "solvers:build"],
  ["npm", "run", "lint:go"],
  ["npm", "test"],
  ["npm", "run", "lint:ts"],
];

export { steps };
