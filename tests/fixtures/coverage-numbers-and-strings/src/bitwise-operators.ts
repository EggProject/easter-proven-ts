import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function lowByte(value: number): PositiveOrZeroNumber {
  return value & 255;
}

export function lowByteWrong(value: number): PositiveOrZeroNumber {
  return value & -256;
}

export function marked(value: number): PositiveOrZeroNumber {
  let flags = value;
  flags &= 7;
  flags |= 8;
  flags ^= 1;
  return flags;
}

export function markedWrong(value: number): PositiveOrZeroNumber {
  let flags = value;
  flags |= 8;
  return flags;
}
