import type { NonEmptyString, NonNegative } from "@easter-proven-ts/types";

export function parsePrice(raw: unknown): NonNegative {
  const price = Number(raw);
  if (typeof raw !== "number" || !Number.isFinite(price) || price < 0) {
    throw new RangeError("invalid price");
  }
  return price;
}

export function parseName(raw: unknown): NonEmptyString {
  const name = String(raw);
  if (typeof raw !== "string" || name.length === 0) {
    throw new RangeError("invalid name");
  }
  return name;
}
