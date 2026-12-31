import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function afterAThrowingGuard(prices: PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  if (prices.length === 0) {
    throw new RangeError("no prices");
  }
  return prices[0];
}

export function afterAPush(): PositiveOrZeroNumber {
  const prices: PositiveOrZeroNumber[] = [];
  prices.push(4);
  return prices[0];
}

export function lengthAfterAPush(prices: PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  const before = prices.length;
  prices.push(1);
  return prices.length === before + 1 ? 1 : -1;
}

export function lengthAfterAFill(prices: PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  const before = prices.length;
  prices.fill(1);
  return prices.length === before ? 1 : -1;
}

export function lengthAfterASplice(prices: PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  const before = prices.length;
  prices.splice(0, 0, 1);
  return prices.length === before + 1 ? 1 : -1;
}

export function lengthAfterAnUnshift(prices: PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  const before = prices.length;
  prices.unshift(1);
  return prices.length === before + 1 ? 1 : -1;
}

export function elementAfterAFill(prices: number[]): PositiveOrZeroNumber {
  prices.fill(1);
  const price = prices[0];
  return price === undefined ? 0 : price;
}

export function elementAfterItsWrite(prices: number[]): PositiveOrZeroNumber {
  prices[0] = 1;
  return prices[0];
}

export function lengthAfterAWrite(prices: number[]): PositiveOrZeroNumber {
  prices[2] = 1;
  return prices.length >= 3 ? 1 : -1;
}

export function lengthAfterAPop(prices: number[]): PositiveOrZeroNumber {
  const before = prices.length;
  prices.pop();
  return prices.length <= before ? 1 : -1;
}

export function lengthAfterAShift(prices: number[]): PositiveOrZeroNumber {
  const before = prices.length;
  prices.shift();
  return prices.length <= before ? 1 : -1;
}

export function lengthAfterAWriteToAnotherObject(prices: number[], item: { price: number }): PositiveOrZeroNumber {
  const before = prices.length;
  item.price = 1;
  return prices.length === before ? 1 : -1;
}

export function lengthAfterAForEach(prices: number[]): PositiveOrZeroNumber {
  const before = prices.length;
  prices.forEach((price: number): void => {
    console.log(price);
  });
  return prices.length === before ? 1 : -1;
}

export function lengthAfterAJoin(prices: number[]): PositiveOrZeroNumber {
  const before = prices.length;
  console.log(prices.join(" "));
  return prices.length === before ? 1 : -1;
}
export function lengthAfterAPushWrong(prices: PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  const before = prices.length;
  prices.push(1);
  return prices.length === before + 1 ? -1 : 1;
}

export function elementAfterItsWriteWrong(prices: number[]): PositiveOrZeroNumber {
  prices[0] = -1;
  return prices[0];
}
