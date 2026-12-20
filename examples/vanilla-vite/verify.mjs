// Runs the production bundle against a minimal DOM stub and checks that the
// contract checks survived bundling: good input renders the total, bad input
// renders the ContractViolation message.
import assert from "node:assert/strict";
import { readdirSync } from "node:fs";
import path from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";

const here = path.dirname(fileURLToPath(import.meta.url));
const assets = path.join(here, "dist", "assets");
const bundle = readdirSync(assets).find((fileName) => fileName.endsWith(".js"));

const listeners = [];
const input = (value) => ({ value, addEventListener: (_type, listener) => listeners.push(listener) });
const elements = { "#price": input("4.5"), "#quantity": input("2"), "#total": { textContent: "" } };
// createElement only serves Vite's modulepreload feature check.
globalThis.document = {
  querySelector: (selector) => elements[selector] ?? null,
  createElement: () => ({ relList: { supports: () => true } }),
};

await import(pathToFileURL(path.join(assets, bundle)).href);
assert.equal(elements["#total"].textContent, "9");

elements["#quantity"].value = "1.5";
listeners[0]();
assert.equal(elements["#total"].textContent, "invalid quantity: 1.5");
console.log("vanilla-vite bundle: total 9 for (4.5, 2); invalid quantity for 1.5");
