// TypeScript finds right/lowest.ts through "typesVersions" of the package.json in the folder, and Node.js runs "main".
import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
import { lowest } from "../modules/versioned";

export function stored(): number {
  const price: PositiveOrZeroNumber = lowest();
  return price;
}
