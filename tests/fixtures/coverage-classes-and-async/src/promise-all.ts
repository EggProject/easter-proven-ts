import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

async function price(): Promise<PositiveOrZeroNumber> {
  return 1;
}
export async function read(): Promise<PositiveOrZeroNumber> {
  const [first] = await Promise.all([price()]);
  return first;
}
export async function readWrong(): Promise<PositiveOrZeroNumber> {
  const [first] = await Promise.all([price()]);
  return first - 2;
}
