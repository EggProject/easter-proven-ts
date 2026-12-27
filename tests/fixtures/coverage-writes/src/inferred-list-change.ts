import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Holder<Inner> {
  inner: Inner;
}

function same<Value>(value: Value): Value {
  return value;
}

function hold<Inner>(inner: Inner): Holder<Inner> {
  return { inner };
}

export function changed(prices: number[]): void {
  same(prices)[0] = -1;
  hold(prices).inner.push(-1);
}

export function elementWrong(prices: PositiveOrZeroNumber[]): void {
  same(prices)[0] = -1;
}

export function pushWrong(prices: PositiveOrZeroNumber[]): void {
  hold(prices).inner.push(-1);
}

export function eitherWrong(prices: PositiveOrZeroNumber[] | number[]): void {
  prices.push(-1);
}
