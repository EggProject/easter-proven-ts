// Tests of scripts/container.mjs with a fake Docker: what it creates carries the label and the name of this checkout, and the clean-up removes that and nothing else.
import {
  COMMAND_FAILED,
  EXECUTABLE_MODE,
  PROJECT_NAME,
  REPOSITORY_ROOT,
  SCRIPTS_PATH,
  SUCCESS,
} from "#scripts/settings.mjs";
import { cp, mkdtemp, readFile, rm, writeFile } from "node:fs/promises";
import assert from "node:assert/strict";
import os from "node:os";
import path from "node:path";
import { runCaptured } from "#scripts/child-process.mjs";
import { test } from "node:test";

const DOCKER_FAILED = 1;
// It names another builder, so it says nothing about the one of the checkout.
const FAILURE_TEXT = 'ERROR: no builder "another-builder" found';

// Writes its arguments into the log, one call per line, and answers as Docker does: with the objects of FAKE_OBJECTS set, one container, two images (one listed twice), one volume and the builder of the checkout exist. The builder cannot reach its container: buildx still describes it and succeeds, with the error in a line of the description.
const FAKE_DOCKER = `#!/bin/sh
printf '%s\\n' "$*" >>"$FAKE_LOG"
if [ "$1 $2" = "$FAKE_FAILURE" ]; then
  echo '${FAILURE_TEXT}' >&2
  exit ${DOCKER_FAILED}
fi
if [ "$1" = run ]; then exit ${COMMAND_FAILED}; fi
if [ "$1 $2" = "buildx inspect" ]; then
  if [ "$3" != "$FAKE_OBJECTS" ]; then
    printf 'ERROR: no builder "%s" found\\n' "$3" >&2
    exit ${DOCKER_FAILED}
  fi
  printf 'Name:   %s\\nDriver: docker-container\\nError:  failed to connect\\n' "$3"
fi
if [ -n "$FAKE_OBJECTS" ]; then
  case "$1 $2" in
    "container ls") echo container1 ;;
    "image ls") printf 'image1\\nimage2\\nimage1\\n' ;;
    "volume ls") echo volume1 ;;
  esac
fi
`;

/**
 * What the fake Docker answers: the name of the builder, when the objects of the checkout exist, and the first two words of the call that fails. With isCopy set, the script runs as a copy in a checkout of its own.
 * @typedef {{ readonly objects?: string, readonly failure?: string, readonly isCopy?: boolean }} FakeAnswers
 */

/**
 * What a run of the script did: its exit status, its output and the calls of Docker.
 * @typedef {{ readonly status: number, readonly output: string, readonly calls: readonly string[] }} FakeRun
 */

/**
 * Runs scripts/container.mjs with the fake Docker of a directory.
 * @param {string} directory - An empty directory.
 * @param {readonly string[]} commandArguments - The arguments of the script.
 * @param {FakeAnswers} answers - What the fake answers.
 * @returns {Promise<FakeRun>} What the run did.
 */
const runWithFake = async (directory, commandArguments, answers) => {
  const log = path.join(directory, "log");
  await writeFile(path.join(directory, "docker"), FAKE_DOCKER, { mode: EXECUTABLE_MODE });
  const environment = {
    FAKE_FAILURE: answers.failure ?? "",
    FAKE_LOG: log,
    FAKE_OBJECTS: answers.objects ?? "",
    PATH: `${directory}${path.delimiter}${process.env.PATH ?? ""}`,
  };
  if (answers.isCopy === true) {
    // Without the installed packages: another test installs them again at the same time.
    await cp(SCRIPTS_PATH, path.join(directory, "scripts"), {
      filter: (source) => path.basename(source) !== "node_modules",
      recursive: true,
    });
  }
  const checkout = answers.isCopy === true ? directory : REPOSITORY_ROOT;
  const script = path.join(checkout, "scripts", "container.mjs");
  const result = await runCaptured(process.execPath, [script, ...commandArguments], {
    directory: REPOSITORY_ROOT,
    environment,
  });
  const text = await readFile(log, "utf8");
  return { calls: text.trimEnd().split("\n"), output: result.output, status: result.status };
};

/**
 * Runs scripts/container.mjs with a fake Docker in a directory of its own.
 * @param {readonly string[]} commandArguments - The arguments of the script.
 * @param {FakeAnswers} answers - What the fake answers.
 * @returns {Promise<FakeRun>} What the run did.
 */
