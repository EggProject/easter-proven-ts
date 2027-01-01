import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

function read(reader: () => PositiveOrZeroNumber): PositiveOrZeroNumber {
  return reader();
}
export function price(): PositiveOrZeroNumber {
  const lowest = (): number => -1;
  return read(lowest);
}
export function priceCorrect(): PositiveOrZeroNumber {
  return read((): PositiveOrZeroNumber => 1);
}
