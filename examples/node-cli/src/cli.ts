// Usage: node dist/cli.js <price> <quantity> [discount] [percent]
// Arguments arrive as strings. The parse functions of the cart prove the
// contracts at build time; a bad argument throws a RangeError.
import { applyDiscount, lineLabel, lineTotal, parsePercent, parsePrice, parseQuantity, percentOff, roundCents } from "./cart";

const argumentsStart = 2;
const [priceArgument = "", quantityArgument = "", discountArgument = "0", percentArgument = "0"] =
  process.argv.slice(argumentsStart);

/**
 * The label and total of the cart line the arguments describe.
 * @returns {string} The line, as text.
 */
const describeLine = (): string => {
  const quantity = parseQuantity(Number(quantityArgument));
  const line = lineTotal(parsePrice(Number(priceArgument)), quantity);
  const afterDiscount = applyDiscount(line, parsePrice(Number(discountArgument)));
  const rate = parsePercent(Number(percentArgument));
  const total = roundCents(percentOff(afterDiscount, rate));
  return `${lineLabel("item", quantity)}: ${total}`;
};

try {
  console.log(describeLine());
} catch (error) {
  if (!(error instanceof RangeError)) {
    throw error;
  }
  console.error(error.message);
  process.exitCode = 1;
}
