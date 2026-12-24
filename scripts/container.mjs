// Runs a command in the Linux container of the Dockerfile, or removes everything that made for this checkout. "node scripts/container.mjs run <command>" builds the image and runs the command (npm test when none is given); "node scripts/container.mjs clean" removes the container, the images, the volume and the builder. Each checkout has its own, so two worktrees never share one. The name says which checkout they belong to, and the label easter-proven-ts carries the same name; nothing without them is touched.
import {
  ARGUMENTS_START,
  CONTAINER_CHECKOUT_PATH,
  CONTAINER_COMMAND,
  CONTAINER_DIGEST_LENGTH,
  CONTAINER_LABEL,
  CONTAINER_VOLUME_PATH,
  EMPTY_LENGTH,
  REPOSITORY_ROOT,
  SUCCESS,
} from "./settings.mjs";
import { runCaptured, runInherited } from "./child-process.mjs";
import { createHash } from "node:crypto";

const DIGEST_START = 0;
const digest = createHash("sha256").update(REPOSITORY_ROOT).digest("hex");
const name = `${CONTAINER_LABEL}-${digest.slice(DIGEST_START, CONTAINER_DIGEST_LENGTH)}`;
const label = `${CONTAINER_LABEL}=${name}`;
const USAGE = "usage: node scripts/container.mjs run [command...] | clean";

/**
 * Runs Docker with the standard streams of this process.
 * @param {readonly string[]} commandArguments - The arguments of Docker.
 * @returns {Promise<void>} When it succeeded.
 * @throws {Error} When it failed.
 */
const docker = async (commandArguments) => {
  const status = await runInherited("docker", commandArguments, { environment: process.env });
  if (status !== SUCCESS) {
    throw new Error(`docker ${commandArguments.join(" ")} failed with the status ${status}`);
  }
};

/**
 * Whether the builder of this checkout exists. It asks for this one only, because "docker buildx ls" contacts every builder and context of the computer, remote ones too.
 * @returns {Promise<boolean>} True when it exists, also when it is stopped or cannot be reached.
 * @throws {Error} When Docker cannot tell whether it exists.
 */
const hasBuilder = async () => {
  const inspected = await runCaptured("docker", ["buildx", "inspect", name], {
    environment: process.env,
  });
  if (inspected.status === SUCCESS) {
    return true;
  }
  // A missing builder has the same exit status as other failures, so only the message tells that it is missing.
  if (inspected.output.includes(`no builder "${name}" found`)) {
    return false;
  }
  throw new Error(`docker cannot inspect the builder ${name}:\n${inspected.output}`);
};

/**
 * Builds the image with the builder of this checkout and runs a command in it.
 * @param {readonly string[]} command - The command.
 * @returns {Promise<number>} The exit status of the command.
 */
const run = async (command) => {
  if (!(await hasBuilder())) {
    await docker(["buildx", "create", "--driver", "docker-container", "--name", name]);
  }
  await docker([
    "buildx",
    "build",
    "--builder",
    name,
    "--load",
    "--label",
    label,
    "--tag",
    name,
    REPOSITORY_ROOT,
  ]);
  await docker(["volume", "create", "--label", label, name]);
  // --init forwards the signals to the command and reaps its children; --rm removes the container also when the command fails.
  // An interrupted run can leave a lock of ttsc in the volume. ttsc takes it over only when the process that holds it is gone from the computer of the same name, and Docker gives every container another one: each check would wait for the lock until its time is over.
  const container = ["--rm", "--init", "--name", name, "--hostname", name, "--label", label];
  const mounts = [
    "--volume",
    `${REPOSITORY_ROOT}:${CONTAINER_CHECKOUT_PATH}:ro`,
    "--volume",
    `${name}:${CONTAINER_VOLUME_PATH}`,
  ];
  const status = await runInherited("docker", ["run", ...container, ...mounts, name, ...command], {
    environment: process.env,
  });
  return status;
};

/**
 * The identifiers of the Docker objects of one kind that carry the label of this checkout.
 * @param {string} kind - The kind: container, image, volume or network.
 * @returns {Promise<string[]>} The identifiers.
 * @throws {Error} When Docker cannot list them.
 */
const labelled = async (kind) => {
  const all = kind === "container" || kind === "image" ? ["--all"] : [];
  const listed = await runCaptured(
    "docker",
    [kind, "ls", ...all, "--quiet", "--filter", `label=${label}`],
    { environment: process.env },
  );
  if (listed.status !== SUCCESS) {
    throw new Error(`docker cannot list the ${kind} objects:\n${listed.output}`);
  }
  return [...new Set(listed.output.split("\n").filter((line) => line !== ""))];
};

/**
 * Removes the Docker objects of one kind that carry the label of this checkout.
 * @param {string} kind - The kind: container, image, volume or network.
 * @param {readonly string[]} options - The options of the removal.
 * @returns {Promise<void>} When they are removed.
 */
const removeLabelled = async (kind, options) => {
  const identifiers = await labelled(kind);
  if (identifiers.length > EMPTY_LENGTH) {
    await docker([kind, "rm", ...options, ...identifiers]);
  }
};

/**
 * Removes the container, the images, the volume and the builder of this checkout. The container goes first, also when it still runs after an interrupted run, because it uses the others.
 * @returns {Promise<void>} When nothing of them is left.
 */
const clean = async () => {
  await removeLabelled("container", ["--force", "--volumes"]);
  await removeLabelled("image", ["--force"]);
  await removeLabelled("volume", []);
  if (await hasBuilder()) {
    await docker(["buildx", "rm", name]);
  }
};

const [action = "", ...command] = process.argv.slice(ARGUMENTS_START);
if (action === "run") {
  process.exitCode = await run(command.length === EMPTY_LENGTH ? CONTAINER_COMMAND : command);
} else if (action === "clean") {
  await clean();
  console.log(`container: nothing named ${name} is left`);
} else {
  throw new Error(USAGE);
}
