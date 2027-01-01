import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Reader {
  readonly read: () => PositiveOrZeroNumber;
}
export function reader(): Reader {
  return { read: (): number => -1 };
}

export function readers(): readonly (() => PositiveOrZeroNumber)[] {
  return [(): number => -1];
}

export function readersByName(): Map<string, () => PositiveOrZeroNumber> {
  return new Map([["tea", (): number => -1]]);
}

export function written(store: { read: () => PositiveOrZeroNumber }): void {
  store.read = (): number => -1;
}

export class Till {
  readonly read: () => PositiveOrZeroNumber = (): number => -1;
}
export function readerCorrect(): Reader {
  return { read: (): PositiveOrZeroNumber => 1 };
}
export function readersCorrect(): readonly (() => PositiveOrZeroNumber)[] {
  return [(): PositiveOrZeroNumber => 1];
}
