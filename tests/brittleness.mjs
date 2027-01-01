// Looks for brittle proofs in a fixture or an example, for fixtures.test.mjs and examples.test.mjs (docs/ci.md).
import { BRITTLENESS_PATH, SUCCESS } from "#scripts/settings.mjs";
import assert from "node:assert/strict";
import { runCaptured } from "#scripts/child-process.mjs";

/**
 * Asks z3 every proof of a project again in several variants, and fails when a proof is lost or comes too near to its limit. The time and the steps are printed.
 * @param {string} directory - The folder with the tsconfig.json.
 * @returns {Promise<void>} When no proof is brittle.
 */
const expectNoBrittleProof = async (directory) => {
  const { output, status } = await runCaptured(BRITTLENESS_PATH, [directory], {
    directory,
    environment: process.env,
  });
  console.log(output);
  assert.equal(
    status,
    SUCCESS,
    `the check of ${directory} for brittle proofs ended with the status ${status}\n${output}`,
  );
};

export { expectNoBrittleProof };
