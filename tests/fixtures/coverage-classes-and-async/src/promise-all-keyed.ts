import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

async function price(): Promise<PositiveOrZeroNumber> {
  return 1;
}
export async function read(): Promise<PositiveOrZeroNumber> {
  const prices = await Promise.allKeyed({ tea: price() });
  const outcomes = await Promise.allSettledKeyed({ tea: price() });
  return outcomes.tea.status === "fulfilled" ? prices.tea : 0;
}
