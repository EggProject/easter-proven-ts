// TypeScript uses "types" in "imports" of package.json, and Node.js the default.
import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
import { lowest } from "#lowest";

export function stored(): number {
  const price: PositiveOrZeroNumber = lowest();
  return price;
}
