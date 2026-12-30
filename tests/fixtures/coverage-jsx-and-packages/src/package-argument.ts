import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
import { Effect } from "effect";

export function price(): number {
  const result: unknown = Effect.runSync(Effect.succeed<PositiveOrZeroNumber>(1));
  return typeof result === "number" ? result : 0;
}

export function priceWrong(): number {
  const result: unknown = Effect.runSync(Effect.succeed<PositiveOrZeroNumber>(-1));
  return typeof result === "number" ? result : 0;
}
