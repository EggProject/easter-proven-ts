import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
import { priced } from "price-tools";

export function next(name: string): PositiveOrZeroNumber {
  const { count } = priced(name);
  return count > 5 ? 0 : 1;
}
