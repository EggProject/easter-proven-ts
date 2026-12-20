import type { NonEmptyString, NonNegative, Percent, PositiveInt } from "@easter-proven-ts/types";

/**
 * Price of one cart line.
 * @param price - The price of one item.
 * @param quantity - The number of items.
 * @returns The price of all items of the line.
 */
const lineTotal = (price: NonNegative, quantity: PositiveInt): NonNegative => {
  const total = price * quantity;
  if (total === Infinity) {
    throw new RangeError("line total too large");
  }
  return total;
};

/**
 * Subtracts a fixed discount; never goes below zero.
 * @param total - The price before the discount.
 * @param discount - The amount to subtract.
 * @returns The price after the discount.
 */
const applyDiscount = (total: NonNegative, discount: NonNegative): NonNegative => {
  const lowestPrice = 0;
  return discount >= total ? lowestPrice : total - discount;
};

/**
 * Takes `rate` percent off the total.
 * @param total - The price before the reduction.
 * @param rate - The reduction in percent.
 * @returns The price after the reduction.
 */
const percentOff = (total: NonNegative, rate: Percent): NonNegative => {
  const noReduction = 0;
  if (rate === noReduction) {
    return total;
  }
  const hundredPercent = 100;
  const lowestPrice = 0;
  const cut = (total * rate) / hundredPercent;
  return cut >= total ? lowestPrice : total - cut;
};

/**
 * Rounds to whole cents.
 * @param amount - The amount to round.
 * @returns The amount rounded to whole cents.
 */
const roundCents = (amount: NonNegative): NonNegative => {
  const centsPerUnit = 100;
  const cents = Math.round(amount * centsPerUnit);
  if (cents === Infinity) {
    throw new RangeError("amount too large");
  }
  return cents / centsPerUnit;
};

/**
 * Adds items to a line. Quantities stay safe integers.
 * @param quantity - The quantity of the line.
 * @param more - The number of items to add.
 * @returns The new quantity.
 */
const addQuantity = (quantity: PositiveInt, more: PositiveInt): PositiveInt => {
  const largestSafeInteger = 9_007_199_254_740_991;
  const sum = quantity + more;
  if (sum > largestSafeInteger) {
    throw new RangeError("quantity too large");
  }
  return sum;
};

/**
 * Display label of a line.
 * @param name - The name of the product.
 * @param quantity - The quantity of the line.
 * @returns The name, marked when the line has more than one item.
 */
const lineLabel = (name: NonEmptyString, quantity: PositiveInt): NonEmptyString => {
  const singleItem = 1;
  // oxlint-disable-next-line eslint/prefer-template -- the prover models + on strings, not template literals (README, What the prover covers)
  return quantity > singleItem ? name + " (multiple)" : name;
};

/**
 * Reads a price from untrusted input (a form field, a query parameter).
 * @param value - The number read from the input.
 * @returns The price.
 */
const parsePrice = (value: number): NonNegative => {
  const lowestPrice = 0;
  if (!Number.isFinite(value) || value < lowestPrice) {
    throw new RangeError(`invalid price: ${String(value)}`);
  }
  return value;
};

/**
 * Reads a quantity from untrusted input.
 * @param value - The number read from the input.
 * @returns The quantity.
 */
const parseQuantity = (value: number): PositiveInt => {
  const noItems = 0;
  // oxlint-disable-next-line unicorn-js/prefer-number-is-safe-integer -- the prover models Number.isInteger, not Number.isSafeInteger (README, What the prover covers)
  if (!Number.isInteger(value) || value <= noItems) {
    throw new RangeError(`invalid quantity: ${String(value)}`);
  }
  return value;
};

/**
 * Reads a discount rate in percent from untrusted input.
 * @param value - The number read from the input.
 * @returns The rate in percent.
 */
const parsePercent = (value: number): Percent => {
  const lowestPercent = 0;
  const highestPercent = 100;
  if (!(value >= lowestPercent && value <= highestPercent)) {
    throw new RangeError(`invalid percent: ${String(value)}`);
  }
  return value;
};

/**
 * Reads a product name from untrusted input.
 * @param value - The text read from the input.
 * @returns The name.
 */
const parseName = (value: string): NonEmptyString => {
  const emptyLength = 0;
  if (value.length === emptyLength) {
    throw new RangeError("invalid name: empty");
  }
  return value;
};

export {
  addQuantity,
  applyDiscount,
  lineLabel,
  lineTotal,
  parseName,
  parsePercent,
  parsePrice,
  parseQuantity,
  percentOff,
  roundCents,
};
