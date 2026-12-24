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

// Writes its arguments into the log, one call per line, and answers the lists: with the objects of FAKE_OBJECTS set, one container, two images (one listed twice), one volume and the builder of the checkout exist.
const FAKE_DOCKER = `#!/bin/sh
printf '%s\\n' "$*" >>"$FAKE_LOG"
if [ "$1 $2" = "$FAKE_FAILURE" ]; then exit ${DOCKER_FAILED}; fi
if [ "$1" = run ]; then exit ${COMMAND_FAILED}; fi
if [ "$1 $2" = "buildx ls" ]; then
  echo default
  echo another-builder
fi
if [ -n "$FAKE_OBJECTS" ]; then
  case "$1 $2" in
    "buildx ls") echo "$FAKE_OBJECTS" ;;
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
 * Runs scripts/container.mjs with the fake Docker of a directory.
 * @param {string} directory - An empty directory.
 * @param {readonly string[]} commandArguments - The arguments of the script.
 * @param {FakeAnswers} answers - What the fake answers.
 * @returns {Promise<{ readonly status: number, readonly calls: readonly string[] }>} The exit status and the calls of Docker.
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
    await cp(SCRIPTS_PATH, path.join(directory, "scripts"), { recursive: true });
  }
  const checkout = answers.isCopy === true ? directory : REPOSITORY_ROOT;
  const script = path.join(checkout, "scripts", "container.mjs");
  const result = await runCaptured(process.execPath, [script, ...commandArguments], {
    directory: REPOSITORY_ROOT,
    environment,
  });
  const text = await readFile(log, "utf8");
  return { calls: text.trimEnd().split("\n"), status: result.status };
};

/**
 * Runs scripts/container.mjs with a fake Docker in a directory of its own.
 * @param {readonly string[]} commandArguments - The arguments of the script.
 * @param {FakeAnswers} answers - What the fake answers.
 * @returns {Promise<{ readonly status: number, readonly calls: readonly string[] }>} The exit status and the calls of Docker.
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
const label = `easter-proven-ts=${name}`;

await test("run creates everything with the label and the name of the checkout and returns the status of the command", () => {
  assert.equal(first.status, COMMAND_FAILED);
  assert.deepEqual(first.calls, [
    "buildx ls --format {{.Name}}",
    `buildx create --driver docker-container --name ${name}`,
    `buildx build --builder ${name} --load --label ${label} --tag ${name} ${REPOSITORY_ROOT}`,
    `volume create --label ${label} ${name}`,
    `run --rm --init --name ${name} --label ${label} --volume ${REPOSITORY_ROOT}:/source:ro --volume ${name}:/workspace ${name} npm run lint:go`,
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
    "buildx ls --format {{.Name}}",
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

await test("clean fails when Docker cannot list or remove", async () => {
  const listed = await runContainer(["clean"], { failure: "image ls" });
  const removed = await runContainer(["clean"], { failure: "volume rm", objects: name });
  assert.notEqual(listed.status, SUCCESS);
  assert.notEqual(removed.status, SUCCESS);
});
