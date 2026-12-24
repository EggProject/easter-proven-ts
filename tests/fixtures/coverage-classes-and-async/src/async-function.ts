import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export async function price(): Promise<PositiveOrZeroNumber> {
  return 1;
}
export async function priceWrong(): Promise<PositiveOrZeroNumber> {
  return -1;
}
