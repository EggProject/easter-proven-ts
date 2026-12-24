import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

import { lowest } from "price-list";
export function read(): PositiveOrZeroNumber {
  return lowest();
}
