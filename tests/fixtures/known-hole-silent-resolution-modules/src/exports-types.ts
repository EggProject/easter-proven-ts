// TypeScript uses "types" in "exports" of package.json, and Node.js the default.
import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
import { lowest } from "shop/types";

export function stored(): number {
  const price: PositiveOrZeroNumber = lowest();
  return price;
}
