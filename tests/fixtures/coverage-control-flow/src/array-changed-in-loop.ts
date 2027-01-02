import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function arrayPush(values: readonly number[]): PositiveOrZeroNumber {
  const list: PositiveOrZeroNumber[] = [];
  for (const value of values) {
    if (value > 0 && Number.isFinite(value)) { list.push(value); }
  }
  let largest = 0;
  for (const item of list) { largest = Math.max(largest, item); }
  return largest;
}
export function arrayPushPlain(values: readonly number[]): PositiveOrZeroNumber {
  const list: number[] = [];
  for (const value of values) {
    if (value > 0 && Number.isFinite(value)) { list.push(value); }
  }
  let largest = 0;
  for (const item of list) { largest = Math.max(largest, item); }
  return largest;
}
export function arrayLength(values: readonly number[]): PositiveOrZeroNumber {
  const list: number[] = [];
  for (const value of values) { list.push(value); }
  return list.length;
}
export function arrayLengthWrong(values: readonly number[]): PositiveOrZeroNumber {
  const list: number[] = [1];
  for (const value of values) { list.push(value); }
  return list.length === 1 ? 0 : -1;
}
export function sameLength(values: readonly number[]): PositiveOrZeroNumber {
  const list: number[] = [];
  for (const value of values) { list.push(value); }
  return values.length - list.length;
}
export function symbolicWrite(count: number): PositiveOrZeroNumber {
  const list: number[] = [0, 0, 0];
  for (let index = 0; index < list.length; index++) { list[index] = index; }
  let largest = 0;
  for (const item of list) { largest = item; }
  return largest;
}
export function symbolicWriteWrong(count: number): PositiveOrZeroNumber {
  const list: number[] = [0, 0, 0];
  for (let index = 0; index < count; index++) { list[index] = -index; }
  let largest = 0;
  for (const item of list) { largest = item; }
  return largest;
}
export function nestedPush(rows: readonly (readonly PositiveOrZeroNumber[])[]): PositiveOrZeroNumber {
  const flat: number[] = [];
  for (const row of rows) { for (const cell of row) { flat.push(cell); } }
  let last = 0;
  for (const cell of flat) { last = cell; }
  return last;
}
export function nestedPushWrong(rows: readonly (readonly number[])[]): PositiveOrZeroNumber {
  const flat: number[] = [];
  for (const row of rows) { for (const cell of row) { flat.push(cell); } }
  let last = 0;
  for (const cell of flat) { last = cell; }
  return last;
}
// forEach does not visit what its callback adds.
export function addedByACallback(): PositiveOrZeroNumber {
  const list: number[] = [1, 2];
  let seen: number = 0;
  list.forEach((one: number): void => {
    list.push(one);
    seen = seen + 1;
  });
  return 2 - seen;
}
export function addedByACallbackWrong(): PositiveOrZeroNumber {
  const list: number[] = [1, 2];
  let seen: number = 0;
  list.forEach((one: number): void => {
    list.push(one);
    seen = seen + 1;
  });
  return 1 - seen;
}
