import type { PositiveOrZeroInteger } from "@easter-proven-ts/types";

// Code between a call and the body changes what the call gave.
export function assignedByADefault(left: PositiveOrZeroInteger, _more: number = (left = 5)): number {
  return left === 0 ? 0 : assignedByADefault(left - 1);
}

export function filledByADefault(list: number[], _more: number = list.push(1)): number {
  if (list.length === 0) {
    return 0;
  }
  list.pop();
  return filledByADefault(list);
}

export function filledInAPattern(list: number[], { more = list.push(1) }: { more?: number }): number {
  if (list.length === 0) {
    return more;
  }
  list.pop();
  return filledInAPattern(list, {});
}

const all: number[] = [1];
class Filled {
  public readonly more: number = all.push(1);
  public constructor(list: number[]) {
    if (list.length === 0) {
      return;
    }
    list.pop();
    new Filled(list);
  }
}
export function filledByAField(): number {
  return new Filled(all).more;
}

// The generator reads the list when somebody asks for its first value.
export function* filledBeforeTheStart(list: readonly number[]): Generator<number> {
  if (list.length === 0) {
    return;
  }
  const copy = [...list];
  copy.pop();
  const inner = filledBeforeTheStart(copy);
  copy.push(1);
  yield* inner;
}

// An element that is undefined does not show that the list has ended.
export function listWithoutElements(values: readonly number[]): number {
  const [first, ...rest] = values;
  if (first === undefined) {
    return values.length > 0 ? listWithoutElements(values) : 0;
  }
  return 1 + listWithoutElements(rest);
}
