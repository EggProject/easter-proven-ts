import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}

class Counted {
  make(): PositiveOrZeroNumber {
    return 1;
  }
}

class Measured {
  make(): number {
    return -1;
  }
}

function made(source: Counted | Measured): number {
  const item: Item = { price: source.make() };
  return item.price;
}

export function madeByMethod(): number {
  return made(new Measured());
}

type Reader = (() => PositiveOrZeroNumber) | (() => number);

function read(reader: Reader): number {
  const item: Item = { price: reader() };
  return item.price;
}

export function readByFunction(): number {
  return read((): number => -1);
}
export function madeCorrectly(source: Counted | { make(): PositiveOrZeroNumber }): PositiveOrZeroNumber {
  return source.make();
}
