// Tests that a run goes on without the cache server when that does not answer (scripts/cache-server.mjs). A server of the test on this computer stands in for it.
import { SCRIPTS_PATH, SUCCESS } from "#scripts/settings.mjs";
import { cp, readFile, writeFile } from "node:fs/promises";
import assert from "node:assert/strict";
import { constants } from "node:http2";
import { createServer } from "node:http";
import { once } from "node:events";
import path from "node:path";
import { runCaptured } from "#scripts/child-process.mjs";
import { test } from "node:test";
import { withDirectory } from "./setup-fakes.mjs";

const ASK =
  'import { variablesOfCache } from "./cache-server.mjs"; console.log(JSON.stringify(await variablesOfCache(process.env)));';
const WITHOUT_SERVER = '{"TURBO_CACHE":"local:rw"}';
const NOTICE = /^NOTICE: the cache server does not answer\./mu;

/**
 * Asks with a time limit of one second for the answer.
 * @param {string} address - The address of the server.
 * @returns {Promise<string>} What the program prints: the variables stand in the last line.
 */
const ask = async (address) => {
  return withDirectory(async (directory) => {
    await cp(path.join(SCRIPTS_PATH, "cache-server.mjs"), path.join(directory, "cache-server.mjs"));
    const settings = await readFile(path.join(SCRIPTS_PATH, "settings.mjs"), "utf8");
    const shorter = settings.replace(/(?<=^const CACHE_SERVER_TIMEOUT = )\d+/mu, "1");
    assert.notEqual(shorter, settings);
    await writeFile(path.join(directory, "settings.mjs"), shorter);
    const words = ["--input-type=module", "--eval", ASK];
    const { output, status } = await runCaptured(process.execPath, words, {
      directory,
      environment: { TURBO_API: address },
    });
    assert.equal(status, SUCCESS, output);
    return output.trimEnd();
  });
};

/**
 * Asks a server.
 * @param {import("node:http").RequestListener} listener - What the server does with the question.
 * @returns {Promise<{ readonly address: string, readonly output: string }>} Its address, and what the program prints.
 */
const askServer = async (listener) => {
  const server = createServer(listener).listen({ host: "127.0.0.1", port: 0 });
  try {
    await once(server, "listening");
    const { port } = /** @type {import("node:net").AddressInfo} */ (server.address());
    const address = `http://127.0.0.1:${String(port)}`;
    return { address, output: await ask(address) };
  } finally {
    server.closeAllConnections();
    server.close();
  }
};

/**
 * Answers with a status.
 * @param {number} status - The status.
 * @returns {import("node:http").RequestListener} What the server does.
 */
const answering = (status) => {
  return (_request, response) => {
    response.writeHead(status).end();
  };
};

await test("a server that answers is used, whatever it says about the token", async () => {
  for (const status of [
    constants.HTTP_STATUS_OK,
    constants.HTTP_STATUS_UNAUTHORIZED,
    constants.HTTP_STATUS_NOT_FOUND,
  ]) {
    // oxlint-disable-next-line eslint/no-await-in-loop -- one server at a time
    const { output } = await askServer(answering(status));
    assert.equal(output, "{}");
  }
});

await test("without an answer the run leaves the server out, and says it without the address", async () => {
  const silent = await askServer(() => {
    // The connection stays open.
  });
  const broken = await askServer(answering(constants.HTTP_STATUS_SERVICE_UNAVAILABLE));
  for (const { address, output } of [silent, broken]) {
    assert.match(output, NOTICE);
    assert.ok(output.endsWith(WITHOUT_SERVER));
    assert.ok(!output.includes(address));
  }
  // Nothing listens there any more.
  const gone = await ask(silent.address);
  assert.ok(gone.endsWith(WITHOUT_SERVER));
});

await test("without an address nothing is asked", async () => {
  assert.equal(await ask(""), "{}");
});
