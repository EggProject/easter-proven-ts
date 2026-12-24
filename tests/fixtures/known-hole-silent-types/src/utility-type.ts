import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Item = { price: PositiveOrZeroNumber };

export function free(): Readonly<Item> {
  return { price: -1 };
}

export function present(): NonNullable<Item> {
  return { price: -1 };
}

export function notInferred(): NoInfer<Item> {
  return { price: -1 };
}

export function awaited(): Awaited<Item> {
  return { price: -1 };
}

export function excluded(): Exclude<Item | string, string> {
  return { price: -1 };
}

export function extracted(): Extract<Item | string, object> {
  return { price: -1 };
}
namespace Own {
  export type NoInfer<Value> = intrinsic;
}

export function notInferredByAnOwnType(): Own.NoInfer<Item> {
  return { price: -1 };
}
