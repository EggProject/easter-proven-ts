import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Reader {
  read(): PositiveOrZeroNumber;
}
export function ofAFunction(read: () => PositiveOrZeroNumber): number {
  return read();
}
export function ofAMethod(reader: Reader): number {
  return reader.read();
}
