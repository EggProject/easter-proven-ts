import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

async function price(): Promise<PositiveOrZeroNumber> {
  return 1;
}
export const lowest: PositiveOrZeroNumber = await price();
export const lowestWrong: PositiveOrZeroNumber = (await price()) - 2;
