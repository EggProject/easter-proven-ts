// Reads every file of the repository. It stands apart from tests/scripts.test.mjs because every change affects it.
import { lstat, readFile } from "node:fs/promises";
import { REPOSITORY_ROOT } from "#scripts/settings.mjs";
import assert from "node:assert/strict";
import { isUtf8 } from "node:buffer";
import path from "node:path";
import { runCaptured } from "#scripts/child-process.mjs";
import { test } from "node:test";

// The CodeQL extractor of JavaScript and TypeScript, a required check, crashed on a file with bytes that are not valid UTF-8. A fixture that needs them names them with markers (tests/fixtures.test.mjs).
await test("every file of the repository is valid UTF-8", async () => {
  const { output } = await runCaptured("git", ["ls-files", "-z"], { directory: REPOSITORY_ROOT });
  const files = output.split("\0").filter((file) => file !== "");
  const invalid = await Promise.all(
    files.map(async (file) => {
      const location = path.join(REPOSITORY_ROOT, file);
      // A link to a directory, such as .claude/skills, has no text of its own.
      const status = await lstat(location);
      return !status.isFile() || isUtf8(await readFile(location)) ? [] : [file];
    }),
  );
  assert.ok(files.includes("package.json"));
  assert.deepEqual(invalid.flat(), []);
});
