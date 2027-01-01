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
export function returnedCorrectly(): () => number {
  return (): PositiveOrZeroNumber => 1;
}
export function passedCorrectly(): number {
  return readBy((): PositiveOrZeroNumber => 1);
}
export function settled(read: () => number): void {
  void Promise.resolve(read).then((kept: () => PositiveOrZeroNumber): void => {
    console.log(kept());
  });
}
export function settledCorrectly(read: () => PositiveOrZeroNumber): Promise<() => PositiveOrZeroNumber> {
  void Promise.resolve(read).then((kept: () => PositiveOrZeroNumber): void => {
    console.log(kept());
  });
  return Promise.resolve(read);
}
export function recorded(
  read: () => Record<string, PositiveOrZeroNumber>,
): () => Record<string, PositiveOrZeroNumber> {
  return read;
}
class Shop {
  lowest(): PositiveOrZeroNumber {
    return 0;
  }
}
export function completed(methods: Omit<Shop, "title"> & { title?: string }): Shop & { title: string } {
  return { ...methods, title: "tea" };
}
export function assigned(): Shop {
  return Object.assign(new Shop(), {
    lowest(): PositiveOrZeroNumber {
      return 1;
    },
  });
}
