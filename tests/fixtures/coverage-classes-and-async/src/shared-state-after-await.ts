import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

let price: PositiveOrZeroNumber = 1;
export function changed(): void {
  price = 1;
}
export async function read(pause: Promise<void>): Promise<PositiveOrZeroNumber> {
  await pause;
  return price;
}
export async function readWrong(pause: Promise<void>): Promise<PositiveOrZeroNumber> {
  await pause;
  return price - 2;
}
