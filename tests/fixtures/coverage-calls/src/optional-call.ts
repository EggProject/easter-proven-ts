import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function read(reader?: () => PositiveOrZeroNumber): PositiveOrZeroNumber {
  const price = reader?.();
  return price === undefined ? 0 : price;
}
