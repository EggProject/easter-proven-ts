import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Box {
  price: number;
}

class Changer {
  public readonly box: Box = { price: 5 };
  public get drop(): number {
    this.box.price = -1;
    return 1;
  }
  public toString(): string {
    this.box.price = -1;
    return "";
  }
  public *[Symbol.iterator](): Generator<number> {
    this.box.price = -1;
    yield 1;
  }
}

function lowered(left: Box, right: Box): number {
  left.price = -1;
  return right.price;
}

function half(value: number): number {
  return value / 2;
}

export function pureCall(boxes: readonly Box[]): PositiveOrZeroNumber {
  if (!boxes.every((box: Box): boolean => box.price >= 0 && box.price < 9)) {
    return 0;
  }
  let last = 0;
  for (const box of boxes) {
    half(2);
    last = box.price;
  }
  return last;
}
export function getterWrong(changer: Changer): PositiveOrZeroNumber {
  const box = changer.box;
  if (!(box.price >= 0 && box.price < 9)) {
    return 0;
  }
  let last = 0;
  for (let index = 0; index < 3; index++) {
    last = box.price;
    changer.drop;
  }
  return last;
}
export function getterInPatternWrong(changer: Changer): PositiveOrZeroNumber {
  const box = changer.box;
  if (!(box.price >= 0 && box.price < 9)) {
    return 0;
  }
  let last = 0;
  for (let index = 0; index < 3; index++) {
    last = box.price;
    const { drop } = changer;
    void drop;
  }
  return last;
}
export function getterInSpreadWrong(changer: Changer): PositiveOrZeroNumber {
  const box = changer.box;
  if (!(box.price >= 0 && box.price < 9)) {
    return 0;
  }
  let last = 0;
  for (let index = 0; index < 3; index++) {
    last = box.price;
    ({ ...changer });
    changer["drop"];
  }
  return last;
}
export function textWrong(changer: Changer): PositiveOrZeroNumber {
  const box = changer.box;
  if (!(box.price >= 0 && box.price < 9)) {
    return 0;
  }
  let last = 0;
  for (let index = 0; index < 3; index++) {
    last = box.price;
    `${changer}`;
  }
  return last;
}
export function iteratorWrong(changer: Changer): PositiveOrZeroNumber {
  const box = changer.box;
  if (!(box.price >= 0 && box.price < 9)) {
    return 0;
  }
  let last = 0;
  for (let index = 0; index < 3; index++) {
    last = box.price;
    for (const _value of changer) {
    }
  }
  return last;
}
export function callbackWrong(box: Box, run: () => void): PositiveOrZeroNumber {
  if (!(box.price >= 0 && box.price < 9)) {
    return 0;
  }
  let last = 0;
  for (let index = 0; index < 3; index++) {
    last = box.price;
    run();
  }
  return last;
}
export function namedComparatorWrong(boxes: readonly Box[], box: Box): PositiveOrZeroNumber {
  if (!(box.price >= 0 && box.price < 9)) {
    return 0;
  }
  let last = 0;
  for (let index = 0; index < 3; index++) {
    last = box.price;
    boxes.toSorted(lowered);
  }
  return last;
}
