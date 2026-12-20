// Starts the production server and calls the backend route: valid input is
// answered, invalid input is rejected by the contract entry check (HTTP 400).
import assert from "node:assert/strict";
import { spawn } from "node:child_process";
import path from "node:path";
import { fileURLToPath } from "node:url";

const here = path.dirname(fileURLToPath(import.meta.url));
const port = 3000 + Math.floor(Math.random() * 2000);
const next = path.join(here, "node_modules", "next", "dist", "bin", "next");
const server = spawn(process.execPath, [next, "start", "-p", String(port)], { cwd: here, stdio: "pipe", env: { ...process.env, NEXT_TELEMETRY_DISABLED: "1" } });

async function get(requestPath) {
  for (let attempt = 0; attempt < 100; attempt++) {
    try {
      return await fetch(`http://127.0.0.1:${port}${requestPath}`);
    } catch {
      await new Promise((resolve) => setTimeout(resolve, 200));
    }
  }
  throw new Error("server did not start");
}

try {
  const valid = await get("/api/total?price=4.5&quantity=3&discount=2");
  assert.equal(valid.status, 200);
  assert.deepEqual(await valid.json(), { total: 11.5 });
  const invalid = await get("/api/total?price=4.5&quantity=1.5");
  assert.equal(invalid.status, 400);
  assert.equal((await invalid.json()).error, "invalid quantity: 1.5");
  const page = await get("/");
  assert.match(await page.text(), /Green tea \(multiple\)(<!-- -->)?: (<!-- -->)?11\.5/);
  console.log("GET /api/total: 200 {total: 11.5} for valid input, 400 invalid quantity for 1.5; page renders 11.5");
} finally {
  server.kill();
}
