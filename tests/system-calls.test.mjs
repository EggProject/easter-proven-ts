// Tests that the traces of a command that starts very many processes are written and read (scripts/system-calls.mjs). What a line of a trace says is tested in trace.test.mjs. A program in place of strace writes the files, because a task already runs under strace, and a process can have only one tracer (https://man7.org/linux/man-pages/man2/ptrace.2.html).
import { REPOSITORY_ROOT, SUCCESS } from "#scripts/settings.mjs";
import { mkdir, writeFile } from "node:fs/promises";
import { pathWith, withDirectory, writeExecutable } from "./setup-fakes.mjs";
import { readTrace, runUnderStrace } from "#scripts/system-calls.mjs";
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

// It does for two processes with the same number, one after the other, what strace 6.8 does.
const FAKE_STRACE = `#!/bin/sh
append=no
ending='+++ exited with 0 +++'
for option in "$@"; do
  case "$option" in
    --output-append-mode) append=yes ;;
    --quiet=all | --quiet=*exit*) ending='' ;;
    --output=*) output="\${option#--output=}" ;;
  esac
done
for line in "$FIRST_CALL" "$SECOND_CALL"; do
  if [ "$append" = no ]; then : > "$output.7"; fi
  printf 'chdir("sub") = 0\\naccess("%s", F_OK) = 0\\n' "$line" >> "$output.7"
  if [ -n "$ending" ]; then printf '%s\\n' "$ending" >> "$output.7"; fi
done
`;

await test("a process keeps its trace when a later one gets its number", async () => {
  await withDirectory(async (directory) => {
    const programs = path.join(directory, "programs");
    const traces = path.join(directory, "traces");
    await writeExecutable(path.join(programs, "strace"), FAKE_STRACE);
    await mkdir(traces);
    const environment = { FIRST_CALL: "first", PATH: pathWith(programs), SECOND_CALL: "second" };
    const { status } = await runUnderStrace(["true"], { directory, environment }, traces);
    const { found } = await readTrace(traces, "/work");
    assert.equal(status, SUCCESS);
    // The second process begins in the folder of the command again, not in the one of the first.
    assert.deepEqual(found, new Set(["/work/sub", "/work/sub/first", "/work/sub/second"]));
  });
});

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
