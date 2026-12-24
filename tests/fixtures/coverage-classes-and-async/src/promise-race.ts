import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

async function price(): Promise<PositiveOrZeroNumber> {
  return 1;
}
export async function read(): Promise<PositiveOrZeroNumber> {
  return await Promise.race([price()]);
}
