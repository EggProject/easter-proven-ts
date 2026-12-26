import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
import type { Box } from "./calls-named-library-functions.js";
/** Its members have the names of functions, and hold objects. */
interface Settings {
  readonly toJSON: Box;
  readonly Number: Box;
  readonly parse: Box;
  next: Box | null;
}
export function settings(box: Box): Settings {
  const made: Settings = { toJSON: box, Number: box, parse: box, next: null };
  made.next = box;
  return made;
}
function run(text: string, boxes: readonly Box[]): number {
  const read: unknown = JSON.parse(text);
  let sum = Number(text) + JSON.stringify(read).length;
  for (const box of boxes) { sum += box.price; }
  return sum;
}
export function use(product: Box, boxes: readonly Box[]): PositiveOrZeroNumber {
  if (product.price !== 5) { return 0; }
  run("1", boxes);
  return product.price - 5;
}
