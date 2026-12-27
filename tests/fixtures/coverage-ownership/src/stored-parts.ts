import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Part {
  price: PositiveOrZeroNumber;
}

const kept: Part[] = [];

export function keptAll(parts: readonly Part[]): PositiveOrZeroNumber {
  for (const part of parts) {
    kept.push(part);
  }
  return 0;
}

export function keptAllWrong(parts: readonly Part[]): PositiveOrZeroNumber {
  let last: PositiveOrZeroNumber = 0;
  for (const part of parts) {
    last = part.price;
    kept.push(part);
  }
  return last - 1;
}
