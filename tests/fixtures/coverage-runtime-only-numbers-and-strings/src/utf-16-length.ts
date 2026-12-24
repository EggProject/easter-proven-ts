import type { PositiveInteger } from "@easter-proven-ts/types";

export function remaining(): PositiveInteger {
  const text = "\u{1F600}";
  return 2 - text.length;
}
