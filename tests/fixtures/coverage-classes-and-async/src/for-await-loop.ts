import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

async function* prices(): AsyncGenerator<number> {
  yield 1;
}
export async function counted(): Promise<PositiveOrZeroNumber> {
  let count = 0;
  for await (const price of prices()) {
    count = price > 1 ? 1 : 2;
  }
  return count;
}
export async function countedWrong(): Promise<PositiveOrZeroNumber> {
  let count = 0;
  for await (const price of prices()) {
    count = count - 1;
  }
  return count;
}
