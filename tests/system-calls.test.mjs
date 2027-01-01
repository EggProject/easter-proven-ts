// Tests that the traces of a command that starts very many processes are read, and which question counts as no access (scripts/system-calls.mjs). What a line of a trace says is tested in trace.test.mjs.
import { REPOSITORY_ROOT, SUCCESS } from "#scripts/settings.mjs";
import { addCall, readTrace, runUnderStrace } from "#scripts/system-calls.mjs";
import { mkdir, writeFile } from "node:fs/promises";
import { pathWith, withDirectory, writeExecutable } from "./setup-fakes.mjs";
import assert from "node:assert/strict";
import path from "node:path";
import { pathToFileURL } from "node:url";
import { runCaptured } from "#scripts/child-process.mjs";
import { test } from "node:test";

const PROCESSES = 400;
const OPEN_FILES = 128;
const READER = `const { readTrace } = await import(process.argv[1]);
const { found } = await readTrace(process.argv[2], "/work");
console.log(found.size);`;

await test("a command may start more processes than a program may have files open", async () => {
  await withDirectory(async (directory) => {
    await Promise.all(
      Array.from({ length: PROCESSES }, async (_item, index) =>
        writeFile(path.join(directory, `process.${index}`), `access("${index}", F_OK) = 0\n`),
      ),
    );
    const reader = pathToFileURL(path.join(REPOSITORY_ROOT, "scripts", "system-calls.mjs")).href;
    const limited = ["-c", `ulimit -n ${OPEN_FILES} && exec "$@"`, "sh", process.execPath];
    const { output, status } = await runCaptured(
      "sh",
      [...limited, "--input-type=module", "--eval", READER, reader, directory],
      { directory, environment: process.env },
    );
    assert.deepEqual(
      { output: output.trim(), status },
      { output: String(PROCESSES), status: SUCCESS },
    );
  });
});

// Stands in for strace: two processes that got the same number, one after the other. Like the real one, it empties the file of a process first, but not in the append mode.
const REUSED_NUMBER = `#!/bin/sh
for argument in "$@"; do
  case $argument in
    --output=*) file=\${argument#--output=}.7 ;;
    --output-append-mode) append=yes ;;
  esac
done
for name in first second; do
  [ "$append" = yes ] || : > "$file"
  echo "access(\\"/$name\\", F_OK) = 0" >> "$file"
done
`;

await test("a later process with the number of an ended one does not remove what that one read", async () => {
  await withDirectory(async (directory) => {
    const programs = path.join(directory, "programs");
    const output = path.join(directory, "output");
    await mkdir(output);
    await writeExecutable(path.join(programs, "strace"), REUSED_NUMBER);
    const environment = { PATH: pathWith(programs) };
    const { status } = await runUnderStrace(["true"], { directory, environment }, output);
    const { found } = await readTrace(output, directory);
    assert.deepEqual(
      { found: [...found], status },
      { found: ["/first", "/second"], status: SUCCESS },
    );
  });
});

/**
 * Reads lines of strace.
 * @param {readonly string[]} lines - The lines of one process.
 * @returns {{ readonly found: readonly string[], readonly missing: readonly string[] }} The paths.
 */
const accessesOf = (lines) => {
  /**
   * The paths of the lines.
   * @type {{ readonly found: Set<string>, readonly listed: Set<string>, readonly missing: Set<string> }}
   */
  const accesses = { found: new Set(), listed: new Set(), missing: new Set() };
  for (const line of lines) {
    addCall(line, "/work", accesses);
  }
  return { found: [...accesses.found], missing: [...accesses.missing] };
};

await test("a question for the letters of a name reads neither of the two names", () => {
  const other = 'lstat("/work/README.md", 0x1) = -1 ENOENT (No such file or directory)';
  const name = 'lstat("/work/readme.MD", {st_mode=S_IFREG|0644, st_size=5, ...}) = 0';
  const opened = 'openat(AT_FDCWD</work>, "readme.MD", O_RDONLY) = 3</work/readme.MD>';
  const read = { found: ["/work/readme.MD"], missing: [] };
  assert.deepEqual(accessesOf([other, name]), { found: [], missing: [] });
  assert.deepEqual(accessesOf([opened, other, name]), read);
  assert.deepEqual(accessesOf([other, name, opened]), read);
  assert.deepEqual(accessesOf([name]), read);
  assert.deepEqual(accessesOf([other]), { found: [], missing: ["/work/README.md"] });
});
