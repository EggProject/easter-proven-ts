import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

declare function lookup(name: string): Promise<PositiveOrZeroNumber>;

export async function priceOrZero(name: string): Promise<PositiveOrZeroNumber> {
  return lookup(name).catch((): PositiveOrZeroNumber => 0);
}
