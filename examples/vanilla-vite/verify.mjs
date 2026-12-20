// Runs the production bundle against a minimal DOM stub and checks that the contract checks survived bundling: good input renders the total, bad input renders the ContractViolation message.
import { readFile, readdir } from "node:fs/promises";
import assert from "node:assert/strict";
import path from "node:path";
import vm from "node:vm";

/**
 * A stub of an input element: its value and its input listeners.
 * @typedef {{ value: string, listeners: (() => void)[], addEventListener: (type: string, listener: () => void) => void }} InputStub
 */

/**
 * Creates an input element stub with a value.
 * @param {string} value - The value of the input.
 * @returns {InputStub} The stub.
 */
const input = (value) => {
  /**
   * The input listeners of the stub.
   * @type {(() => void)[]}
   */
  const listeners = [];
  return {
    addEventListener: (_type, listener) => {
      listeners.push(listener);
    },
    listeners,
    value,
  };
};

const assets = path.join(import.meta.dirname, "dist", "assets");
const files = await readdir(assets);
const bundle = files.find((fileName) => fileName.endsWith(".js"));
assert.ok(typeof bundle === "string", "the build wrote no JavaScript bundle");
const price = input("4.5");
const quantity = input("2");
const total = { textContent: "" };

/**
 * The elements of the page, by selector.
 * @type {Map<string, unknown>}
 */
const elements = new Map();
elements.set("#price", price).set("#quantity", quantity).set("#total", total);

/**
 * Finds an element of the stub page.
 * @param {string} selector - The selector of the element.
 * @returns {unknown} The element.
 */
const querySelector = (selector) => elements.get(selector);

// The bundle reads the global document of a browser. It runs in a context of its own whose global object holds the stub page, so the global object of this program stays unchanged. Its createElement only serves the modulepreload feature check of Vite.
const page = vm.createContext({
  document: { createElement: () => ({ relList: { supports: () => true } }), querySelector },
});
vm.runInContext(await readFile(path.join(assets, bundle), "utf8"), page, { filename: bundle });
assert.equal(total.textContent, "9");

quantity.value = "1.5";
for (const listener of quantity.listeners) {
  listener();
}
assert.equal(total.textContent, "invalid quantity: 1.5");
console.log("vanilla-vite bundle: total 9 for (4.5, 2); invalid quantity for 1.5");
