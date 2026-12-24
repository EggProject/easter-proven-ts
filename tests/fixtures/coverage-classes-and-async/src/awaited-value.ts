import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

async function price(): Promise<PositiveOrZeroNumber> {
  return 1;
}
export async function read(): Promise<PositiveOrZeroNumber> {
  return await price();
}
export async function readWrong(): Promise<PositiveOrZeroNumber> {
  return (await price()) - 2;
}
