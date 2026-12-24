import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

const bytes = new Uint8Array([1, 2]);
export function last(): PositiveOrZeroNumber {
  let found = 0;
  bytes.forEach((byte: number): void => {
    found = byte;
  });
  return found;
}
export function counted(): PositiveOrZeroNumber {
  return [...bytes.keys()].length + [...bytes.values()].length + [...bytes.entries()].length + [...bytes[Symbol.iterator]()].length - 1;
}
