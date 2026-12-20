// Runs the production bundle against a minimal DOM stub and checks that the
// contract checks survived bundling: good input renders the total, bad input
// renders the ContractViolation message.
import assert from "node:assert/strict";
import { readdirSync } from "node:fs";
import path from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";

const here = path.dirname(fileURLToPath(import.meta.url));
const assets = path.join(here, "dist", "assets");
const bundle = readdirSync(assets).find((f) => f.endsWith(".js"));

const listeners = [];
const input = (value) => ({ value, addEventListener: (_type, fn) => listeners.push(fn) });
const elements = { "#price": input("4.5"), "#qty": input("2"), "#total": { textContent: "" } };
// createElement only serves Vite's modulepreload feature check.
globalThis.document = {
  querySelector: (sel) => elements[sel] ?? null,
  createElement: () => ({ relList: { supports: () => true } }),
};

await import(pathToFileURL(path.join(assets, bundle)).href);
assert.equal(elements["#total"].textContent, "9");

elements["#qty"].value = "1.5";
assert.throws(
  () => listeners[0](),
  (e) => e.name === "ContractViolation" && /PositiveInt .* violated at render parameter qtyValue \(src\/main\.ts:10\): got 1\.5/.test(e.message),
);
console.log("vanilla-vite bundle: total 9 for (4.5, 2); ContractViolation for qty 1.5");
