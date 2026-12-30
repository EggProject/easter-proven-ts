import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Item = { price: PositiveOrZeroNumber };

export function free(): Readonly<Item> {
  return { price: 1 };
}

export function freeWrong(): Readonly<Item> {
  return { price: -1 };
}

export function present(): NonNullable<Item> {
  return { price: 1 };
}

export function presentWrong(): NonNullable<Item> {
  return { price: -1 };
}

export function notInferred(): NoInfer<Item> {
  return { price: 1 };
}

export function notInferredWrong(): NoInfer<Item> {
  return { price: -1 };
}

export function excluded(): Exclude<Item | string, string> {
  return { price: 1 };
}

export function excludedWrong(): Exclude<Item | string, string> {
  return { price: -1 };
}

export function extracted(): Extract<Item | string, object> {
  return { price: 1 };
}

export function extractedWrong(): Extract<Item | string, object> {
  return { price: -1 };
}
