import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
import { total } from "price-tools";

export function next(name: string): PositiveOrZeroNumber {
  const count = total(name);
  return count > 5 ? 0 : 1;
}
