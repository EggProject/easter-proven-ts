// Usage: node dist/cli.js <price> <quantity> [discount] [percent]
// Arguments arrive as strings. The parse functions of the cart prove the
// contracts at build time; a bad argument throws a RangeError.
import { applyDiscount, lineLabel, lineTotal, parsePercent, parsePrice, parseQuantity, percentOff, roundCents } from "./cart";

const [, , priceArgument = "", quantityArgument = "", discountArgument = "0", percentArgument = "0"] = process.argv;

try {
  const quantity = parseQuantity(Number(quantityArgument));
  const line = lineTotal(parsePrice(Number(priceArgument)), quantity);
  const afterDiscount = applyDiscount(line, parsePrice(Number(discountArgument)));
  const total = roundCents(percentOff(afterDiscount, parsePercent(Number(percentArgument))));
  console.log(`${lineLabel("item", quantity)}: ${total}`);
} catch (error) {
  if (error instanceof RangeError) {
    console.error(error.message);
    process.exitCode = 1;
  } else {
    throw error;
  }
}
