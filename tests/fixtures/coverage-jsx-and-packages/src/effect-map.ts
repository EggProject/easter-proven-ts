import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

import { Effect } from "effect";
function need(price: PositiveOrZeroNumber): number {
  return price;
}
export function price(): Effect.Effect<number> {
  return Effect.map(Effect.succeed(1), (value: number): number => need(Math.max(0, Math.min(1, value > 0 ? value : 0))));
}
export function priceWrong(): Effect.Effect<number> {
  return Effect.map(Effect.succeed(1), (value: number): number => need(value - 2));
}
