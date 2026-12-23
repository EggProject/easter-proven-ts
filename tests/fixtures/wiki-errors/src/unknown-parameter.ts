import type { NonNegative } from "@easter-proven-ts/types";

export function parsePrice(raw: unknown): NonNegative {
  if (typeof raw !== "number" || !Number.isFinite(raw) || raw < 0) {
    throw new RangeError("invalid price");
  }
  return raw;
}
