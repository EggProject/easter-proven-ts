import type { PositiveNumber } from "@easter-proven-ts/types";

class Prices {
  static [name: string]: PositiveNumber;
}

export function stored(): void {
  Prices["first"] = 1;
}

export function storedWrong(): void {
  Prices["first"] = -1;
}

export function namedWrong(): void {
  Prices.second = -1;
}
