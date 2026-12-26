import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

function need(price: PositiveOrZeroNumber): number {
  return price;
}

export function writtenWrong(
  record: Record<string, number>,
): PositiveOrZeroNumber {
  let last = 1;
  delete record[(last = -1)];
  return last;
}
export function written(record: Record<string, number>): PositiveOrZeroNumber {
  let last = -1;
  delete record[(last = 1)];
  return last;
}
export function calledWrong(record: Record<string, number>): void {
  delete record[need(-1)];
}
export function called(record: Record<string, number>): void {
  delete record[need(1)];
}
export function inALoopWrong(
  record: Record<string, number>,
): PositiveOrZeroNumber {
  let last = 1;
  for (let index = 0; index < 3; index++) {
    delete record[(last = -1)];
  }
  return last;
}
