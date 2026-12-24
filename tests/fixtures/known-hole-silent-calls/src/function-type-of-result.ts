import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export const callback: () => PositiveOrZeroNumber = (): number => -1;

export function returned(): () => PositiveOrZeroNumber {
  const lowest = (): number => -1;
  return lowest;
}

export function returnedDeclaration(): () => PositiveOrZeroNumber {
  function lowest(): number {
    return -1;
  }
  return lowest;
}

export function returnedBuiltIn(): (text: string) => PositiveOrZeroNumber {
  return Number.parseFloat;
}

export function assignedLater(): number {
  let read: () => PositiveOrZeroNumber = (): PositiveOrZeroNumber => 1;
  read = (): number => -1;
  return read();
}

function readBy(read: () => PositiveOrZeroNumber): number {
  return read();
}

export function passed(): number {
  return readBy((): number => -1);
}

export function passedByDefault(read: () => PositiveOrZeroNumber = (): number => -1): number {
  return read();
}
export function returnedAsync(): () => Promise<PositiveOrZeroNumber> {
  const lowest = async (): Promise<number> => -1;
  return lowest;
}
