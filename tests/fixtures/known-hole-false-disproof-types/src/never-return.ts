import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

function stopped(): never {
  throw new RangeError("stopped");
}
export function amount(price: number): PositiveOrZeroNumber {
  if (!Number.isFinite(price) || price < 0) {
    stopped();
  }
  return price;
}

export function amountOrStopped(price: number): PositiveOrZeroNumber {
  (Number.isFinite(price) && price >= 0) || stopped();
  return price;
}

function endless(): never {
  while (true) {}
}
export function amountOrEndless(price: number): PositiveOrZeroNumber {
  if (!Number.isFinite(price) || price < 0) {
    endless();
  }
  return price;
}
