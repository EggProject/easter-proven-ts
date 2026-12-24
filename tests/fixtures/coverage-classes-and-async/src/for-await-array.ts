import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

async function price(): Promise<PositiveOrZeroNumber> {
  return 1;
}
export async function last(): Promise<PositiveOrZeroNumber> {
  let found = 0;
  for await (const value of [price()]) {
    found = value;
  }
  return found;
}
