import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

async function price(): Promise<PositiveOrZeroNumber> {
  return 1;
}
export async function collected(): Promise<PositiveOrZeroNumber[]> {
  return await Array.fromAsync([price()]);
}
