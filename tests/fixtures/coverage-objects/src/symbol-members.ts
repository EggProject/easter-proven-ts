import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function registered(): PositiveOrZeroNumber {
  const key = Symbol.for("price");
  return Symbol.keyFor(key) === "price" && key.description === "price" && key.toString() === "Symbol(price)" && key.valueOf() === key ? 1 : -1;
}
