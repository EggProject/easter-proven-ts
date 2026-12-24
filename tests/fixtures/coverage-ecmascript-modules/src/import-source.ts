import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

import source prices from "./price-list.wasm";
export function known(): PositiveOrZeroNumber {
  return prices instanceof WebAssembly.Module ? 1 : -1;
}
