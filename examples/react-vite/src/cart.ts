import type {
  NonEmptyString,
  Owned,
  Percent,
  PositiveInteger,
  PositiveOrZeroInteger,
  PositiveOrZeroNumber,
} from "@easter-proven-ts/types";

/**
 * The price of one cart line.
 * @param price - The price of one item.
 * @param quantity - The number of items.
 * @returns The price of all items of the line.
 */
const lineTotal = (
  price: PositiveOrZeroNumber,
  quantity: PositiveInteger,
): PositiveOrZeroNumber => {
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
const applyDiscount = (
  total: PositiveOrZeroNumber,
  discount: PositiveOrZeroNumber,
): PositiveOrZeroNumber => {
  const lowestPrice = 0;
  return discount >= total ? lowestPrice : total - discount;
};

/**
 * Takes `rate` percent off the total.
 * @param total - The price before the reduction.
 * @param rate - The reduction in percent.
 * @returns The price after the reduction.
 */
const percentOff = (total: PositiveOrZeroNumber, rate: Percent): PositiveOrZeroNumber => {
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
const roundCents = (amount: PositiveOrZeroNumber): PositiveOrZeroNumber => {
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
const addQuantity = (quantity: PositiveInteger, more: PositiveInteger): PositiveInteger => {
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
const lineLabel = (name: NonEmptyString, quantity: PositiveInteger): NonEmptyString => {
  const singleItem = 1;
  // oxlint-disable-next-line eslint/prefer-template -- the prover models + on strings, not template literals (docs/wiki/How-the-Proof-Works.md)
  return quantity > singleItem ? name + " (multiple)" : name;
};

/**
 * Reads a price from untrusted input (a form field, a query parameter).
 * @param value - The number read from the input.
 * @returns The price.
 */
const parsePrice = (value: number): PositiveOrZeroNumber => {
  const lowestPrice = 0;
  if (!Number.isFinite(value) || value < lowestPrice) {
    throw new RangeError(`invalid price: ${String(value)}`);
  }
  return value;
};

/**
 * Waits for a price that a price service or a database answers with. The number comes from outside the program and is not analysed; parsePrice guards it, so the promise is proven to resolve to a PositiveOrZeroNumber, and the emitted code checks the value it resolves to.
 * @param answer - The pending answer of the service.
 * @returns The price.
 */
const lookupPrice = async (answer: Readonly<Promise<number>>): Promise<PositiveOrZeroNumber> =>
  parsePrice(await answer);

/**
 * Reads a quantity from untrusted input.
 * @param value - The number read from the input.
 * @returns The quantity.
 */
const parseQuantity = (value: number): PositiveInteger => {
  const noItems = 0;
  const largestSafeInteger = 9_007_199_254_740_991;
  // oxlint-disable-next-line unicorn-js/prefer-number-is-safe-integer -- the prover models Number.isInteger, not Number.isSafeInteger (docs/wiki/How-the-Proof-Works.md)
  if (!Number.isInteger(value) || value <= noItems || value > largestSafeInteger) {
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

/**
 * One line of a cart: a product, its price and how many of it.
 */
interface Item {
  readonly name: NonEmptyString;
  readonly price: PositiveOrZeroNumber;
  readonly quantity: PositiveInteger;
}

/**
 * A cart: its lines, in the order they were added.
 */
interface Cart {
  readonly items: readonly Item[];
}

/**
 * A cart without lines.
 * @returns The cart.
 */
const emptyCart = (): Cart => ({ items: [] });

/**
 * Adds a line to a cart. It takes ownership of both (Owned): the new cart holds the lines of cart and item, so the caller cannot use them afterwards.
 * @param cart - The cart.
 * @param item - The line to add.
 * @returns A new cart with the line after the lines of cart.
 */
const addItem = (cart: Owned<Cart>, item: Owned<Item>): Cart => ({ items: [...cart.items, item] });

/**
 * Reads a line from untrusted input.
 * @param name - The text read for the product name.
 * @param price - The number read for the price.
 * @param quantity - The number read for the quantity.
 * @returns The line.
 */
const parseItem = (name: string, price: number, quantity: number): Item => {
  return {
    name: parseName(name),
    price: parsePrice(price),
    quantity: parseQuantity(quantity),
  };
};

/**
 * The price of each line of a cart.
 * @param cart - The cart.
 * @returns The line totals, in the order of the lines.
 */
const lineTotals = (cart: Cart): readonly PositiveOrZeroNumber[] =>
  cart.items.map((item: Item): PositiveOrZeroNumber => lineTotal(item.price, item.quantity));

/**
 * The price of the first line of a cart.
 * @param cart - The cart.
 * @returns The total of its first line, or 0 for an empty cart.
 */
const firstLineTotal = (cart: Cart): PositiveOrZeroNumber => {
  const totals = lineTotals(cart);
  const firstLine = 0;
  const noTotal = 0;
  return totals.length > firstLine ? totals[firstLine] : noTotal;
};

/**
 * The quantity of a product in a cart.
 * @param cart - The cart.
 * @param name - The name of the product.
 * @returns The quantity of its first line, or 0 when the cart has none.
 */
const quantityOf = (cart: Cart, name: NonEmptyString): PositiveOrZeroInteger => {
  const found = cart.items.find((item: Item): boolean => item.name === name);
  const noItems = 0;
  return found ? found.quantity : noItems;
};

export type { Cart, Item };

export {
  addItem,
  addQuantity,
  applyDiscount,
  emptyCart,
  firstLineTotal,
  lineLabel,
  lineTotal,
  lineTotals,
  lookupPrice,
  parseItem,
  parseName,
  parsePercent,
  parsePrice,
  parseQuantity,
  percentOff,
  quantityOf,
  roundCents,
};
