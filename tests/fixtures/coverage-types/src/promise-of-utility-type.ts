import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  readonly price: PositiveOrZeroNumber;
}
export async function settled(): Promise<Readonly<Item>> {
  return { price: 1 };
}

export async function settledWrong(): Promise<Readonly<Item>> {
  return { price: -1 };
}
