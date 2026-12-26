import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber {
  return -1;
}
export interface Item {
  price: PositiveOrZeroNumber;
}
declare function patch(given: unknown): void;
interface Box {
  inside: unknown;
}
class Reader {
  read(item: Item): number {
    return item.price;
  }
}
export function throughName(reader: Reader): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  const hidden: unknown = reader;
  patch(hidden);
  const price = reader.read(item);
  return item.price - 5;
}
function log(given: unknown): void {
  patch(given);
}
export function throughFunction(reader: Reader): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  log(reader);
  const price = reader.read(item);
  return item.price - 5;
}
export function throughField(reader: Reader): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  const box: Box = { inside: reader };
  patch(box);
  const price = reader.read(item);
  return item.price - 5;
}
