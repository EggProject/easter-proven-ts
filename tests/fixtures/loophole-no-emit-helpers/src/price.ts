import "./helpers";
import { lowest } from "./all";
import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function stored(): number {
  const price: PositiveOrZeroNumber = lowest();
  return price;
}
