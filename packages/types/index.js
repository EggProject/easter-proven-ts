/**
 * Runs a round of work again and again, without an end. The declaration in index.d.ts describes it.
 * @param {() => Promise<void>} round - One round of the work.
 * @returns {Promise<never>} A promise that only an error of a round settles.
 */
const runForever = async (round) => {
  for (;;) {
    // oxlint-disable-next-line eslint/no-await-in-loop -- a round begins only after the one before it has ended
    await round();
  }
};

export { runForever };
