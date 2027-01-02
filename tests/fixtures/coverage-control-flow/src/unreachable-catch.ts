import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function afterADeclaration(): PositiveOrZeroNumber {
  try {
    const price = 1;
  } catch {
    return -1;
  }
  return 1;
}
export function afterAReturn(price: PositiveOrZeroNumber): PositiveOrZeroNumber {
  try {
    return price;
  } catch {
    return -1;
  }
}
export function afterAThrowWrong(price: PositiveOrZeroNumber): PositiveOrZeroNumber {
  try {
    if (price > 100) {
      throw new RangeError("too much");
    }
    return price;
  } catch {
    return -1;
  }
}
export function afterACallWrong(run: () => void): PositiveOrZeroNumber {
  try {
    run();
  } catch {
    return -1;
  }
  return 1;
}
