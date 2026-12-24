import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

async function price(): Promise<PositiveOrZeroNumber> {
  return 1;
}
export async function read(): Promise<PositiveOrZeroNumber> {
  const [outcome] = await Promise.allSettled([price()]);
  return outcome.status === "fulfilled" ? outcome.value : 0;
}
