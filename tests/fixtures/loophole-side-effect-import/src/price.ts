import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
import "#patch";
import "./patch.data";
import "./styles.css";

export function price(value: number): PositiveOrZeroNumber {
  return Number.isFinite(value) ? Math.max(value, 0) : 0;
}
