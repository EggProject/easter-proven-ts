import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Part {
  price: PositiveOrZeroNumber;
}

interface PlainPart {
  price: number;
}

const lowered: PlainPart[] = [];

export function keptWrong(options: { part?: PlainPart }): PositiveOrZeroNumber {
  const own: Part = { price: 5 };
  const { part = own } = options;
  lowered.push(part);
  for (const one of lowered) {
    one.price = -1;
  }
  return own.price;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
