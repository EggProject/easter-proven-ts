// TypeScript uses "types" at the top level of the package.json in the folder, and Node.js "main".
import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
import { lowest } from "../modules/typed";

export function stored(): number {
  const price: PositiveOrZeroNumber = lowest();
  return price;
}
