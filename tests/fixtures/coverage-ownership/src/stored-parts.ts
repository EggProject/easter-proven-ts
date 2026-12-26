import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Part {
  price: PositiveOrZeroNumber;
}

interface PlainPart {
  price: number;
}

const kept: Part[] = [];
const lowered: PlainPart[] = [];

export function keptAll(parts: readonly Part[]): PositiveOrZeroNumber {
  for (const part of parts) {
    kept.push(part);
  }
  return 0;
}

export function keptAllWrong(parts: readonly Part[]): PositiveOrZeroNumber {
  let last: PositiveOrZeroNumber = 0;
  for (const part of parts) {
    last = part.price;
    kept.push(part);
  }
  return last - 1;
}

export function keptWrong(options: { part?: PlainPart }): PositiveOrZeroNumber {
  const own: Part = { price: 5 };
  const { part = own } = options;
  lowered.push(part);
  for (const one of lowered) {
    one.price = -1;
  }
  return own.price;
}
