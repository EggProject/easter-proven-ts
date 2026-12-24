// TypeScript finds the module through "paths" of tsconfig.json, and Node.js through "exports" of package.json.
import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
import { lowest } from "shop/paths";

export function stored(): number {
  const price: PositiveOrZeroNumber = lowest();
  return price;
}
