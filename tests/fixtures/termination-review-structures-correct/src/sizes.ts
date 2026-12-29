import type { PositiveOrZeroInteger } from "@easter-proven-ts/types";

// A default that changes nothing keeps the size of the other parameters.
export function besideASet(
  left: readonly number[],
  seen: Set<number> = new Set<number>(),
): number {
  return left.length === 0 ? seen.size : besideASet(left.slice(1), seen);
}

export function ownDefault(left: PositiveOrZeroInteger = 5): number {
  return left === 0 ? 0 : 1 + ownDefault(left - 1);
}

export function sumWithALength(values: readonly number[]): number {
  const [first, ...rest] = values;
  if (values.length === 0) {
    return 0;
  }
  return first + sumWithALength(rest);
}

export function sumWithAPattern([first, ...rest]: readonly number[]): number {
  return first === undefined ? 0 : first + sumWithAPattern(rest);
}

export function takenFromTheRest(values: readonly string[]): number {
  const [first, ...rest] = values;
  if (first === undefined) {
    return 0;
  }
  const last = rest.pop();
  return last === undefined ? 1 : 2 + takenFromTheRest(rest);
}

export function* keptUntilTheStart(list: readonly number[]): Generator<number> {
  if (list.length === 0) {
    return;
  }
  const copy = [...list];
  copy.pop();
  const inner = keptUntilTheStart(copy);
  yield* inner;
  yield 1;
}
