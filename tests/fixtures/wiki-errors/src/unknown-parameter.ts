import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function parsePrice(raw: unknown): PositiveOrZeroNumber {
  if (typeof raw !== "number" || !Number.isFinite(raw) || raw < 0) {
    throw new RangeError("invalid price");
  }
  return raw;
}
