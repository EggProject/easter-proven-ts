import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function keptWhenPresent(keep: ((price: PositiveOrZeroNumber) => number) | undefined, price: PositiveOrZeroNumber): number {
  if (keep === undefined) {
    return 0;
  }
  return keep(price);
}

function amount(kind: "tea"): PositiveOrZeroNumber;
function amount(kind: "milk"): PositiveOrZeroNumber;
function amount(kind: "tea" | "milk"): PositiveOrZeroNumber {
  return kind === "tea" ? 1 : 2;
}
export function milkPrice(): PositiveOrZeroNumber {
  return amount("milk");
}

export function testedResult(read: () => number): PositiveOrZeroNumber {
  const price = read();
  if (!Number.isFinite(price) || price < 0) {
    throw new RangeError("invalid price");
  }
  return price;
}

export function stoppedFor(kind: string): never {
  throw new RangeError(`unknown kind ${kind}`);
}

export function testedAmount(amountFromOutside: number): PositiveOrZeroNumber {
  if (!Number.isFinite(amountFromOutside) || amountFromOutside < 0) {
    throw new RangeError("invalid amount");
  }
  const price: PositiveOrZeroNumber = amountFromOutside;
  return price;
}

export function checked(price: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return price;
}

export function testedMap(price: number): ReadonlyMap<string, number> {
  if (!Number.isFinite(price) || price < 0) {
    throw new RangeError("invalid price");
  }
  return new Map<string, PositiveOrZeroNumber>([["tea", price]]);
}

export function larger(first: PositiveOrZeroNumber, second: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return first > second ? first : second;
}
