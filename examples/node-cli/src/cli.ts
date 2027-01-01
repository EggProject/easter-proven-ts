// Usage: node dist/cli.js <price> <quantity> [discount] [percent]
// Arguments arrive as strings. The parse functions of the cart prove the
// contracts at build time; a bad argument throws a RangeError. The price is
// looked up asynchronously (lookupPrice resolves to a PositiveOrZeroNumber). The line
// is an Item in a Cart, whose fields carry their contracts into the proofs.
import {
  addItem,
  applyDiscount,
  emptyCart,
  firstLineTotal,
  lineLabel,
  lookupPrice,
  parseItem,
  parsePercent,
  parsePrice,
  percentOff,
  roundCents,
} from "./cart.js";

const argumentsStart = 2;
const [priceArgument = "", quantityArgument = "", discountArgument = "0", percentArgument = "0"] =
  process.argv.slice(argumentsStart);

/**
 * The label and total of the cart line the arguments describe.
 * @returns The line, as text.
 */
const describeLine = async (): Promise<string> => {
  const price = await lookupPrice(Promise.resolve(Number(priceArgument)));
  const item = parseItem("item", price, Number(quantityArgument));
  const line = firstLineTotal(addItem(emptyCart(), item));
  const afterDiscount = applyDiscount(line, parsePrice(Number(discountArgument)));
  const rate = parsePercent(Number(percentArgument));
  const total = roundCents(percentOff(afterDiscount, rate));
  // An Item is readonly all the way down: it may be read after the cart got it.
  return `${lineLabel(item.name, item.quantity)}: ${total}`;
};

try {
  console.log(await describeLine());
} catch (error) {
  if (!(error instanceof RangeError)) {
    throw error instanceof Error ? error : new Error("unexpected value", { cause: error });
  }
  console.error(error.message);
  process.exitCode = 1;
}
