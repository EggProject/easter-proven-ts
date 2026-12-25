// TypeScript uses the condition that "customConditions" of tsconfig.json names, and Node.js the default.
import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
import { lowest } from "shop/condition";

export function stored(): number {
  const price: PositiveOrZeroNumber = lowest();
  return price;
}
