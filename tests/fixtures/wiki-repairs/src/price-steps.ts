import type { PositiveOrZeroInteger } from "@easter-proven-ts/types";

export function priceAfter(steps: PositiveOrZeroInteger): number {
  let price = 0;
  for (let step = 0; step < steps; step += 1) {
    price += 0.1;
  }
  return price;
}
