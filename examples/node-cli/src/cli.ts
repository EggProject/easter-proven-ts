// Usage: node dist/cli.js <price> <quantity> [discount] [percent]
// Arguments arrive as strings. The parse functions of the cart prove the
// contracts at build time; a bad argument throws a RangeError. The line is
// an Item in a Cart, whose fields carry their contracts into the proofs.
import {
  addItem,
  applyDiscount,
  emptyCart,
  firstLineTotal,
  lineLabel,
  parseItem,
  parsePercent,
  parsePrice,
  percentOff,
  roundCents,
} from "./cart";

const argumentsStart = 2;
const [priceArgument = "", quantityArgument = "", discountArgument = "0", percentArgument = "0"] =
  process.argv.slice(argumentsStart);

/**
 * The label and total of the cart line the arguments describe.
 * @returns The line, as text.
 */
const describeLine = (): string => {
  const item = parseItem("item", Number(priceArgument), Number(quantityArgument));
  // The cart takes ownership of item (addItem), so its label is read before the call.
  const label = lineLabel(item.name, item.quantity);
  const line = firstLineTotal(addItem(emptyCart(), item));
  const afterDiscount = applyDiscount(line, parsePrice(Number(discountArgument)));
  const rate = parsePercent(Number(percentArgument));
  const total = roundCents(percentOff(afterDiscount, rate));
  return `${label}: ${total}`;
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
