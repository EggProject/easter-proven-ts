// Usage: node dist/cli.js <price> <qty> [discount] [percent]
// Arguments arrive as strings; the contracts are enforced at runtime by the
// entry checks of the cart functions (a bad argument throws ContractViolation).
import { applyDiscount, lineLabel, lineTotal, percentOff, roundCents } from "./cart";

const [, , priceArg = "", qtyArg = "", discountArg = "0", percentArg = "0"] = process.argv;

try {
  const line = lineTotal(Number(priceArg), Number(qtyArg));
  const afterDiscount = applyDiscount(line, Number(discountArg));
  const total = roundCents(percentOff(afterDiscount, Number(percentArg)));
  console.log(`${lineLabel("item", Number(qtyArg))}: ${total}`);
} catch (error) {
  if (error instanceof Error && error.name === "ContractViolation") {
    console.error(error.message);
    process.exitCode = 1;
  } else {
    throw error;
  }
}
