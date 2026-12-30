import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Good {
  price: PositiveOrZeroNumber;
  count: PositiveOrZeroNumber;
}
interface Plain {
  price: PositiveOrZeroNumber;
  count: number;
}
export function stored(isFirst: boolean, key: "first" | "second"): number {
  const one: Good = { price: 1, count: 1 };
  const other: Good = { price: 2, count: 2 };
  const own: { first: Good; second: Good } = { first: one, second: other };
  own[key] = isFirst ? one : other;
  return one.count;
}
export function keyWrong(isFirst: boolean, key: "first" | "second"): PositiveOrZeroNumber {
  const one: Good = { price: 1, count: 1 };
  const other: Good = { price: 2, count: 2 };
  const own: { first: Plain; second: Plain } = { first: { price: 1, count: 1 }, second: { price: 1, count: 1 } };
  own[key] = isFirst ? one : other;
  own.first.count = -1;
  return one.count;
}
export function listWrong(isFirst: boolean): PositiveOrZeroNumber {
  const one: Good = { price: 1, count: 1 };
  const other: Good = { price: 2, count: 2 };
  const first: Plain[] = [];
  const second: Plain[] = [];
  (isFirst ? first : second).push(isFirst ? one : other);
  const got = first[0];
  if (got !== undefined) {
    got.count = -1;
  }
  return one.count;
}
