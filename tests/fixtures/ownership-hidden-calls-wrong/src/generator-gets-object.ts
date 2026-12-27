import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber {
  return -1;
}
export interface Item {
  price: PositiveOrZeroNumber;
}
export interface Plain {
  price: number;
}
const saved: Plain[] = [];
export function spoil(): void {
  for (const one of saved) {
    one.price = -1;
  }
}
function* receives(): Generator<undefined, void, Plain> {
  const given: Plain = yield undefined;
  saved.push(given);
}
export function sent(item: Item): PositiveOrZeroNumber {
  const running = receives();
  running.next();
  running.next(item);
  spoil();
  return item.price;
}
