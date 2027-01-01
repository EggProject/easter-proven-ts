// Runs the calls of the emitted JavaScript that the expect.json of a fixture states. tests/fixtures.test.mjs uses it for every fixture with a build.
import assert from "node:assert/strict";
import path from "node:path";
import { pathToFileURL } from "node:url";
import vm from "node:vm";

/**
 * @typedef {import("#scripts/ttsc-diagnostics.mjs").RuntimeCall} RuntimeCall
 */

/**
 * Checks the promise a call returns: it resolves to the expected value, or it rejects with the expected error.
 * @param {RuntimeCall} call - The call.
 * @param {unknown} result - What the call returned.
 */
const checkSettled = async (call, result) => {
  assert.ok(result instanceof Promise, `${call.expression} should return a promise`);
  if ("rejects" in call) {
    await assert.rejects(
      result,
      (error) => {
        return (
          Error.isError(error) &&
          error.name === call.rejects &&
          error.message.includes(call.message ?? "")
        );
      },
      `${call.expression} should reject with ${call.rejects ?? ""}`,
    );
    return;
  }
  assert.deepEqual(await result, call.resolves, call.expression);
};

/**
 * Runs a call of the emitted JavaScript and checks what it returns, throws, resolves to or rejects with.
 * @param {RuntimeCall} call - The call.
 * @param {string} outputDirectory - Where the JavaScript was emitted.
 */
const checkRuntimeCall = async (call, outputDirectory) => {
  const emitted = /** @type {{ default: unknown }} */ (
    await import(pathToFileURL(path.join(outputDirectory, call.module)).href)
  );
  /**
   * Evaluates the expression of the call with the emitted module as module.
   * @returns {unknown} Its value.
   */
  const evaluate = () => {
    const value = /** @type {unknown} */ (
      vm.runInNewContext(call.expression, { module: emitted.default })
    );
    return value;
  };
  if ("throws" in call) {
    assert.throws(
      evaluate,
      (error) => {
        return (
          Error.isError(error) &&
          error.name === call.throws &&
          error.message.includes(call.message ?? "")
        );
      },
      `${call.expression} should throw ${call.throws ?? ""}`,
    );
    return;
  }
  if ("resolves" in call || "rejects" in call) {
    await checkSettled(call, evaluate());
    return;
  }
  assert.deepEqual(evaluate(), call.returns, call.expression);
};

export { checkRuntimeCall };
