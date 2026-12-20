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

async function get(p) {
  for (let i = 0; i < 100; i++) {
    try {
      return await fetch(`http://127.0.0.1:${port}${p}`);
    } catch {
      await new Promise((r) => setTimeout(r, 200));
    }
  }
  throw new Error("server did not start");
}

try {
  const ok = await get("/api/total?price=4.5&qty=3&discount=2");
  assert.equal(ok.status, 200);
  assert.deepEqual(await ok.json(), { total: 11.5 });
  const bad = await get("/api/total?price=4.5&qty=1.5");
  assert.equal(bad.status, 400);
  assert.match((await bad.json()).error, /PositiveInt .* violated at lineTotal parameter qty \(lib\/cart\.ts:4\): got 1\.5/);
  const page = await get("/");
  assert.match(await page.text(), /Green tea \(multiple\)(<!-- -->)?: (<!-- -->)?11\.5/);
  console.log("GET /api/total: 200 {total: 11.5} for valid input, 400 ContractViolation for qty 1.5; page renders 11.5");
} finally {
  server.kill();
}
