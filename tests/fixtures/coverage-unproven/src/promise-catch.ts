import type { NonNegative } from "@easter-proven-ts/types";

declare function lookup(name: string): Promise<NonNegative>;

export async function priceOrZero(name: string): Promise<NonNegative> {
  return lookup(name).catch((): NonNegative => 0);
}
