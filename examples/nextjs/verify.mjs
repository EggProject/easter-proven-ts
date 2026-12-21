// Starts the production server and calls the backend route: valid input is answered, invalid input is rejected by the contract entry check (HTTP 400).
import assert from "node:assert/strict";
import { setTimeout as delay } from "node:timers/promises";
import path from "node:path";
import { spawn } from "node:child_process";

const lowestPort = 3000;
const portRange = 2000;
const maximumAttempts = 100;
const retryDelay = 200;
const success = 200;
const badRequest = 400;
const oneAttempt = 1;
const port = lowestPort + Math.floor(Math.random() * portRange);
const next = path.join(import.meta.dirname, "node_modules", "next", "dist", "bin", "next");
const server = spawn(process.execPath, [next, "start", "-p", String(port)], {
  cwd: import.meta.dirname,
  env: { ...process.env, NEXT_TELEMETRY_DISABLED: "1" },
  stdio: "pipe",
});

/**
 * Requests a path of the server, and retries while the server starts.
 * @param {string} requestPath - The path and the query to request.
 * @param {number} attemptsLeft - How many more attempts are allowed.
 * @returns {Promise<Response>} The response.
 */
const get = async (requestPath, attemptsLeft) => {
  try {
    return await fetch(`http://127.0.0.1:${port}${requestPath}`);
  } catch (error) {
    if (attemptsLeft <= oneAttempt) {
      throw new Error("server did not start", { cause: error });
    }
    await delay(retryDelay);
    return get(requestPath, attemptsLeft - oneAttempt);
  }
};

try {
  const valid = await get("/api/total?price=4.5&quantity=3&discount=2", maximumAttempts);
  assert.equal(valid.status, success);
  assert.deepEqual(await valid.json(), { total: 11.5 });
  const invalid = await get("/api/total?price=4.5&quantity=1.5", maximumAttempts);
  assert.equal(invalid.status, badRequest);
  assert.deepEqual(await invalid.json(), { error: "invalid quantity: 1.5" });
  const page = await get("/", maximumAttempts);
  assert.match(await page.text(), /Green tea \(multiple\)(?:<!-- -->)?: (?:<!-- -->)?11\.5/u);
  console.log(
    "GET /api/total: 200 {total: 11.5} for valid input, 400 invalid quantity for 1.5; page renders 11.5",
  );
} finally {
  server.kill();
}
