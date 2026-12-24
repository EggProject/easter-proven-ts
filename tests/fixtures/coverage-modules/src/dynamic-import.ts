import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function price(): PositiveOrZeroNumber {
  return 1;
}
export async function read(): Promise<PositiveOrZeroNumber> {
  const prices = await import("./dynamic-import");
  return prices.price();
}
export async function readWrong(): Promise<PositiveOrZeroNumber> {
  const prices = await import("./dynamic-import");
  return prices.price() - 2;
}
