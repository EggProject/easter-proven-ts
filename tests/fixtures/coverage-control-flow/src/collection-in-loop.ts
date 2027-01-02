import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

// A caller can give a Set or an object with any number of elements.
export function counted(items: Set<number>): PositiveOrZeroNumber {
  let count = 0;
  for (const item of items) {
    count = count + 1;
  }
  return count;
}
export function countedWrong(items: Set<number>): PositiveOrZeroNumber {
  let count = 0;
  for (const item of items) {
    count = count - 1;
  }
  return count;
}
export function countedByACallbackWrong(items: Set<number>): PositiveOrZeroNumber {
  let count: number = 0;
  items.forEach((): void => {
    count = -1;
  });
  return count;
}
