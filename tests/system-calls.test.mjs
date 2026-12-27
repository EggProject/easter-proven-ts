// Tests that the traces of a command that starts very many processes are read (scripts/system-calls.mjs). What a line of a trace says is tested in trace.test.mjs.
import { REPOSITORY_ROOT, SUCCESS } from "#scripts/settings.mjs";
import assert from "node:assert/strict";
import path from "node:path";
import { pathToFileURL } from "node:url";
import { runCaptured } from "#scripts/child-process.mjs";
import { test } from "node:test";
import { withDirectory } from "./setup-fakes.mjs";
import { writeFile } from "node:fs/promises";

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
