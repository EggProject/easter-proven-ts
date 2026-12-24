import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function changed(): number {
  const container = globalThis as unknown as { price: PositiveOrZeroNumber };
  container.price = 1;
  return container.price;
}
export function changedWrong(): number {
  const container = globalThis as unknown as { price: PositiveOrZeroNumber };
  container.price = -1;
  return container.price;
}
