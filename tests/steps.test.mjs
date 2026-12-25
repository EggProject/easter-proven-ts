// Tests what scripts/steps.mjs states about this repository. That a step states what it reads is not tested here: the traced run of the CI proves it (scripts/trace.mjs).
import { EMPTY_LENGTH, REPOSITORY_ROOT } from "#scripts/settings.mjs";
import { allSteps } from "#scripts/steps.mjs";
import assert from "node:assert/strict";
import { isKnown } from "#scripts/affected.mjs";
import { lstat } from "node:fs/promises";
import path from "node:path";
import { repositoryFiles } from "#scripts/changes.mjs";
import { test } from "node:test";

const LINK_TO_SKILLS = ".claude/skills";

const files = await repositoryFiles();
const steps = await allSteps(files);

await test("every file of the repository is known to a step or listed with the reason", () => {
  assert.deepEqual(
    files.filter((file) => !isKnown(steps, file)),
    [],
  );
});

// What a link leads to changes without a change of the link, and .gitmodules can hide a new commit of a submodule from Git. An expression of a step does not match a line break in a name.
await test("the repository has no other link than the one to the skills, no submodule and no name with a control character or a line break", async () => {
  const kinds = await Promise.all(
    files.map(async (file) => {
      const status = await lstat(path.join(REPOSITORY_ROOT, file));
      return { file, isPlain: status.isFile() && !/[\p{Cc}\p{Zl}\p{Zp}]/u.test(file) };
    }),
  );
  assert.deepEqual(
    kinds.filter(({ isPlain }) => !isPlain).map(({ file }) => file),
    [LINK_TO_SKILLS],
  );
});

// The name of a fixture or of an example is a part of the expression that selects its test, and an expression that matches no test succeeds.
await test("the name of a step has no character with a meaning in an expression", () => {
  assert.deepEqual(
    steps.map(({ item }) => item).filter((item) => !/^[\w./ -]*$/u.test(item)),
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
