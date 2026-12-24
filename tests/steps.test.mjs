// Tests what scripts/steps.mjs states about this repository. That a step states what it reads is not tested here: the traced run of the CI proves it (scripts/trace.mjs).
import { EMPTY_LENGTH } from "#scripts/settings.mjs";
import { allSteps } from "#scripts/steps.mjs";
import assert from "node:assert/strict";
import { isKnown } from "#scripts/affected.mjs";
import { repositoryFiles } from "#scripts/changes.mjs";
import { test } from "node:test";

const files = await repositoryFiles();
const steps = await allSteps(files);

await test("every file of the repository is known to a step or listed with the reason", () => {
  assert.deepEqual(
    files.filter((file) => !isKnown(steps, file)),
    [],
  );
});

await test("without z3 the tests of Go still run, because those that ask it skip themselves", () => {
  const tests = steps.filter(({ name }) => name === "go");
  assert.ok(tests.some(({ usesZ3 = false }) => usesZ3));
  assert.ok(tests.every(({ needsZ3 = false }) => !needsZ3));
});

await test("every Go step names its package, because without one Go would test the folder it runs in", () => {
  const commands = steps.filter(({ name }) => ["go", "vet"].includes(name));
  assert.ok(commands.length > EMPTY_LENGTH);
  assert.ok(commands.every(({ command, item }) => command.includes(`./${item}`)));
});
