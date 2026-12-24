import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
import lowest from "./exported-default-value";

const price: PositiveOrZeroNumber = 1;
export default price;
export function read(): PositiveOrZeroNumber {
  return lowest;
}
export function readWrong(): PositiveOrZeroNumber {
  return lowest - 2;
}
