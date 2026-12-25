// TypeScript finds suffixed.fake.ts through "moduleSuffixes" of tsconfig.json, and Node.js runs suffixed.js.
import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
import { lowest } from "../modules/suffixed";

export function stored(): number {
  const price: PositiveOrZeroNumber = lowest();
  return price;
}
