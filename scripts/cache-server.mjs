// Asks the cache server for a sign of life before Turborepo starts. Turborepo waits the whole time limit of turbo.json for each task again when the server takes a connection and does not answer, so a run of many tasks would never end.
import { CACHE_SERVER_TIMEOUT, MILLISECONDS_IN_SECOND } from "./settings.mjs";
import { constants } from "node:http2";
import http from "node:http";

// The address with which Turborepo asks whether the cache is on.
const STATUS = "v8/artifacts/status";

/**
 * Whether the server answers. What it answers says nothing here: Turborepo reads that itself.
 * @param {string} address - The address of the server, which is a secret: no message may have it.
 * @returns {Promise<boolean>} False without an answer in time, and when the server says that it cannot work.
 */
const isAnswering = async (address) => {
  try {
    const { status } = await fetch(`${address.replace(/\/$/u, "")}/${STATUS}`, {
      signal: AbortSignal.timeout(CACHE_SERVER_TIMEOUT * MILLISECONDS_IN_SECOND),
    });
    return status < constants.HTTP_STATUS_INTERNAL_SERVER_ERROR;
  } catch {
    return false;
  }
};

/**
 * What Turborepo gets besides the environment.
 * @param {Readonly<Record<string, string | undefined>>} environment - The environment.
 * @returns {Promise<Readonly<Record<string, string>>>} Nothing, or the variable that leaves the server out.
 */
const variablesOfCache = async ({ TURBO_API: address = "" }) => {
  if (address === "") {
    return {};
  }
  // As Turborepo does, and unlike fetch by itself.
  http.setGlobalProxyFromEnv();
  if (await isAnswering(address)) {
    return {};
  }
  console.log(
    "NOTICE: the cache server does not answer. This run takes nothing from it and stores nothing on it.",
  );
  return { TURBO_CACHE: "local:rw" };
};

export { variablesOfCache };
