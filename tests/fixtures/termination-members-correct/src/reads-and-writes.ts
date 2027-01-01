// A read of a field runs a getter and no setter, and a plain write runs a setter and no
// getter. Only a class that does the other thing has a field with the same name here.

const written: number[] = [];
const read: number[] = [];

export class OnlyWritten {
  public set price(value: number) {
    written.push(value);
  }
}

export class OnlyRead {
  public get count(): number {
    read.push(1);
    return 1;
  }
}

interface Box {
  readonly price: number;
}

interface Counter {
  count: number;
}

export function readInTraversal(boxes: readonly Box[]): number {
  let last = 0;
  for (const box of boxes) {
    last = box.price;
  }
  return last;
}

export function readWithAnIndex(boxes: readonly Box[]): number {
  let last = 0;
  for (let index = 0; index < boxes.length; index++) {
    last = boxes[index]?.price ?? 0;
  }
  return last;
}

export function readByPatternAndSpread(boxes: readonly Box[]): number {
  let last = 0;
  for (const box of boxes) {
    const { price } = box;
    const copy = { ...box };
    ({ price: last } = box);
    last = price + copy.price;
  }
  return last;
}

export function writtenInTraversal(counters: readonly Counter[]): void {
  for (const counter of counters) {
    counter.count = 1;
  }
}

export function writtenByPattern(counters: readonly Counter[]): void {
  for (const counter of counters) {
    [counter.count] = [1];
    ({ next: counter.count } = { next: 2 });
  }
}
