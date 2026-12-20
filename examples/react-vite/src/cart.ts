import type { NonEmptyString, NonNegative, Percent, PositiveInt } from "@ts-contracts/types";

/**
 * Price of one cart line.
 * @param {NonNegative} price - The price of one item.
 * @param {PositiveInt} quantity - The number of items.
 * @returns {NonNegative} The price of all items of the line.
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
 * @param {NonNegative} total - The price before the discount.
 * @param {NonNegative} discount - The amount to subtract.
 * @returns {NonNegative} The price after the discount.
 */
const applyDiscount = (total: NonNegative, discount: NonNegative): NonNegative => {
  const free = 0;
  return discount >= total ? free : total - discount;
};

/**
 * Takes `rate` percent off the total.
 * @param {NonNegative} total - The price before the reduction.
 * @param {Percent} rate - The reduction in percent.
 * @returns {NonNegative} The price after the reduction.
 */
const percentOff = (total: NonNegative, rate: Percent): NonNegative => {
  const free = 0;
  if (rate === free) {
    return total;
  }
  const whole = 100;
  const cut = (total * rate) / whole;
  return cut >= total ? free : total - cut;
};

/**
 * Rounds to whole cents.
 * @param {NonNegative} amount - The amount to round.
 * @returns {NonNegative} The amount rounded to whole cents.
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
 * @param {PositiveInt} quantity - The quantity of the line.
 * @param {PositiveInt} more - The number of items to add.
 * @returns {PositiveInt} The new quantity.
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
 * @param {NonEmptyString} name - The name of the product.
 * @param {PositiveInt} quantity - The quantity of the line.
 * @returns {NonEmptyString} The name, marked when the line has more than one item.
 */
const lineLabel = (name: NonEmptyString, quantity: PositiveInt): NonEmptyString => {
  const single = 1;
  // oxlint-disable-next-line eslint/prefer-template -- the prover models + on strings, not template literals (README, What the prover covers)
  return quantity > single ? name + " (multiple)" : name;
};

/**
 * Reads a price from untrusted input (a form field, a query parameter).
 * @param {number} value - The number read from the input.
 * @returns {NonNegative} The price.
 */
const parsePrice = (value: number): NonNegative => {
  const free = 0;
  if (!Number.isFinite(value) || value < free) {
    throw new RangeError(`invalid price: ${String(value)}`);
  }
  return value;
};

/**
 * Reads a quantity from untrusted input.
 * @param {number} value - The number read from the input.
 * @returns {PositiveInt} The quantity.
 */
const parseQuantity = (value: number): PositiveInt => {
  const none = 0;
  // oxlint-disable-next-line unicorn-js/prefer-number-is-safe-integer -- the prover models Number.isInteger, not Number.isSafeInteger (README, What the prover covers)
  if (!Number.isInteger(value) || value <= none) {
    throw new RangeError(`invalid quantity: ${String(value)}`);
  }
  return value;
};

/**
 * Reads a discount rate in percent from untrusted input.
 * @param {number} value - The number read from the input.
 * @returns {Percent} The rate in percent.
 */
const parsePercent = (value: number): Percent => {
  const none = 0;
  const whole = 100;
  if (!(value >= none && value <= whole)) {
    throw new RangeError(`invalid percent: ${String(value)}`);
  }
  return value;
};

/**
 * Reads a product name from untrusted input.
 * @param {string} value - The text read from the input.
 * @returns {NonEmptyString} The name.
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
