import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
import { Effect } from "effect";

export function price(): number {
  return Effect.runSync(Effect.succeed<PositiveOrZeroNumber>(1));
}

export function priceWrong(): number {
  return Effect.runSync(Effect.succeed<PositiveOrZeroNumber>(-1));
}
