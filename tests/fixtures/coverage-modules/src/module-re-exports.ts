import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

import { amount } from "./module-re-exports";
export * from "./module-exports";
export * as prices from "./module-exports";
export { price as amount } from "./module-exports";
export type { Item as Product } from "./module-exports";
export function read(): PositiveOrZeroNumber {
  return amount();
}
export function readWrong(): PositiveOrZeroNumber {
  return amount() - 2;
}
