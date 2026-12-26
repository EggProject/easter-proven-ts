"use strict";

/**
 * Runs a round of work again and again, without an end. The declaration in index.d.ts describes it. This is the file for "require"; index.mjs has the same function for "import".
 * @param {() => Promise<void>} round - One round of the work.
 * @returns {Promise<never>} A promise that only an error of a round settles.
 */
const runForever = async (round) => {
  for (;;) {
    // oxlint-disable-next-line eslint/no-await-in-loop -- a round begins only after the one before it has ended
    await round();
  }
};

// Nobody can write this property, as nobody can write a name that an ES module exports.
Object.defineProperty(module.exports, "runForever", { enumerable: true, value: runForever });