const runContainer = async (commandArguments, answers) => {
  const directory = await mkdtemp(path.join(os.tmpdir(), `${PROJECT_NAME}-container-`));
  try {
    return await runWithFake(directory, commandArguments, answers);
  } finally {
    await rm(directory, { force: true, recursive: true });
  }
};

/**
 * The name a run gives to the builder.
 * @param {readonly string[]} calls - The calls of Docker.
 * @returns {string} The name, or an empty text.
 */
const builderName = (calls) =>
  /--name (?<name>easter-proven-ts-[0-9a-f]+)$/mu.exec(calls.join("\n"))?.groups?.name ?? "";

const first = await runContainer(["run", "npm", "run", "lint:go"], {});
const name = builderName(first.calls);
assert.notEqual(name, "", "the builder has a name of its own");
const label = `${PROJECT_NAME}=${name}`;

await test("run creates everything with the label and the name of the checkout and returns the status of the command", () => {
  assert.equal(first.status, COMMAND_FAILED);
  assert.deepEqual(first.calls, [
    `buildx inspect ${name}`,
    `buildx create --driver docker-container --name ${name}`,
    `buildx build --builder ${name} --load --label ${label} --tag ${name} ${REPOSITORY_ROOT}`,
    `volume create --label ${label} ${name}`,
    `run --rm --init --name ${name} --hostname ${name} --label ${label} --volume ${REPOSITORY_ROOT}:/source:ro --volume ${name}:/workspace ${name} npm run lint:go`,
  ]);
});

await test("two checkouts have two names", async () => {
  const [one, other] = await Promise.all([
    runContainer(["run"], { isCopy: true }),
    runContainer(["run"], { isCopy: true }),
  ]);
  assert.notEqual(builderName(one.calls), "");
  assert.notEqual(builderName(one.calls), builderName(other.calls));
});

await test("run uses the builder that exists and runs npm test by default", async () => {
  const { calls } = await runContainer(["run"], { objects: name });
  assert.ok(
    calls.every((call) => !call.startsWith("buildx create")),
    calls.join("\n"),
  );
  assert.match(calls.join("\n"), /:\/workspace \S+ npm test$/u);
});

await test("run starts no container when the image cannot be built", async () => {
  const { calls, status } = await runContainer(["run"], { failure: "buildx build" });
  assert.notEqual(status, SUCCESS);
  assert.ok(
    calls.every((call) => !call.startsWith("run ")),
    calls.join("\n"),
  );
});

await test("clean removes what carries the label of the checkout, the container first, and its builder", async () => {
  const { calls, status } = await runContainer(["clean"], { objects: name });
  assert.equal(status, SUCCESS);
  assert.deepEqual(calls, [
    `container ls --all --quiet --filter label=${label}`,
    "container rm --force --volumes container1",
    `image ls --all --quiet --filter label=${label}`,
    "image rm --force image1 image2",
    `volume ls --quiet --filter label=${label}`,
    "volume rm volume1",
    `buildx inspect ${name}`,
    `buildx rm ${name}`,
  ]);
});

await test("clean removes nothing when nothing of the checkout exists", async () => {
  const { calls, status } = await runContainer(["clean"], {});
  assert.equal(status, SUCCESS);
  assert.deepEqual(
    calls.filter((call) => / rm /u.test(call)),
    [],
  );
});

await test("run and clean ask only for the builder of the checkout, because a list contacts every builder and context of the computer", async () => {
  const runs = await Promise.all([
    runContainer(["run"], {}),
    runContainer(["run"], { objects: name }),
    runContainer(["clean"], {}),
    runContainer(["clean"], { objects: name }),
  ]);
  for (const { calls } of runs) {
    assert.deepEqual(
      calls.filter((call) => /^buildx (?:inspect|ls)/u.test(call)),
      [`buildx inspect ${name}`],
    );
  }
});

await test("run and clean stop when Docker cannot tell whether the builder exists", async () => {
  const runs = await Promise.all([
    runContainer(["run"], { failure: "buildx inspect" }),
    runContainer(["clean"], { failure: "buildx inspect" }),
  ]);
  for (const { calls, output, status } of runs) {
    assert.notEqual(status, SUCCESS);
    assert.ok(output.includes(FAILURE_TEXT), output);
    assert.ok(calls.join("\n").endsWith(`buildx inspect ${name}`), calls.join("\n"));
  }
});

await test("clean fails when Docker cannot list or remove", async () => {
  const listed = await runContainer(["clean"], { failure: "image ls" });
  const removed = await runContainer(["clean"], { failure: "volume rm", objects: name });
  assert.notEqual(listed.status, SUCCESS);
  assert.notEqual(removed.status, SUCCESS);
});
